// Package debug provides debugging utilities for model repository entities.
package debug

import (
	"context"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/domain"
)

// LogModelRevisionEntity 记录模型版本实体信息用于调试
func LogModelRevisionEntity(ctx context.Context, e *domain.ModelRevisionEntity) {
	trace.GetLogger(ctx).Debugf("ModelRevisionEntity Info:")
	trace.GetLogger(ctx).Debugf("  ID: %s", e.ID.String())
	trace.GetLogger(ctx).Debugf("  Name: %s", e.Name)
	trace.GetLogger(ctx).Debugf("  ModelID: %s", e.ModelID.String())
	trace.GetLogger(ctx).Debugf("  SourceID: %s", e.SourceID.String())
	trace.GetLogger(ctx).Debugf("  State: %s", e.State)
	trace.GetLogger(ctx).Debugf("  ImportMethod: %s", e.ImportMethod)
	if e.Description != nil {
		trace.GetLogger(ctx).Debugf("  Description: %s", *e.Description)
	}
	if e.FileMountPath != nil {
		trace.GetLogger(ctx).Debugf("  FileMountPath: %s", *e.FileMountPath)
	}
	if e.SaveAsStoragePath != nil {
		trace.GetLogger(ctx).Debugf("  SaveAsStoragePath: %s", *e.SaveAsStoragePath)
	}
	trace.GetLogger(ctx).Debugf("  CreatedAt: %s", e.CreatedAt.Format(time.RFC3339))
	trace.GetLogger(ctx).Debugf("  UpdatedAt: %s", e.UpdatedAt.Format(time.RFC3339))
}
