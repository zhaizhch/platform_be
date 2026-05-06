// Package internalservice 提供内部服务实现，用于处理异步镜像操作
// 包括镜像导入、保存、删除和清理等操作
package internalservice

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"text/template"
	"time"

	"gitlab.bjuci.io/platform-be/internal/api"
	commonclient "gitlab.bjuci.io/platform-be/internal/common/client"
	"gitlab.bjuci.io/platform-be/internal/common/config"
	"gitlab.bjuci.io/platform-be/internal/common/env"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/imagemanager/clients"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/imagemanager/models"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/imagemanager/repositories"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/imagemanager/utils"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	jmpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/jobmanager"
	qmpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/quotamanager"

	"go.uber.org/zap"
	grpcCodes "google.golang.org/grpc/codes"
	grpcStatus "google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	k8serrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"sigs.k8s.io/yaml"
)

// OperationType 定义操作类型枚举
// 用于标识不同的异步操作类型
type OperationType string

const (
	// OperationImport 表示导入镜像操作
	OperationImport OperationType = "import"
	// OperationSave 表示保存镜像操作
	OperationSave OperationType = "save"
	// OperationDelete 表示删除镜像操作
	OperationDelete OperationType = "delete"
	// OperationCleanup 表示清理镜像操作
	OperationCleanup OperationType = "cleanup"
	// OperationShare 表示分享镜像操作
	OperationShare            OperationType = "share"
	saveJobRegistrySecretName string        = "image-worker-registry-secret" // #nosec G101 -- constant resource name, not credentials
	defaultSaveExcludePath    string        = "/workspace"
)

var (
	buildKubeConfig     = commonclient.BuildConfig
	newKubernetesClient = kubernetes.NewForConfig
)

// InternalService 内部操作服务结构体
// 负责处理各种异步镜像操作，包括导入、保存、删除和清理等
// 包含配额管理客户端、镜像仓库和操作仓库的依赖
// 注意：registry字段已移除以支持配置热更新，每次操作时动态创建
//
// 字段说明:
// - jmClient: JobManager客户端
// - quotaClient: 配额管理服务客户端，用于配额相关操作
// - imageRepo: 镜像数据仓库接口，用于镜像CRUD操作
// - opRepo: 操作记录仓库接口，用于操作记录CRUD操作
type InternalService struct {
	jmClient    clients.JobManagerClient
	quotaClient clients.QuotaClient
	imageRepo   repositories.ImageRepository
	opRepo      repositories.OperationRepository
	// registry字段已移除以支持配置热更新
}

// NewInternalService 创建并返回一个新的 InternalService 实例
// 提供处理镜像异步操作所需的所有仓库与配额管理依赖
//
// 参数:
// - jmClient: JobManager客户端
// - quotaClient: 配额管理服务客户端实例
// - imageRepo: 镜像数据仓库实现
// - opRepo: 操作记录仓库实现
//
// 返回值:
// - *InternalService: 初始化完成的内部服务对象
//
// 处理流程:
// 1. 组装传入依赖到 InternalService 结构体
// 2. 返回构造完成的实例
func NewInternalService(
	jmClient clients.JobManagerClient,
	quotaClient clients.QuotaClient,
	imageRepo repositories.ImageRepository,
	opRepo repositories.OperationRepository,
) *InternalService {
	zap.S().Info("internal service initialized")
	return &InternalService{
		jmClient:    jmClient,
		quotaClient: quotaClient,
		imageRepo:   imageRepo,
		opRepo:      opRepo,
	}
}

// EnsureSaveJobRegistrySecret 创建或更新 image worker 复用的仓库认证 Secret
// 启动阶段执行一次，供后续所有 save job 直接挂载使用
//
// 参数:
// - 无
//
// 返回值:
// - error: 构建 K8s 客户端或创建/更新 Secret 失败时返回错误
//
// 处理流程:
// 1. 读取当前镜像仓库配置并构造固定名称的 Secret
// 2. 建立 Kubernetes 客户端并查询目标命名空间中的同名 Secret
// 3. 不存在则创建，存在则按最新配置更新
func EnsureSaveJobRegistrySecret() error {
	if os.Getenv("KUBERNETES_SERVICE_HOST") == "" {
		zap.S().Warn("skipping save registry secret initialization outside Kubernetes")
		return nil
	}

	configSnapshot := config.GetConfig()
	if configSnapshot == nil {
		return fmt.Errorf("configuration not initialized")
	}

	secret := buildRegistryCredentialSecret(saveJobRegistrySecretName, &configSnapshot.Image.Common.Registry)

	kubeConfig, err := buildKubeConfig(&commonclient.ResourceClientOptions{})
	if err != nil {
		return fmt.Errorf("build kube config for save registry secret: %w", err)
	}

	kubeClient, err := newKubernetesClient(kubeConfig)
	if err != nil {
		return fmt.Errorf("create kube client for save registry secret: %w", err)
	}

	secretClient := kubeClient.CoreV1().Secrets(secret.Namespace)
	existing, err := secretClient.Get(context.Background(), secret.Name, metav1.GetOptions{})
	if err != nil {
		if !k8serrors.IsNotFound(err) {
			return fmt.Errorf("get save registry secret %s: %w", secret.Name, err)
		}
		if _, err := secretClient.Create(context.Background(), secret, metav1.CreateOptions{}); err != nil {
			return fmt.Errorf("create save registry secret %s: %w", secret.Name, err)
		}
		return nil
	}

	secret.ResourceVersion = existing.ResourceVersion
	if _, err := secretClient.Update(context.Background(), secret, metav1.UpdateOptions{}); err != nil {
		return fmt.Errorf("update save registry secret %s: %w", secret.Name, err)
	}

	return nil
}

// buildRegistryCredentialSecret 构造供 save job 复用的仓库认证 Secret
// 使用固定名称输出 config.json 文件，供 job 容器直接挂载读取
//
// 参数:
// - secretName: 需要创建的 Secret 名称
// - registryCfg: 镜像仓库认证配置
//
// 返回值:
// - *corev1.Secret: 构造完成的 Kubernetes Secret 对象
// - error: 序列化认证信息失败时返回错误
//
// 处理流程:
// 1. 读取命名空间并拼接 registry 认证串
// 2. 生成 docker config json 内容
// 3. 返回带固定 config.json 数据的 Secret 对象
func buildRegistryCredentialSecret(
	secretName string,
	registryCfg *config.ImageRegistryConfig,
) *corev1.Secret {
	authStr := base64.StdEncoding.EncodeToString([]byte(registryCfg.Username + ":" + registryCfg.Password))
	dockerCfg := fmt.Sprintf(`{"auths":{%q:{"auth":%q}}}`, registryCfg.Address, authStr)

	return &corev1.Secret{
		TypeMeta: metav1.TypeMeta{
			APIVersion: "v1",
			Kind:       "Secret",
		},
		ObjectMeta: metav1.ObjectMeta{
			Name:      secretName,
			Namespace: env.GetNamespace(),
		},
		Data: map[string][]byte{
			"config.json": []byte(dockerCfg),
		},
	}
}

// OperationHandler 表示用于处理消息的回调函数类型
type OperationHandler func([]byte) error

// RecoverRunningOperations 恢复处于运行中状态的操作
// 在服务启动时被调用，用于重新调度状态为 Running 的异步任务
//
// 参数:
// - handler: 处理已序列化操作负载的回调，用于复用消息处理逻辑
//
// 返回值:
// - error: 恢复过程中产生的错误，成功时返回 nil
//
// 处理流程:
// 1. 校验 handler 是否有效
// 2. 查询状态为 Running 的操作集合
// 3. 为每个操作生成负载并通过 handler 重新触发
// 4. 记录触发失败的日志并继续其他操作
func (s *InternalService) RecoverRunningOperations(handler OperationHandler) error {
	if handler == nil {
		zap.S().Error("recover running operations: operation handler is nil")
		return fmt.Errorf("operation handler is nil")
	}

	zap.S().Info("recover running operations invoked")
	deadline := time.Now().Add(time.Second)
	runningOps, err := s.opRepo.ListByStatusBefore(models.Running, deadline)
	if err != nil {
		zap.S().Errorf("startup failover: list running operations failed: %v", err)
		return fmt.Errorf("startup failover: list running operations failed: %w", err)
	}
	zap.S().Infow(
		"recover running operations fetched",
		"count", len(runningOps),
		"deadline", deadline,
	)

	for _, op := range runningOps {
		zap.S().
			Infof("startup failover: retrigger running operation %s (type=%d)", op.ID.String(), op.OperationType)
		if err := s.triggerOperation(op, handler); err != nil {
			zap.S().Errorf("startup failover: operation %s trigger failed: %v", op.ID.String(), err)
		}
	}

	return nil
}

