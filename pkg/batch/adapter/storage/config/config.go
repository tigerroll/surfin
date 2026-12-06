// Package config defines the configuration structures for storage adapters.
package config

// StorageConfig holds configuration for a single storage connection.
type StorageConfig struct {
	// Type of storage (e.g., "gcs", "s3", "local", "ftp", "sftp").
	Type string `yaml:"type"`
	// BucketName is the default bucket name for operations.
	BucketName string `yaml:"bucket_name"`
	// CredentialsFile is the path to the credentials file (e.g., service account key for GCS).
	CredentialsFile string `yaml:"credentials_file"`
	// BaseDir is the base directory for local file system operations.
	BaseDir string `yaml:"base_dir"`

	// S3 specific fields
	// Endpoint is the custom endpoint URL for S3-compatible services (e.g., MinIO, R2).
	// Leave empty for standard AWS S3.
	Endpoint string `yaml:"endpoint"`
	// Region is the AWS region (e.g., "us-east-1").
	Region string `yaml:"region"`
	// AccessKey is the static access key for authentication.
	AccessKey string `yaml:"access_key"`
	// SecretKey is the static secret key for authentication.
	SecretKey string `yaml:"secret_key"`
	// UsePathStyle forces path-style addressing (e.g., s3.amazonaws.com/bucket/key).
	// Required for some S3-compatible emulators like MinIO or R2.
	UsePathStyle bool `yaml:"use_path_style"`
}

// DatasourcesConfig holds a map of named storage configurations.
type DatasourcesConfig map[string]StorageConfig
