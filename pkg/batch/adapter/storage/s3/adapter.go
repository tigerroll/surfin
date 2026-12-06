// Package s3 provides an implementation of the storage.StorageAdapter interface
// for AWS S3 and S3-compatible storage services.
package s3

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/feature/s3/manager"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/mitchellh/mapstructure"

	storageAdapter "github.com/tigerroll/surfin/pkg/batch/adapter/storage"
	storageConfig "github.com/tigerroll/surfin/pkg/batch/adapter/storage/config"
	coreConfig "github.com/tigerroll/surfin/pkg/batch/core/config"
	"github.com/tigerroll/surfin/pkg/batch/support/util/logger"
)

// S3API defines the subset of S3 operations required by the s3Adapter.
type S3API interface {
	GetObject(ctx context.Context, params *s3.GetObjectInput, optFns ...func(*s3.Options)) (*s3.GetObjectOutput, error)
	ListObjectsV2(ctx context.Context, params *s3.ListObjectsV2Input, optFns ...func(*s3.Options)) (*s3.ListObjectsV2Output, error)
	DeleteObject(ctx context.Context, params *s3.DeleteObjectInput, optFns ...func(*s3.Options)) (*s3.DeleteObjectOutput, error)
	HeadObject(ctx context.Context, params *s3.HeadObjectInput, optFns ...func(*s3.Options)) (*s3.HeadObjectOutput, error)
}

// UploaderAPI defines the upload operations required by the manager.Uploader.
type UploaderAPI interface {
	Upload(ctx context.Context, input *s3.PutObjectInput, opts ...func(*manager.Uploader)) (*manager.UploadOutput, error)
}

// s3Adapter implements the storage.StorageAdapter interface for S3-compatible storage.
type s3Adapter struct {
	client   S3API
	uploader UploaderAPI
	cfg      storageConfig.StorageConfig
	name     string
}

var _ storageAdapter.StorageAdapter = (*s3Adapter)(nil)

// NewS3Adapter creates a new s3Adapter instance.
// It configures the AWS SDK v2 with the provided configuration, supporting
// both IAM roles (default) and static credentials.
func NewS3Adapter(ctx context.Context, cfg storageConfig.StorageConfig, name string) (storageAdapter.StorageAdapter, error) {
	opts := []func(*config.LoadOptions) error{
		config.WithRegion(cfg.Region),
	}

	if cfg.AccessKey != "" && cfg.SecretKey != "" {
		opts = append(opts, config.WithCredentialsProvider(
			credentials.NewStaticCredentialsProvider(cfg.AccessKey, cfg.SecretKey, ""),
		))
	}

	awsCfg, err := config.LoadDefaultConfig(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("failed to load AWS config: %w", err)
	}

	s3Options := func(o *s3.Options) {
		if cfg.Endpoint != "" {
			o.EndpointResolver = s3.EndpointResolverFromURL(cfg.Endpoint)
		}
		o.UsePathStyle = cfg.UsePathStyle
	}

	client := s3.NewFromConfig(awsCfg, s3Options)
	uploader := manager.NewUploader(client)

	return NewS3AdapterWithClient(client, uploader, cfg, name), nil
}

// NewS3AdapterWithClient creates a new s3Adapter instance with injected dependencies.
func NewS3AdapterWithClient(client S3API, uploader UploaderAPI, cfg storageConfig.StorageConfig, name string) storageAdapter.StorageAdapter {
	return &s3Adapter{
		client:   client,
		uploader: uploader,
		cfg:      cfg,
		name:     name,
	}
}

// Config returns the storage configuration associated with this adapter.
func (a *s3Adapter) Config() storageConfig.StorageConfig { return a.cfg }

// Type returns the storage type identifier (e.g., "s3").
func (a *s3Adapter) Type() string { return a.cfg.Type }

// Name returns the unique name of this connection.
func (a *s3Adapter) Name() string { return a.name }

// Close performs cleanup for the adapter. Currently, it is a no-op for S3.
func (a *s3Adapter) Close() error { return nil }

// Upload uploads data to the specified bucket and object name using the S3 manager.
func (a *s3Adapter) Upload(ctx context.Context, bucket, objectName string, data io.Reader, contentType string) error {
	if bucket == "" {
		bucket = a.cfg.BucketName
	}
	_, err := a.uploader.Upload(ctx, &s3.PutObjectInput{
		Bucket:      aws.String(bucket),
		Key:         aws.String(objectName),
		Body:        data,
		ContentType: aws.String(contentType),
	})
	return err
}

// Download retrieves an object from the specified bucket and object name.
// The caller is responsible for closing the returned io.ReadCloser.
func (a *s3Adapter) Download(ctx context.Context, bucket, objectName string) (io.ReadCloser, error) {
	if bucket == "" {
		bucket = a.cfg.BucketName
	}
	output, err := a.client.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(bucket),
		Key:    aws.String(objectName),
	})
	if err != nil {
		return nil, err
	}
	return output.Body, nil
}