// RecoverPendingOperations 重试长时间未启动的 Pending 操作
// 基于配置的自动触发间隔筛选目标操作并重新发送消息
//
// 参数:
// - interval: Pending 操作自动触发的等待时长
// - handler: 处理操作负载的回调
//
// 返回值:
// - error: 恢复过程中出现的错误，成功时返回 nil
//
// 处理流程:
// 1. 校验 handler 有效性并处理无效间隔
// 2. 计算时间阈值并查询超时 Pending 操作
// 3. 将符合条件的操作逐个标记为运行中并触发 handler
// 4. 记录触发失败的错误信息
func (s *InternalService) RecoverPendingOperations(
	interval time.Duration,
	handler OperationHandler,
) error {
	logger := zap.S()
	if handler == nil {
		logger.Error("recover pending operations: operation handler is nil")
		return fmt.Errorf("operation handler is nil")
	}
	if interval <= 0 {
		logger.Errorf("recover pending operations: invalid interval %v", interval)
		return nil
	}

	logger.Infow("recover pending operations invoked", "interval", interval)

	pendingCutoff := time.Now().Add(-interval)
	pendingOps, err := s.opRepo.ListByStatusBefore(models.Pending, pendingCutoff)
	if err != nil {
		logger.Errorf(
			"recover pending operations: list pending operations before %s failed: %v",
			pendingCutoff,
			err,
		)
		return fmt.Errorf("list pending operations before %s failed: %w", pendingCutoff, err)
	}
	logger.Infow(
		"recover pending operations fetched",
		"count",
		len(pendingOps),
		"cutoff",
		pendingCutoff,
	)

	for _, op := range pendingOps {
		if err := s.startPendingOperation(op, handler); err != nil {
			logger.Errorf("failover: operation %s trigger failed: %v", op.ID.String(), err)
		}
	}

	return nil
}

// startPendingOperation 将 Pending 操作标记为运行中并重新触发执行
// 在故障恢复阶段使用，以推进长时间未开始的任务
//
// 参数:
// - op: 需要恢复的镜像操作记录
// - handler: 负责处理消息负载的回调函数
//
// 返回值:
// - error: 状态更新或触发失败时返回错误，成功时返回 nil
//
// 处理流程:
// 1. 校验 handler 是否有效
// 2. 更新操作状态和时间戳为 Running
// 3. 持久化最新状态
// 4. 构造消息并通过 handler 重新执行
func (s *InternalService) startPendingOperation(
	op *models.ImageOperation,
	handler OperationHandler,
) error {
	if handler == nil {
		zap.S().Error("start pending operation: operation handler is nil")
		return fmt.Errorf("operation handler is nil")
	}

	zap.S().Infow(
		"failover: promoting pending operation",
		"operation_id", op.ID.String(),
		"operation_type", op.OperationType,
	)
	now := time.Now()
	op.Status = models.Running
	op.StartedAt = &now
	op.UpdatedAt = &now
	op.CompletedAt = nil
	op.Progress = 0
	if err := s.opRepo.Update(op); err != nil {
		return fmt.Errorf("failover: failed to mark operation %s running: %w", op.ID.String(), err)
	}

	return s.triggerOperation(op, handler)
}

// triggerOperation 构造操作负载并调用回调执行
// 将数据库中的操作信息转换为 MQ 消息实现重放
//
// 参数:
// - op: 当前待触发的操作记录
// - handler: 消息处理回调，实现实际业务逻辑
//
// 返回值:
// - error: 序列化或执行失败时返回的错误
//
// 处理流程:
// 1. 构造符合 MQ 要求的消息负载
// 2. 失败时调用 markOperationFailed 做降级
// 3. 成功时调用 handler 执行业务处理
func (s *InternalService) triggerOperation(
	op *models.ImageOperation,
	handler OperationHandler,
) error {
	if handler == nil {
		zap.S().Error("trigger operation: operation handler is nil")
		return fmt.Errorf("operation handler is nil")
	}

	message, traceID, err := s.buildOperationPayload(op)
	if err != nil {
		s.markOperationFailed(op, err)
		return err
	}

	zap.S().Infow(
		"failover: dispatching operation",
		"operation_id", op.ID.String(),
		"operation_type", op.OperationType,
		"trace_id", traceID,
	)

	if err := handler(message); err != nil {
		zap.S().Errorw(
			"failover: handler execution failed",
			"operation_id", op.ID.String(),
			"operation_type", op.OperationType,
			"trace_id", traceID,
			"error", err,
		)
		return err
	}

	return nil
}

// buildOperationPayload 根据操作类型构造 JSON 消息负载
// 动态加载配置并调用具体构造函数生成 MQ 消息
//
// 参数:
// - op: 包含目标镜像与操作类型的信息记录
//
// 返回值:
// - []byte: 序列化后的消息负载
// - string: 消息关联的 Trace ID
// - error: 构造失败时返回的错误
//
// 处理流程:
// 1. 读取配置快照获取镜像命名所需信息
// 2. 按操作类型路由至指定的负载构造函数
// 3. 返回已构造的消息、Trace ID 与错误信息
func (s *InternalService) buildOperationPayload(op *models.ImageOperation) ([]byte, string, error) {
	imageCfg, err := s.fetchImageConfig()
	if err != nil {
		return nil, "", err
	}

	switch op.OperationType {
	case models.ImportOp:
		return s.buildImportPayload(op, imageCfg)
	case models.SaveOp:
		return s.buildSavePayload(op, imageCfg)
	case models.CopyOp:
		return s.buildSharePayload(op, imageCfg)
	case models.DeleteOp:
		return s.buildDeletePayload(op, imageCfg)
	default:
		return nil, "", fmt.Errorf("unsupported operation type %d", op.OperationType)
	}
}

// fetchImageConfig 加载镜像服务配置
//
// 参数:
// - 无
//
// 返回值:
// - *config.ImageConfig: 镜像相关配置结构
// - error: 配置未初始化时返回错误
//
// 处理流程:
// 1. 调用全局配置读取方法获取最新快照
// 2. 校验配置是否初始化
// 3. 返回镜像配置引用
func (s *InternalService) fetchImageConfig() (*config.ImageConfig, error) {
	configSnapshot := config.GetConfig()
	if configSnapshot == nil {
		zap.S().Error("fetch image config: configuration not initialized")
		return nil, fmt.Errorf("configuration not initialized")
	}
	return &configSnapshot.Image, nil
}

// buildImportPayload 构造导入操作负载
//
// 参数:
// - op: 导入镜像操作记录
// - imageCfg: 镜像服务配置
//
// 返回值:
// - []byte: 序列化后的导入消息
// - string: 消息 Trace ID
// - error: 构造失败时返回错误
//
// 处理流程:
// 1. 查询目标镜像并校验来源信息
// 2. 生成内部/外部 FQIN 并组装消息体
// 3. 序列化消息并记录日志后返回
func (s *InternalService) buildImportPayload(
	op *models.ImageOperation,
	imageCfg *config.ImageConfig,
) ([]byte, string, error) {
	logger := zap.S().With(
		"operation_id", op.ID.String(),
		"operation_type", op.OperationType,
	)
	image, err := s.imageRepo.GetByID(op.TargetID)
	if err != nil {
		logger.Errorf("failed to load image for import: %v", err)
		return nil, "", fmt.Errorf(
			"failed to load image %s for import operation: %w",
			op.TargetID.String(),
			err,
		)
	}
	if image.SourceFrom == "" {
		logger.Error("import operation missing source reference")
		return nil, "", fmt.Errorf("import operation %s missing source", op.ID.String())
	}
	payload := utils.ImageImportMessage{
		ImageID:       image.ID.String(),
		OperationID:   op.ID.String(),
		InternalFQIN:  utils.GenerateFQIN(image.Type, image.Fqin, imageCfg),
		ExternalFQIN:  image.SourceFrom,
		OperationType: "import",
		TraceID:       types.NewUUID().String(),
	}
	message, err := json.Marshal(payload)
	if err != nil {
		logger.Errorf("failed to marshal import payload: %v", err)
		return nil, payload.TraceID, fmt.Errorf("failed to marshal import payload: %w", err)
	}
	zap.S().Infow(
		"failover: built import payload",
		"operation_id", op.ID.String(),
		"operation_type", op.OperationType,
		"trace_id", payload.TraceID,
	)
	return message, payload.TraceID, nil
}

func (s *InternalService) buildSavePayload(
	op *models.ImageOperation,
	imageCfg *config.ImageConfig,
) ([]byte, string, error) {
	logger := zap.S().With(
		"operation_id", op.ID.String(),
		"operation_type", op.OperationType,
	)
	image, err := s.imageRepo.GetByID(op.TargetID)
	if err != nil {
		logger.Errorf("failed to load image for save: %v", err)
		return nil, "", fmt.Errorf(
			"failed to load image %s for save operation: %w",
			op.TargetID.String(),
			err,
		)
	}
	if image.SourceFrom == "" {
		logger.Error("save operation missing source reference")
		return nil, "", fmt.Errorf("save operation %s missing source", op.ID.String())
	}

	excludePaths, err := parseSaveOperationExcludePaths(op.Message)
	if err != nil {
		logger.Errorf("failed to parse save operation metadata: %v", err)
		return nil, "", fmt.Errorf("failed to parse save operation metadata: %w", err)
	}

	payload := utils.ImageSaveMessage{
		ImageID:       image.ID.String(),
		OperationID:   op.ID.String(),
		SourceID:      image.SourceFrom,
		ExcludePaths:  excludePaths,
		OperationType: "save",
		TraceID:       types.NewUUID().String(),
		TargetImage:   utils.GenerateFQIN(image.Type, image.Fqin, imageCfg),
	}
	message, err := json.Marshal(payload)
	if err != nil {
		logger.Errorf("failed to marshal save payload: %v", err)
		return nil, payload.TraceID, fmt.Errorf("failed to marshal save payload: %w", err)
	}
	zap.S().Infow(
		"failover: built save payload",
		"operation_id", op.ID.String(),
		"operation_type", op.OperationType,
		"trace_id", payload.TraceID,
	)
	return message, payload.TraceID, nil
}

