package s3_test

import (
	"context"
	"io"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/feature/s3/manager"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/tigerroll/surfin/pkg/batch/adapter/storage/config"
	"github.com/tigerroll/surfin/pkg/batch/adapter/storage/s3"
)

// MockS3Client is a mock implementation of the S3API interface.
type MockS3Client struct{ mock.Mock }

func (m *MockS3Client) GetObject(ctx context.Context, params *s3.GetObjectInput, optFns ...func(*s3.Options)) (*s3.GetObjectOutput, error) {
	args := m.Called(ctx, params)
	return args.Get(0).(*s3.GetObjectOutput), args.Error(1)
}
func (m *MockS3Client) ListObjectsV2(ctx context.Context, params *s3.ListObjectsV2Input, optFns ...func(*s3.Options)) (*s3.ListObjectsV2Output, error) {
	args := m.Called(ctx, params)
	return args.Get(0).(*s3.ListObjectsV2Output), args.Error(1)
}
func (m *MockS3Client) DeleteObject(ctx context.Context, params *s3.DeleteObjectInput, optFns ...func(*s3.Options)) (*s3.DeleteObjectOutput, error) {
	args := m.Called(ctx, params)
	return args.Get(0).(*s3.DeleteObjectOutput), args.Error(1)
}
func (m *MockS3Client) HeadObject(ctx context.Context, params *s3.HeadObjectInput, optFns ...func(*s3.Options)) (*s3.HeadObjectOutput, error) {
	args := m.Called(ctx, params)
	return args.Get(0).(*s3.HeadObjectOutput), args.Error(1)
}

// MockUploader is a mock implementation of the UploaderAPI interface.
type MockUploader struct{ mock.Mock }

func (m *MockUploader) Upload(ctx context.Context, input *s3.PutObjectInput, opts ...func(*manager.Uploader)) (*manager.UploadOutput, error) {
	args := m.Called(ctx, input)
	return args.Get(0).(*manager.UploadOutput), args.Error(1)
}

func TestS3Adapter_Download(t *testing.T) {
	mockClient := new(MockS3Client)
	mockUploader := new(MockUploader)
	cfg := config.StorageConfig{BucketName: "my-bucket"}
	adapter := s3.NewS3AdapterWithClient(mockClient, mockUploader, cfg, "test-s3")

	// Set up mock expectations
	mockClient.On("GetObject", mock.Anything, mock.Anything).Return(&s3.GetObjectOutput{
		Body: io.NopCloser(strings.NewReader("hello world")),
	}, nil)

	// Execute the test
	rc, err := adapter.Download(context.Background(), "my-bucket", "test.txt")

	// Verify the results
	assert.NoError(t, err)
	content, _ := io.ReadAll(rc)
	assert.Equal(t, "hello world", string(content))
	mockClient.AssertExpectations(t)
}
