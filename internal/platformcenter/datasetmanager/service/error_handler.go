package service

import (
	"context"
	"errors"

	api "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	commonerrors "gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/business"
)

// handleError converts business layer errors to appropriate RPC errors
func handleError(ctx context.Context, err error, resourceType string) error {
	if err == nil {
		return nil
	}

	// Get logger from context
	logger := trace.GetLogger(ctx)

	// Handle specific business errors
	switch {
	case errors.Is(err, api.ErrNotFound):
		logger.Infof("%s not found error: %v", resourceType, err)
		// Return different error codes based on resource type
		switch resourceType {
		case "Dataset":
			return commonerrors.NewRPCErrorf(codes.DatasetNotFound, "%s", err.Error())
		case "Preprocessjob":
			return commonerrors.NewRPCErrorf(codes.PreprocessJobNotFound, "%s", err.Error())
		default:
			// Default to dataset not found for unknown resource types
			return commonerrors.NewRPCErrorf(codes.DatasetNotFound, "%s", err.Error())
		}
	case errors.Is(err, api.ErrValidation):
		logger.Infof("Validation error: %v", err)
		return commonerrors.NewRPCErrorf(codes.InvalidArguments, "%s", err.Error())
	case errors.Is(err, api.ErrPermissionDenied):
		logger.Infof("Permission denied error: %v", err)
		return commonerrors.NewRPCErrorf(codes.PermissionDenied, "%s", err.Error())
	case errors.Is(err, api.ErrUnauthenticated):
		logger.Infof("Unauthenticated error: %v", err)
		return commonerrors.NewRPCErrorf(codes.Unauthenticated, "%s", err.Error())
	case errors.Is(err, api.ErrAlreadyExists):
		logger.Infof("%s already exists error: %v", resourceType, err)
		return commonerrors.NewRPCErrorf(codes.DatasetAlreadyExists, "%s", err.Error())
	case errors.Is(err, business.ErrDatasetInUse):
		logger.Infof("%s in use error: %v", resourceType, err)
		return commonerrors.NewRPCErrorf(codes.DatasetInUse, "%s", err.Error())
	case errors.Is(err, business.ErrVersionInUse):
		logger.Infof("%s in use error: %v", resourceType, err)
		return commonerrors.NewRPCErrorf(codes.VersionInUse, "%s", err.Error())
	case errors.Is(err, api.ErrQuotaNotEnough):
		logger.Infof("Quota not enough error: %v", err)
		return commonerrors.NewRPCErrorf(codes.QuotaNotEnough, "%s", err.Error())
	case errors.Is(err, api.ErrInternal):
		logger.Errorf("Internal error: %v", err)
		// Log full error details for debugging while returning generic message to frontend
		return commonerrors.NewRPCErrorf(codes.UnknownInternalError, "internal server error: %v", err)
	default:
		// For unknown errors, log full details and return as internal error
		logger.Errorf("Unknown error type: %v, returning internal error", err)
		return commonerrors.NewRPCErrorf(codes.UnknownInternalError, "internal server error: %v", err)
	}
}

// handleDatasetError converts dataset business layer errors to appropriate RPC errors
func handleDatasetError(ctx context.Context, err error) error {
	return handleError(ctx, err, "Dataset")
}

// handlePreprocessJobError converts preprocess job business layer errors to appropriate RPC errors
func handlePreprocessJobError(ctx context.Context, err error) error {
	return handleError(ctx, err, "Preprocessjob")
}