func parseSaveOperationExcludePaths(message string) ([]string, error) {
	if strings.TrimSpace(message) == "" {
		return nil, nil
	}

	var metadata struct {
		ExcludePaths []string `json:"exclude_paths,omitempty"`
	}
	if err := json.Unmarshal([]byte(message), &metadata); err != nil {
		return nil, err
	}

	return metadata.ExcludePaths, nil
}

// buildSharePayload 构造分享操作负载
//
// 参数:
// - op: 分享镜像操作记录
// - imageCfg: 镜像服务配置
//
// 返回值:
// - []byte: 序列化后的分享消息
// - string: 消息 Trace ID
// - error: 构造失败时返回错误
//
// 处理流程:
// 1. 查询目标与原始镜像信息
// 2. 校验原镜像 ID 并生成新旧 FQIN
// 3. 序列化消息并记录日志后返回
func (s *InternalService) buildSharePayload(
	op *models.ImageOperation,
	imageCfg *config.ImageConfig,
) ([]byte, string, error) {
	logger := zap.S().With(
		"operation_id", op.ID.String(),
		"operation_type", op.OperationType,
	)
	image, err := s.imageRepo.GetByID(op.TargetID)
	if err != nil {
		logger.Errorf("failed to load target image for share: %v", err)
		return nil, "", fmt.Errorf(
			"failed to load target image %s for share operation: %w",
			op.TargetID.String(),
			err,
		)
	}
	originID, err := types.ParseUUID(image.SourceFrom)
	if err != nil {
		logger.Errorf("invalid origin image id for share: %v", err)
		return nil, "", fmt.Errorf(
			"invalid origin image id %s for operation %s: %w",
			image.SourceFrom,
			op.ID.String(),
			err,
		)
	}
	originImage, err := s.imageRepo.GetByID(originID)
	if err != nil {
		logger.Errorf("failed to load origin image for share: %v", err)
		return nil, "", fmt.Errorf(
			"failed to load origin image %s for share operation %s: %w",
			originID.String(),
			op.ID.String(),
			err,
		)
	}
	payload := utils.ImageShareMessage{
		OriginImageID: originID.String(),
		NewImageID:    image.ID.String(),
		OriginFQIN:    utils.GenerateFQIN(originImage.Type, originImage.Fqin, imageCfg),
		NewFQIN:       utils.GenerateFQIN(image.Type, image.Fqin, imageCfg),
		OperationID:   op.ID.String(),
		OperationType: "share",
		TraceID:       types.NewUUID().String(),
	}
	message, err := json.Marshal(payload)
	if err != nil {
		logger.Errorf("failed to marshal share payload: %v", err)
		return nil, payload.TraceID, fmt.Errorf("failed to marshal share payload: %w", err)
	}
	zap.S().Infow(
		"failover: built share payload",
		"operation_id", op.ID.String(),
		"operation_type", op.OperationType,
		"trace_id", payload.TraceID,
	)
	return message, payload.TraceID, nil
}

// buildDeletePayload 构造删除操作负载
//
// 参数:
// - op: 删除镜像操作记录
// - imageCfg: 镜像服务配置
//
// 返回值:
// - []byte: 序列化后的删除消息
// - string: 消息 Trace ID
// - error: 构造失败时返回错误
//
// 处理流程:
// 1. 查询目标镜像信息
// 2. 生成内部 FQIN 并组装消息体
// 3. 序列化消息并记录日志后返回
func (s *InternalService) buildDeletePayload(
	op *models.ImageOperation,
	imageCfg *config.ImageConfig,
) ([]byte, string, error) {
	logger := zap.S().With(
		"operation_id", op.ID.String(),
		"operation_type", op.OperationType,
	)
	image, err := s.imageRepo.GetByID(op.TargetID)
	if err != nil {
		logger.Errorf("failed to load image for delete: %v", err)
		return nil, "", fmt.Errorf(
			"failed to load image %s for delete operation: %w",
			op.TargetID.String(),
			err,
		)
	}
	payload := utils.ImageDeleteMessage{
		ImageID:       image.ID.String(),
		OperationID:   op.ID.String(),
		InternalFQIN:  utils.GenerateFQIN(image.Type, image.Fqin, imageCfg),
		OperationType: "delete",
		TraceID:       types.NewUUID().String(),
	}
	message, err := json.Marshal(payload)
	if err != nil {
		logger.Errorf("failed to marshal delete payload: %v", err)
		return nil, payload.TraceID, fmt.Errorf("failed to marshal delete payload: %w", err)
	}
	zap.S().Infow(
		"failover: built delete payload",
		"operation_id", op.ID.String(),
		"operation_type", op.OperationType,
		"trace_id", payload.TraceID,
	)
	return message, payload.TraceID, nil
}

// markOperationFailed 将操作与目标镜像标记为失败
// 作为触发流程中的降级逻辑，防止任务无限重试
//
// 参数:
// - op: 需要更新的操作记录
// - reason: 失败原因，用于记录错误信息
//
// 返回值:
// - 无
//
// 处理流程:
// 1. 兜底错误信息，保证 reason 非空
// 2. 更新操作状态、消息与时间戳
// 3. 持久化操作状态并根据需要更新镜像状态
func (s *InternalService) markOperationFailed(op *models.ImageOperation, reason error) {
	if reason == nil {
		reason = fmt.Errorf("unknown failover error")
	}
	zap.S().Errorw(
		"marking operation failed",
		"operation_id", op.ID.String(),
		"operation_type", op.OperationType,
		"reason", reason.Error(),
	)
	if op.TargetType == models.ImageTarget {
		if err := s.imageRepo.SetStatus(op.TargetID, models.Failed); err != nil {
			zap.S().
				Errorf("failover: failed to set image %s status to failed: %v", op.TargetID.String(), err)
		}
	}
	now := time.Now()
	op.Status = models.FailedOp
	op.Message = reason.Error()
	op.CompletedAt = &now
	op.UpdatedAt = &now
	if err := s.opRepo.Update(op); err != nil {
		zap.S().Errorf("failover: failed to update operation %s to failed: %v", op.ID.String(), err)
	}
}

// HandleOperation 处理异步操作请求的主入口函数
// 根据操作类型分发到具体的处理函数
//
// 参数:
// - ctx: 上下文对象，用于传递请求上下文信息
// - opType: 操作类型枚举值，指定要执行的操作类型
// - payload: 操作负载数据，JSON格式的字节数组
//
// 返回值:
// - error: 操作执行过程中遇到的错误，成功时返回nil
//
// 处理流程:
// 1. 动态创建registry实例（支持配置热更新）
// 2. 根据操作类型调用相应的处理函数
// 3. 返回处理结果或错误
func (s *InternalService) HandleOperation(
	ctx context.Context,
	opType OperationType,
	payload []byte,
) error {
	zap.S().Infow("handle operation invoked", "operation_type", opType)
	// 创建registry实例（支持配置热更新）
	registry, err := clients.NewRegistry()
	if err != nil {
		zap.S().Errorf("failed to create registry instance: %v", err)
		return fmt.Errorf("创建registry实例失败: %w", err)
	}

	switch opType {
	case OperationImport:
		return s.handleImport(ctx, payload, registry)
	case OperationSave:
		return s.handleSave(ctx, payload, registry)
	case OperationDelete:
		return s.handleDelete(ctx, payload, registry)
	case OperationShare:
		return s.handleShare(ctx, payload, registry)
	default:
		return nil
	}
}

