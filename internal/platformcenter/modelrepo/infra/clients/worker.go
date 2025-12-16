package clients

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/env"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
)

// workerClient model repo worker服务客户端实现
type workerClient struct {
	baseURL    string
	httpClient *http.Client
	apiKey     string // 服务间通信的 API Key，从环境变量 SERVICE_TOKEN 或 PLATFORM_SERVICE_TOKEN 读取
}

// NewWorkerClient 创建worker客户端实例
// 从环境变量读取配置：
//   - WORKER_SERVICE_URL: worker 服务地址，支持 http:// 和 https://，默认值为 http://localhost:8081
//   - SERVICE_TOKEN 或 PLATFORM_SERVICE_TOKEN: 服务间通信的 token（可选），如果设置则会在所有请求中自动添加 Authorization 头
//     优先级：SERVICE_TOKEN > PLATFORM_SERVICE_TOKEN
//
// 注意：fake worker 的控制在 service 层通过命令行参数 fake-model-worker-client 控制
func NewWorkerClient() WorkerClient {
	baseURL := env.GetEnvOrDefault("WORKER_SERVICE_URL", "http://localhost:8081")
	apiKey := env.GetServiceToken()

	logger := trace.GetLogger(context.Background())
	logger.Infof("NewWorkerClient: Using real worker client, baseURL=%s, serviceToken configured=%v",
		baseURL, apiKey != "")

	return &workerClient{
		baseURL: baseURL,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
		apiKey: apiKey,
	}
}

// doRequest 执行HTTP请求的通用逻辑
// 职责：统一处理HTTP请求的创建、执行、响应读取和错误处理
// 参数:
//   - ctx: 上下文
//   - method: HTTP方法（GET, POST, DELETE等）
//   - url: 请求URL
//   - body: 请求体（nil表示无请求体）
//   - header: 请求头（用于设置Authorization）
//   - contentType: Content-Type头（可选，为空则不设置）
//   - successLogMsg: 成功时的日志消息
//
// 返回:
//   - []byte: 响应体内容
//   - error: 请求失败时的错误信息
func (c *workerClient) doRequest(
	ctx context.Context,
	method, url string,
	body io.Reader,
	header *common.Header,
	contentType string,
	successLogMsg string,
) ([]byte, error) {
	logger := trace.GetLogger(ctx)

	// 创建HTTP请求
	req, err := http.NewRequestWithContext(ctx, method, url, body)
	if err != nil {
		return nil, fmt.Errorf("failed to create HTTP request: %w", err)
	}

	// 设置请求头
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}

	// 设置 Authorization 头
	// 优先级：header 参数中的 token > 服务间 SERVICE_TOKEN
	if header != nil && header.GetToken() != "" {
		// 如果 header 中有 token，使用 header 中的 token（用户级鉴权）
		req.Header.Set("Authorization", fmt.Sprintf("APIKey %s", header.GetToken()))
	} else if c.apiKey != "" {
		// 如果 header 中没有 token，但配置了 SERVICE_TOKEN，使用服务间 token（服务级鉴权）
		req.Header.Set("Authorization", fmt.Sprintf("APIKey %s", c.apiKey))
	}

	// 执行HTTP请求
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to execute HTTP request: %w", err)
	}
	defer func() {
		if err := resp.Body.Close(); err != nil {
			logger.Debugf("Failed to close response body: %v", err)
		}
	}()

	// 读取响应体
	responseBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response body: %w", err)
	}

	// 检查状态码
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("request failed with status %d: %s", resp.StatusCode, string(responseBody))
	}

	// 记录成功日志
	if successLogMsg != "" {
		logger.Infof(successLogMsg)
	}

	return responseBody, nil
}

