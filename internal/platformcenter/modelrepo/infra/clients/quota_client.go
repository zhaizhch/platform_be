// Package clients 实现配额管理服务客户端
package clients

import (
	"context"
	"fmt"
	"strconv"

	"gitlab.bjuci.io/platform-be/internal/common/grpcdial"
	"gitlab.bjuci.io/platform-be/internal/common/interceptor/timeout"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/common/util"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pbqm "gitlab.bjuci.io/platform-be/proto/aipilot/v2/quotamanager"

	"google.golang.org/grpc"
)

// realQuotaManagerClient 配额管理服务客户端的实际实现
type realQuotaManagerClient struct {
	quotaManager pbqm.QuotaManagerServiceClient
}

// 确保 realQuotaManagerClient 实现了 QuotaManagerClient 接口
var _ QuotaManagerClient = (*realQuotaManagerClient)(nil)

// NewQuotaManagerClient 创建新的配额管理服务客户端实例
//
// 参数：
// - conn: gRPC 连接，用于连接配额管理服务
//
// 返回值：
//   - QuotaManagerClient：配额管理服务客户端接口的实现
//     如果 conn 为 nil，返回 nil
func NewQuotaManagerClient(conn *grpc.ClientConn) QuotaManagerClient {
	if conn == nil {
		return nil
	}
	return &realQuotaManagerClient{
		quotaManager: pbqm.NewQuotaManagerServiceClient(conn),
	}
}

// NewQuotaManagerClientFromEndpoint 从 endpoint 创建配额管理服务客户端实例
// 这是一个便捷函数，用于直接从 endpoint 字符串创建客户端，无需手动创建 gRPC 连接
//
// 参数：
//   - endpoint: 配额管理服务的 endpoint 地址（例如 "localhost:31111"）
//
// 返回值：
//   - QuotaManagerClient：配额管理服务客户端接口的实现
//   - error: 如果连接失败，返回错误
func NewQuotaManagerClientFromEndpoint(endpoint string) (QuotaManagerClient, error) {
	if endpoint == "" {
		return nil, fmt.Errorf("quota manager endpoint cannot be empty")
	}

	// 创建 gRPC 连接
	conn, err := grpc.NewClient(
		endpoint,
		grpcdial.Options(grpcdial.SetOptionParams(timeout.InfinityTimeout))...,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to quota manager at %s: %w", endpoint, err)
	}

	// 创建 quota client
	quotaClient := NewQuotaManagerClient(conn)
	if quotaClient == nil {
		return nil, fmt.Errorf("failed to create quota manager client")
	}

	return quotaClient, nil
}

// buildServiceHeaderForQuota 创建带有 service token 的 header，保留 trace 信息以便链路追踪
// 这是一个辅助函数，用于统一 quota client 的 header 构建逻辑
// 已废弃：请使用 util.CreateServiceHeaderWithTrace 替代
// Deprecated: Use util.CreateServiceHeaderWithTrace instead
func buildServiceHeaderForQuota(ctx context.Context) *pbcommon.Header {
	return util.CreateServiceHeaderWithTrace(ctx, nil)
}

// DeductStorageQuota 扣除存储配额
func (c *realQuotaManagerClient) DeductStorageQuota(
	ctx context.Context,
	ownerType types.OwnerType,
	ownerID string,
	projectID string,
	assetType string,
	assetID types.UUID,
	size int64,
	force bool,
) (bool, error) {
	// 构造存储配额使用请求
	storageQuotaUsage := &pbcommon.StorageQuotaUsage{
		AssetType:  assetType,
		AssetId:    assetID.String(),
		UsageBytes: size,
		Enforce:    force,
		Precheck:   false,
	}

	// 根据OwnerType设置entity_or_user_info
	if err := c.setEntityOrUserInfo(storageQuotaUsage, ownerType, ownerID, projectID); err != nil {
		return false, err
	}

	// 创建带有 service token 的 header，保留 trace 信息以便链路追踪
	serviceHeader := buildServiceHeaderForQuota(ctx)

	// 构造请求
	request := &pbqm.StorageQuotaUsageRequest{
		Header:                serviceHeader,
		StorageQuotaUsageList: []*pbcommon.StorageQuotaUsage{storageQuotaUsage},
	}

	// 记录请求详情
	logger := trace.GetLogger(ctx)
	logger.Infof(
		"[QUOTA_DEBUG] Deducting storage quota: ownerType=%v, ownerID=%s, projectID=%s, assetType=%s, assetID=%s, size=%d bytes (%.2f MB), force=%v",
		ownerType,
		ownerID,
		projectID,
		assetType,
		assetID.String(),
		size,
		float64(size)/(1024*1024),
		force,
	)

	// 打印StorageQuotaUsage的详细信息
	if storageQuotaUsage.EntityOrUserInfo != nil {
		switch info := storageQuotaUsage.EntityOrUserInfo.(type) {
		case *pbcommon.StorageQuotaUsage_EntityId:
			logger.Infof("[QUOTA_DEBUG] Using EntityId: %s", info.EntityId)
		case *pbcommon.StorageQuotaUsage_UserInfo:
			logger.Infof("[QUOTA_DEBUG] Using UserInfo: UserId=%d, ProjectId=%s", info.UserInfo.UserId, info.UserInfo.ProjectId)
		}
	}

	// 调用配额管理服务
	response, err := c.quotaManager.PutStorageQuotaUsage(ctx, request)
	if err != nil {
		logger.Errorf("[QUOTA_DEBUG] Quota manager call failed: %v", err)
		return false, fmt.Errorf("failed to deduct storage quota: %w", err)
	}

	// 检查响应结果
	if len(response.Items) == 0 {
		logger.Errorf("[QUOTA_DEBUG] No response items from quota manager")
		return false, fmt.Errorf("no response items from quota manager")
	}

	item := response.Items[0]
	logger.Infof("[QUOTA_DEBUG] Quota manager response: assetID=%s, pass=%v, message=%s",
		item.AssetId, item.Pass, item.Message)

	return item.Pass, nil
}