// handleShare 处理镜像分享（物理复制）操作
// 将源镜像复制到目标 FQIN，并更新操作与镜像状态
//
// 参数:
// - ctx: 请求上下文，当前未使用
// - payload: 分享操作的 JSON 负载
// - registry: 镜像仓库客户端，用于执行复制
//
// 返回值:
// - error: 分享过程中出现的错误，成功时返回 nil
//
// 处理流程:
// 1. 解析 payload 并构建日志上下文
// 2. 校验并更新操作状态为 Running
// 3. 调用 registry 复制镜像并更新目标镜像状态
// 4. 完成操作记录并返回执行结果
func (s *InternalService) handleShare(
	_ context.Context,
	payload []byte,
	registry clients.RegistryClient,
) error {
	var sharePayload utils.ImageShareMessage
	if err := json.Unmarshal(payload, &sharePayload); err != nil {
		zap.S().Errorf("failed to parse share payload: %v", err)
		return fmt.Errorf("failed to parse share payload: %w", err)
	}
	logger := zap.S().With("trace_id", sharePayload.TraceID)
	logger.Infof(
		"Handling share operation: operation_id=%s, origin_image_id=%s, new_image_id=%s",
		sharePayload.OperationID,
		sharePayload.OriginImageID,
		sharePayload.NewImageID,
	)

	operation, err := s.getAndValidateOperation(sharePayload.OperationID, logger)
	if err != nil {
		return err
	}

	if err := s.updateOperationToRunning(operation, logger); err != nil {
		return err
	}

	// 物理复制镜像
	if err := registry.CopyImage(sharePayload.OriginFQIN, sharePayload.NewFQIN); err != nil {
		logger.Errorf("failed to copy image for share: %v", err)
		s.markOperationFailed(operation, err)
		return fmt.Errorf("failed to copy image for share: %w", err)
	}
	// 更新新镜像状态为Active
	_ = s.imageRepo.SetStatus(types.MustParseUUID(sharePayload.NewImageID), models.Active)
	logger.Infof(
		"image shared successfully: %s -> %s",
		sharePayload.OriginFQIN,
		sharePayload.NewFQIN,
	)

	newImage, err := s.imageRepo.GetByID(types.MustParseUUID(sharePayload.NewImageID))
	if err != nil {
		logger.Warnf(
			"skip quota deduction for shared image %s: %v",
			sharePayload.NewImageID,
			err,
		)
		return nil
	}

	s.applyQuotaUsage(newImage, sharePayload.TraceID, newImage.Size, true, "deduct", logger)

	if err := s.completeOperation(operation, logger); err != nil {
		return err
	}

	return nil
}

// handleImport 处理镜像导入操作
// 将外部镜像复制到内部仓库并维护操作与镜像状态
//
// 参数:
// - ctx: 请求上下文，当前未使用
// - payload: 导入操作的 JSON 负载
// - registry: 镜像仓库客户端，用于执行复制
//
// 返回值:
// - error: 导入过程中发生的错误，成功时返回 nil
//
// 处理流程:
// 1. 解析 payload 并生成带 trace 的日志
// 2. 校验操作并更新状态为 Running
// 3. 调用 registry 复制镜像，失败时回滚状态
// 4. 刷新镜像元数据并完成操作
func (s *InternalService) handleImport(
	_ context.Context,
	payload []byte,
	registry clients.RegistryClient,
) error {
	importPayload, logger, err := s.parseImportPayload(payload)
	if err != nil {
		return err
	}

	operation, err := s.getAndValidateOperation(importPayload.OperationID, logger)
	if err != nil {
		return err
	}

	if err := s.updateOperationToRunning(operation, logger); err != nil {
		return err
	}

	if err := s.copyImage(registry, &importPayload, operation, logger); err != nil {
		s.markOperationFailed(operation, err)
		return err
	}

	updatedImage, err := s.updateImageStatus(types.MustParseUUID(importPayload.ImageID), operation, logger)
	if err != nil {
		return err
	}

	if updatedImage != nil {
		s.applyQuotaUsage(updatedImage, importPayload.TraceID, updatedImage.Size, true, "deduct", logger)
	}

	if err := s.completeOperation(operation, logger); err != nil {
		return err
	}

	return nil
}

// parseImportPayload 解析导入操作的 payload 并返回日志上下文
//
// 参数:
// - payload: 原始导入消息的 JSON 字节
//
// 返回值:
// - utils.ImageImportMessage: 解析后的导入参数
// - *zap.SugaredLogger: 带 trace 信息的日志对象
// - error: 解析失败时返回的错误
//
// 处理流程:
// 1. 使用 json.Unmarshal 解码 payload
// 2. 构建包含 trace_id 的日志实例
// 3. 返回解码结果与日志对象
func (s *InternalService) parseImportPayload(
	payload []byte,
) (utils.ImageImportMessage, *zap.SugaredLogger, error) {
	var importPayload utils.ImageImportMessage

	if err := json.Unmarshal(payload, &importPayload); err != nil {
		zap.S().Errorf("failed to parse import payload: %v", err)
		return importPayload, nil, fmt.Errorf("failed to parse import payload: %w", err)
	}

	logger := zap.S().With("trace_id", importPayload.TraceID)
	logger.Infof(
		"Starting import operation: image_id=%s, operation_id=%s, internal_fqin=%s, external_fqin=%s",
		importPayload.ImageID,
		importPayload.OperationID,
		importPayload.InternalFQIN,
		importPayload.ExternalFQIN,
	)

	return importPayload, logger, nil
}

// getAndValidateOperation 根据 ID 获取操作记录并验证状态
//
// 参数:
// - operationID: 目标操作的唯一标识
// - logger: 日志实例，用于输出错误信息
//
// 返回值:
// - *models.ImageOperation: 合法的操作记录
// - error: 查询失败或状态不合法时返回的错误
//
// 处理流程:
// 1. 通过仓库查询操作记录
// 2. 校验操作状态是否为 Pending 或 Running
// 3. 返回检查通过的操作
func (s *InternalService) getAndValidateOperation(
	operationID string,
	logger *zap.SugaredLogger,
) (*models.ImageOperation, error) {
	operation, err := s.opRepo.GetByID(operationID)
	if err != nil {
		logger.Errorf("failed to get operation: %v", err)
		return nil, fmt.Errorf("failed to get operation: %w", err)
	}

	if operation.Status != models.Pending && operation.Status != models.Running {
		logger.Errorf(
			"operation is not in pending or running status, current status: %s",
			operation.Status,
		)
		return nil, fmt.Errorf(
			"operation is not in pending or running status, current status: %v",
			operation.Status,
		)
	}

	logger.Infof("operation %s validated successfully", operationID)

	return operation, nil
}

// updateOperationToRunning 将操作状态更新为 Running
//
// 参数:
// - operation: 需要更新的操作记录
// - logger: 日志实例，用于记录更新结果
//
// 返回值:
// - error: 更新数据库失败时返回的错误
//
// 处理流程:
// 1. 若操作为空则直接返回
// 2. 更新状态及开始时间为当前时刻
// 3. 持久化改动并输出日志
func (s *InternalService) updateOperationToRunning(
	operation *models.ImageOperation,
	logger *zap.SugaredLogger,
) error {
	if operation == nil {
		return nil
	}

	operation.Status = models.Running
	now := time.Now()
	if operation.StartedAt == nil {
		operation.StartedAt = &now
	} else {
		*operation.StartedAt = now
	}
	if err := s.opRepo.Update(operation); err != nil {
		logger.Errorf("failed to update operation to running: %v", err)
		return fmt.Errorf("failed to update operation: %w", err)
	}
	logger.Infof("operation status updated to running")
	return nil
}

// copyImage 调用 registry 将外部镜像复制到内部
//
// 参数:
// - registry: 镜像仓库客户端
// - importPayload: 导入消息体，提供 FQIN 信息
// - operation: 当前操作记录
// - logger: 日志实例
//
// 返回值:
// - error: 复制失败时返回的错误
//
// 处理流程:
// 1. 若操作为空则直接返回
// 2. 调用 registry.CopyImage 执行复制
// 3. 失败时更新操作状态并写入日志
func (s *InternalService) copyImage(
	registry clients.RegistryClient,
	importPayload *utils.ImageImportMessage,
	operation *models.ImageOperation,
	logger *zap.SugaredLogger,
) error {
	if operation == nil {
		return nil
	}

	if err := registry.CopyImage(importPayload.ExternalFQIN, importPayload.InternalFQIN); err != nil {
		operation.Status = models.FailedOp
		operation.Message = err.Error()
		operation.CompletedAt = &time.Time{}
		*operation.CompletedAt = time.Now()
		s.opRepo.Update(operation) //nolint:errcheck // 忽略更新错误，记录主要错误
		logger.Errorf("failed to copy image: %v", err)
		return fmt.Errorf("failed to copy image: %w", err)
	}
	logger.Infof("image copied successfully")
	return nil
}