// doPostRequest 执行POST请求的通用逻辑
// 职责：统一处理HTTP POST请求的创建、执行、响应读取和错误处理
// 参数:
//   - ctx: 上下文
//   - url: 请求URL
//   - requestBody: 请求体（会被序列化为JSON）
//   - header: 请求头（用于设置Authorization）
//   - successLogMsg: 成功时的日志消息
//
// 返回:
//   - error: 请求失败时的错误信息
func (c *workerClient) doPostRequest(
	ctx context.Context,
	url string,
	requestBody map[string]interface{},
	header *common.Header,
	successLogMsg string,
) error {
	// 序列化请求体
	jsonData, err := json.Marshal(requestBody)
	if err != nil {
		return fmt.Errorf("failed to marshal request data: %w", err)
	}

	_, err = c.doRequest(
		ctx,
		http.MethodPost,
		url,
		bytes.NewBuffer(jsonData),
		header,
		"application/json",
		successLogMsg,
	)
	return err
}

// DownloadModel 下载模型
// 调用worker服务下载指定模型版本
func (c *workerClient) DownloadModel(
	ctx context.Context,
	header *common.Header,
	modelID, revisionID *types.UUID,
	sourceInfo map[string]interface{},
) error {
	// 从 sourceInfo 中提取参数并构建请求体
	sourceWebsite, _ := sourceInfo["source_website"].(string)
	sourceName, _ := sourceInfo["source_model_id"].(string)
	sourceVersion, _ := sourceInfo["source_version"].(string)

	requestBody := map[string]interface{}{
		"source_website": sourceWebsite,
		"source_name":    sourceName,
		"source_version": sourceVersion,
	}

	// 构建请求URL
	requestURL := fmt.Sprintf("%s/internalapi/v2/models/%s/revisions/%s/download",
		c.baseURL, modelID.String(), revisionID.String())

	// 使用公共函数执行POST请求
	successLogMsg := fmt.Sprintf("Download model task created successfully: modelID=%s, revisionID=%s",
		modelID.String(), revisionID.String())
	return c.doPostRequest(ctx, requestURL, requestBody, header, successLogMsg)
}

// GetDownloadModelSize 获取下载模型的大小
// 用于download模式，worker端会通过外部源网站的接口计算模型文件的真实总大小
func (c *workerClient) GetDownloadModelSize(
	ctx context.Context,
	header *common.Header,
	sourceInfo map[string]interface{},
) (int64, error) {
	logger := trace.GetLogger(ctx)

	// 从 sourceInfo 中提取参数
	sourceWebsite, _ := sourceInfo["source_website"].(string)
	sourceModelID, _ := sourceInfo["source_model_id"].(string)
	sourceVersion, _ := sourceInfo["source_version"].(string)

	// 构建查询参数
	queryParams := url.Values{}
	queryParams.Set("source_website", sourceWebsite)
	queryParams.Set("source_model_id", sourceModelID)
	queryParams.Set("source_version", sourceVersion)

	// 构建请求URL
	requestURL := fmt.Sprintf("%s/internalapi/v2/models/download/file-size?%s",
		c.baseURL, queryParams.Encode())

	// 使用通用函数执行GET请求
	body, err := c.doRequest(ctx, http.MethodGet, requestURL, http.NoBody, header, "", "")
	if err != nil {
		return 0, err
	}

	// 解析响应
	var response struct {
		TotalSize int64 `json:"total_size"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return 0, fmt.Errorf("failed to unmarshal response: %w", err)
	}

	logger.Infof("Download model size obtained: %d bytes", response.TotalSize)
	return response.TotalSize, nil
}

// GetDownloadProgress 获取模型版本下载进度
// 用于download模式，调用worker服务获取指定模型版本的下载进度
func (c *workerClient) GetDownloadProgress(
	ctx context.Context,
	header *common.Header,
	modelID, revisionID *types.UUID,
) (float64, int64, int64, error) {
	logger := trace.GetLogger(ctx)
	logger.Infof("Calling worker service to get download progress: modelID=%s, revisionID=%s",
		modelID.String(), revisionID.String())

	// 构建请求URL
	requestURL := fmt.Sprintf("%s/internalapi/v2/models/%s/revisions/%s/download-progress",
		c.baseURL, modelID.String(), revisionID.String())

	// 使用通用函数执行GET请求
	body, err := c.doRequest(ctx, http.MethodGet, requestURL, http.NoBody, header, "", "")
	if err != nil {
		return 0, 0, 0, err
	}

	// 解析响应
	var response struct {
		Progress    float64 `json:"progress"`
		CurrentSize int64   `json:"current_size"`
		TotalSize   int64   `json:"total_size"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return 0, 0, 0, fmt.Errorf("failed to unmarshal response: %w", err)
	}

	logger.Infof(
		"Download progress obtained: progress=%.2f%%, currentSize=%d bytes (%.2f MB), totalSize=%d bytes (%.2f MB)",
		response.Progress*100,
		response.CurrentSize,
		float64(response.CurrentSize)/(1024*1024),
		response.TotalSize,
		float64(response.TotalSize)/(1024*1024),
	)
	return response.Progress, response.CurrentSize, response.TotalSize, nil
}

