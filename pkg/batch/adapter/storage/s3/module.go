// Package s3 provides the Fx module for the S3 storage adapter.
package s3

import (
	"go.uber.org/fx"

	storageAdapter "github.com/tigerroll/surfin/pkg/batch/adapter/storage"
)

// Module is the Fx module for the S3 storage adapter.
// It provides the S3Provider to the application dependency graph,
// tagged for collection by the storage system.
var Module = fx.Options(
	fx.Provide(fx.Annotate(
		NewS3Provider,
		fx.As(new(storageAdapter.StorageProvider)),
		fx.ResultTags(`group:"storage_providers"`),
	)),
)