// updateImageStatus 在导入成功后更新镜像元数据
// 查询镜像实体、更新状态并返回最新的镜像信息。
//
// 参数:
// - imageID: 镜像唯一标识
// - operation: 当前操作记录
// - logger: 日志实例
//
// 返回值:
// - *models.Image: 更新后的镜像实体，失败时返回 nil
// - error: 查询或更新镜像失败时返回的错误
//
// 处理流程:
// 1. 若操作为空直接返回
// 2. 查询镜像元数据，失败时标记操作失败
// 3. 更新镜像状态为 Active 并持久化
// 4. 返回更新后的镜像及错误信息
func (s *InternalService) updateImageStatus(
	imageID types.UUID,
	operation *models.ImageOperation,
	logger *zap.SugaredLogger,
) (*models.Image, error) {
	if operation == nil {
		return nil, nil
	}

	image, err := s.imageRepo.GetByID(imageID)
	if err != nil {
		operation.Status = models.FailedOp
		operation.Message = fmt.Sprintf(
			"copy image succeeded but get image meta data failed: %v",
			err,
		)
		operation.CompletedAt = &time.Time{}
		*operation.CompletedAt = time.Now()
		s.opRepo.Update(operation) //nolint:errcheck // 忽略更新错误，记录主要错误
		logger.Errorf("get image meta data failed: %v", err)
		return nil, fmt.Errorf("get image meta data failed: %w", err)
	}

	image.Status = models.Active
	if err := s.imageRepo.Update(image); err != nil {
		operation.Status = models.FailedOp
		operation.Message = fmt.Sprintf("failed to update image meta data: %v", err)
		operation.CompletedAt = &time.Time{}
		*operation.CompletedAt = time.Now()
		s.opRepo.Update(operation) //nolint:errcheck // 忽略更新错误，记录主要错误
		logger.Errorf("failed to update image meta data: %v", err)
		return nil, fmt.Errorf("failed to update image meta data: %w", err)
	}
	logger.Infof("image status updated to active")
	return image, nil
}

// completeOperation 将操作标记为成功完成
//
// 参数:
// - operation: 需要更新的操作记录
// - logger: 日志实例，用于记录成功信息
//
// 返回值:
// - error: 更新数据库失败时返回的错误
//
// 处理流程:
// 1. 若操作为空直接返回
// 2. 更新状态、进度和完成时间
// 3. 持久化改动并输出成功日志
func (s *InternalService) completeOperation(
	operation *models.ImageOperation,
	logger *zap.SugaredLogger,
) error {
	if operation == nil {
		return nil
	}

	operation.Status = models.Success
	operation.Progress = 100
	operation.CompletedAt = &time.Time{}
	*operation.CompletedAt = time.Now()
	if err := s.opRepo.Update(operation); err != nil {
		logger.Errorf("failed to update operation when completing: %v", err)
		return fmt.Errorf("failed to update operation: %w", err)
	}
	logger.Infof("operation completed successfully")
	return nil
}

// handleSave 处理镜像保存操作
// 从底层存储中实际提取、打包并回传镜像至仓库
//
// 参数:
// - ctx: 请求上下文
// - payload: 保存操作的 JSON 负载
// - registry: 镜像仓库客户端实例
//
// 返回值:
// - error: 操作验证、投递任务或镜像信息同步期间返回的错误
//
// 处理流程:
// 1. 解析负载并校验操作状态合法性
// 2. 拦截测试环境执行模拟响应，或向 JobManager 投递实际封装任务
// 3. 任务执行完成后向 Registry 查询生成后大小，并更新状态与配额
func (s *InternalService) handleSave(_ context.Context, payload []byte, registry clients.RegistryClient) error {
	var savePayload utils.ImageSaveMessage
	if err := json.Unmarshal(payload, &savePayload); err != nil {
		zap.S().Errorf("failed to parse save payload: %v", err)
		return fmt.Errorf("failed to parse save payload: %w", err)
	}

	logger := zap.S().With("trace_id", savePayload.TraceID)
	logger.Infof("Starting save operation: image_id=%s, operation_id=%s, source_id=%s",
		savePayload.ImageID, savePayload.OperationID, savePayload.SourceID)

	operation, err := s.getAndValidateOperation(savePayload.OperationID, logger)
	if err != nil {
		return err
	}

	if err := s.updateOperationToRunning(operation, logger); err != nil {
		return err
	}

	// Fake registry 行为，用于 LocalFVT / UT 环境跳过真正 K8s 调用
	if os.Getenv("FAKE_REGISTRY") == "true" {
		logger.Infof("Mocking K8s job save for %s", savePayload.ImageID)
		time.Sleep(1 * time.Second)
		return s.completeSaveOperation(&savePayload, operation, logger, 100*1024*1024)
	}

	err = s.runK8sSaveJob(&savePayload, logger)
	if err != nil {
		s.markOperationFailed(operation, err)
		return err
	}

	logger.Infof(
		"save job submitted asynchronously, waiting for jobmanager mq event: operation_id=%s",
		savePayload.OperationID,
	)
	_ = registry
	return nil
}

// HandleSaveJobEvent 根据 JobManager 推送的 MQ 事件完成镜像保存收尾逻辑
// 仅处理 IMAGE_SAVE 的状态事件，并在终态时更新镜像与操作状态。
//
// 参数:
// - ctx: 事件处理上下文，当前实现不依赖外部取消信号
// - rawEvent: JobManager 发布的 protobuf 编码事件消息
//
// 返回值:
// - error: 事件解析失败、操作查询失败或终态收尾失败时返回错误
//
// 处理流程:
// 1. 反序列化 MQ 事件并过滤非 IMAGE_SAVE 状态消息
// 2. 根据 workload_id 查找当前保存操作并检查是否已终态
// 3. 成功事件触发收尾更新，失败事件则标记操作失败
func (s *InternalService) HandleSaveJobEvent(_ context.Context, rawEvent []byte) error {
	var event pbcommon.JobEvent
	if err := proto.Unmarshal(rawEvent, &event); err != nil {
		return fmt.Errorf("unmarshal save job event: %w", err)
	}

	if event.GetType() != pbcommon.JobEventType_STATE {
		return nil
	}
	if event.GetWorkloadType() != pbcommon.WorkloadType_IMAGE_SAVE {
		return nil
	}

	operationID := strings.TrimSpace(event.GetWorkloadId())
	if operationID == "" {
		return fmt.Errorf("save job event missing workload_id")
	}

	logger := zap.S().With(
		"operation_id", operationID,
		"job_id", strings.TrimSpace(event.GetJobId()),
	)
	operation, err := s.opRepo.GetByID(operationID)
	if err != nil {
		return fmt.Errorf("get save operation %s: %w", operationID, err)
	}
	if operation == nil {
		return fmt.Errorf("save operation %s not found", operationID)
	}
	if operation.OperationType != models.SaveOp {
		logger.Debugf("skip non-save operation event: %d", operation.OperationType)
		return nil
	}
	if operation.Status == models.Success || operation.Status == models.FailedOp {
		logger.Infof("skip terminal save operation %s with status %d", operationID, operation.Status)
		return nil
	}

	switch event.GetJobState() {
	case pbcommon.JobState_SUCCEEDED:
		return s.finalizeSaveOperation(operation, logger)
	case pbcommon.JobState_FAILED, pbcommon.JobState_DELETED, pbcommon.JobState_STOPPED:
		err = buildSaveJobEventAbnormalStateError(event.GetJobId(), &event)
		s.markOperationFailed(operation, err)
		return err
	default:
		logger.Debugf("ignore non-terminal save job state: %v", event.GetJobState())
		return nil
	}
}

// finalizeSaveOperation 在保存任务成功后补齐镜像元数据与操作状态
// 该步骤会重新查询镜像信息，并从仓库读取落地后的镜像体积。
//
// 参数:
// - operation: 当前保存操作记录，用于关联目标镜像
// - logger: 带上下文的日志记录器
//
// 返回值:
// - error: 查询镜像、获取配置、读取镜像大小或完成操作失败时返回错误
//
// 处理流程:
// 1. 根据操作目标重新加载镜像实体
// 2. 按当前配置计算目标镜像地址并查询实际大小
// 3. 调用 completeSaveOperation 完成镜像与配额更新
func (s *InternalService) finalizeSaveOperation(
	operation *models.ImageOperation,
	logger *zap.SugaredLogger,
) error {
	image, err := s.imageRepo.GetByID(operation.TargetID)
	if err != nil {
		s.markOperationFailed(operation, fmt.Errorf("get image failed: %w", err))
		return err
	}
	if image == nil {
		err = fmt.Errorf("image %s not found for save operation %s", operation.TargetID.String(), operation.ID.String())
		s.markOperationFailed(operation, err)
		return err
	}

	imageCfg, err := s.fetchImageConfig()
	if err != nil {
		s.markOperationFailed(operation, err)
		return err
	}

	targetImage := utils.GenerateFQIN(image.Type, image.Fqin, imageCfg)
	registry, err := clients.NewRegistry()
	if err != nil {
		s.markOperationFailed(operation, fmt.Errorf("create registry instance failed: %w", err))
		return err
	}

	size, err := registry.GetImageSize(targetImage)
	if err != nil {
		logger.Warnf(
			"failed to get image size for target %s: %v, fallback to original image size %d",
			targetImage,
			err,
			image.Size,
		)
		size = image.Size
	}

	payload := &utils.ImageSaveMessage{
		ImageID:     image.ID.String(),
		OperationID: operation.ID.String(),
		TraceID:     operation.ID.String(),
		TargetImage: targetImage,
	}
	return s.completeSaveOperation(payload, operation, logger, size)
}