// ReleaseStorageQuota 释放存储配额
func (c *realQuotaManagerClient) ReleaseStorageQuota(
	ctx context.Context,
	ownerType types.OwnerType,
	ownerID string,
	projectID string,
	assetType string,
	assetID types.UUID,
) error {
	// 释放配额就是设置使用量为0
	_, err := c.DeductStorageQuota(ctx, ownerType, ownerID, projectID, assetType, assetID, 0, true)
	return err
}

// CheckStorageQuota 检查存储配额是否足够
func (c *realQuotaManagerClient) CheckStorageQuota(
	ctx context.Context,
	ownerType types.OwnerType,
	ownerID string,
	projectID string,
	assetType string,
	assetID types.UUID,
	size int64,
) (bool, error) {
	// 构造存储配额使用请求（仅预检查）
	storageQuotaUsage := &pbcommon.StorageQuotaUsage{
		AssetType:  assetType,
		AssetId:    assetID.String(),
		UsageBytes: size,
		Enforce:    false,
		Precheck:   true, // 只做预检查，不实际扣减
	}

	// 根据OwnerType设置entity_or_user_info
	if err := c.setEntityOrUserInfo(storageQuotaUsage, ownerType, ownerID, projectID); err != nil {
		return false, err
	}

	// 创建带有 service token 的 header，保留 trace 信息以便链路追踪
	serviceHeader := buildServiceHeaderForQuota(ctx)

	// 构造请求
	request := &pbqm.StorageQuotaUsageRequest{
		Header:                serviceHeader,
		StorageQuotaUsageList: []*pbcommon.StorageQuotaUsage{storageQuotaUsage},
	}

	logger := trace.GetLogger(ctx)
	logger.Infof(
		"[QUOTA_DEBUG] Checking storage quota: ownerType=%v, ownerID=%s, projectID=%s, assetType=%s, assetID=%s, size=%d bytes (%.2f MB)",
		ownerType,
		ownerID,
		projectID,
		assetType,
		assetID.String(),
		size,
		float64(size)/(1024*1024),
	)

	// 调用配额管理服务
	response, err := c.quotaManager.PutStorageQuotaUsage(ctx, request)
	if err != nil {
		logger.Errorf("[QUOTA_DEBUG] Quota manager call failed: %v", err)
		return false, fmt.Errorf("failed to check storage quota: %w", err)
	}

	// 检查响应结果
	if len(response.Items) == 0 {
		logger.Errorf("[QUOTA_DEBUG] No response items from quota manager")
		return false, fmt.Errorf("no response items from quota manager")
	}

	item := response.Items[0]
	logger.Infof("[QUOTA_DEBUG] Quota check response: assetID=%s, pass=%v, message=%s",
		item.AssetId, item.Pass, item.Message)
	return item.Pass, nil
}

// setEntityOrUserInfo 根据OwnerType设置StorageQuotaUsage的EntityOrUserInfo字段
// 这是一个辅助函数，用于简化重复的OwnerType处理逻辑
func (c *realQuotaManagerClient) setEntityOrUserInfo(
	storageQuotaUsage *pbcommon.StorageQuotaUsage,
	ownerType types.OwnerType,
	ownerID string,
	projectID string,
) error {
	switch ownerType {
	case types.OwnerTypePlatform, types.OwnerTypeOrganization, types.OwnerTypeProject:
		// 平台级、组织级、项目级：都使用EntityId
		storageQuotaUsage.EntityOrUserInfo = &pbcommon.StorageQuotaUsage_EntityId{
			EntityId: ownerID,
		}
	case types.OwnerTypeUser:
		// 用户级：使用用户信息
		storageQuotaUsage.EntityOrUserInfo = &pbcommon.StorageQuotaUsage_UserInfo{
			UserInfo: &pbcommon.UserStorageInfo{
				UserId:    func() int64 { id, _ := strconv.ParseInt(ownerID, 10, 64); return id }(),
				ProjectId: projectID, // 用户级模型需要项目ID
			},
		}
	default:
		return fmt.Errorf("unsupported owner type: %v", ownerType)
	}
	return nil
}
