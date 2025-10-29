// Package offlinejob contains common functions and utilities for managing offline jobs.
package offlinejob

import (
	"errors"

	"gitlab.bjuci.io/platform-be/internal/common/check"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"

	"go.uber.org/zap"
)

// CheckStatusUpdateCondition 检查状态更新条件
func CheckStatusUpdateCondition(currentStatus, newStatus int32, jobID types.UUID) bool {
	// 只有消息体中的状态大于数据库中的状态才进行更新
	if currentStatus <= newStatus {
		zap.S().Infof("Message status %d is not greater than current status %d for batch job %s, skipping update",
			currentStatus, newStatus, jobID.String())
		return false
	}
	return true
}

// CheckJobName validates fine tune name
func CheckJobName(name string) error {
	if err := check.IsString(name); err != nil {
		return errors.New("invalid Name")
	}

	if err := check.IsTrainName(name); err != nil {
		return errors.New("invalid Name")
	}

	return nil
}

// CheckResourceList validates model parameters
func CheckResourceList(resourceList []*pbcommon.ResourceIdentifier) error {
	if len(resourceList) == 0 {
		return errors.New("resource is empty")
	}

	for _, model := range resourceList {
		if err := check.IsString(model.GetId()); err != nil {
			return errors.New("invalid resource id")
		}
		if err := check.IsString(model.GetName()); err != nil {
			return errors.New("invalid resource name")
		}
		if err := check.IsString(model.GetRev()); err != nil {
			return errors.New("invalid resource rev")
		}
	}

	return nil
}