// CopyModel 复制模型文件
// 用于save as模式，调用worker的copy作业接口异步复制模型版本文件
// 注意：targetPath由worker服务根据revisionID自动计算，无需传入
func (c *workerClient) CopyModel(
	ctx context.Context,
	header *common.Header,
	modelID, revisionID *types.UUID,
	sourcePath string,
) error {
	// 构建请求体
	requestBody := map[string]interface{}{
		"saveas_storage_path": sourcePath,
	}

	jsonData, err := json.Marshal(requestBody)
	if err != nil {
		return fmt.Errorf("failed to marshal request data: %w", err)
	}

	// 构建请求URL
	requestURL := fmt.Sprintf("%s/internalapi/v2/models/%s/revisions/%s/saveas",
		c.baseURL, modelID.String(), revisionID.String())

	// 使用通用函数执行POST请求
	successLogMsg := fmt.Sprintf("Saveas model task created successfully: modelID=%s, revisionID=%s, sourcePath=%s",
		modelID.String(), revisionID.String(), sourcePath)
	_, err = c.doRequest(
		ctx,
		http.MethodPost,
		requestURL,
		bytes.NewBuffer(jsonData),
		header,
		"application/json",
		successLogMsg,
	)
	return err
}

// GetLocalModelSize 获取本地模型的大小
// 用于save as模式，worker端通过内部文件系统的统计接口计算模型文件的真实大小
// 接口路径: GET /internalapi/v2/models/saveas/local-model-size
func (c *workerClient) GetLocalModelSize(
	ctx context.Context,
	header *common.Header,
	sourcePath string,
) (int64, error) {
	logger := trace.GetLogger(ctx)
	logger.Infof("Calling worker service to get local model size: sourcePath=%s", sourcePath)

	// 验证 sourcePath 必须是 hostpath 格式
	const hostpathPrefix = "hostpath://"
	if sourcePath == "" {
		return 0, fmt.Errorf("source_path is required and cannot be empty")
	}
	if !strings.HasPrefix(sourcePath, hostpathPrefix) {
		return 0, fmt.Errorf("source_path must be a hostpath URL starting with 'hostpath://', got: %s", sourcePath)
	}

	// 构建查询参数
	queryParams := url.Values{}
	queryParams.Set("source_path", sourcePath)

	// 构建请求URL
	requestURL := fmt.Sprintf("%s/internalapi/v2/models/saveas/local-model-size?%s",
		c.baseURL, queryParams.Encode())

	// 使用通用函数执行GET请求
	body, err := c.doRequest(ctx, http.MethodGet, requestURL, http.NoBody, header, "", "")
	if err != nil {
		return 0, err
	}

	// 解析响应
	var response struct {
		TotalSize int64 `json:"total_size"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return 0, fmt.Errorf("failed to unmarshal response: %w", err)
	}

	logger.Infof(
		"Local model size obtained: %d bytes (%.2f MB)",
		response.TotalSize,
		float64(response.TotalSize)/(1024*1024),
	)
	return response.TotalSize, nil
}

// ShareModel 分享模型版本
// 用于share模式，调用worker创建软链接，将源版本的source id关联到新版本
// Worker 会：
// - 创建 file_mount_path 的软链接指向源版本 source id 对应的 file_storage_path
// - 将 source id 填入 revision 表的 source_id 字段
// - 根据 source 的状态更新版本和模型的状态
func (c *workerClient) ShareModel(
	ctx context.Context,
	header *common.Header,
	modelID, revisionID *types.UUID,
	sourceID *types.UUID,
) error {
	// 构建请求体
	requestBody := map[string]interface{}{
		"source_id": sourceID.String(),
	}

	jsonData, err := json.Marshal(requestBody)
	if err != nil {
		return fmt.Errorf("failed to marshal request data: %w", err)
	}

	// 构建请求URL
	requestURL := fmt.Sprintf("%s/internalapi/v2/models/%s/revisions/%s/share",
		c.baseURL, modelID.String(), revisionID.String())

	// 使用通用函数执行POST请求
	successLogMsg := fmt.Sprintf("Share model task created successfully: modelID=%s, revisionID=%s, sourceID=%s",
		modelID.String(), revisionID.String(), sourceID.String())
	_, err = c.doRequest(
		ctx,
		http.MethodPost,
		requestURL,
		bytes.NewBuffer(jsonData),
		header,
		"application/json",
		successLogMsg,
	)
	return err
}

// DeleteRevision 删除模型版本
// 调用worker服务删除指定模型版本，Worker 负责文件系统清理：
// - 停止作业（如果有）：如果 revision 有正在运行的下载/复制任务，必须停止
// - 删除软链接：删除文件挂载路径（unmount）
// - 清理 source（如果唯一关联）：如果 revision 是 source 的唯一关联，删除 source 文件和 source 的 db 记录
//
// 注意：
// - Worker 不删除数据库中的 revision 记录，由 Platform Center 负责删除（软删除）
// - 必须是幂等操作：重复调用必须返回成功，即使文件/revision 已经删除
//
// 参考 worker_api.md: DELETE /internalapi/v2/models/{model_id}/revisions/{revision_id}
func (c *workerClient) DeleteRevision(
	ctx context.Context,
	header *common.Header,
	modelID, revisionID *types.UUID,
) error {
	// 构建请求URL
	requestURL := fmt.Sprintf("%s/internalapi/v2/models/%s/revisions/%s",
		c.baseURL, modelID.String(), revisionID.String())

	// 使用通用函数执行DELETE请求
	successLogMsg := fmt.Sprintf("Delete revision completed successfully: modelID=%s, revisionID=%s",
		modelID.String(), revisionID.String())
	_, err := c.doRequest(ctx, http.MethodDelete, requestURL, http.NoBody, header, "", successLogMsg)
	return err
}

// DeleteSourceFiles 删除源文件存储路径
// 调用worker服务删除指定源的文件存储路径
// 注意：此方法在 worker_api.md 中没有对应的接口，保留为占位符
func (c *workerClient) DeleteSourceFiles(
	ctx context.Context,
	header *common.Header,
	sourceID *types.UUID,
	storagePath string,
) error {
	_ = header // 保留参数以保持接口一致性，未来实现时可能需要用于认证
	logger := trace.GetLogger(ctx)
	logger.Infof("Calling worker service to delete source files: sourceID=%s, storagePath=%s",
		sourceID.String(), storagePath)

	// TODO: 实现实际的HTTP调用
	// 目前先记录日志，等待worker服务的具体实现

	logger.Infof("Worker service delete source files call completed (mock): sourceID=%s, storagePath=%s",
		sourceID.String(), storagePath)

	return nil
}

// RedownloadModel 重新下载已存在的模型版本
func (c *workerClient) RedownloadModel(
	ctx context.Context,
	header *common.Header,
	modelID, revisionID *types.UUID,
	sourceInfo map[string]interface{},
) error {
	// 从 sourceInfo 中提取参数并构建请求体
	sourceWebsite, _ := sourceInfo["source_website"].(string)
	sourceName, _ := sourceInfo["source_model_id"].(string)
	sourceVersion, _ := sourceInfo["source_version"].(string)

	requestBody := map[string]interface{}{
		"source_website": sourceWebsite,
		"source_name":    sourceName,
		"source_version": sourceVersion,
	}

	// 构建请求URL
	requestURL := fmt.Sprintf("%s/internalapi/v2/models/%s/revisions/%s/redownload",
		c.baseURL, modelID.String(), revisionID.String())

	// 使用公共函数执行POST请求
	successLogMsg := fmt.Sprintf("Redownload model task created successfully: modelID=%s, revisionID=%s",
		modelID.String(), revisionID.String())
	return c.doPostRequest(ctx, requestURL, requestBody, header, successLogMsg)
}

// StopModel 终止模型的下载或复制任务
func (c *workerClient) StopModel(
	ctx context.Context,
	header *common.Header,
	modelID, revisionID *types.UUID,
) error {
	// 构建请求URL
	requestURL := fmt.Sprintf("%s/internalapi/v2/models/%s/revisions/%s/stop",
		c.baseURL, modelID.String(), revisionID.String())

	// 使用通用函数执行POST请求
	successLogMsg := fmt.Sprintf("Stop model task completed successfully: modelID=%s, revisionID=%s",
		modelID.String(), revisionID.String())
	_, err := c.doRequest(ctx, http.MethodPost, requestURL, http.NoBody, header, "", successLogMsg)
	return err
}

// CompleteUpload 完成手动上传，更新源文件统计信息并更新版本/模型状态
func (c *workerClient) CompleteUpload(
	ctx context.Context,
	header *common.Header,
	modelID, revisionID *types.UUID,
	readmeFilename string,
) ([]byte, error) {
	// 如果 readmeFilename 为空，使用默认值
	if readmeFilename == "" {
		readmeFilename = "README.md"
	}

	// 构建请求体
	requestBody := map[string]interface{}{
		"readme_filename": readmeFilename,
	}

	jsonData, err := json.Marshal(requestBody)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request data: %w", err)
	}

	// 构建请求URL
	requestURL := fmt.Sprintf("%s/internalapi/v2/models/%s/revisions/%s/upload/complete",
		c.baseURL, modelID.String(), revisionID.String())

	// 使用通用函数执行POST请求
	successLogMsg := fmt.Sprintf("Complete upload completed successfully: modelID=%s, revisionID=%s",
		modelID.String(), revisionID.String())
	responseBody, err := c.doRequest(
		ctx,
		http.MethodPost,
		requestURL,
		bytes.NewBuffer(jsonData),
		header,
		"application/json",
		successLogMsg,
	)
	return responseBody, err
}

// ManualUploadModel 创建手动上传模型版本的目录结构
// 用于 manual upload 模式，worker 负责创建：
// - file_storage_path: 存储 source 文件的目录（根据 sourceID 生成）
// - file_mount_path: 软连接到 source 的目录（从数据库读取 revision.file_mount_path）
func (c *workerClient) ManualUploadModel(
	ctx context.Context,
	header *common.Header,
	modelID, revisionID, sourceID *types.UUID,
) error {
	logger := trace.GetLogger(ctx)

	// 构建请求体（只传递 sourceID，worker 从数据库读取路径）
	requestBody := map[string]interface{}{
		"source_id": sourceID.String(),
	}

	// 构建请求URL
	requestURL := fmt.Sprintf("%s/internalapi/v2/models/%s/revisions/%s/manual-upload",
		c.baseURL, modelID.String(), revisionID.String())

	// 使用通用函数执行POST请求
	successLogMsg := fmt.Sprintf(
		"Manual upload model directories created successfully: modelID=%s, revisionID=%s, sourceID=%s",
		modelID.String(),
		revisionID.String(),
		sourceID.String(),
	)
	if err := c.doPostRequest(ctx, requestURL, requestBody, header, successLogMsg); err != nil {
		return err
	}

	logger.Infof("Manual upload model directories created: modelID=%s, revisionID=%s, sourceID=%s (paths read from DB)",
		modelID.String(), revisionID.String(), sourceID.String())
	return nil
}