// completeSaveOperation 完成镜像保存操作后的数据库更新与配额扣除
// 该动作通常在对应的实际镜像落地任务完成并获取目标物理字节后调用
//
// 参数:
// - payload: 保存操作透传的数据内容
// - operation: 当前异步操作的主控记录
// - logger: 日志调用对象
// - size: 镜像入库成功的实际大小（字节）
//
// 返回值:
// - error: 检查镜像、更新数据库或修改进度出现错误时返回反馈信息
//
// 处理流程:
// 1. 通过 payload 中的目标标识查询待更新镜像记录
// 2. 将镜像状态激活，回写占据底层的空间大小
// 3. 通报扣减相应的分配配额用量
// 4. 操作记作成功完成结束此次循环
func (s *InternalService) completeSaveOperation(
	payload *utils.ImageSaveMessage,
	operation *models.ImageOperation,
	logger *zap.SugaredLogger,
	size int64,
) error {
	imageID := types.MustParseUUID(payload.ImageID)

	image, err := s.imageRepo.GetByID(imageID)
	if err != nil {
		s.markOperationFailed(operation, fmt.Errorf("get image failed: %w", err))
		return err
	}

	// 更新镜像状态和尺寸
	image.Status = models.Active
	image.Size = size
	if err := s.imageRepo.Update(image); err != nil {
		s.markOperationFailed(operation, fmt.Errorf("update image failed: %w", err))
		return err
	}

	// 扣减 quota
	s.applyQuotaUsage(image, payload.TraceID, size, true, "deduct", logger)

	if err := s.completeOperation(operation, logger); err != nil {
		return err
	}
	logger.Infof("Successfully completed save for %s", payload.ImageID)
	return nil
}

// runK8sSaveJob 提交并触发 JobManager 执行镜像落盘存储与压缩的封装任务
//
// 参数:
// - payload: 保存操作发送和挂载请求所需的上下文数据
// - logger: 日志实体
//
// 返回值:
// - error: 创建任务或调度执行过程中未通过的错误
//
// 处理流程:
// 1. 获取源容器所属的元数据用于继承所属用户权限与调度亲和信息
// 2. 基于元信息与负载构造并发送 Job 层级部署对象
// 3. Job 创建成功后立即返回，由 JobManager MQ 事件异步驱动后续收尾
func (s *InternalService) runK8sSaveJob(payload *utils.ImageSaveMessage, logger *zap.SugaredLogger) error {
	logger.Infof("Submitting jobmanager job for save. exclude_paths: %v", payload.ExcludePaths)

	ctx := context.Background()
	imageCfg := config.GetConfig().Image
	commonCfg := config.GetConfig().Common

	// 1. 获取目标任务的信息，以便组装调度规则和权限信息
	getHeader := &pbcommon.Header{
		Token: env.GetServiceTokenWithPrefix(),
	}
	types.FillHeader(getHeader)
	sourceReq := &jmpb.GetJobRequest{
		Header: getHeader,
		Id:     payload.SourceID,
	}

	sourceResp, err := s.jmClient.GetJob(ctx, sourceReq)
	if err != nil {
		return fmt.Errorf("failed to get source job %s via jobmanager: %w", payload.SourceID, err)
	}

	if sourceResp == nil || sourceResp.Job == nil || sourceResp.Job.Metadata == nil {
		return fmt.Errorf("invalid job metadata returned from jobmanager for job %s", payload.SourceID)
	}
	sourceMeta := sourceResp.Job.Metadata
	utilsImageName := strings.TrimSpace(imageCfg.Common.UtilsImageName)
	if utilsImageName == "" {
		utilsImageName = "aipilot-image-utils"
	}
	utilsImage := fmt.Sprintf(
		"%s/%s/%s:%s",
		imageCfg.Common.Registry.Address,
		imageCfg.Common.Registry.StockProject,
		utilsImageName,
		commonCfg.Version,
	)

	listPodsHeader := &pbcommon.Header{
		Token: env.GetServiceTokenWithPrefix(),
		User: &pbcommon.User{
			Id: sourceMeta.OwnerId,
		},
		Context: &pbcommon.Context{
			OrganizationId: sourceMeta.OrganizationId,
			ProjectId:      sourceMeta.ProjectId,
		},
	}

	listPodsReq := &jmpb.ListPodsRequest{
		Header: listPodsHeader,
		Filters: &jmpb.PodFilters{
			JobId: &payload.SourceID,
		},
	}
	podsResp, err := s.jmClient.ListPods(ctx, listPodsReq)
	if err != nil {
		return fmt.Errorf("failed to list pods for source job %s via jobmanager: %w", payload.SourceID, err)
	}
	if podsResp == nil || len(podsResp.Pods) == 0 {
		return fmt.Errorf("no pods found for source job %s", payload.SourceID)
	}
	var containerID string
	if len(podsResp.Pods[0].ContainerStatuses) > 0 {
		containerID = podsResp.Pods[0].ContainerStatuses[0].Id
		if strings.HasPrefix(containerID, "containerd://") {
			containerID = strings.TrimPrefix(containerID, "containerd://")
		} else if strings.HasPrefix(containerID, "docker://") {
			containerID = strings.TrimPrefix(containerID, "docker://")
		}
	}
	if containerID == "" {
		return fmt.Errorf("no container status found in pod for source job %s", payload.SourceID)
	}

	createReq, err := buildCreateJobRequest(payload, sourceMeta, utilsImage, containerID)
	if err != nil {
		return err
	}

	createResp, err := s.jmClient.CreateJob(ctx, createReq)
	if err != nil {
		return fmt.Errorf("failed to create save job via jobmanager: %w", err)
	}

	jobID := createResp.GetId()
	logger.Infof("Successfully submitted create job request to jobmanager, job_id: %s", jobID)

	return nil
}

// buildSaveJobEventAbnormalStateError 根据 MQ 事件构造保存任务异常错误信息
// 输出中会尽量带上 reason 与 message，便于定位 JobManager 失败原因。
//
// 参数:
// - jobID: JobManager 返回的保存任务 ID
// - event: JobManager 发布的状态事件
//
// 返回值:
// - error: 包含任务状态、原因与消息的格式化错误
//
// 处理流程:
// 1. 校验事件对象是否为空
// 2. 提取状态原因与状态消息并拼接上下文
// 3. 返回统一格式的异常状态错误
func buildSaveJobEventAbnormalStateError(jobID string, event *pbcommon.JobEvent) error {
	if event == nil {
		return fmt.Errorf("save job %s finished with abnormal state: <nil>", jobID)
	}

	details := make([]string, 0, 2)
	if reason := strings.TrimSpace(event.GetJobStateReason()); reason != "" {
		details = append(details, fmt.Sprintf("reason=%s", reason))
	}
	if message := strings.TrimSpace(event.GetJobStateMessage()); message != "" {
		details = append(details, fmt.Sprintf("message=%s", message))
	}

	if len(details) == 0 {
		return fmt.Errorf("save job %s finished with abnormal state: %v", jobID, event.GetJobState())
	}

	return fmt.Errorf(
		"save job %s finished with abnormal state: %v (%s)",
		jobID,
		event.GetJobState(),
		strings.Join(details, ", "),
	)
}

// buildSaveJobQueryError 将查询保存任务状态的错误转换为终态错误
// 当前仅将 NotFound 视作可直接返回的终态失败。
//
// 参数:
// - jobID: JobManager 返回的保存任务 ID
// - err: 查询任务状态时得到的原始错误
//
// 返回值:
// - error: 可直接终止流程的错误；非终态错误返回 nil
//
// 处理流程:
// 1. 校验原始错误是否为空
// 2. 判断 gRPC 错误码是否为 NotFound
// 3. 将可终止错误包装为统一的保存任务错误
func buildSaveJobQueryError(jobID string, err error) error {
	if err == nil {
		return nil
	}

	if grpcStatus.Code(err) == grpcCodes.NotFound {
		return fmt.Errorf("save job %s not found: %w", jobID, err)
	}

	return nil
}

// buildSaveJobAbnormalStateError 根据 JobManager 状态结构构造保存任务异常错误
// 该函数兼容旧测试与旧调用方，内部复用事件版错误构造逻辑。
//
// 参数:
// - jobID: JobManager 返回的保存任务 ID
// - status: JobManager 查询接口返回的任务状态结构
//
// 返回值:
// - error: 包含异常状态详情的格式化错误
//
// 处理流程:
// 1. 校验 status 是否为空
// 2. 将状态结构转换为统一的 JobEvent 视图
// 3. 复用事件版错误构造函数返回结果
func buildSaveJobAbnormalStateError(jobID string, status *jmpb.JobStatus) error {
	if status == nil {
		return fmt.Errorf("save job %s finished with abnormal state: <nil>", jobID)
	}

	state := status.State
	event := &pbcommon.JobEvent{
		JobState:        &state,
		JobStateReason:  &status.StateReason,
		JobStateMessage: &status.StateMessage,
	}
	return buildSaveJobEventAbnormalStateError(jobID, event)
}

