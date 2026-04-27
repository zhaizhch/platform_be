// Package codes defines error codes for storage manager module.
package codes

import (
	"net/http"

	"google.golang.org/grpc/codes"
)

// storagemanager (async directory task) related error codes.
var (
	// StorageInvalidArguments invalid request arguments when calling storagemanager
	StorageInvalidArguments = Factory.RegisterCode(
		"140001",
		"StorageInvalidArguments",
		codes.InvalidArgument,
		http.StatusBadRequest)

	// DirectoryTaskEnqueueFailed means failed to persist / enqueue async directory task
	DirectoryTaskEnqueueFailed = Factory.RegisterCode(
		"140002",
		"DirectoryTaskEnqueueFailed",
		codes.Internal,
		http.StatusInternalServerError)

	// DirectoryTaskNotFound means async directory task not found
	DirectoryTaskNotFound = Factory.RegisterCode(
		"140003",
		"DirectoryTaskNotFound",
		codes.NotFound,
		http.StatusNotFound)

	// DirectoryTaskQueryFailed means failed to query async directory task from database
	DirectoryTaskQueryFailed = Factory.RegisterCode(
		"140004",
		"DirectoryTaskQueryFailed",
		codes.Internal,
		http.StatusInternalServerError)
)