// ListObjects lists objects within the specified bucket and prefix using pagination.
func (a *s3Adapter) ListObjects(ctx context.Context, bucket, prefix string, fn func(objectName string) error) error {
	if bucket == "" {
		bucket = a.cfg.BucketName
	}
	// Note: Paginator is not easily mockable with S3API interface directly.
	// For full testability, we might need a custom paginator wrapper,
	// but for now we use the client directly.
	// In a real scenario, we would mock the paginator or use ListObjectsV2 directly.
	paginator := s3.NewListObjectsV2Paginator(a.client.(*s3.Client), &s3.ListObjectsV2Input{
		Bucket: aws.String(bucket),
		Prefix: aws.String(prefix),
	})
	for paginator.HasMorePages() {
		page, err := paginator.NextPage(ctx)
		if err != nil {
			return err
		}
		for _, obj := range page.Contents {
			if err := fn(*obj.Key); err != nil {
				return err
			}
		}
	}
	return nil
}

// DeleteObject removes the specified object from the bucket.
func (a *s3Adapter) DeleteObject(ctx context.Context, bucket, objectName string) error {
	if bucket == "" {
		bucket = a.cfg.BucketName
	}
	_, err := a.client.DeleteObject(ctx, &s3.DeleteObjectInput{
		Bucket: aws.String(bucket),
		Key:    aws.String(objectName),
	})
	return err
}

// Exists checks if the specified object exists in the bucket using HeadObject.
func (a *s3Adapter) Exists(ctx context.Context, bucket, objectName string) (bool, error) {
	if bucket == "" {
		bucket = a.cfg.BucketName
	}
	_, err := a.client.HeadObject(ctx, &s3.HeadObjectInput{
		Bucket: aws.String(bucket),
		Key:    aws.String(objectName),
	})
	if err != nil {
		var nsk *types.NotFound
		if errors.As(err, &nsk) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

// S3Provider implements the storage.StorageProvider interface, managing the lifecycle of S3 connections.
type S3Provider struct {
	cfg         *coreConfig.Config
	connections map[string]storageAdapter.StorageAdapter
	mu          sync.RWMutex
}

// NewS3Provider creates a new S3Provider instance.
func NewS3Provider(cfg *coreConfig.Config) storageAdapter.StorageProvider {
	return &S3Provider{
		cfg:         cfg,
		connections: make(map[string]storageAdapter.StorageAdapter),
	}
}

// GetConnection retrieves or creates a StorageAdapter connection with the specified name.
func (p *S3Provider) GetConnection(name string) (storageAdapter.StorageAdapter, error) {
	p.mu.RLock()
	conn, ok := p.connections[name]
	p.mu.RUnlock()
	if ok {
		return conn, nil
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	// Double-check locking
	conn, ok = p.connections[name]
	if ok {
		return conn, nil
	}

	// Create new connection
	var storageCfg storageConfig.StorageConfig
	rawAdapterConfig := p.cfg.Surfin.AdapterConfigs
	adapterConfig, ok := rawAdapterConfig["storage"]
	if !ok {
		return nil, fmt.Errorf("no 'storage' adapter configuration found in Surfin.AdapterConfigs")
	}

	storageConfigsMap, ok := adapterConfig.(map[string]interface{})
	if !ok {
		return nil, fmt.Errorf("invalid 'storage' configuration format: expected map[string]interface{}")
	}

	namedConfig, ok := storageConfigsMap[name]
	if !ok {
		return nil, fmt.Errorf("storage configuration for name '%s' not found", name)
	}

	decoderConfig := &mapstructure.DecoderConfig{
		Result:           &storageCfg,
		WeaklyTypedInput: true,
		DecodeHook: mapstructure.ComposeDecodeHookFunc(
			mapstructure.StringToTimeHookFunc(time.RFC3339),
			mapstructure.StringToSliceHookFunc(","),
		),
		TagName: "yaml",
	}
	decoder, err := mapstructure.NewDecoder(decoderConfig)
	if err != nil {
		return nil, fmt.Errorf("failed to create decoder for storage config: %w", err)
	}
	if err := decoder.Decode(namedConfig); err != nil {
		return nil, fmt.Errorf("failed to decode storage config for '%s': %w", name, err)
	}

	if storageCfg.Type != p.Type() {
		return nil, fmt.Errorf("requested storage type '%s' does not match provider type '%s'", storageCfg.Type, p.Type())
	}

	conn, err = NewS3Adapter(context.Background(), storageCfg, name)
	if err != nil {
		return nil, fmt.Errorf("failed to create S3 adapter for '%s': %w", name, err)
	}

	p.connections[name] = conn
	logger.Infof("Created new S3 connection '%s'.", name)
	return conn, nil
}

// CloseAll closes all connections managed by this provider.
func (p *S3Provider) CloseAll() error {
	p.mu.Lock()
	defer p.mu.Unlock()

	for name, conn := range p.connections {
		if err := conn.Close(); err != nil {
			logger.Warnf("Failed to close S3 connection '%s': %v", name, err)
		}
		delete(p.connections, name)
	}
	return nil
}

// Type returns the type of resource handled by this provider ("s3").
func (p *S3Provider) Type() string {
	return "s3"
}

// ForceReconnect forces the closure and re-establishment of an existing connection.
func (p *S3Provider) ForceReconnect(name string) (storageAdapter.StorageAdapter, error) {
	p.mu.Lock()
	if conn, ok := p.connections[name]; ok {
		_ = conn.Close()
		delete(p.connections, name)
	}
	p.mu.Unlock()

	return p.GetConnection(name)
}