// buildK8sJobSpec 构造基于 Kubernetes 原生的任务结构(Job)定义
// 构建的作业将调度并绑定底层宿主机套接字，对接导出指定正在活动的实例卷
//
// 参数:
// - jobName: 新派发处理该业务的工作负载指定名
// - sourceID: 需求导出数据的来源容器(源端负载)绑定项
//
// 返回值:
// - *batchv1.Job: 生成的可执行核心规范对象模型
//
// 处理流程:
// 1. 获取所分配作业需注入的特定网络命名空间
// 2. 架构建与所需提取源对应的节点强制调度关联
// 3. 通过 HostPath 形式将 runtime 的进程守护套件关联到作业并下达封装指令
func buildK8sJobSpec(
	jobName, sourceID, containerID, targetImage, utilsImage, secretName string,
	excludePaths []string,
) *batchv1.Job {
	job, err := renderSaveJobTemplate(
		jobName,
		sourceID,
		containerID,
		targetImage,
		utilsImage,
		secretName,
		normalizeSaveExcludePaths(excludePaths),
	)
	if err != nil {
		panic(err)
	}
	return job
}

// normalizeSaveExcludePaths 规范化镜像保存任务的排除路径列表
// 默认追加 workspace 目录，避免将运行时挂载的工作区内容打进保存镜像。
//
// 参数:
// - excludePaths: 调用方显式传入的排除路径列表
//
// 返回值:
// - []string: 去重并补齐默认项后的排除路径列表
//
// 处理流程:
// 1. 清理空字符串与多余空白
// 2. 按出现顺序去重保留显式传入路径
// 3. 确保默认 workspace 路径始终被排除
func normalizeSaveExcludePaths(excludePaths []string) []string {
	seen := make(map[string]struct{}, len(excludePaths)+1)
	normalized := make([]string, 0, len(excludePaths)+1)

	appendPath := func(path string) {
		path = strings.TrimSpace(path)
		if path == "" {
			return
		}
		if _, ok := seen[path]; ok {
			return
		}
		seen[path] = struct{}{}
		normalized = append(normalized, path)
	}

	for _, path := range excludePaths {
		appendPath(path)
	}
	appendPath(defaultSaveExcludePath)

	return normalized
}

// renderSaveJobTemplate 渲染镜像保存 Job 模板并转换为 Kubernetes Job 对象
// 模板负责承载大部分静态结构，函数只填充与当前任务相关的动态参数。
//
// 参数:
// - jobName: 保存任务在 Kubernetes 中使用的 Job 名称
// - sourceID: 来源容器所属任务 ID，用于亲和调度与参数传递
// - targetImage: 保存后的目标镜像地址
// - utilsImage: 执行保存逻辑的工具镜像地址
// - secretName: 挂载到 Job 中的仓库认证 Secret 名称
// - excludePaths: 可选的排除目录列表
//
// 返回值:
// - *batchv1.Job: 渲染完成的 Kubernetes Job 对象
// - error: 模板读取、渲染或 YAML 反序列化失败时返回错误
//
// 处理流程:
// 1. 读取保存任务模板文件并解析为 Go template
// 2. 组装运行时参数并执行模板渲染
// 3. 将渲染结果反序列化为 Kubernetes Job 对象
func renderSaveJobTemplate(
	jobName, sourceID, containerID, targetImage, utilsImage, secretName string,
	excludePaths []string,
) (*batchv1.Job, error) {
	templateBytes, err := os.ReadFile(saveJobTemplatePath())
	if err != nil {
		return nil, fmt.Errorf("read save job template: %w", err)
	}

	tmpl, err := template.New("save_job_default.yaml").Parse(string(templateBytes))
	if err != nil {
		return nil, fmt.Errorf("parse save job template: %w", err)
	}

	params := struct {
		JobName             string
		Namespace           string
		SourceID            string
		ContainerID         string
		TargetImage         string
		UtilsImage          string
		SecretName          string
		ContainerdNamespace string
		ContainerdSockPath  string
		JobIDLabel          string
		ExcludePathsArg     string
	}{
		JobName:             jobName,
		Namespace:           env.GetNamespace(),
		SourceID:            sourceID,
		ContainerID:         containerID,
		TargetImage:         targetImage,
		UtilsImage:          utilsImage,
		SecretName:          secretName,
		ContainerdNamespace: env.GetEnvOrDefault("CONTAINERD_NAMESPACE", "k8s.io"),
		ContainerdSockPath:  env.GetEnvOrDefault("CONTAINERD_SOCK_PATH", "/run/k3s/containerd/containerd.sock"),
		JobIDLabel:          types.JobIDLabel,
		ExcludePathsArg:     strings.Join(excludePaths, ","),
	}

	var rendered bytes.Buffer
	if err := tmpl.Execute(&rendered, params); err != nil {
		return nil, fmt.Errorf("execute save job template: %w", err)
	}

	var job batchv1.Job
	if err := yaml.Unmarshal(rendered.Bytes(), &job); err != nil {
		return nil, fmt.Errorf("unmarshal save job template: %w", err)
	}

	return &job, nil
}

// saveJobTemplatePath 返回镜像保存任务模板的绝对路径
// 优先基于当前源文件位置推导路径，避免依赖进程工作目录。
//
// 参数:
// - 无
//
// 返回值:
// - string: 模板文件路径；当无法获取当前文件位置时返回回退相对路径
//
// 处理流程:
// 1. 通过 runtime.Caller 获取当前源文件路径
// 2. 成功时按仓库结构拼接模板绝对路径
// 3. 失败时返回兼容测试环境的相对路径
func saveJobTemplatePath() string {
	candidates := []string{
		"/opt/uci/ai-platform/template/image/save_job_default.yaml",
		filepath.Join("template", "image", "save_job_default.yaml"),
	}

	_, currentFile, _, ok := runtime.Caller(0)
	if ok {
		candidates = append(candidates, filepath.Join(
			filepath.Dir(currentFile),
			"..", "..", "..",
			"template", "image", "save_job_default.yaml",
		))
	}

	for _, candidate := range candidates {
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
	}

	return candidates[len(candidates)-1]
}

// buildCreateJobRequest 编译给 JobManager 发起创建镜像底舱采集的封装请求体
// 支持重写该操作下的组织和集群并避免同其他源级工作负载冲突的任务下发
//
// 参数:
// - payload: 带有关联目标的镜像工作请求消息正文
// - sourceMeta: 源级工作端挂载或所属的基础描述和属性表
//
// 返回值:
// - *jmpb.CreateJobRequest: 转交后续网络透传的最终服务层对象
// - error: 当 JSON 化底层规格对象抛错后的原因信息
//
// 处理流程:
// 1. 构建符合规范字符数要求的不重名独立任务派发名
// 2. 将底层对象的规范定义转化为可下发的载体组块
// 3. 将原属于上游应用的用户标识补充在头部并发往 JobManager 请求结构中
func buildCreateJobRequest(
	payload *utils.ImageSaveMessage,
	sourceMeta *jmpb.JobMeta,
	utilsImage string,
	containerID string,
) (*jmpb.CreateJobRequest, error) {
	jobName := fmt.Sprintf("image-save-%s", payload.OperationID)
	if len(jobName) > 63 {
		jobName = jobName[:63]
	}
	k8sJob := buildK8sJobSpec(
		jobName,
		payload.SourceID,
		containerID,
		payload.TargetImage,
		utilsImage,
		saveJobRegistrySecretName,
		payload.ExcludePaths,
	)
	k8sBytes, err := json.Marshal(k8sJob)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal k8s job for %s: %w", jobName, err)
	}

	createHeader := &pbcommon.Header{
		Token: env.GetServiceTokenWithPrefix(),
		User: &pbcommon.User{
			Id: sourceMeta.OwnerId, // 系统级任务模拟原用户行为
		},
		Context: &pbcommon.Context{
			ProjectId:      sourceMeta.ProjectId,
			OrganizationId: sourceMeta.OrganizationId,
		},
	}
	types.FillHeader(createHeader)

	// 3. 构建供 JobManager 识别的任务结构并提交
	return &jmpb.CreateJobRequest{
		Header: createHeader,
		Metadata: &jmpb.JobMeta{
			WorkloadType:   pbcommon.WorkloadType_IMAGE_SAVE,
			WorkloadId:     payload.OperationID, // 避免重复可以用本次操作单 ID 充当独立 Workload
			Priority:       "low",
			OwnerId:        sourceMeta.OwnerId,
			OrganizationId: sourceMeta.OrganizationId,
			ProjectId:      sourceMeta.ProjectId,
			ClusterId:      sourceMeta.ClusterId,
			QueueId:        sourceMeta.QueueId,
			Name:           jobName,
		},
		Spec: &jmpb.JobSpec{
			JobQuotaRequestDetail: &pbcommon.JobQuotaRequestDetail{
				JobId:    payload.OperationID,
				QueueId:  sourceMeta.QueueId,
				Priority: "low",
			},
			K8SObjects: []*jmpb.WrappedK8SObject{
				{
					Type:      jmpb.JobK8SObjectType_JOB,
					IsCrucial: true,
					K8SObject: k8sBytes,
				},
			},
		},
	}, nil
}

