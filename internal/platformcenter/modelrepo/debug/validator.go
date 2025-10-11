package debug

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/domain"
)

// ValidateModelRevisionForCreation 验证模型版本实体是否可以创建
func ValidateModelRevisionForCreation(ctx context.Context, e *domain.ModelRevisionEntity) error {
	trace.GetLogger(ctx).Debug("Validating ModelRevisionEntity for creation")

	if e.Name == "" {
		return errors.NewRPCErrorf(codes.InvalidArguments, "name is required")
	}

	if e.ModelID.IsEmpty() {
		return errors.NewRPCErrorf(codes.InvalidArguments, "model_id is required")
	}

	if e.SourceID.IsEmpty() {
		return errors.NewRPCErrorf(codes.InvalidArguments, "source_id is required")
	}

	if e.State == "" {
		return errors.NewRPCErrorf(codes.InvalidArguments, "state is required")
	}

	if e.ImportMethod == "" {
		return errors.NewRPCErrorf(codes.InvalidArguments, "import_method is required")
	}

	trace.GetLogger(ctx).Debug("ModelRevisionEntity validation passed")
	return nil
}
