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

// CheckResourceList validates resource parameters based on resource type
func CheckResourceList(resourceList []*pbcommon.ResourceIdentifier, allowNil bool) error {
	// 检查长度 允许为空是true 不允许为空是false
	if len(resourceList) == 0 && !allowNil {
		return errors.New("resource is empty")
	}
	// 校验每个资源的id和rev字段
	for _, resource := range resourceList {
		if err := check.IsString(resource.GetId()); err != nil {
			return errors.New("invalid resource id")
		}
		if err := check.IsString(resource.GetRev()); err != nil {
			return errors.New("invalid resource rev")
		}
	}

	return nil
}

// CheckTrainCode validates train code
func CheckTrainCode(trainCode *pbcommon.TrainCodeConfig) error {
	// 基础判断
	if trainCode == nil {
		return errors.New("train code is empty")
	}
	// 仅支持代码来源为代码库的时候 才进行判空校验
	if trainCode.GetCodeSource() != types.CodeSource[0] {
		return nil
	}

	if trainCode.GetCodeAddress() == "" {
		return errors.New("train code address is empty")
	}
	// 地址#分支 需要存在一个"#"
	if err := check.IsStringMatch(trainCode.GetCodeAddress(), "^.+#.+$"); err != nil {
		return errors.New("invalid train code address")
	}

	if trainCode.GetLaunchCmd() == "" {
		return errors.New("train code rev is empty")
	}

	return nil
}
