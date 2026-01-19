package clients

import (
	"context"
	"encoding/json"
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
)

const (
	// DefaultDownloadModelSize 默认下载模型大小（1GB）
	DefaultDownloadModelSize = 1024 * 1024 * 1024
	// DefaultLocalModelSize 默认本地模型大小（200MB）
	DefaultLocalModelSize = 1024 * 1024 * 200
)

// fakeWorkerClient 是 WorkerClient 的测试替代实现，供测试使用
// 与生产实现不同，它不会连接真实的 worker 服务
type fakeWorkerClient struct{}

// NewFakeWorkerClient 创建一个新的 fake worker client 实例
func NewFakeWorkerClient() WorkerClient {
	return &fakeWorkerClient{}
}

// DownloadModel 在测试环境中模拟模型下载
func (f *fakeWorkerClient) DownloadModel(
	ctx context.Context,
	_ *common.Header,
	modelID, revisionID *types.UUID,
	sourceInfo map[string]interface{},
) error {
	logger := trace.GetLogger(ctx)
	logger.Debugf("[FAKE] DownloadModel called: modelID=%s, revisionID=%s, sourceInfo=%v",
		modelID.String(), revisionID.String(), sourceInfo)
	return nil
}

// GetDownloadModelSize 在测试环境中返回固定大小，便于测试
func (f *fakeWorkerClient) GetDownloadModelSize(
	ctx context.Context,
	_ *common.Header,
	sourceInfo map[string]interface{},
) (int64, error) {
	logger := trace.GetLogger(ctx)
	logger.Debugf("[FAKE] GetDownloadModelSize called: sourceInfo=%v", sourceInfo)
	return DefaultDownloadModelSize, nil
}

// GetDownloadProgress 在测试环境中返回模拟的下载进度
func (f *fakeWorkerClient) GetDownloadProgress(
	ctx context.Context,
	_ *common.Header,
	modelID, revisionID *types.UUID,
) (float64, int64, int64, error) {
	logger := trace.GetLogger(ctx)
	logger.Debugf("[FAKE] GetDownloadProgress called: modelID=%s, revisionID=%s",
		modelID.String(), revisionID.String())
	// 返回模拟进度：65% 完成
	progress := 0.65
	currentSize := int64(float64(DefaultDownloadModelSize) * progress)
	return progress, currentSize, DefaultDownloadModelSize, nil
}

// CopyModel 在测试环境中模拟模型复制
func (f *fakeWorkerClient) CopyModel(
	ctx context.Context,
	_ *common.Header,
	modelID, revisionID *types.UUID,
	sourcePath string,
) error {
	logger := trace.GetLogger(ctx)
	logger.Debugf("[FAKE] CopyModel called: modelID=%s, revisionID=%s, sourcePath=%s",
		modelID.String(), revisionID.String(), sourcePath)
	return nil
}

// GetLocalModelSize 在测试环境中返回固定大小，便于测试
func (f *fakeWorkerClient) GetLocalModelSize(
	ctx context.Context,
	_ *common.Header,
	sourcePath string,
) (int64, error) {
	logger := trace.GetLogger(ctx)
	logger.Debugf("[FAKE] GetLocalModelSize called: sourcePath=%s", sourcePath)
	return DefaultLocalModelSize, nil
}

// ShareModel 在测试环境中模拟分享模型版本
func (f *fakeWorkerClient) ShareModel(
	ctx context.Context,
	_ *common.Header,
	modelID, revisionID *types.UUID,
	sourceID *types.UUID,
) error {
	logger := trace.GetLogger(ctx)
	logger.Debugf("[FAKE] ShareModel called: modelID=%s, revisionID=%s, sourceID=%s",
		modelID.String(), revisionID.String(), sourceID.String())
	return nil
}

// DeleteRevision 在测试环境中模拟删除模型版本
func (f *fakeWorkerClient) DeleteRevision(
	ctx context.Context,
	_ *common.Header,
	modelID, revisionID *types.UUID,
) error {
	logger := trace.GetLogger(ctx)
	logger.Debugf("[FAKE] DeleteRevision called: modelID=%s, revisionID=%s",
		modelID.String(), revisionID.String())
	return nil
}

// DeleteSourceFiles 在测试环境中模拟删除源文件
func (f *fakeWorkerClient) DeleteSourceFiles(
	ctx context.Context,
	_ *common.Header,
	sourceID *types.UUID,
	storagePath string,
) error {
	logger := trace.GetLogger(ctx)
	logger.Debugf("[FAKE] DeleteSourceFiles called: sourceID=%s, storagePath=%s",
		sourceID.String(), storagePath)
	return nil
}

// RedownloadModel 在测试环境中模拟重新下载模型
func (f *fakeWorkerClient) RedownloadModel(
	ctx context.Context,
	_ *common.Header,
	modelID, revisionID *types.UUID,
	sourceInfo map[string]interface{},
) error {
	logger := trace.GetLogger(ctx)
	logger.Debugf("[FAKE] RedownloadModel called: modelID=%s, revisionID=%s, sourceInfo=%v",
		modelID.String(), revisionID.String(), sourceInfo)
	return nil
}

// StopModel 在测试环境中模拟停止模型任务
func (f *fakeWorkerClient) StopModel(
	ctx context.Context,
	_ *common.Header,
	modelID, revisionID *types.UUID,
) error {
	logger := trace.GetLogger(ctx)
	logger.Debugf("[FAKE] StopModel called: modelID=%s, revisionID=%s",
		modelID.String(), revisionID.String())
	return nil
}

// CompleteUpload 在测试环境中模拟完成上传
func (f *fakeWorkerClient) CompleteUpload(
	ctx context.Context,
	_ *common.Header,
	modelID, revisionID *types.UUID,
	readmeFilename string,
) ([]byte, error) {
	logger := trace.GetLogger(ctx)
	logger.Debugf("[FAKE] CompleteUpload called: modelID=%s, revisionID=%s, readmeFilename=%s",
		modelID.String(), revisionID.String(), readmeFilename)

	// 返回模拟的响应数据
	// 注意：source_id 使用固定的测试 UUID，与测试数据中的 source 记录保持一致
	// 这个 UUID 用于测试 CompleteUpload 功能，对应 revision d1111111-2222-4333-8444-555566667777
	mockResponse := map[string]interface{}{
		"message":      "Manual upload completed successfully",
		"model_id":     modelID.String(),
		"revision_id":  revisionID.String(),
		"source_id":    "e1111111-2222-4333-8444-555566667777",
		"file_count":   2,
		"total_size":   1024000, // 1MB
		"storage_path": "hostpath:///opt/platform-assets/model_storage/fake/version",
	}

	responseBody, err := json.Marshal(mockResponse)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal mock response: %w", err)
	}

	return responseBody, nil
}

// ManualUploadModel 在测试环境中模拟创建手动上传模型目录
func (f *fakeWorkerClient) ManualUploadModel(
	ctx context.Context,
	_ *common.Header,
	modelID, revisionID, sourceID *types.UUID,
) error {
	logger := trace.GetLogger(ctx)
	logger.Debugf("[FAKE] ManualUploadModel called: modelID=%s, revisionID=%s, sourceID=%s (paths read from DB)",
		modelID.String(), revisionID.String(), sourceID.String())
	// 模拟成功，不返回路径
	return nil
}