// handleDelete 处理镜像删除操作
// 根据 payload 调用 registry 删除镜像并同步状态
//
// 参数:
// - ctx: 请求上下文
// - payload: 删除操作的 JSON 负载
// - registry: 镜像仓库客户端实例（当前未直接使用）
//
// 返回值:
// - error: 删除过程中出现的错误，成功时返回 nil
//
// 处理流程:
// 1. 解析 payload 并构建日志上下文
// 2. 校验并更新操作状态为 Running
// 3. 创建 registry 客户端并执行删除
// 4. 更新镜像与操作状态，记录执行结果
func (s *InternalService) handleDelete(
	_ context.Context,
	payload []byte,
	_ clients.RegistryClient,
) error {
	// 实现镜像删除逻辑
	var deletePayload utils.ImageDeleteMessage
	if err := json.Unmarshal(payload, &deletePayload); err != nil {
		zap.S().Errorf("failed to parse delete payload: %v", err)
		return fmt.Errorf("failed to parse delete payload: %w", err)
	}
	logger := zap.S().With("trace_id", deletePayload.TraceID)
	logger.Infof("Starting delete operation: image_id=%s, operation_id=%s, internal_fqin=%s",
		deletePayload.ImageID,
		deletePayload.OperationID,
		deletePayload.InternalFQIN,
	)

	imageID := types.MustParseUUID(deletePayload.ImageID)
	imageForQuota, fetchErr := s.imageRepo.GetByID(imageID)
	if fetchErr != nil {
		logger.Warnf(
			"failed to load image %s for quota release: %v",
			deletePayload.ImageID,
			fetchErr,
		)
		imageForQuota = nil
	}

	operation, err := s.getAndValidateOperation(deletePayload.OperationID, logger)
	if err != nil {
		return err
	}
	if err := s.updateOperationToRunning(operation, logger); err != nil {
		return err
	}

	// 创建 registry 客户端
	registry, err := clients.NewRegistry()
	if err != nil {
		s.markOperationFailed(operation, err)
		return err
	}

	// 删除镜像
	if err := registry.DeleteImage(deletePayload.InternalFQIN); err != nil {
		s.markOperationFailed(operation, err)
		return err
	}
	logger.Infof("image deleted successfully: %s", deletePayload.InternalFQIN)

	// 更新镜像状态为 Deleted
	if err := s.imageRepo.SetStatus(imageID, models.Deleted); err != nil {
		logger.Errorf("failed to set image status: %v", err)
	}

	if imageForQuota != nil {
		s.applyQuotaUsage(imageForQuota, deletePayload.TraceID, 0, false, "release", logger)
	}

	if err := s.completeOperation(operation, logger); err != nil {
		return err
	}

	return nil
}

// applyQuotaUsage 调用配额服务更新镜像使用量或归还配额
// 将镜像上下文转换为配额请求并调用配额管理服务。
//
// 参数:
// - image: 目标镜像实体
// - traceID: 链路追踪 ID，用于请求头
// - usageBytes: 需要上报的使用量（字节）
// - enforce: 是否强制更新使用量
// - action: 日志记录中的动作描述，例如 deduct 或 release
// - logger: 日志记录器
//
// 返回值:
// - 无
//
// 处理流程:
// 1. 校验镜像实体与配额客户端是否就绪
// 2. 构造配额请求头与实体信息
// 3. 调用配额服务更新存储使用量
// 4. 根据调用结果输出日志
func (s *InternalService) applyQuotaUsage(
	image *models.Image,
	traceID string,
	usageBytes int64,
	enforce bool,
	action string,
	logger *zap.SugaredLogger,
) {
	if image == nil {
		logger.Warnf("skip storage quota %s: image is nil", action)
		return
	}
	if s.quotaClient == nil {
		logger.Debugf(
			"skip storage quota %s for image %s: quota client not initialized",
			action,
			image.ID.String(),
		)
		return
	}

	req, traceUserID, err := prepareQuotaUsageRequest(image, traceID, usageBytes, enforce)
	if err != nil {
		logger.Warnf(
			"skip storage quota %s for image %s: %v",
			action,
			image.ID.String(),
			err,
		)
		return
	}

	quotaCtx := trace.SetTraceInfo(context.Background(), req.GetHeader().GetTrace().GetId(), traceUserID)
	if _, err := s.quotaClient.PutStorageQuotaUsage(quotaCtx, req); err != nil {
		logger.Errorf(
			"failed to %s storage quota for image %s: %v",
			action,
			image.ID.String(),
			err,
		)
		return
	}

	logger.Infof("storage quota %s succeeded for image %s", action, image.ID.String())
}

// prepareQuotaUsageRequest 根据镜像信息构造配额请求
// 将镜像所有权映射为配额实体或用户信息，并生成请求头。
//
// 参数:
// - image: 目标镜像实体
// - traceID: 链路追踪 ID
// - usageBytes: 需要上报的存储使用量
// - enforce: 是否强制更新使用量
//
// 返回值:
// - *qmpb.StorageQuotaUsageRequest: 构造完成的配额请求
// - int64: 用于链路追踪的用户 ID
// - error: 构造过程中发生的错误
//
// 处理流程:
// 1. 校验镜像实体及必要字段
// 2. 初始化请求头并填充追踪信息
// 3. 根据镜像归属类型构造用户或实体信息
// 4. 返回配额请求与追踪用户 ID
func prepareQuotaUsageRequest(
	image *models.Image,
	traceID string,
	usageBytes int64,
	enforce bool,
) (*qmpb.StorageQuotaUsageRequest, int64, error) {
	if image == nil {
		return nil, 0, fmt.Errorf("image is nil")
	}

	header := &pbcommon.Header{
		Token: env.GetServiceTokenWithPrefix(),
	}
	types.FillHeader(header)
	if traceID != "" {
		header.Trace.Id = traceID
	} else {
		header.Trace.Id = types.NewUUID().String()
	}

	usage := &pbcommon.StorageQuotaUsage{
		AssetType:  "image",
		AssetId:    image.ID.String(),
		UsageBytes: usageBytes,
		Enforce:    enforce,
		Precheck:   false,
	}

	var traceUserID int64

	switch image.OwnerType {
	case types.OwnerTypeUser:
		ownerID, err := strconv.ParseInt(image.OwnerID, 10, 64)
		if err != nil || ownerID <= 0 {
			return nil, 0, fmt.Errorf("invalid user owner id %q", image.OwnerID)
		}
		if image.ProjectID == nil || image.ProjectID.IsEmpty() {
			return nil, 0, fmt.Errorf(
				"project id is required for user image %s",
				image.ID.String(),
			)
		}
		usage.EntityOrUserInfo = &pbcommon.StorageQuotaUsage_UserInfo{
			UserInfo: &pbcommon.UserStorageInfo{
				UserId:    ownerID,
				ProjectId: image.ProjectID.String(),
			},
		}
		header.User.Id = ownerID
		header.Context.ProjectId = image.ProjectID.String()
		header.Context.OrganizationId = utils.UUIDToString(image.OrganizationID)
		traceUserID = ownerID
	case types.OwnerTypeProject:
		if image.ProjectID == nil || image.ProjectID.IsEmpty() {
			return nil, 0, fmt.Errorf(
				"project id is required for project image %s",
				image.ID.String(),
			)
		}
		usage.EntityOrUserInfo = &pbcommon.StorageQuotaUsage_EntityId{
			EntityId: image.ProjectID.String(),
		}
		header.Context.ProjectId = image.ProjectID.String()
		header.Context.OrganizationId = utils.UUIDToString(image.OrganizationID)
		header.User.Id = image.CreatorID
		traceUserID = image.CreatorID
	case types.OwnerTypeOrganization:
		if image.OrganizationID == nil || image.OrganizationID.IsEmpty() {
			return nil, 0, fmt.Errorf(
				"organization id is required for organization image %s",
				image.ID.String(),
			)
		}
		usage.EntityOrUserInfo = &pbcommon.StorageQuotaUsage_EntityId{
			EntityId: image.OrganizationID.String(),
		}
		header.Context.OrganizationId = image.OrganizationID.String()
		header.User.Id = image.CreatorID
		traceUserID = image.CreatorID
	case types.OwnerTypePlatform:
		usage.EntityOrUserInfo = &pbcommon.StorageQuotaUsage_EntityId{
			EntityId: api.GetPlatformID().String(),
		}
		header.User.Id = image.CreatorID
		traceUserID = image.CreatorID
	default:
		return nil, 0, fmt.Errorf("unsupported owner type %v", image.OwnerType)
	}

	return &qmpb.StorageQuotaUsageRequest{
		Header:                header,
		StorageQuotaUsageList: []*pbcommon.StorageQuotaUsage{usage},
	}, traceUserID, nil
}

// utils.UUIDToString 安全地将 UUID 指针转换为字符串
// 指针为空或零值时返回空字符串。
//
// 参数:
// - id: 待转换的 UUID 指针
//
// 返回值:
// - string: UUID 的字符串表示，若为空则返回空串
//
// 处理流程:
// 1. 判断指针是否为空或零值
// 2. 非空时返回对应的字符串表示
