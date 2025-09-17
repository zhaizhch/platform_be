// Package external client for other services
package external

import (
	"context"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/retryhandler"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api/common"
)

// CheckAuth IAM 检查用户权限
func CheckAuth(_ context.Context) ([]string, error) {
	return []string{}, nil
}

// GetUserInfo IAM 获取管理员涉及的管理范围
func GetUserInfo(_ context.Context) (types.UUIDList, error) {
	return types.NewUUIDList(0), nil
}

// PreCheckQuota Quota Manager 预检查资源配额
func PreCheckQuota(_ context.Context) error {
	return nil
}

// SubmitJob Job Manager 提交任务
func SubmitJob(_ context.Context) (types.UUID, error) {
	return types.NewUUID(), nil
}

// CancelJob Job Manager 取消任务
func CancelJob(_ context.Context, ids []types.UUID) error {
	// 转换 UUID 列表为字符串列表
	stringIDs := make([]string, len(ids))
	for i, id := range ids {
		stringIDs[i] = id.String()
	}

	// 定义带重试的函数
	retryableFunc := func() error {
		// 这里需要实际调用 JobManagerServiceClient.StopJobs 方法
		return nil
	}

	// 使用简单的重试逻辑，带有指数退避策略
	var lastErr error
	for attempt := 0; attempt < common.RetryMaxAttempts; attempt++ {
		if attempt > 0 {
			// 指数退避: 4s 8s 16s...
			time.Sleep(time.Duration(1<<(attempt-1)) * common.RetryInterval * time.Millisecond)
		}

		err := retryableFunc()
		if err == nil {
			return nil
		}
		lastErr = err

		// 如果错误不可恢复，则不重试
		if !retryhandler.IsRecoverable(err) {
			return err
		}
	}
	return lastErr
}

// GetModelAndRevision ModelRepo 获取模型和版本信息
func GetModelAndRevision(_ context.Context) error {
	return nil
}

// GetDatasetAndRevision DatasetRepo 获取数据集和版本信息
func GetDatasetAndRevision(_ context.Context) error {
	return nil
}
