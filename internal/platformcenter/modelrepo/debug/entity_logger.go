// Package debug provides debugging utilities for model repository entities.
package debug

import (
	"time"

	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/domain"

	"go.uber.org/zap"
)

// LogModelRevisionEntity 记录模型版本实体信息用于调试
func LogModelRevisionEntity(e *domain.ModelRevisionEntity) {
	zap.S().Debugf("ModelRevisionEntity Info:")
	zap.S().Debugf("  ID: %s", e.ID.String())
	zap.S().Debugf("  Name: %s", e.Name)
	zap.S().Debugf("  ModelID: %s", e.ModelID.String())
	zap.S().Debugf("  SourceID: %s", e.SourceID.String())
	zap.S().Debugf("  State: %s", e.State)
	zap.S().Debugf("  ImportMethod: %s", e.ImportMethod)
	if e.Description != nil {
		zap.S().Debugf("  Description: %s", *e.Description)
	}
	if e.FileMountPath != nil {
		zap.S().Debugf("  FileMountPath: %s", *e.FileMountPath)
	}
	if e.SaveAsStoragePath != nil {
		zap.S().Debugf("  SaveAsStoragePath: %s", *e.SaveAsStoragePath)
	}
	zap.S().Debugf("  CreatedAt: %s", e.CreatedAt.Format(time.RFC3339))
	zap.S().Debugf("  UpdatedAt: %s", e.UpdatedAt.Format(time.RFC3339))
}
