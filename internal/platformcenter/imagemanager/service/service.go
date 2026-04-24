// Package service 包含了镜像管理服务的 gRPC Handlers 的实现
package service

import (
	"context"
	"encoding/json"
	libErrors "errors"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/config"
	localerrors "gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/mq"
	"gitlab.bjuci.io/platform-be/internal/common/retryhandler"
	"gitlab.bjuci.io/platform-be/internal/common/server"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/i18n"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/imagemanager/clients"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/imagemanager/internalservice"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/imagemanager/models"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/imagemanager/repositories"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/imagemanager/utils"
	projectInternalAPI "gitlab.bjuci.io/platform-be/internal/projectcommon/internalapi"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	proto "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/imagemanager"
	qmpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/quotamanager"

	"github.com/prometheus/client_golang/prometheus"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	pbproto "google.golang.org/protobuf/proto"
	"gorm.io/gorm"
)

// ==== Service ====

// Service 是 ImageService 的 gRPC Handler，封装了 internalservice 层以处理业务请求
type Service struct {
	server.PlatformServiceBase
	proto.UnimplementedImageServiceServer

	internalService internalservice.InternalService // 处理镜像相关的业务逻辑
	mqClient        mq.PlatformMQ                   // 消息队列客户端
	iamClient       IAMPermissionChecker            // Auth 客户端，用于权限检查
	quotaClient     clients.QuotaClient             // 配额客户端，用于配额检查
	registryClient  clients.RegistryClient          // Registry 客户端，用于镜像信息查询
}

// NewService 创建 Service 实例，负责构建 repository 和 internalservice 的依赖等
//
// 参数:
// - db: 数据库连接对象
// - mq: 平台消息队列对象
// - quotaManagerEndpoint: 配额管理服务地址
//
// 返回值:
// - *Service: 构建后的服务实例
// - error: 如果仓库构建或客户端初始化失败，则返回此错误
//
// 处理流程:
// 1. 初始化相关的 Image 和 Operation 的 repository
// 2. 初始化各类依赖 Client (IAM、Registry等)
// 3. 构建 Service 对象并配置定期清理策略任务
func NewService(db *gorm.DB, mq mq.PlatformMQ, quotaManagerEndpoint string) (*Service, error) {
	imageRepo, err := newImageRepository(db)
	if err != nil {
		return nil, err
	}
	opRepo, err := newOperationRepository(db)
	if err != nil {
		return nil, err
	}
	iamClient := newIAMClient(db)
	internalService, err := newInternalService(imageRepo, opRepo)
	if err != nil {
		return nil, err
	}
	registryClient, err := newRegistryClient()
	if err != nil {
		return nil, fmt.Errorf("failed to create registry client: %w", err)
	}

	cfg := config.GetConfig()
	if cfg == nil {
		return nil, fmt.Errorf("configuration not initialized")
	}
	quotaManagerEndpoint = strings.TrimSpace(quotaManagerEndpoint)
	if quotaManagerEndpoint == "" {
		quotaManagerEndpoint = strings.TrimSpace(cfg.Image.Common.Quota.QuotaManagerEndpoint)
	}
	if quotaManagerEndpoint == "" {
		return nil, fmt.Errorf("quota manager endpoint is not configured")
	}
	quotaClient, err := newQuotaClient(quotaManagerEndpoint)
	if err != nil {
		return nil, fmt.Errorf("failed to create quota manager client: %w", err)
	}
	return &Service{
		internalService: internalService,
		mqClient:        mq,
		iamClient:       iamClient,
		quotaClient:     quotaClient,
		registryClient:  registryClient,
	}, nil
}

// constructor variables for easier testing (can be overridden by tests)
var (
	newImageRepository     = repositories.NewImageRepository
	newOperationRepository = repositories.NewOperationRepository
	newInternalService     = internalservice.NewInternalService
	newIAMClient           = clients.NewIAMClient
	newQuotaClient         = clients.NewQuotaClient
	newRegistryClient      = clients.NewRegistry
)

// IAMPermissionChecker 定义了 IAM 权限检查客户端的接口，便于测试
type IAMPermissionChecker interface {
	IsGlobalAdmin(userID int64) bool
	ResolveAdminScope(userID int64) (projectInternalAPI.AdminScope, error)
	CanCreateImageInProject(
		userID int64,
		projectID types.UUID,
		inManagementMode bool,
		failOnNonActive bool,
	) (bool, error)
	CanCreateImageInOrganization(
		userID int64,
		orgID types.UUID,
		inManagementMode bool,
		failOnNonActive bool,
	) (bool, error)
	CanManageImage(userID int64, targetID types.UUID, scope string) (bool, error)
	CanShareImage(
		userID int64,
		ownerID types.UUID,
		ownerType string,
		inManagementMode bool,
		failOnNonActive bool,
	) (bool, error)
	CanDeleteSharedImage(
		userID int64,
		ownerID types.UUID,
		ownerType string,
		inManagementMode bool,
		failOnNonActive bool,
	) (bool, error)
	CanDeleteUserImage(
		userID int64,
		ownerID types.UUID,
		ownerType string,
		inManagementMode bool,
		failOnNonActive bool,
	) (bool, error)
	CanViewUserImage(
		userID int64,
		projectID types.UUID,
		inManagementMode bool,
		failOnNonActive bool,
	) (bool, error)
	CanViewSharedImage(
		userID int64,
		ownerID types.UUID,
		ownerType string,
		inManagementMode bool,
		failOnNonActive bool,
	) (bool, error)
	GetOrgUnitIDNameMap(userID int64, inManagementMode bool) (map[string]string, error)
	GetUserDisplayNameMap(userIDs []int64) (map[int64]string, error)
	GetOrgIDForProject(projectID types.UUID) (types.UUID, error)
	// CanModifySharedImageMeta checks whether the user has permission to modify shared image metadata
	CanModifySharedImageMeta(
		userID int64,
		ownerID types.UUID,
		ownerType string,
		inManagementMode bool,
		failOnNonActive bool,
	) (bool, error)
}

// headerSnapshot 记录请求头中的常用信息，避免在多个处理器中重复解析
type headerSnapshot struct {
	userID         int64
	organizationID types.UUID
	projectID      types.UUID
	traceID        string
	Language       string
}

// AttachToServer 将 ImageService 注册到指定的 gRPC 服务器
// 该方法在服务启动时被调用以暴露 RPC 接口
//
// 参数:
// - server: gRPC Server 实例，用于注册服务实现
//
// 返回值:
// - 无
//
// 处理流程:
// 1. 调用 protobuf 生成的注册方法
// 2. 将当前 Service 绑定到传入的 server
func (h *Service) AttachToServer(server *grpc.Server) {
	proto.RegisterImageServiceServer(server, h)
}

// CollectMetrics 返回服务暴露的 Prometheus 指标集合
// 当前未注册额外指标，保留接口兼容平台框架
//
// 参数:
// - 无
//
// 返回值:
// - []prometheus.Collector: 指标采集器切片
//
// 处理流程:
// 1. 返回预定义的指标集合（当前为空）
func (h *Service) CollectMetrics() []prometheus.Collector {
	return []prometheus.Collector{}
}

// ServiceName 返回服务在平台中的注册名
//
// 参数:
// - 无
//
// 返回值:
// - string: Service 名称
//
// 处理流程:
// 1. 返回常量字符串 "ImageService"
func (h *Service) ServiceName() string {
	return "ImageService"
}

// GetServiceHandlerRegisterFn 返回 grpc-gateway 的注册函数
// 供 HTTP Gateway 在初始化时将 RPC 服务映射到 HTTP 路由
//
// 参数:
// - 无
//
// 返回值:
// - server.ServiceHandlerRegisterFn: gateway 注册函数
//
// 处理流程:
// 1. 返回由 protobuf 生成的 RegisterImageServiceHandler
func (h *Service) GetServiceHandlerRegisterFn() server.ServiceHandlerRegisterFn {
	return proto.RegisterImageServiceHandler
}

// ==== Handler 函数 ====

// CreateImage 处理 CreateImage RPC 请求
// 根据用户输入创建镜像记录并触发异步导入任务
//
// 参数:
// - ctx: 请求上下文，承载链路追踪与超时控制
// - req: CreateImage 请求体，包含镜像元数据与请求头信息
//
// 返回值:
// - *proto.CreateImageResponse: 创建成功后返回镜像 ID 与操作 ID
// - error: 创建流程中遇到的错误，成功时为 nil
//
// 处理流程:
// 1. 校验请求头并解析用户、项目等上下文信息
// 2. 校验调用者的项目成员身份，确保具备创建权限
// 3. 生成目标仓库名并检查是否存在重名镜像
// 4. 调用 internal service 写入镜像及操作记录
// 5. 通过 MQ 发布导入消息并返回响应
func (h *Service) CreateImage(
	ctx context.Context,
	req *proto.CreateImageRequest,
) (*proto.CreateImageResponse, error) {
	logger := trace.GetLogger(ctx)
	if err := types.ValidateHeader(req.Header, true, false, true, true); err != nil {
		logger.Errorf("invalid header for create image: %v", err)
		return nil, err
	}

	ctx, header := h.prepareContext(ctx, req.Header)
	logger = trace.GetLogger(ctx)
	inManagementMode := isManagementMode(req.Header)

	if err := h.ensureMembership(ctx, header.userID, header.projectID, types.OwnerTypeProject, inManagementMode, header.Language); err != nil {
		logger.Errorf("failed to ensure membership for create image: %v", err)
		return nil, err
	}

	infoWithTrace(
		ctx,
		logger,
		"received create image request",
		"user_id", header.userID,
		"name", req.Name,
		"tag", req.Tag,
	)

	// 生成用户私有镜像在仓库中的唯一名称，后续用于判重
	newRepoName := utils.GenerateRepoName(
		types.OwnerTypeUser,
		strconv.FormatInt(header.userID, 10),
		req.Name,
		req.Tag,
	)

	imageSize, err := h.prepareSourceImage(req, logger, header.Language)
	if err != nil {
		logger.Errorf("failed to prepare source image: %v", err)
		return nil, err
	}

	imageID := types.NewUUID()
	if err := h.reserveImageQuota(ctx, req, header, imageID, imageSize, logger); err != nil {
		logger.Errorf("failed to reserve image quota: %v", err)
		return nil, err
	}

	if err := h.ensureImageNotExists(newRepoName, header.Language); err != nil {
		logger.Errorf("ensure image not exists failed: %v", err)
		return nil, err
	}

	createReq := buildCreateImageRequest(
		req,
		header.userID,
		header.organizationID,
		header.projectID,
		imageID,
		imageSize,
	)

	// 在数据库中创建镜像记录和操作记录
	image, operationID, err := h.internalService.CreateImage(createReq)
	if err != nil {
		h.releaseImageQuotaAsync(req.Header, header, imageID, logger)

		if localerrors.IsUniqueConstraintViolation(err) {
			logger.Errorf("image already exists: %v", err)
			return nil, localerrors.NewRPCError(
				codes.ImageAlreadyExists,
				i18n.TWithData(
					header.Language,
					i18n.ImageAlreadyExists.ID,
					map[string]interface{}{"name": newRepoName},
				),
			)
		}
		logger.Errorf("failed to insert new image to database: %v", err)
		return nil, localerrors.NewRPCError(codes.ImageOperationFailed,
			i18n.TWithData(
				header.Language,
				i18n.ImageOperationFailed.ID,
				map[string]interface{}{"err": err.Error()},
			),
		)
	}

	// 发送消息给Worker，开始异步执行
	if utils.ToModelSourceType(req.SourceType) == models.Save {
		h.enqueueSaveMessage(header, image, operationID, header.traceID, req.ExcludePaths)
	} else {
		h.enqueueImportMessage(header, image, operationID, header.traceID)
	}

	return &proto.CreateImageResponse{
		Id:          image.ID.String(),
		OperationId: operationID,
	}, nil
}

// ShareImage 负责处理镜像分享请求
// 将用户或共享镜像复制到新的归属范围并触发复制任务
//
// 参数:
// - ctx: 请求上下文，传递日志与追踪信息
// - req: ShareImage 请求体，包含源镜像、目标归属及元数据
//
// 返回值:
// - *proto.ShareImageResponse: 分享成功后返回新镜像的 ID
// - error: 分享过程中出现的错误，成功时为 nil
//
// 处理流程:
// 1. 解析请求头并获取源镜像详情与标签
// 2. 校验调用者的镜像所有权与目标范围分享权限
// 3. 生成新镜像的仓库名、标签及元数据
// 4. 调用 internal service 创建镜像记录并生成操作
// 5. 发送 MQ 消息通知 worker 执行镜像复制
//
//nolint:funlen // ShareImage 逻辑较复杂，暂不拆分 --- IGNORE ---
func (h *Service) ShareImage(
	ctx context.Context,
	req *proto.ShareImageRequest,
) (*proto.ShareImageResponse, error) {
	ctx, header := h.prepareContext(ctx, req.Header)
	logger := trace.GetLogger(ctx)
	infoWithTrace(
		ctx,
		logger,
		"received share image request",
		"image_id", req.Id,
		"target_owner_type", req.OwnerType,
		"target_owner_id", req.OwnerId,
	)

	inManagementMode := isManagementMode(req.Header)

	originID := types.MustParseUUID(req.Id)
	originImage, originLabels, err := h.loadShareOrigin(ctx, originID, req.Id, header.Language)
	if err != nil {
		return nil, err
	}

	targetOwnerType, err := validateShareTarget(originImage, req, header.Language)
	if err != nil {
		return nil, err
	}

	// 确保用户对原镜像具有所有权
	err = h.ensureOwnership(ctx, header.userID, originImage, header.Language)
	if err != nil {
		logger.Errorf("failed to ensure ownership: %v", err)
		return nil, err
	}

	// 确保用户在目标项目/组织/平台中具有 PermissionCreateSharedImage 权限
	err = h.ensureSharePermission(
		ctx,
		header.userID,
		req.OwnerId,
		req.OwnerType,
		inManagementMode,
		false,
		header.Language,
	)
	if err != nil {
		logger.Errorf("failed to ensure share permission: %v", err)
		return nil, err
	}

	// 计算新镜像的名称、标签与仓库名
	name, tag := resolveNameTag(req, originImage)
	newRepoName := utils.GenerateRepoName(
		targetOwnerType,
		req.OwnerId,
		name,
		tag,
	)

	// 检查 repo 名是否已存在（DB 中的 Fqin 存的是 repo 名）
	if exist, err := h.internalService.ExistsByFQIN(newRepoName); err != nil {
		logger.Errorf("failed to check FQIN existence for %s: %v", newRepoName, err)
		return nil, localerrors.NewRPCError(
			codes.ImageOperationFailed,
			i18n.TWithData(
				req.Header.AcceptLanguage,
				i18n.ImageGetFQINFailed.ID,
				map[string]interface{}{"err": err.Error()},
			),
		)
	} else if exist {
		logger.Warnf("image with FQIN %s already exists", newRepoName)
		return nil, localerrors.NewRPCError(
			codes.ImageAlreadyExists,
			i18n.TWithData(
				req.Header.AcceptLanguage,
				i18n.ImageAlreadyExists.ID,
				map[string]interface{}{"name": newRepoName},
			),
		)
	}

	// 合并标签
	newLabels := mergeLabels(originLabels, req.Labels)

	// 构造新镜像对象
	newImage := buildSharedImage(ctx, originImage, name, tag, newRepoName, req, targetOwnerType, h.iamClient)

	if err := h.reserveSharedImageQuota(ctx, req.Header, newImage, logger); err != nil {
		logger.Errorf("failed to reserve shared image quota: %v", err)
		return nil, err
	}

	// 创建镜像和操作记录
	image, operationID, err := h.internalService.CreateImageFromShare(newImage, newLabels, originID)
	if err != nil {
		h.releaseSharedImageQuotaAsync(req.Header, header, newImage, logger)
		if localerrors.IsUniqueConstraintViolation(err) {
			logger.Warnf("shared image creation hit unique constraint: %v", err)
			return nil, localerrors.NewRPCError(
				codes.ImageAlreadyExists,
				i18n.TWithData(
					req.Header.AcceptLanguage,
					i18n.ImageAlreadyExists.ID,
					map[string]interface{}{"name": newRepoName},
				),
			)
		}
		logger.Errorf("failed to create shared image record: %v", err)
		return nil, localerrors.NewRPCError(
			codes.ImageOperationFailed,
			i18n.TWithData(
				req.Header.AcceptLanguage,
				i18n.ImageOperationFailed.ID,
				map[string]interface{}{"err": err.Error()},
			),
		)
	}

	// MQ 通知 imageworker 复制镜像内容
	h.enqueueShareMessage(header, originImage, newImage, originID, operationID, header.traceID)

	return &proto.ShareImageResponse{Id: image.ID.String()}, nil
}

// loadShareOrigin 加载源镜像及其相关标签
//
// 参数:
// - ctx: 请求上下文
// - originID: 目标源镜像记录的 UUID
// - requestID: 当作日志记录标识的原始请求 ID
// - lang: 多语言标识
//
// 返回值:
// - *models.Image: 原镜像模型
// - []*models.ImageLabel: 原镜像标签列表
// - error: 加载失败或找不到时返回的错误
//
// 处理流程:
// 1. 从 internal service 中查询给定 UUID 的镜像及其标签
// 2. 异常时判定是否是未找到 (ErrRecordNotFound)，转化 RPC 异常返回
func (h *Service) loadShareOrigin(
	ctx context.Context,
	originID types.UUID,
	requestID string,
	lang string,
) (*models.Image, []*models.ImageLabel, error) {
	logger := trace.GetLogger(ctx)
	originImage, originLabels, err := h.internalService.GetImage(originID)
	if err != nil {
		logger.Errorf("failed to get image details: %v", err)
		if libErrors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil, localerrors.NewRPCError(
				codes.ImageNotFound,
				i18n.TWithData(
					lang,
					i18n.ImageNotFound.ID,
					map[string]interface{}{"id": requestID},
				),
			)
		}
		return nil, nil, localerrors.NewRPCError(
			codes.ImageShareFailed,
			i18n.TWithData(
				lang,
				i18n.ImageShareFailed.ID,
				map[string]interface{}{"err": err.Error()},
			),
		)
	}

	if originImage.OwnerType == types.OwnerTypePlatform {
		logger.Warnf("platform image %s requested for share", originID.String())
		return nil, nil, localerrors.NewRPCError(
			codes.ImagePermissionDenied,
			i18n.T(lang, i18n.ImagePermissionDenied.ID),
		)
	}

	return originImage, originLabels, nil
}

// validateShareTarget 校验镜像分享的目标所有者类型与标识有效性
//
// 参数:
// - targetType: 分享目标的类型（如组织机构、项目等）
// - targetID: 分享目标的具体 ID
// - lang: 多语言标识
//
// 返回值:
// - types.OwnerType: 解析后合法的内部目标所有者类型
// - types.UUID: 解析后的目标拥有者 ID（UUID）
// - error: 不支持该类型或 ID 非法时的错误
//
// 处理流程:
// 1. 将 targetType 类型转换并判定是否落在合法允许分享给的集合（平台/组/项目等）内
// 2. 解析 targetID 为符合格式的 UUID
// 3. 构造并返回对应的正确类型
func validateShareTarget(
	originImage *models.Image,
	req *proto.ShareImageRequest,
	lang string,
) (types.OwnerType, error) {
	if (originImage.OwnerType == types.OwnerTypeProject ||
		originImage.OwnerType == types.OwnerTypeOrganization) &&
		req.OwnerId == originImage.OwnerID {
		return 0, localerrors.NewRPCError(
			codes.InvalidArguments,
			i18n.T(lang, i18n.ImageShareSameOwner.ID),
		)
	}

	targetOwnerType, ok := utils.ParseProtoOwnerType(req.OwnerType)
	if !ok {
		return 0, localerrors.NewRPCError(
			codes.InvalidArguments,
			i18n.T(lang, i18n.ImageShareUnsupportedTarget.ID),
		)
	}

	switch originImage.OwnerType {
	case types.OwnerTypeProject:
		if targetOwnerType == types.OwnerTypeUser {
			return 0, localerrors.NewRPCError(
				codes.InvalidArguments,
				i18n.T(lang, i18n.ImageShareCannotToUser.ID),
			)
		}
	case types.OwnerTypeOrganization:
		if targetOwnerType == types.OwnerTypeProject || targetOwnerType == types.OwnerTypeUser {
			return 0, localerrors.NewRPCError(
				codes.InvalidArguments,
				i18n.T(lang, i18n.ImageShareUnsupportedTarget.ID),
			)
		}
	default:
		// no additional scope checks for other owner types
	}

	return targetOwnerType, nil
}

// GetImage 返回指定镜像的详细信息
// 调用方可获取镜像元数据与标签集合
//
// 参数:
// - ctx: 请求上下文，承载 trace 与日志能力
// - req: GetImage 请求体，包含镜像 ID 与请求头
//
// 返回值:
// - *proto.GetImageResponse: 镜像详情的 proto 表达形式
// - error: 查询流程中的错误，成功时为 nil
//
// 处理流程:
// 1. 校验请求头并解析基本上下文
// 2. 调用 internal service 查询镜像与标签数据
// 3. 根据镜像归属执行可见性校验
// 4. 转换模型为 protobuf 并返回响应
func (h *Service) GetImage(
	ctx context.Context,
	req *proto.GetImageRequest,
) (*proto.GetImageResponse, error) {
	logger := trace.GetLogger(ctx)
	if err := types.ValidateHeader(req.Header, true, false, false, false); err != nil {
		logger.Errorf("invalid header for get image: %v", err)
		return nil, err
	}
	imageID := types.MustParseUUID(req.Id)

	ctx, header := h.prepareContext(ctx, req.Header)
	logger = trace.GetLogger(ctx)
	infoWithTrace(
		ctx,
		logger,
		"received get image request",
		"image_id", req.GetId(),
		"user_id", header.userID,
	)

	inManagementMode := isManagementMode(req.Header)

	// 调用 service 层获取镜像详情和标签列表
	image, labels, err := h.internalService.GetImage(imageID)
	if err != nil {
		logger.Errorf("failed to get image details: %v", err)
		// 区分找不到和其它错误
		if libErrors.Is(err, gorm.ErrRecordNotFound) {
			return nil, localerrors.NewRPCError(
				codes.ImageNotFound,
				i18n.TWithData(
					req.Header.AcceptLanguage,
					i18n.ImageNotFound.ID,
					map[string]interface{}{"id": req.Id},
				),
			)
		}
		return nil, localerrors.NewRPCError(
			codes.GetImageFailed,
			i18n.TWithData(
				req.Header.AcceptLanguage,
				i18n.ImageGetImageFailed.ID,
				map[string]interface{}{"err": err.Error()},
			),
		)
	}

	imageOwnerTypeStr := utils.ToProtoOwnerType(image.OwnerType)
	if imageOwnerTypeStr != utils.ToProtoOwnerType(
		types.OwnerTypePlatform,
	) { // 平台镜像（包括内置镜像及平台共享镜像）无需鉴权
		err := h.ensureVisibility(ctx, image, header.userID, inManagementMode, req.Header.AcceptLanguage)
		if err != nil {
			logger.Errorf("failed to ensure visibility: %v", err)
			return nil, err
		}
	}

	pbImage := utils.ToProtoImage(image, labels)
	h.populateImageDetailNames(logger, header, req.Header, image, pbImage, inManagementMode)
	debugWithTrace(
		ctx,
		logger,
		"retrieved image details",
		"image_id", req.GetId(),
		"status", pbImage.Status,
	)
	return &proto.GetImageResponse{Image: pbImage}, nil
}

// ListImages 基于过滤条件返回镜像列表
// 支持用户模式、管理员模式与控制台模式的多态查询
//
// 参数:
// - ctx: 请求上下文，提供日志与 trace 信息
// - req: ListImages 请求体，包含分页、过滤条件及模式
//
// 返回值:
// - *proto.ListImagesResponse: 带分页信息的镜像列表响应
// - error: 查询过程中的错误，成功时为 nil
//
// 处理流程:
// 1. 解析请求头并构建分页及过滤参数
// 2. 根据查询模式补充组织范围与权限限制
// 3. 调用 internal service 查询镜像列表与总数
// 4. 填充创建者与拥有者的展示信息
// 5. 聚合标签并返回响应
//
//nolint:funlen // split later
func (h *Service) ListImages(
	ctx context.Context,
	req *proto.ListImagesRequest,
) (*proto.ListImagesResponse, error) {
	ctx, header := h.prepareContext(ctx, req.Header)
	logger := trace.GetLogger(ctx)

	limit, page, offset := resolvePaging(req.Paging)
	filter := buildImageFilterFromRequest(req)

	inManagementMode := isManagementMode(req.Header)
	mode := h.resolveListMode(req, inManagementMode)

	infoWithTrace(
		ctx,
		logger,
		"received list images request",
		"mode", mode,
		"user_id", header.userID,
		"page", page,
		"page_size", limit,
	)

	orgUnitIDNameMap, adminScope, scopeErr := h.resolveOrgScope(
		logger,
		mode,
		header.userID,
		inManagementMode,
		header.Language,
	)
	if scopeErr != nil {
		return nil, scopeErr
	}

	if err := h.applyListModeFilters(
		ctx,
		filter,
		mode,
		header.userID,
		header.projectID,
		header.organizationID,
		inManagementMode,
		orgUnitIDNameMap,
		adminScope,
		header.Language,
	); err != nil {
		logger.Errorf("failed to apply list mode %s: %v", mode, err)
		return nil, localerrors.NewRPCError(
			codes.GetImageListFailed,
			i18n.TWithData(
				header.Language,
				i18n.ImageGetImageListFailed.ID,
				map[string]interface{}{"err": fmt.Sprintf("failed to apply list mode %s: %v", mode, err)},
			),
		)
	}

	images, total, err := h.internalService.ListImages(filter, offset, int(limit))
	if err != nil {
		logger.Errorf("failed to list images: %v", err)
		return nil, localerrors.NewRPCError(
			codes.GetImageListFailed,
			i18n.TWithData(
				header.Language,
				i18n.ImageGetImageListFailed.ID,
				map[string]interface{}{"err": err.Error()},
			),
		)
	}

	userDisplayNameMap, nameErr := h.fetchUserDisplayNames(images)
	if nameErr != nil {
		logger.Errorf("failed to fetch user names: %v", nameErr)
		return nil, localerrors.NewRPCError(
			codes.GetImageListFailed,
			i18n.TWithData(
				header.Language,
				i18n.ImageGetImageListFailed.ID,
				map[string]interface{}{"err": nameErr.Error()},
			),
		)
	}

	h.enrichOrgUnitNamesFromContext(orgUnitIDNameMap, header, req.Header)

	pbImages := h.buildProtoImages(images, orgUnitIDNameMap, userDisplayNameMap)

	var pbStats *proto.ListImagesStatistics
	if req.GetStatistics() {
		stats, statsErr := h.internalService.AggregateImageStatistics(filter)
		if statsErr != nil {
			logger.Errorf("failed to aggregate image statistics: %v", statsErr)
			return nil, localerrors.NewRPCError(
				codes.GetImageListFailed,
				i18n.TWithData(
					header.Language,
					i18n.ImageGetImageListFailed.ID,
					map[string]interface{}{"err": statsErr.Error()},
				),
			)
		}
		pbStats = h.buildListImagesStatistics(stats)
	}

	return &proto.ListImagesResponse{
		Paging: &pbcommon.PagingInfo{
			PageSize: limit,
			Page:     page,
			Total:    int64(total),
		},
		Images:     pbImages,
		Statistics: pbStats,
	}, nil
}

// resolveOrgScope 检查请求分享的目标组织是否在调用者的作用域内
//
// 参数:
// - inManagementMode: 判断是否属于平台级管理模式跳过校验
// - headerOrgID: 会话 Header 中携带的所属组/组织 ID
// - targetOrgID: 要操作的对象的组/组织 ID
// - lang: 多语言标识
//
// 返回值:
// - error: 当作用域外越权操作时抛出的鉴权错误
//
// 处理流程:
// 1. 根据 inManagementMode 判断并直接放行
// 2. 对比请求者的组织和需操作的组织，不同则丢出禁止跨组织异常
func (h *Service) resolveOrgScope(
	logger *zap.SugaredLogger,
	mode string,
	userID int64,
	inManagementMode bool,
	lang string,
) (map[string]string, projectInternalAPI.AdminScope, error) {
	orgUnitIDNameMap, fetchErr := h.fetchOrgUnitNameMap(logger, userID, inManagementMode, lang)
	if fetchErr != nil {
		logger.Errorf("failed to fetch org unit name map: %v", fetchErr)
		return nil, nil, localerrors.NewRPCError(
			codes.GetImageListFailed,
			i18n.TWithData(
				lang,
				i18n.ImageGetImageListFailed.ID,
				map[string]interface{}{"err": fetchErr.Error()},
			),
		)
	}

	var adminScope projectInternalAPI.AdminScope
	if mode == types.ListModeAdmin {
		scope, scopeErr := h.iamClient.ResolveAdminScope(userID)
		if scopeErr != nil {
			logger.Errorf("failed to resolve admin scope: %v", scopeErr)
			return nil, nil, localerrors.NewRPCError(
				codes.GetImageListFailed,
				i18n.TWithData(
					lang,
					i18n.ImageGetImageListFailed.ID,
					map[string]interface{}{"err": fmt.Sprintf("failed to resolve admin scope: %v", scopeErr)},
				),
			)
		}
		adminScope = scope
	}

	if orgUnitIDNameMap == nil {
		orgUnitIDNameMap = map[string]string{}
	}

	if adminScope != nil {
		for id, name := range adminScope.OrganizationNames() {
			orgUnitIDNameMap[id.String()] = name
		}
		for id, name := range adminScope.ProjectNames() {
			orgUnitIDNameMap[id.String()] = name
		}
	}

	return orgUnitIDNameMap, adminScope, nil
}

// validateImageAccessForFQIN 校验 FQIN 访问权限
// 对镜像的归属、可见性和状态进行校验，若校验失败返回本地化的 RPC 错误
//
// 参数:
// - ctx: 请求上下文，用于日志与链路追踪
// - image: 镜像模型实体
// - header: 请求头快照，包含用户、项目与组织信息
// - inManagementMode: 是否处于管理模式
// - lang: 语言代码，用于本地化错误信息
//
// 返回值:
// - error: 校验失败时返回本地化的 RPC 错误，成功时为 nil
//
// 处理流程:
// 1. 确保镜像不能跨项目/组织访问
// 2. 调用 ensureVisibility 校验可见性
// 3. 校验镜像状态为 active
// 4. 返回校验结果或本地化错误
func (h *Service) validateImageAccessForFQIN(
	ctx context.Context,
	image *models.Image,
	header headerSnapshot,
	inManagementMode bool,
	lang string,
) error {
	logger := trace.GetLogger(ctx)

	// Ensure image cannot be accessed across project/organization boundaries
	switch image.OwnerType {
	case types.OwnerTypeProject:
		projectID := *image.ProjectID
		if projectID != header.projectID {
			logger.Warnf(
				"image %s belongs to project %s, but requester in project %s",
				image.ID,
				projectID,
				header.projectID,
			)
			return localerrors.NewRPCError(
				codes.ImagePermissionDenied,
				i18n.T(lang, i18n.ImagePermissionDenied.ID),
			)
		}
	case types.OwnerTypeOrganization:
		orgID := *image.OrganizationID
		if orgID != header.organizationID {
			logger.Warnf(
				"image %s belongs to organization %s, but requester in organization %s",
				image.ID,
				orgID,
				header.organizationID,
			)
			return localerrors.NewRPCError(
				codes.ImagePermissionDenied,
				i18n.T(lang, i18n.ImagePermissionDenied.ID),
			)
		}
	}

	// Ensure caller has visibility permission
	if utils.ToProtoOwnerType(image.OwnerType) != utils.ToProtoOwnerType(types.OwnerTypePlatform) {
		if err := h.ensureVisibility(ctx, image, header.userID, inManagementMode, lang); err != nil {
			logger.Errorf("failed to ensure visibility before returning FQIN: %v", err)
			return err
		}
	}

	if image.Status != models.Active {
		logger.Warnf(
			"image %s status is not active, current status: %s",
			image.ID,
			utils.ToProtoStatus(image.Status),
		)
		return localerrors.NewRPCError(
			codes.ImageNotInActiveOrFailedState,
			i18n.T(lang, i18n.ImageNotInActiveOrFailedState.ID),
		)
	}

	return nil
}

// GetStatistics 统计不同归属范围下的镜像数量
// 统计结果用于前端展示我的镜像与共享镜像的数量概览
//
// 参数:
// - ctx: 请求上下文，用于 trace 与日志
// - req: 统计请求体，指定目标范围与请求头
//
// 返回值:
// - *proto.GetStatisticsResponse: 包含我的镜像和共享镜像数量的响应
// - error: 统计过程中出现的错误，成功时为 nil
//
// 处理流程:
// 1. 校验请求参数并解析上下文
// 2. 加载调用者可访问的组织单元范围
// 3. 根据目标范围构建过滤条件并查询镜像
// 4. 分类统计自有镜像与共享镜像数量并返回
func (h *Service) GetStatistics(
	ctx context.Context,
	req *proto.GetStatisticsRequest,
) (*proto.GetStatisticsResponse, error) {
	ctx, header := h.prepareContext(ctx, req.Header)
	targetType := utils.ToProtoOwnerType(types.OwnerTypePlatform)
	targetID := api.GetPlatformID().String()
	if !header.projectID.IsEmpty() {
		targetType = utils.ToProtoOwnerType(types.OwnerTypeProject)
		targetID = header.projectID.String()
	} else if !header.organizationID.IsEmpty() {
		targetType = utils.ToProtoOwnerType(types.OwnerTypeOrganization)
		targetID = header.organizationID.String()
	}
	logger := trace.GetLogger(ctx)
	infoWithTrace(
		ctx,
		logger,
		"received get image statistics request",
		"target_type", targetType,
		"target_id", targetID,
		"user_id", header.userID,
	)

	// 参数校验
	if err := validateGetStatisticsRequest(targetType, targetID, header.Language); err != nil {
		logger.Errorf("invalid get statistics request: %v", err)
		return nil, err
	}

	filter := &repositories.ImageFilter{}
	inManagementMode := isManagementMode(req.Header)

	ownerIDs := newOwnerIDSet(header.userID)

	orgUnitIDNameMap, err := h.fetchAccessibleOrgUnits(
		targetType,
		header.userID,
		inManagementMode,
		header.Language,
	)
	if err != nil {
		logger.Errorf("failed to fetch accessible org units: %v", err)
		return nil, err
	}

	if err := h.applyStatisticsTargetFilter(targetType, targetID, filter, orgUnitIDNameMap, ownerIDs, header.Language); err != nil {
		logger.Errorf("failed to apply target filter for %s: %v", targetType, err)
		return nil, err
	}

	filter.OwnerIDs = ownerIDSlice(ownerIDs)

	images, _, err := h.internalService.ListImages(filter, 0, 0)
	if err != nil {
		logger.Errorf("failed to list images for statistics: %v", err)
		return nil, localerrors.NewRPCError(codes.GetImageFailed, err.Error())
	}

	var myImages, sharedImages int32
	for _, img := range images {
		if img.OwnerType == types.OwnerTypeUser {
			myImages++
		} else {
			sharedImages++
		}
	}

	return &proto.GetStatisticsResponse{
		SharedImages: sharedImages,
		MyImages:     myImages,
	}, nil
}

// UpdateImageMetadata 更新镜像的描述和标签
// 支持用户镜像与共享镜像在权限校验通过后修改元数据
//
// 参数:
// - ctx: 请求上下文，提供日志和 trace 信息
// - req: UpdateImageMetadata 请求体，包含镜像 ID 与修改内容
//
// 返回值:
// - *proto.UpdateImageMetadataResponse: 返回镜像 ID，表示修改已受理
// - error: 更新流程中的错误，成功时为 nil
//
// 处理流程:
// 1. 解析上下文并获取镜像详情
// 2. 按镜像归属类型执行权限校验
// 3. 构造新的标签集合并调用 internal service 更新
// 4. 返回确认响应
func (h *Service) UpdateImageMetadata(
	ctx context.Context,
	req *proto.UpdateImageMetadataRequest,
) (*proto.UpdateImageMetadataResponse, error) {
	imageID := types.MustParseUUID(req.Id)
	ctx, header := h.prepareContext(ctx, req.Header)
	logger := trace.GetLogger(ctx)
	infoWithTrace(
		ctx,
		logger,
		"received update image metadata request",
		"image_id", req.GetId(),
		"user_id", header.userID,
	)

	inManagementMode := isManagementMode(req.Header)

	image, _, err := h.internalService.GetImage(imageID)
	if err != nil {
		logger.Errorf("failed to get image info: %v", err)
		if libErrors.Is(err, gorm.ErrRecordNotFound) {
			return nil, localerrors.NewRPCError(
				codes.ImageNotFound,
				i18n.TWithData(
					req.Header.AcceptLanguage,
					i18n.ImageNotFound.ID,
					map[string]interface{}{"id": req.Id},
				),
			)
		}
		return nil, localerrors.NewRPCError(
			codes.GetImageFailed,
			i18n.TWithData(
				req.Header.AcceptLanguage,
				i18n.ImageGetImageFailed.ID,
				map[string]interface{}{"err": err.Error()},
			),
		)
	}
	logger.Info("successfully retrieved image info for update")

	if image.Type == models.Stock { // 平台内置镜像不能被更新
		logger.Warnf("metadata update denied for stock image %s", imageID.String())
		return nil, localerrors.NewRPCError(
			codes.ImagePermissionDenied,
			i18n.T(
				req.Header.AcceptLanguage,
				i18n.ImagePermissionDenied.ID,
			),
		)
	}

	if err := h.ensureMetadataUpdatePermission(image, header, inManagementMode, logger); err != nil {
		logger.Errorf("failed to ensure metadata update permission: %v", err)
		return nil, err
	}

	labels := buildImageLabels(req.Labels)

	if err := h.internalService.UpdateImageMetadata(imageID, req.Description, labels); err != nil {
		logger.Errorf("failed to update image metadata: %v", err)
		if libErrors.Is(err, gorm.ErrRecordNotFound) {
			return nil, localerrors.NewRPCError(
				codes.ImageNotFound,
				i18n.TWithData(
					req.Header.AcceptLanguage,
					i18n.ImageNotFound.ID,
					map[string]interface{}{"id": req.Id},
				),
			)
		}
		return nil, localerrors.NewRPCError(
			codes.ImageOperationFailed,
			i18n.TWithData(
				req.Header.AcceptLanguage,
				i18n.ImageOperationFailed.ID,
				map[string]interface{}{"err": err.Error()},
			),
		)
	}

	logger.Infof("successfully updated image metadata: %s", imageID.String())
	return &proto.UpdateImageMetadataResponse{
		Id: imageID.String(),
	}, nil
}

// DeleteImage 删除指定镜像
// 提供镜像 ID 后将触发数据库删除与异步清理
//
// 参数:
// - ctx: 请求上下文，包括 trace 与日志
// - req: DeleteImage 请求体，包含镜像 ID 与请求头
//
// 返回值:
// - *proto.DeleteImageResponse: 返回镜像 ID 与操作 ID
// - error: 删除流程中的错误，成功时为 nil
//
// 处理流程:
// 1. 解析上下文并加载镜像详情
// 2. 根据镜像归属执行删除权限校验
// 3. 调用 internal service 删除镜像并生成操作记录
// 4. 发布 MQ 消息通知 worker 进行后台删除
func (h *Service) DeleteImage(
	ctx context.Context,
	req *proto.DeleteImageRequest,
) (*proto.DeleteImageResponse, error) {
	imageID := types.MustParseUUID(req.Id)
	ctx, header := h.prepareContext(ctx, req.Header)
	logger := trace.GetLogger(ctx)
	infoWithTrace(
		ctx,
		logger,
		"received delete image request",
		"image_id", imageID.String(),
		"user_id", header.userID,
	)

	image, _, err := h.internalService.GetImage(imageID)
	if err != nil {
		logger.Errorf("failed to get image info before delete: %v", err)
		if libErrors.Is(err, gorm.ErrRecordNotFound) {
			return nil, localerrors.NewRPCError(
				codes.ImageNotFound,
				fmt.Sprintf("image not found: %s", req.Id),
			)
		}
		return nil, localerrors.NewRPCError(
			codes.GetImageFailed,
			fmt.Sprintf("failed to get image info before delete: %v", err),
		)
	}

	inManagementMode := isManagementMode(req.Header)

	if err := h.ensureDeletePermission(ctx, header.userID, image, inManagementMode, header.Language); err != nil {
		logger.Errorf("failed to ensure delete permission: %v", err)
		return nil, err
	}

	operationID, code, err := h.internalService.DeleteImage(imageID, false)
	if err != nil {
		logger.Errorf("failed to delete image with image ID: %s, error: %v", imageID, err)
		return nil, localerrors.NewRPCError(code,
			fmt.Sprintf("failed to delete image with image ID: %s, error: %v", imageID, err))
	}

	// 发送消息队列通知，通知镜像删除操作已发起
	internalFqin := utils.GenerateFQIN(image.Type, image.Fqin, &config.GetConfig().Image)
	deleteMsg := &utils.ImageDeleteMessage{
		ImageID:       req.Id,
		OperationID:   operationID,
		InternalFQIN:  internalFqin,
		OperationType: "delete",
		TraceID:       header.traceID,
	}
	h.enqueueDeleteMessage(header.userID, deleteMsg)

	h.refundQuotaAfterImageDeletion(req.Header, header, image, logger)

	logger.Infof(
		"successfully initiated delete operation for image ID: %s, operation ID: %s",
		imageID,
		operationID,
	)
	return &proto.DeleteImageResponse{
		Id:          req.Id,
		OperationId: operationID,
	}, nil
}

// GetImageFQIN 返回镜像的完整 FQIN（全限定镜像名）
// 调用方可通过该接口获取可拉取的内部仓库地址
//
// 参数:
// - ctx: 请求上下文，用于 trace 与日志
// - req: GetImageFQIN 请求体，包含镜像 ID 与请求头
//
// 返回值:
// - *proto.GetImageFQINResponse: 含内部仓库地址的响应
// - error: 查询过程中遇到的错误，成功时为 nil
//
// 处理流程:
// 1. 校验请求头并解析上下文信息
// 2. 读取镜像详情并执行可见性校验
// 3. 校验镜像状态后生成内部 FQIN 并返回
func (h *Service) GetImageFQIN(
	ctx context.Context,
	req *proto.GetImageFQINRequest,
) (*proto.GetImageFQINResponse, error) {
	logger := trace.GetLogger(ctx)
	if err := types.ValidateHeader(req.Header, true, false, false, false); err != nil {
		logger.Errorf("invalid header for get image FQIN: %v", err)
		return nil, err
	}

	imageID := types.MustParseUUID(req.Id)
	ctx, header := h.prepareContext(ctx, req.Header)
	logger = trace.GetLogger(ctx)
	infoWithTrace(
		ctx,
		logger,
		"received get image FQIN request",
		"image_id", req.GetId(),
		"user_id", header.userID,
	)

	inManagementMode := isManagementMode(req.Header)

	image, _, err := h.internalService.GetImage(imageID)
	if err != nil {
		logger.Errorf("failed to get image before retrieving FQIN: %v", err)
		if libErrors.Is(err, gorm.ErrRecordNotFound) {
			return nil, localerrors.NewRPCError(
				codes.ImageNotFound,
				i18n.TWithData(
					req.Header.AcceptLanguage,
					i18n.ImageNotFound.ID,
					map[string]interface{}{"id": req.Id},
				),
			)
		}
		return nil, localerrors.NewRPCError(
			codes.GetFQINFailed,
			i18n.TWithData(
				req.Header.AcceptLanguage,
				i18n.ImageGetFQINFailed.ID,
				map[string]interface{}{"err": err.Error()},
			),
		)
	}

	if err := h.validateImageAccessForFQIN(ctx, image, header, inManagementMode, req.Header.AcceptLanguage); err != nil {
		return nil, err
	}

	fullFqin := utils.GenerateFQIN(image.Type, image.Fqin, &config.GetConfig().Image)
	debugWithTrace(
		ctx,
		logger,
		"returning image FQIN",
		"image_id", imageID.String(),
		"fqin", fullFqin,
	)
	return &proto.GetImageFQINResponse{Fqin: fullFqin, Type: utils.ToProtoImageType(image.Type)}, nil
}

// CleanupImages 执行批量镜像清理操作
// 常用于组织或项目成员删除、平台批量清理等场景
//
// 参数:
// - ctx: 请求上下文，提供 trace 与日志能力
// - req: DeleteWithScopeRequest，描述清理范围、目标对象及操作人
//
// 返回值:
// - *pbcommon.SuccessResponse: 清理成功返回空响应
// - error: 清理过程中出现的错误，成功时为 nil
//
// 处理流程:
// 1. 解析请求头并补全链路追踪信息
// 2. 根据范围与是否移除成员确定待删除镜像集合
// 3. 调用 internal service 删除镜像并记录操作
// 4. 逐个发布 MQ 消息通知 worker 执行后台清理
func (h *Service) CleanupImages(
	ctx context.Context,
	req *pbcommon.DeleteWithScopeRequest,
) (*pbcommon.SuccessResponse, error) {
	if req.Header == nil {
		trace.GetLogger(ctx).Error("cleanup images request missing header")
		return nil, localerrors.NewRPCError(
			codes.InvalidArguments,
			i18n.T(
				"",
				i18n.ImageHeaderRequired.ID,
			),
		)
	}
	types.FillHeader(req.Header)

	ctx, header := h.prepareContext(ctx, req.Header)
	logger := trace.GetLogger(ctx)
	if header.userID <= 0 {
		logger.Errorf("cleanup images request rejected due to invalid user id: %d", header.userID)
		return nil, localerrors.NewRPCError(
			codes.ImagePermissionDenied,
			i18n.T(
				req.Header.AcceptLanguage,
				i18n.ImagePermissionDenied.ID,
			),
		)
	}
	traceID := header.traceID
	if traceID == "" {
		traceID = types.NewUUID().String()
		ctx = trace.SetTraceInfo(ctx, traceID, header.userID)
		logger = trace.GetLogger(ctx)
	}

	infoWithTrace(
		ctx,
		logger,
		"received cleanup images request",
		"scope_type", req.ScopeType.String(),
		"scope_id", req.ScopeId,
		"request_user_id", header.userID,
	)

	scopeType := req.ScopeType
	scopeID := req.ScopeId
	isRemoveMember := req.IsRemoveMember
	userID := req.UserId

	imagesToDelete, err := h.listImagesForCleanup(scopeType, scopeID, userID, isRemoveMember, header.Language)
	if err != nil {
		logger.Errorf("failed to list images for cleanup: %v", err)
		return nil, localerrors.NewRPCError(
			codes.ImageOperationFailed,
			i18n.T(header.Language, i18n.ImageOperationFailed.ID),
		)
	}

	for _, img := range imagesToDelete {
		if err := h.deleteImageAndNotify(ctx, img, traceID, header.Language); err != nil {
			logger.Errorf("failed to delete image during cleanup: %v", err)
			return nil, err
		}
	}

	return &pbcommon.SuccessResponse{}, nil
}

// ==== 工具函数 ====

func (h *Service) handleSaveSourceType(
	req *proto.CreateImageRequest,
	logger *zap.SugaredLogger,
	lang string,
) (int64, error) {
	// 保存模式下 From 传入的是容器/任务的标识
	sourceID := strings.TrimSpace(req.GetFrom())
	if sourceID == "" {
		logger.Error("source ID is required for save")
		return 0, localerrors.NewRPCError(
			codes.InvalidArguments,
			i18n.T(lang, i18n.ImageSourceIDRequiredForSave.ID),
		)
	}
	sourceImageID := strings.TrimSpace(req.GetSourceImageId())
	if sourceImageID == "" {
		logger.Error("source image id is required for save")
		return 0, localerrors.NewRPCError(
			codes.InvalidArguments,
			i18n.T(lang, i18n.ImageSourceImageIDRequiredForSave.ID),
		)
	}

	// 尝试从 origin 镜像获取一个预估的镜像大小
	originID, err := types.ParseUUID(sourceImageID)
	if err == nil {
		img, _, getErr := h.internalService.GetImage(originID)
		if getErr == nil && img != nil {
			return img.Size, nil
		}
	}

	// 保存模式目前无法在此阶段提前知晓镜像体积，返回一个合理默认值 或 0
	return 0, nil
}

// prepareSourceImage 校验导入来源并查询镜像大小
// 仅支持 import 来源并依赖 Registry 客户端
//
// 参数:
// - req: CreateImage 请求体
// - logger: 请求日志记录器
//
// 返回值:
// - imageSize: 源镜像的字节大小
// - err: 校验或查询失败时返回的错误
//
// 处理流程:
// 1. 校验来源类型并检查来源 FQIN
// 2. 确认 registry 客户端可用后查询镜像大小
// 3. 返回镜像大小或对应错误
func (h *Service) prepareSourceImage(
	req *proto.CreateImageRequest,
	logger *zap.SugaredLogger,
	lang string,
) (int64, error) {
	if req.SourceType == "save" {
		return h.handleSaveSourceType(req, logger, lang)
	}

	if req.SourceType != "import" {
		logger.Errorf("invalid source type: %s", req.SourceType)
		return 0, localerrors.NewRPCError(
			codes.InvalidArguments,
			i18n.T(lang, i18n.ImageInvalidTargetType.ID),
		)
	}

	sourceFQIN := strings.TrimSpace(req.GetFrom())
	if sourceFQIN == "" {
		logger.Error("source image FQIN is required for import")
		return 0, localerrors.NewRPCError(codes.InvalidArguments, i18n.T(lang, i18n.ImageSourceImageFQINRequired.ID))
	}

	if h.registryClient == nil {
		logger.Error("registry client is not initialized")
		return 0, localerrors.NewRPCError(
			codes.ImageOperationFailed,
			i18n.TWithData(
				lang,
				i18n.ImageOperationFailed.ID,
				map[string]interface{}{"err": "registry client is not initialized"},
			),
		)
	}

	imageSize, err := h.registryClient.GetImageSize(sourceFQIN)
	if err != nil {
		logger.Errorf("failed to get image size for %s: %v", sourceFQIN, err)
		return 0, localerrors.NewRPCError(
			codes.InvalidArguments, // 一般情况下是FQIN错误导致无法获取大小
			i18n.TWithData(
				lang,
				i18n.ImageOperationFailed.ID,
				map[string]interface{}{"err": err.Error()},
			),
		)
	}
	if imageSize < 0 {
		logger.Errorf("registry returned negative image size for %s: %d", sourceFQIN, imageSize)
		return 0, localerrors.NewRPCError(
			codes.ImageOperationFailed,
			i18n.TWithData(
				lang,
				i18n.ImageOperationFailed.ID,
				map[string]interface{}{"err": "invalid image size returned by registry"},
			),
		)
	}

	return imageSize, nil
}

// reserveImageQuota 上报镜像用量并校验存储配额
// 调用配额服务避免超额创建
//
// 参数:
// - ctx: 请求上下文
// - req: CreateImage 请求体
// - header: 请求头快照，包含用户与项目
// - imageID: 待创建镜像 ID
// - imageSize: 镜像大小（字节）
// - logger: 日志记录器
//
// 返回值:
// - err: 配额不足或上报失败时返回错误
//
// 处理流程:
// 1. 组装存储配额上报请求
// 2. 调用配额服务执行配额校验
// 3. 分析返回结果并决定是否通过
func (h *Service) reserveImageQuota(
	ctx context.Context,
	req *proto.CreateImageRequest,
	header headerSnapshot,
	imageID types.UUID,
	imageSize int64,
	logger *zap.SugaredLogger,
) error {
	if h.quotaClient == nil {
		logger.Error("quota client is not initialized")
		return localerrors.NewRPCError(
			codes.ImageOperationFailed,
			"quota client is not initialized",
		)
	}

	quotaReq := &qmpb.StorageQuotaUsageRequest{
		Header: req.Header,
		StorageQuotaUsageList: []*pbcommon.StorageQuotaUsage{
			{
				EntityOrUserInfo: &pbcommon.StorageQuotaUsage_UserInfo{
					UserInfo: &pbcommon.UserStorageInfo{
						UserId:    header.userID,
						ProjectId: header.projectID.String(),
					},
				},
				AssetType:  "image",
				AssetId:    imageID.String(),
				UsageBytes: imageSize,
				Enforce:    false,
				Precheck:   false,
			},
		},
	}

	quotaResp, err := h.quotaClient.PutStorageQuotaUsage(ctx, quotaReq)
	if err != nil {
		logger.Errorf("failed to update storage quota usage: %v", err)
		return localerrors.NewRPCError(
			codes.ImageOperationFailed,
			fmt.Sprintf("failed to update storage quota usage: %v", err),
		)
	}

	items := quotaResp.GetItems()
	if len(items) == 0 {
		logger.Error("quota manager returned empty result for storage quota usage")
		return localerrors.NewRPCError(
			codes.ImageOperationFailed,
			"quota manager returned empty response",
		)
	}
	if result := items[0]; !result.GetPass() {
		message := result.GetMessage()
		if message == "" {
			message = "storage quota usage rejected"
		}
		logger.Errorf("storage quota usage rejected: %s", message)
		return localerrors.NewRPCError(codes.QuotaNotEnough, message)
	}

	return nil
}

// reserveSharedImageQuota 更新共享镜像目标范围的存储配额使用
// 仅支持项目、组织或平台范围的镜像分享
//
// 参数:
// - ctx: 请求上下文
// - reqHeader: gRPC 请求头，用于复制链路上下文
// - image: 目标共享镜像实体
// - logger: 日志记录器
//
// 返回值:
// - error: 配额扣减失败或请求参数非法时返回错误
//
// 处理流程:
// 1. 校验输入参数与Quota客户端
// 2. 解析目标配额实体并构造配额请求
// 3. 调用配额服务扣减存储使用量
// 4. 校验返回结果并处理配额不足场景
func (h *Service) reserveSharedImageQuota(
	ctx context.Context,
	reqHeader *pbcommon.Header,
	image *models.Image,
	logger *zap.SugaredLogger,
) error {
	entityID, ownerType, err := resolveSharedQuotaEntity(image, reqHeader.AcceptLanguage)
	if err != nil {
		logger.Errorf(
			"failed to resolve quota entity for shared image %s: %v",
			image.ID.String(),
			err,
		)
		return err
	}

	usage := &pbcommon.StorageQuotaUsage{
		EntityOrUserInfo: &pbcommon.StorageQuotaUsage_EntityId{EntityId: entityID},
		AssetType:        "image",
		AssetId:          image.ID.String(),
		UsageBytes:       image.Size,
		Enforce:          false,
		Precheck:         false,
	}

	quotaReq := &qmpb.StorageQuotaUsageRequest{
		Header:                reqHeader,
		StorageQuotaUsageList: []*pbcommon.StorageQuotaUsage{usage},
	}

	quotaResp, callErr := h.quotaClient.PutStorageQuotaUsage(ctx, quotaReq)
	if callErr != nil {
		logger.Errorf(
			"failed to update storage quota usage for shared image %s (%s %s): %v",
			image.ID.String(),
			utils.ToProtoOwnerType(ownerType),
			entityID,
			callErr,
		)
		return localerrors.NewRPCError(
			codes.ImageOperationFailed,
			fmt.Sprintf("failed to update storage quota usage: %v", callErr),
		)
	}

	items := quotaResp.GetItems()
	if len(items) == 0 {
		logger.Errorf(
			"quota manager returned empty response for shared image %s",
			image.ID.String(),
		)
		return localerrors.NewRPCError(
			codes.ImageOperationFailed,
			"quota manager returned empty response",
		)
	}
	if result := items[0]; !result.GetPass() {
		message := result.GetMessage()
		if message == "" {
			message = "storage quota usage rejected"
		}
		logger.Errorf(
			"storage quota usage rejected for shared image %s (%s %s): %s",
			image.ID.String(),
			utils.ToProtoOwnerType(ownerType),
			entityID,
			message,
		)
		return localerrors.NewRPCError(codes.QuotaNotEnough, message)
	}

	return nil
}

// releaseImageQuotaAsync 异步释放单个关联的镜像存储配额
//
// 参数:
// - ctx: 触发释放动作的原上下文
// - logger: 重复使用的结构型日志对象
// - image: 将要被扣除配额的目标镜像模型
//
// 返回值:
// - 无: 由于纯异步执行，不返回错误
//
// 处理流程:
// 1. 辨识出该 Image 所属者的标识及业务类型（项目、组织等）
// 2. 带有重试地调用 Quota 服务的释放 API 修正计费值
// 3. 异常打印或吞没避免干扰主删除链路
func (h *Service) releaseImageQuotaAsync(
	reqHeader *pbcommon.Header,
	header headerSnapshot,
	imageID types.UUID,
	logger *zap.SugaredLogger,
) {
	if h.quotaClient == nil {
		logger.Warnf(
			"skip releasing storage quota for image %s: quota client is uninitialized",
			imageID.String(),
		)
		return
	}
	if reqHeader == nil {
		logger.Warnf(
			"skip releasing storage quota for image %s: request header is nil",
			imageID.String(),
		)
		return
	}
	if header.userID == 0 || header.projectID.IsEmpty() {
		logger.Warnf(
			"skip releasing storage quota for image %s: incomplete header context",
			imageID.String(),
		)
		return
	}

	releaseHeader, ok := pbproto.Clone(reqHeader).(*pbcommon.Header)
	if !ok {
		logger.Warnf(
			"skip releasing storage quota for image %s: failed to clone header",
			imageID.String(),
		)
		return
	}
	types.FillHeader(releaseHeader)

	releaseReq := &qmpb.StorageQuotaUsageRequest{
		Header: releaseHeader,
		StorageQuotaUsageList: []*pbcommon.StorageQuotaUsage{
			{
				EntityOrUserInfo: &pbcommon.StorageQuotaUsage_UserInfo{
					UserInfo: &pbcommon.UserStorageInfo{
						UserId:    header.userID,
						ProjectId: header.projectID.String(),
					},
				},
				AssetType:  "image",
				AssetId:    imageID.String(),
				UsageBytes: 0,
				Enforce:    true,
				Precheck:   false,
			},
		},
	}

	retryKey := fmt.Sprintf("image-quota-release-%s", imageID.String())

	retryhandler.AddReq(retryhandler.Apply(func() error {
		releaseCtx := trace.SetTraceInfo(context.Background(), header.traceID, header.userID)
		_, err := h.quotaClient.PutStorageQuotaUsage(releaseCtx, releaseReq)
		if err != nil {
			trace.GetLogger(releaseCtx).Errorf(
				"failed to release storage quota for image %s: %v",
				imageID.String(),
				err,
			)
		}
		return err
	},
		retryhandler.Attempts(3),
		retryhandler.Type(retryhandler.StorageRetryType),
		retryhandler.Key(retryKey),
	))
}

// releaseSharedImageQuotaAsync 异步归还共享镜像配额
// 当分享流程失败时触发归还，避免占用目标范围的配额
//
// 参数:
// - reqHeader: 请求头，用于传递链路上下文
// - header: 请求头快照，用于回填追踪信息
// - image: 待归还配额的镜像实体
// - logger: 日志记录器
//
// 返回值:
// - 无
//
// 处理流程:
// 1. 校验输入参数并解析目标配额实体
// 2. 克隆请求头并构建归还配额请求
// 3. 通过重试器异步调用配额服务释放使用量
func (h *Service) releaseSharedImageQuotaAsync(
	reqHeader *pbcommon.Header,
	header headerSnapshot,
	image *models.Image,
	logger *zap.SugaredLogger,
) {
	entityID, ownerType, err := resolveSharedQuotaEntity(image, header.Language)
	if err != nil {
		logger.Warnf(
			"skip releasing shared image quota for image %s: %v",
			image.ID.String(),
			err,
		)
		return
	}

	releaseHeader, ok := pbproto.Clone(reqHeader).(*pbcommon.Header)
	if !ok {
		logger.Warnf(
			"skip releasing shared image quota for image %s: failed to clone header",
			image.ID.String(),
		)
		return
	}
	types.FillHeader(releaseHeader)

	releaseReq := &qmpb.StorageQuotaUsageRequest{
		Header: releaseHeader,
		StorageQuotaUsageList: []*pbcommon.StorageQuotaUsage{
			{
				EntityOrUserInfo: &pbcommon.StorageQuotaUsage_EntityId{EntityId: entityID},
				AssetType:        "image",
				AssetId:          image.ID.String(),
				UsageBytes:       0,
				Enforce:          true,
				Precheck:         false,
			},
		},
	}

	retryKey := fmt.Sprintf("image-share-quota-release-%s", image.ID.String())

	retryhandler.AddReq(retryhandler.Apply(func() error {
		releaseCtx := trace.SetTraceInfo(context.Background(), header.traceID, header.userID)
		_, callErr := h.quotaClient.PutStorageQuotaUsage(releaseCtx, releaseReq)
		if callErr != nil {
			trace.GetLogger(releaseCtx).Errorf(
				"failed to release shared image quota for image %s (%s %s): %v",
				image.ID.String(),
				utils.ToProtoOwnerType(ownerType),
				entityID,
				callErr,
			)
		}
		return callErr
	},
		retryhandler.Attempts(3),
		retryhandler.Type(retryhandler.StorageRetryType),
		retryhandler.Key(retryKey),
	))
}

// refundQuotaAfterImageDeletion 归还镜像删除后的存储配额
// 根据镜像归属类型选择用户或共享范围归还配额
//
// 参数:
// - reqHeader: 请求头，用于构造配额请求
// - requestHeader: 请求头快照，提供追踪信息
// - image: 待归还配额的镜像实体
// - logger: 日志记录器
//
// 返回值:
// - 无
//
// 处理流程:
// 1. 判空并根据 ownerType 分派处理逻辑
// 2. 用户镜像构造所有者上下文归还用户配额
// 3. 共享镜像调用共享配额归还逻辑
// 4. 缺失信息或解析失败时记录警告并跳过
func (h *Service) refundQuotaAfterImageDeletion(
	reqHeader *pbcommon.Header,
	requestHeader headerSnapshot,
	image *models.Image,
	logger *zap.SugaredLogger,
) {
	switch image.OwnerType {
	case types.OwnerTypeUser:
		ownerID, err := strconv.ParseInt(image.OwnerID, 10, 64)
		if err != nil || ownerID <= 0 {
			logger.Warnf(
				"skip releasing user image quota for image %s: invalid owner id %s",
				image.ID.String(),
				image.OwnerID,
			)
			return
		}
		if image.ProjectID == nil || image.ProjectID.IsEmpty() {
			logger.Warnf(
				"skip releasing user image quota for image %s: empty project id",
				image.ID.String(),
			)
			return
		}
		orgID := types.UUID{}
		if image.OrganizationID != nil {
			orgID = *image.OrganizationID
		}
		ownerHeader := headerSnapshot{
			userID:         ownerID,
			organizationID: orgID,
			projectID:      *image.ProjectID,
			traceID:        requestHeader.traceID,
		}
		h.releaseImageQuotaAsync(reqHeader, ownerHeader, image.ID, logger)
	case types.OwnerTypeProject, types.OwnerTypeOrganization, types.OwnerTypePlatform:
		h.releaseSharedImageQuotaAsync(reqHeader, requestHeader, image, logger)
	default:
		// no quota adjustments required for other owner types
	}
}

// enqueueDeleteMessage 初始化删除操作记录并下发消息给消费端执行队列
//
// 参数:
// - ctx: 生命周期上下文
// - image: 欲删除清空的镜像模型实例
// - lang: 请求携带的国际化环境语言
//
// 返回值:
// - string: 返回落库后产生的操作跟踪 ID
// - error: 若写入、派发操作流出现异常给出的抛错
//
// 处理流程:
// 1. 使用 internal service 创建以“删除”为动作目标的库操作记录
// 2. 调用 publisher 给下游处理 worker 抛事件包裹体
func (h *Service) enqueueDeleteMessage(
	userID int64,
	msg *utils.ImageDeleteMessage,
) {
	if msg == nil {
		return
	}
	if msg.TraceID == "" {
		msg.TraceID = types.NewUUID().String()
	}
	traceID := msg.TraceID

	retryKey := fmt.Sprintf("image-delete-%s", msg.ImageID)
	if msg.ImageID == "" {
		retryKey = fmt.Sprintf("image-delete-op-%s", msg.OperationID)
	}

	retryhandler.AddReq(retryhandler.Apply(func() error {
		retryCtx := trace.SetTraceInfo(context.Background(), traceID, userID)
		err := h.publishDeleteMessage(retryCtx, msg)
		if err != nil {
			trace.GetLogger(retryCtx).Errorf(
				"failed to publish delete message for image %s: %v",
				msg.ImageID,
				err,
			)
		}
		return err
	},
		retryhandler.Attempts(0),
		retryhandler.Type(retryhandler.ImageMQRetryType),
		retryhandler.Key(retryKey),
	))
}

// enqueueShareMessage 生成复制/分享记录落库操作并抛掷对应的执行事件流
//
// 参数:
// - ctx: 生命周期上下文
// - sourceImage: 当做输入源的镜像信息包
// - targetImage: 作为输出存放目标的镜像信息包
// - lang: 错误文案翻译所需的 locale 码
//
// 返回值:
// - string: 本次分享任务生成的操作单 ID
// - error: DB、MQ 处理出异常抛出异常
//
// 处理流程:
// 1. 向表中添加一次标识 Share 能力的操作履历
// 2. 发消息唤起拷贝端进行后续分步的拷贝活动
func (h *Service) enqueueShareMessage(
	header headerSnapshot,
	originImage *models.Image,
	newImage *models.Image,
	originID types.UUID,
	operationID string,
	traceID string,
) {
	if newImage == nil {
		return
	}
	shareTraceID := traceID
	if shareTraceID == "" {
		shareTraceID = types.NewUUID().String()
	}
	userID := header.userID

	retryKey := fmt.Sprintf("image-share-%s", newImage.ID.String())
	if newImage.ID.IsEmpty() {
		retryKey = fmt.Sprintf("image-share-op-%s", operationID)
	}

	retryhandler.AddReq(retryhandler.Apply(func() error {
		retryCtx := trace.SetTraceInfo(context.Background(), shareTraceID, userID)
		err := h.publishShareMessage(
			retryCtx,
			originImage,
			newImage,
			originID,
			operationID,
			shareTraceID,
		)
		if err != nil {
			trace.GetLogger(retryCtx).Errorf(
				"failed to publish share message for new image %s: %v",
				newImage.ID.String(),
				err,
			)
		}
		return err
	},
		retryhandler.Attempts(0),
		retryhandler.Type(retryhandler.ImageMQRetryType),
		retryhandler.Key(retryKey),
	))
}

// ensureImageNotExists 验证仓库名是否已存在
// 防止重复创建导致唯一约束冲突
//
// 参数:
// - repoName: 待校验的镜像仓库名
//
// 返回值:
// - err: 镜像已存在或校验失败时返回错误
//
// 处理流程:
// 1. 调用 internal service 查询仓库名是否存在
// 2. 若存在则返回重复错误
// 3. 校验成功时返回 nil
func (h *Service) ensureImageNotExists(repoName string, lang string) error {
	if exist, err := h.internalService.ExistsByFQIN(repoName); err != nil {
		return localerrors.NewRPCError(
			codes.ImageOperationFailed,
			i18n.TWithData(
				lang,
				i18n.ImageOperationFailed.ID,
				map[string]interface{}{"err": err.Error()},
			),
		)
	} else if exist {
		return localerrors.NewRPCError(codes.ImageAlreadyExists, i18n.TWithData(lang, i18n.ImageAlreadyExists.ID, map[string]interface{}{"name": repoName}))
	}
	return nil
}

// resolveListMode 解析镜像列表查询模式
// 根据请求和管理模式决定默认模式
//
// 参数:
// - req: ListImages 请求体
// - inManagementMode: 是否处于管理模式
//
// 返回值:
// - mode: 解析后的查询模式
//
// 处理流程:
// 1. 读取请求中的 mode
// 2. 若未设置则按管理模式选择默认值
// 3. 返回最终模式
func (h *Service) resolveListMode(req *proto.ListImagesRequest, inManagementMode bool) string {
	mode := req.Mode
	if mode == "" {
		mode = "user"
		if inManagementMode {
			mode = types.ListModeAdmin
		}
	}
	return mode
}

// fetchOrgUnitNameMap 获取调用者可访问的组织单元名称映射
// 结合管理模式通过 IAM 客户端查询结果
//
// 参数:
// - logger: 日志记录器
// - userID: 调用者用户 ID
// - inManagementMode: 是否处于管理模式
//
// 返回值:
// - orgUnitIDNameMap: 组织单元 ID 到名称的映射
// - err: IAM 查询失败时返回的错误
//
// 处理流程:
// 1. 若 IAM 客户端为空直接返回空映射
// 2. 调用 IAM 客户端获取可访问组织单元
// 3. 返回组织单元映射或错误
func (h *Service) fetchOrgUnitNameMap(
	logger *zap.SugaredLogger,
	userID int64,
	inManagementMode bool,
	_ string,
) (map[string]string, error) {
	if h.iamClient == nil {
		return map[string]string{}, nil
	}

	orgUnitIDNameMap, err := h.iamClient.GetOrgUnitIDNameMap(userID, inManagementMode)
	if err != nil {
		logger.Errorf("failed to fetch accessible org units: %v", err)
		return nil, fmt.Errorf("failed to fetch accessible org units: %w", err)
	}

	return orgUnitIDNameMap, nil
}

// enrichOrgUnitNamesFromContext 依据 Context 内容缓存未提取过的机构名称对象
//
// 参数:
// - header: API 全局信息如工程 ID 与名
// - orgUnitNames: 先前步骤积攒的标识及名配对哈希表
// - pbImages: 需要用来查缺补充信息的列表对象
// - lang: 多语言化标头
//
// 返回值:
// - map[string]string: 附加当前作用域之后丰富完的全机构查询表
//
// 处理流程:
// 1. 将现有的所有请求上下文（组织/项目等）放入查找中减少 IO
// 2. 并行判断所需要但仍旧空缺的关联名
func (h *Service) enrichOrgUnitNamesFromContext(
	orgUnitIDNameMap map[string]string,
	header headerSnapshot,
	reqHeader *pbcommon.Header,
) {
	if orgUnitIDNameMap == nil || reqHeader == nil {
		return
	}

	ctx := reqHeader.GetContext()
	if ctx == nil {
		return
	}

	if !header.organizationID.IsEmpty() {
		if name := strings.TrimSpace(ctx.GetOrganizationName()); name != "" {
			orgUnitIDNameMap[header.organizationID.String()] = name
		}
	}

	if !header.projectID.IsEmpty() {
		if name := strings.TrimSpace(ctx.GetProjectName()); name != "" {
			orgUnitIDNameMap[header.projectID.String()] = name
		}
	}
}

// buildProtoImages 构建镜像列表的 protobuf 表达
// 聚合标签与展示信息填充响应
//
// 参数:
// - images: 镜像模型列表
// - orgUnitIDNameMap: 组织单元名称映射
// - userDisplayNameMap: 用户显示名映射
//
// 返回值:
// - pbImages: 转换后的 protobuf 镜像切片
//
// 处理流程:
// 1. 遍历镜像集合并填充基础字段
// 2. 补全项目、组织及拥有者展示信息
// 3. 合并标签并返回结果
func (h *Service) buildProtoImages(
	images []*models.Image,
	orgUnitIDNameMap map[string]string,
	userDisplayNameMap map[int64]string,
) []*proto.Img {
	pbImages := make([]*proto.Img, 0, len(images))
	for _, img := range images {
		labels, _ := h.internalService.GetLabelsForImage(img.ID)
		pbImg := &proto.Img{
			Id:               img.ID.String(),
			Name:             img.Name,
			Tag:              img.Tag,
			Type:             utils.ToProtoImageType(img.Type),
			Size:             img.Size,
			UsedFor:          utils.ToProtoUsedFor(img.UsedFor),
			Status:           utils.ToProtoStatus(img.Status),
			Labels:           make([]*proto.ImageLabel, 0, len(labels)),
			CreatorName:      "",
			CreatorId:        img.CreatorID,
			OwnerId:          img.OwnerID,
			OwnerName:        "",
			OwnerType:        utils.ToProtoOwnerType(img.OwnerType),
			ClusterId:        "",
			ProjectId:        "",
			ProjectName:      "",
			OrganizationId:   "",
			OrganizationName: "",
			SourceType:       utils.ToProtoSourceType(img.SourceType),
			CreatedAt:        img.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
			UpdatedAt:        img.UpdatedAt.Format("2006-01-02T15:04:05Z07:00"),
			DeletedAt:        "",
		}

		if img.ProjectID != nil && !img.ProjectID.IsEmpty() {
			projectIDStr := img.ProjectID.String()
			pbImg.ProjectId = projectIDStr
			if name, ok := orgUnitIDNameMap[projectIDStr]; ok {
				pbImg.ProjectName = name
			}
		}
		if img.OrganizationID != nil && !img.OrganizationID.IsEmpty() {
			organizationIDStr := img.OrganizationID.String()
			pbImg.OrganizationId = organizationIDStr
			if name, ok := orgUnitIDNameMap[organizationIDStr]; ok {
				pbImg.OrganizationName = name
			}
		}
		populateOwnerName(pbImg, img, orgUnitIDNameMap, userDisplayNameMap)
		if name, ok := userDisplayNameMap[img.CreatorID]; ok {
			pbImg.CreatorName = name
		}

		for _, label := range labels {
			pbImg.Labels = append(pbImg.Labels, &proto.ImageLabel{
				Key:   label.Key,
				Value: label.Value,
			})
		}
		pbImages = append(pbImages, pbImg)
	}

	return pbImages
}

// buildListImagesStatistics 构建镜像列表统计响应
// 将仓储层统计结果转换为 protobuf 表达
//
// 参数:
// - stats: 仓储层返回的聚合统计结果
//
// 返回值:
// - *proto.ListImagesStatistics: 用于接口返回的统计信息
//
// 处理流程:
// 1. 初始化统计响应结构防止空指针
// 2. 遍历 owner 类型统计并转换为字符串键
// 3. 对标签键进行排序并填充标签统计数组
func (h *Service) buildListImagesStatistics(
	stats *repositories.ImageStatistics,
) *proto.ListImagesStatistics {
	pbStats := &proto.ListImagesStatistics{
		OwnerTypes: map[string]int32{},
		Labels:     []*proto.ListImagesLabelStatistic{},
	}
	if stats == nil {
		return pbStats
	}

	for ownerType, count := range stats.OwnerTypeCounts {
		ownerTypeStr := utils.ToProtoOwnerType(ownerType)
		if ownerTypeStr == "" {
			continue
		}
		pbStats.OwnerTypes[ownerTypeStr] = count
	}

	labelKeys := make([]string, 0, len(stats.LabelCounts))
	for key := range stats.LabelCounts {
		labelKeys = append(labelKeys, key)
	}
	sort.Strings(labelKeys)

	for _, key := range labelKeys {
		count := stats.LabelCounts[key]
		pbStats.Labels = append(pbStats.Labels, &proto.ListImagesLabelStatistic{
			Key:   key,
			Count: count,
		})
	}

	return pbStats
}

// ensureMetadataUpdatePermission 校验镜像元数据更新权限
// 根据镜像归属类型选择对应鉴权策略
//
// 参数:
// - image: 待更新的镜像实体
// - header: 请求头快照，包含用户上下文
// - inManagementMode: 是否处于管理模式
// - logger: 日志记录器
//
// 返回值:
// - err: 权限不足或校验失败时返回错误
//
// 处理流程:
// 1. 根据镜像归属类型走不同分支
// 2. 用户镜像校验拥有者是否为当前用户
// 3. 共享镜像调用 checkSharedImageMetaPermission 鉴权
func (h *Service) ensureMetadataUpdatePermission(
	image *models.Image,
	header headerSnapshot,
	inManagementMode bool,
	logger *zap.SugaredLogger,
) error {
	switch image.OwnerType {
	case types.OwnerTypeUser:
		oID, err := strconv.ParseInt(image.OwnerID, 10, 64)
		if err != nil || oID != header.userID {
			logger.Warnf(
				"metadata update permission denied for image %s: owner %s, requester %d",
				image.ID.String(),
				image.OwnerID,
				header.userID,
			)
			return localerrors.NewRPCError(
				codes.ImagePermissionDenied,
				i18n.T(
					header.Language,
					i18n.ImagePermissionDenied.ID,
				),
			)
		}
		return nil
	case types.OwnerTypeProject:
		projectID := types.MustParseUUID(image.OwnerID)
		return h.checkSharedImageMetaPermission(
			header.userID,
			projectID,
			utils.ToProtoOwnerType(types.OwnerTypeProject),
			inManagementMode,
			logger,
			utils.ToProtoOwnerType(types.OwnerTypeProject),
			header.Language,
		)
	case types.OwnerTypeOrganization:
		orgID := types.MustParseUUID(image.OwnerID)
		return h.checkSharedImageMetaPermission(
			header.userID,
			orgID,
			utils.ToProtoOwnerType(types.OwnerTypeOrganization),
			inManagementMode,
			logger,
			utils.ToProtoOwnerType(types.OwnerTypeOrganization),
			header.Language,
		)
	default:
		platformID := api.GetPlatformID()
		return h.checkSharedImageMetaPermission(
			header.userID,
			platformID,
			utils.ToProtoOwnerType(types.OwnerTypePlatform),
			inManagementMode,
			logger,
			utils.ToProtoOwnerType(types.OwnerTypePlatform),
			header.Language,
		)
	}
}

// checkSharedImageMetaPermission 校验共享镜像元数据修改权限
// 通过 IAM 服务确认用户是否具备修改能力
//
// 参数:
// - userID: 调用者用户 ID
// - ownerID: 镜像归属对象 ID
// - ownerType: 镜像归属对象类型
// - inManagementMode: 是否处于管理模式
// - logger: 日志记录器
// - scope: 日志使用的范围标识
//
// 返回值:
// - err: 权限不足或 IAM 调用失败时返回错误
//
// 处理流程:
// 1. 检查 IAM 客户端是否初始化
// 2. 调用 CanModifySharedImageMeta 校验权限
// 3. 根据结果记录日志并返回错误或通过
func (h *Service) checkSharedImageMetaPermission(
	userID int64,
	ownerID types.UUID,
	ownerType string,
	inManagementMode bool,
	logger *zap.SugaredLogger,
	scope string,
	lang string,
) error {
	if h.iamClient == nil {
		return localerrors.NewRPCError(
			codes.ImagePermissionDenied,
			i18n.T(
				lang,
				i18n.ImagePermissionDenied.ID,
			),
		)
	}

	ok, err := h.iamClient.CanModifySharedImageMeta(
		userID,
		ownerID,
		ownerType,
		inManagementMode,
		true,
	)
	if err != nil || !ok {
		logger.Errorf(
			"user %d cannot modify shared image meta in %s %s: %v",
			userID,
			scope,
			ownerID.String(),
			err,
		)
		return localerrors.NewRPCError(
			codes.ImagePermissionDenied,
			i18n.T(
				lang,
				i18n.ImagePermissionDenied.ID,
			),
		)
	}
	return nil
}

// buildImageLabels 将 protobuf 标签转换为模型标签
// 忽略空输入并保持顺序
//
// 参数:
// - pbLabels: protobuf 标签切片
//
// 返回值:
// - labels: 模型层标签切片
//
// 处理流程:
// 1. 初始化结果切片
// 2. 遍历输入追加键值对
// 3. 返回转换后的标签集合
func buildImageLabels(pbLabels []*proto.ImageLabel) []*models.ImageLabel {
	labels := make([]*models.ImageLabel, 0, len(pbLabels))
	for _, pbLabel := range pbLabels {
		labels = append(labels, &models.ImageLabel{
			Key:   pbLabel.Key,
			Value: pbLabel.Value,
		})
	}
	return labels
}

// infoWithTrace 输出附带 trace 信息的 Info 级日志
// 若上下文包含 trace ID 则自动补充到日志键值
//
// 参数:
// - ctx: 请求上下文
// - logger: 日志记录器
// - msg: 日志消息
// - keyValues: 日志键值对
//
// 返回值:
// - 无
//
// 处理流程:
// 1. 尝试从上下文提取 trace 信息
// 2. 若存在 trace ID 则追加到键值对中
// 3. 输出 Info 级别日志
func infoWithTrace(
	ctx context.Context,
	logger *zap.SugaredLogger,
	msg string,
	keyValues ...interface{},
) {
	if info, ok := trace.GetTraceInfo(ctx); ok && info.ID != "" {
		keyValues = append(keyValues, "trace_id", info.ID)
	}
	logger.Infow(msg, keyValues...)
}

// debugWithTrace 输出带 trace 信息的调试日志
// 若上下文存在 trace ID 则附加到日志键值
//
// 参数:
// - ctx: 请求上下文
// - logger: 日志记录器
// - msg: 日志消息
// - keyValues: 日志键值对
//
// 返回值:
// - 无
//
// 处理流程:
// 1. 从上下文读取 trace 信息
// 2. 若存在 trace ID 则追加到键值对
// 3. 输出调试级日志
func debugWithTrace(
	ctx context.Context,
	logger *zap.SugaredLogger,
	msg string,
	keyValues ...interface{},
) {
	if info, ok := trace.GetTraceInfo(ctx); ok && info.ID != "" {
		keyValues = append(keyValues, "trace_id", info.ID)
	}
	logger.Debugw(msg, keyValues...)
}

// prepareContext 解析请求头并初始化链路追踪
// 将请求头中的用户、组织、项目及追踪信息提取为快照
//
// 参数:
// - ctx: 原始请求上下文
// - header: protobuf Header，包含调用方上下文信息
//
// 返回值:
// - context.Context: 注入 trace 信息后的上下文
// - headerSnapshot: 解析后的头部关键字段
//
// 处理流程:
// 1. 从 header 提取用户、组织、项目与 trace ID
// 2. 将 trace 信息写入上下文以供后续日志使用
// 3. 返回新的上下文与头部快照
func (h *Service) prepareContext(
	ctx context.Context,
	header *pbcommon.Header,
) (context.Context, headerSnapshot) {
	userID, organizationID, projectID, traceID := types.GetHeaderInfo(header)
	lang := ""
	if header != nil && header.AcceptLanguage != "" {
		lang = header.AcceptLanguage
	}
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	return ctx, headerSnapshot{
		userID:         userID,
		organizationID: organizationID,
		projectID:      projectID,
		traceID:        traceID,
		Language:       lang,
	}
}

// isManagementMode 判断是否处于管理模式
// 管理模式用于放宽部分权限校验
//
// 参数:
// - header: protobuf Header，可能包含管理模式标记
//
// 返回值:
// - bool: true 表示管理模式，false 表示普通模式
//
// 处理流程:
// 1. 若 header 或上下文为空返回 false
// 2. 读取 InManagementMode 字段并返回
func isManagementMode(header *pbcommon.Header) bool {
	if header == nil || header.Context == nil {
		return false
	}
	return header.Context.InManagementMode
}

// ensureVisibility 校验用户是否具备镜像可见性
// 根据镜像归属类型调用 IAM 能力判断访问权限
//
// 参数:
// - ctx: 请求上下文，用于记录权限校验日志
// - image: 镜像模型实体
// - userID: 调用者用户 ID
// - inManagementMode: 是否处于管理模式
//
// 返回值:
// - error: 权限不足或校验失败时返回错误，成功时为 nil
//
// 处理流程:
// 1. 区分镜像归属类型
// 2. 针对用户镜像校验是否本人或可见权限
// 3. 针对共享镜像调用 IAM 校验可见性
// 4. 返回校验结果
func (h *Service) ensureVisibility(
	ctx context.Context,
	image *models.Image,
	userID int64,
	inManagementMode bool,
	lang string,
) error {
	switch image.OwnerType {
	case types.OwnerTypeUser:
		ownerID, _ := strconv.ParseInt(image.OwnerID, 10, 64)
		if ownerID == userID {
			return nil // 用户拥有该镜像，直接通过
		}
		ok, err := h.iamClient.CanViewUserImage(userID, *image.ProjectID, inManagementMode, false)
		if err != nil {
			return localerrors.NewRPCError(
				codes.ImageOperationFailed,
				i18n.TWithData(
					lang,
					i18n.ImageVisibilityCheckFailed.ID,
					map[string]interface{}{"err": err.Error()},
				),
			)
		}
		if !ok {
			return localerrors.NewRPCError(
				codes.ImagePermissionDenied,
				i18n.T(
					lang,
					i18n.ImagePermissionDenied.ID,
				),
			)
		}
	case types.OwnerTypeProject, types.OwnerTypeOrganization:
		ok, err := h.iamClient.CanViewSharedImage(
			userID,
			types.MustParseUUID(image.OwnerID),
			utils.ToProtoOwnerType(image.OwnerType),
			inManagementMode,
			false,
		)
		if err != nil {
			trace.GetLogger(ctx).Errorf("failed to check image visibility: %v", err)
			return localerrors.NewRPCError(
				codes.ImageOperationFailed,
				i18n.TWithData(
					lang,
					i18n.ImageVisibilityCheckFailed.ID,
					map[string]interface{}{"err": err.Error()},
				),
			)
		}
		if !ok {
			trace.GetLogger(ctx).
				Errorf("user %d is not allowed to view shared image %s", userID, image.ID.String())
			return localerrors.NewRPCError(
				codes.ImagePermissionDenied,
				i18n.T(
					lang,
					i18n.ImagePermissionDenied.ID,
				),
			)
		}
	default:
		// no visibility checks needed for remaining owner types
	}
	return nil
}

// ensureOwnership 校验用户是否拥有镜像所有权
// 仅在分享与更新元数据时调用
//
// 参数:
// - ctx: 请求上下文
// - userID: 调用者用户 ID
// - image: 镜像实体
//
// 返回值:
// - error: 权限不足或校验失败时返回错误，成功时为 nil
//
// 处理流程:
// 1. 判断镜像归属类型
// 2. 用户镜像要求调用者与拥有者一致
// 3. 项目或组织镜像要求调用者为对应管理员
// 4. 返回校验结果
func (h *Service) ensureOwnership(ctx context.Context, userID int64, image *models.Image, lang string) error {
	switch image.OwnerType {
	case types.OwnerTypeUser:
		ownerID, err := strconv.ParseInt(image.OwnerID, 10, 64)
		if err != nil || ownerID != userID {
			return localerrors.NewRPCError(
				codes.ImagePermissionDenied,
				i18n.T(
					lang,
					i18n.ImagePermissionDenied.ID,
				),
			)
		}
	case types.OwnerTypeProject:
		projectID := types.MustParseUUID(image.OwnerID)
		if err := h.ensureAdmin(ctx, userID, projectID, types.OwnerTypeProject, lang); err != nil {
			return err
		}
	case types.OwnerTypeOrganization:
		orgID := types.MustParseUUID(image.OwnerID)
		if err := h.ensureAdmin(ctx, userID, orgID, types.OwnerTypeOrganization, lang); err != nil {
			return err
		}
	default:
		// no ownership checks defined for additional owner types
	}

	return nil
}

// ensureAdmin 校验用户是否为指定范围管理员
// 用于确认调用者具备项目、组织或平台级别的管理权限
//
// 参数:
// - ctx: 请求上下文
// - userID: 调用者用户 ID
// - targetID: 权限范围的唯一标识
// - scope: 权限范围类型（project/organization/platform）
//
// 返回值:
// - error: 不具备管理员权限或 IAM 调用失败时返回错误，成功时为 nil
//
// 处理流程:
// 1. 根据 scope 调用 IAM Admin 校验接口
// 2. 根据返回值和错误判断是否具备管理员权限
// 3. 将结果以错误或 nil 的形式返回
func (h *Service) ensureAdmin(
	ctx context.Context,
	userID int64,
	targetID types.UUID,
	scope types.OwnerType,
	lang string,
) error {
	if h.iamClient == nil || targetID.IsEmpty() {
		return nil
	}

	var (
		ok  bool
		err error
	)

	scopeStr := utils.ToProtoOwnerType(scope)

	switch scope {
	case types.OwnerTypeProject:
		ok, err = h.iamClient.CanManageImage(userID, targetID, scopeStr)
	case types.OwnerTypeOrganization:
		ok, err = h.iamClient.CanManageImage(userID, targetID, scopeStr)
	case types.OwnerTypePlatform:
		ok, err = h.iamClient.CanManageImage(userID, targetID, scopeStr)
	default:
		trace.GetLogger(ctx).Errorf("unsupported admin scope %v", scope)
		return localerrors.NewRPCError(
			codes.ImagePermissionDenied,
			i18n.T(
				lang,
				i18n.ImagePermissionDenied.ID,
			),
		)
	}

	if !ok || err != nil {
		trace.GetLogger(ctx).Errorf(
			"user %d is not an admin of %s %s or IAM check failed: %v",
			userID,
			scopeStr,
			targetID,
			err,
		)
		return localerrors.NewRPCError(
			codes.ImagePermissionDenied,
			i18n.T(
				lang,
				i18n.ImagePermissionDenied.ID,
			),
		)
	}

	return nil
}

// ensureMembership 校验用户是否为项目或组织成员
// 该逻辑主要用于创建镜像时验证前置权限
//
// 参数:
// - ctx: 请求上下文
// - userID: 调用者用户 ID
// - targetID: 项目或组织的唯一标识
// - scope: 权限范围类型（project/organization）
// - inManagementMode: 是否处于管理模式
//
// 返回值:
// - error: 非成员或 IAM 调用失败时返回错误，成功时为 nil
//
// 处理流程:
// 1. 根据 scope 调用 IAM 的成员校验接口
// 2. 判断调用结果是否具备成员资格
// 3. 返回校验结果
func (h *Service) ensureMembership(
	ctx context.Context,
	userID int64,
	targetID types.UUID,
	scope types.OwnerType,
	inManagementMode bool,
	lang string,
) error {
	if h.iamClient == nil || targetID.IsEmpty() {
		return nil
	}

	var (
		ok  bool
		err error
	)

	scopeStr := utils.ToProtoOwnerType(scope)

	switch scope {
	case types.OwnerTypeProject:
		ok, err = h.iamClient.CanCreateImageInProject(userID, targetID, inManagementMode, true)
	case types.OwnerTypeOrganization:
		ok, err = h.iamClient.CanCreateImageInOrganization(userID, targetID, inManagementMode, true)
	default:
		trace.GetLogger(ctx).Errorf("unsupported membership scope %v", scope)
		return localerrors.NewRPCError(
			codes.ImagePermissionDenied,
			i18n.T(
				lang,
				i18n.ImagePermissionDenied.ID,
			),
		)
	}

	if !ok || err != nil {
		trace.GetLogger(ctx).Errorf(
			"user %d is not a member of %s %s or IAM check failed: %v",
			userID,
			scopeStr,
			targetID,
			err,
		)
		return localerrors.NewRPCError(
			codes.ImagePermissionDenied,
			i18n.T(
				lang,
				i18n.ImagePermissionDenied.ID,
			),
		)
	}

	return nil
}

// ensureSharePermission 校验用户是否具备分享镜像的权限
// 根据目标归属范围调用 IAM 校验接口
//
// 参数:
// - ctx: 请求上下文
// - userID: 调用者用户 ID
// - ownerID: 分享目标的唯一标识
// - ownerType: 分享目标类型（project/organization/platform）
// - inManagementMode: 是否处于管理模式
//
// 返回值:
// - error: 权限不足或参数非法时返回错误，成功时为 nil
//
// 处理流程:
// 1. 验证 ownerType 合法性并解析目标 ID
// 2. 调用 IAM 的分享权限接口进行校验
// 3. 返回校验结果
//
//nolint:unparam // keep failOnNonActive for future use
func (h *Service) ensureSharePermission(
	ctx context.Context,
	userID int64,
	ownerID string,
	ownerType string,
	inManagementMode bool,
	failOnNonActive bool,
	lang string,
) error {
	if h.iamClient == nil {
		return nil
	}
	var (
		targetID types.UUID
		err      error
	)

	ownerTypeEnum, ok := utils.ParseProtoOwnerType(ownerType)
	if !ok {
		trace.GetLogger(ctx).Errorf("unsupported owner type %q for share permission", ownerType)
		return localerrors.NewRPCError(
			codes.ImagePermissionDenied,
			i18n.T(
				lang,
				i18n.ImagePermissionDenied.ID,
			),
		)
	}

	ownerTypeStr := utils.ToProtoOwnerType(ownerTypeEnum)

	switch ownerTypeEnum {
	case types.OwnerTypeUser:
		return localerrors.NewRPCError(
			codes.InvalidArguments,
			i18n.T(lang, i18n.ImageShareCannotToUser.ID),
		)
	case types.OwnerTypeProject, types.OwnerTypeOrganization:
		targetID, err = types.ParseUUID(ownerID)
		if err != nil {
			trace.GetLogger(ctx).Errorf(
				"invalid owner id %q for owner type %s: %v",
				ownerID,
				ownerTypeStr,
				err,
			)
			return localerrors.NewRPCError(codes.InvalidArguments, i18n.T(lang, i18n.ImageInvalidOwnerID.ID))
		}
	case types.OwnerTypePlatform:
		return nil // 平台镜像无需分享权限校验
	default:
		trace.GetLogger(ctx).Errorf("unsupported owner type %v for share permission", ownerTypeEnum)
		return localerrors.NewRPCError(
			codes.ImagePermissionDenied,
			i18n.T(
				lang,
				i18n.ImagePermissionDenied.ID,
			),
		)
	}

	if ok, err := h.iamClient.CanShareImage(userID, targetID, ownerTypeStr, inManagementMode, failOnNonActive); err != nil {
		trace.GetLogger(ctx).Errorf(
			"failed to check share permission for user %d on %s %s: %v",
			userID,
			ownerTypeStr,
			ownerID,
			err,
		)
		return localerrors.NewRPCError(
			codes.ImagePermissionDenied,
			i18n.T(
				lang,
				i18n.ImagePermissionDenied.ID,
			),
		)
	} else if !ok {
		trace.GetLogger(ctx).Warnf(
			"user %d does not have share permission on %s %s",
			userID,
			ownerTypeStr,
			ownerID,
		)
		return localerrors.NewRPCError(codes.ImagePermissionDenied, i18n.T(lang, i18n.ImagePermissionDenied.ID))
	}
	return nil
}

// ensureDeletePermission 校验用户是否具备删除镜像的权限
// 根据镜像归属类型分支判断
//
// 参数:
// - ctx: 请求上下文
// - userID: 调用者用户 ID
// - image: 待删除的镜像实体
// - inManagementMode: 是否处于管理模式
//
// 返回值:
// - error: 权限不足时返回错误，成功时为 nil
//
// 处理流程:
// 1. 若为用户镜像要求拥有者等于调用者
// 2. 若为共享镜像调用 ensureDeleteSharedImagePermission
// 3. 返回校验结果
func (h *Service) ensureDeletePermission(
	ctx context.Context,
	userID int64,
	image *models.Image,
	inManagementMode bool,
	lang string,
) error {
	logger := trace.GetLogger(ctx)

	switch image.OwnerType {
	case types.OwnerTypeUser:
		ownerID, err := strconv.ParseInt(image.OwnerID, 10, 64)
		if err == nil && ownerID == userID {
			return nil
		}

		if inManagementMode && image.ProjectID != nil && !image.ProjectID.IsEmpty() {
			if adminErr := h.ensureAdmin(ctx, userID, *image.ProjectID, types.OwnerTypeProject, lang); adminErr == nil {
				return nil
			}
		}

		logger.Warnf(
			"delete permission denied for image %s: owner %s, requester %d",
			image.ID.String(),
			image.OwnerID,
			userID,
		)
		return localerrors.NewRPCError(codes.ImagePermissionDenied, i18n.T(lang, i18n.ImagePermissionDenied.ID))
	case types.OwnerTypeProject:
		return h.ensureDeleteSharedImagePermission(
			ctx,
			userID,
			image.OwnerID,
			types.OwnerTypeProject,
			inManagementMode,
			lang,
		)
	case types.OwnerTypeOrganization:
		return h.ensureDeleteSharedImagePermission(
			ctx,
			userID,
			image.OwnerID,
			types.OwnerTypeOrganization,
			inManagementMode,
			lang,
		)
	case types.OwnerTypePlatform:
		return h.ensureDeleteSharedImagePermission(
			ctx,
			userID,
			api.GetPlatformID().String(),
			types.OwnerTypePlatform,
			inManagementMode,
			lang,
		)
	default:
		logger.Errorf("unsupported owner type %v for image %s", image.OwnerType, image.ID)
		return localerrors.NewRPCError(codes.ImagePermissionDenied, i18n.T(lang, i18n.ImagePermissionDenied.ID))
	}
}

// ensureDeleteSharedImagePermission 校验共享镜像删除权限
// 针对项目、组织或平台范围的镜像执行 IAM 权限判断
//
// 参数:
// - ctx: 请求上下文
// - userID: 调用者用户 ID
// - ownerID: 镜像所属单位 ID
// - ownerType: 镜像所属单位类型
// - inManagementMode: 是否处于管理模式
//
// 返回值:
// - error: 权限不足或 IAM 调用失败时返回错误，成功时为 nil
//
// 处理流程:
// 1. 解析目标 ID（平台镜像使用平台 ID）
// 2. 调用 IAM 的删除共享镜像权限接口
// 3. 根据返回结果决定是否通过
func (h *Service) ensureDeleteSharedImagePermission(
	ctx context.Context,
	userID int64,
	ownerID string,
	ownerType types.OwnerType,
	inManagementMode bool,
	lang string,
) error {
	if h.iamClient == nil {
		return localerrors.NewRPCError(codes.ImagePermissionDenied, i18n.T(lang, i18n.ImagePermissionDenied.ID))
	}

	var (
		targetID types.UUID
		err      error
	)

	ownerTypeStr := utils.ToProtoOwnerType(ownerType)

	if ownerType == types.OwnerTypePlatform {
		targetID = api.GetPlatformID()
	} else {
		targetID, err = types.ParseUUID(ownerID)
		if err != nil {
			trace.GetLogger(ctx).Errorf(
				"invalid owner id %q for owner type %s when deleting image: %v",
				ownerID,
				ownerTypeStr,
				err,
			)
			return localerrors.NewRPCError(codes.ImagePermissionDenied, i18n.T(lang, i18n.ImagePermissionDenied.ID))
		}
	}

	ok, permErr := h.iamClient.CanDeleteSharedImage(
		userID,
		targetID,
		ownerTypeStr,
		inManagementMode,
		false,
	)
	if permErr != nil || !ok {
		trace.GetLogger(ctx).Errorf(
			"user %d cannot delete shared image in %s %s: %v",
			userID,
			ownerTypeStr,
			ownerID,
			permErr,
		)
		return localerrors.NewRPCError(codes.ImagePermissionDenied, i18n.T(lang, i18n.ImagePermissionDenied.ID))
	}

	return nil
}

// buildCreateImageRequest 将 RPC 请求转换为内部创建请求
// 生成 internal service 所需的字段集合
//
// 参数:
// - req: CreateImage 请求体
// - userID: 调用者用户 ID
// - organizationID: 调用者关联的组织 ID
// - projectID: 调用者关联的项目 ID
//
// 返回值:
// - *internalservice.CreateImageRequest: 内部创建镜像所需的输入
//
// 处理流程:
// 1. 复制 RPC 请求中的名称、标签等基础信息
// 2. 填充拥有者与创建者字段
// 3. 返回内部请求对象
func buildCreateImageRequest(
	req *proto.CreateImageRequest,
	userID int64,
	organizationID types.UUID,
	projectID types.UUID,
	imageID types.UUID,
	sizeBytes int64,
) *internalservice.CreateImageRequest {
	return &internalservice.CreateImageRequest{
		ImageID:        imageID,
		Name:           req.Name,
		Tag:            req.Tag,
		From:           req.From,
		UsedFor:        req.UsedFor,
		Description:    req.Description,
		Labels:         convertProtoLabels(req.Labels),
		SourceType:     utils.ToModelSourceType(req.SourceType),
		CreatorID:      userID,
		OwnerID:        strconv.FormatInt(userID, 10),
		OwnerType:      types.OwnerTypeUser,
		ProjectID:      projectID,
		OrganizationID: organizationID,
		ClusterID:      types.UUID{},
		Size:           sizeBytes,
		ExcludePaths:   req.ExcludePaths,
	}
}

// convertProtoLabels 将 protobuf 标签转换为模型标签
// 用于在内部服务中使用统一的数据结构
//
// 参数:
// - labels: protobuf 标签列表
//
// 返回值:
// - []*models.ImageLabel: 模型层标签切片
//
// 处理流程:
// 1. 遍历输入标签并跳过空值
// 2. 构建模型层标签结构体
// 3. 返回转换后的列表
func convertProtoLabels(labels []*proto.ImageLabel) []*models.ImageLabel {
	if len(labels) == 0 {
		return nil
	}
	converted := make([]*models.ImageLabel, 0, len(labels))
	for _, label := range labels {
		if label == nil {
			continue
		}
		converted = append(converted, &models.ImageLabel{Key: label.Key, Value: label.Value})
	}
	return converted
}

// publishImportMessage 发布镜像导入 MQ 消息
// 通知后台 worker 执行镜像导入流程
//
// 参数:
// - ctx: 请求上下文，用于日志记录
// - image: 新创建的镜像实体
// - operationID: 对应的操作 ID
// - traceID: 链路追踪 ID
//
// 返回值:
// - error: 发送 MQ 消息失败时返回错误
//
// 处理流程:
// 1. 生成内部 FQIN 与消息载荷
// 2. 将载荷序列化为 JSON
// 3. 通过 MQ Client 发送消息
func (h *Service) publishImportMessage(
	ctx context.Context,
	image *models.Image,
	operationID string,
	traceID string,
) error {
	logger := trace.GetLogger(ctx)
	infoWithTrace(
		ctx,
		logger,
		"publish import message",
		"image_id", image.ID.String(),
		"operation_id", operationID,
	)
	internalFqin := utils.GenerateFQIN(
		image.Type,
		utils.GenerateRepoName(image.OwnerType, image.OwnerID, image.Name, image.Tag),
		&config.GetConfig().Image,
	)
	payload := map[string]interface{}{
		"image_id":       image.ID.String(),
		"operation_id":   operationID,
		"internal_fqin":  internalFqin,
		"external_fqin":  image.SourceFrom,
		"operation_type": "import",
		"trace_id":       traceID,
	}
	message, err := json.Marshal(payload)
	if err != nil {
		logger.Errorf("failed to marshal import message: %v", err)
		return err
	}
	if err := utils.SendMessage(h.mqClient, message); err != nil {
		logger.Errorf("failed to send message to mq: %v", err)
		return err
	}
	return nil
}

// enqueueImportMessage 给刚注册成功的空导入镜像模型生成具体搬运任务入列动作
//
// 参数:
// - ctx: 执行上下流
// - image: 在系统表中刚落库的记录（状态为 importing）
// - referenceOrID: 对向导入的 FQIN 或原始位置凭据
// - lang: 地区代码
//
// 返回值:
// - string: Import 操作生成的排单任务 ID
// - error: 当动作或消息落地不可达
//
// 处理流程:
// 1. 让持久层绑定此导入任务记录
// 2. 推送携带该命令操作参数至系统消息主干
func (h *Service) enqueueImportMessage(
	header headerSnapshot,
	image *models.Image,
	operationID string,
	traceID string,
) {
	retryKey := fmt.Sprintf("image-import-%s", image.ID.String())
	userID := header.userID

	retryhandler.AddReq(retryhandler.Apply(func() error {
		retryCtx := trace.SetTraceInfo(context.Background(), traceID, userID)
		err := h.publishImportMessage(retryCtx, image, operationID, traceID)
		if err != nil {
			trace.GetLogger(retryCtx).Errorf(
				"failed to publish import message for image %s: %v",
				image.ID.String(),
				err,
			)
		}
		return err
	},
		retryhandler.Attempts(0),
		retryhandler.Type(retryhandler.ImageMQRetryType),
		retryhandler.Key(retryKey),
	))
}

// resolvePaging 根据分页请求计算页大小与偏移量
// 缺省情况下返回默认分页参数
//
// 参数:
// - paging: 分页请求体，可能为空
//
// 返回值:
// - limit: 每页数量
// - page: 当前页码
// - offset: 数据库查询偏移量
//
// 处理流程:
// 1. 设置默认分页值
// 2. 若请求提供合法值则覆盖默认值
// 3. 计算 offset 并返回
func resolvePaging(paging *pbcommon.PagingRequest) (limit int32, page int32, offset int) {
	limit = 20
	page = 1
	if paging != nil {
		if paging.PageSize > 0 {
			limit = paging.PageSize
		}
		if paging.Page > 0 {
			page = paging.Page
		}
	}
	offset = int((page - 1) * limit)
	return limit, page, offset
}

// buildImageFilterFromRequest 根据请求构建镜像过滤条件
// 将 RPC 字段映射到存储层过滤器
//
// 参数:
// - req: ListImages 请求体
//
// 返回值:
// - *repositories.ImageFilter: 填充好的过滤器
//
// 处理流程:
// 1. 映射基本字段（名称、类型、来源等）
// 2. 转换标签筛选条件
// 3. 返回过滤器结果
func buildImageFilterFromRequest(req *proto.ListImagesRequest) *repositories.ImageFilter {
	filter := &repositories.ImageFilter{}
	if req.Name != "" {
		filter.Name = req.Name
	}
	if req.From != "" {
		filter.From = req.From
	}
	if imageTypes := toModelImageTypes(req.Type); len(imageTypes) > 0 {
		filter.Types = imageTypes
	}
	if sourceTypes := toModelSourceTypes(req.SourceType); len(sourceTypes) > 0 {
		filter.SourceTypes = sourceTypes
	}
	if usedFor, ok := toModelUsedFor(req.UsedFor); ok {
		filter.UsedFor = usedFor
	}
	if statuses := toModelStatuses(req.Status); len(statuses) > 0 {
		filter.Statuses = statuses
	}
	filter.LabelKeys = toLabelKeys(req.LabelKeys)
	filter.LabelExact = toLabelExact(req.LabelExact)
	if ownerTypes := toModelOwnerTypes(req.OwnerType); len(ownerTypes) > 0 {
		filter.OwnerTypes = ownerTypes
	}
	// 复用 paging.sort 和 paging.order
	if req.Paging != nil {
		// sort 字段：直接使用，repository 层会做白名单验证
		if req.Paging.GetSort() != "" {
			filter.SortBy = repositories.SortField(req.Paging.GetSort())
		}
		// order 字段：直接使用 types 常量，repository 层会做验证
		if req.Paging.GetOrder() != "" {
			filter.SortOrder = repositories.SortOrder(req.Paging.GetOrder())
		}
	}
	return filter
}

// toModelImageTypes 将镜像类型字符串转换为模型枚举切片
//
// 参数:
// - typeStrings: 请求中的镜像类型字符串列表
//
// 返回值:
// - []models.ImageType: 转换后的镜像类型枚举切片，输入为空时返回 nil
//
// 处理流程:
// 1. 判空直接返回
// 2. 遍历输入并调用工具方法完成转换
// 3. 返回转换结果
func toModelImageTypes(typeStrings []string) []models.ImageType {
	if len(typeStrings) == 0 {
		return nil
	}
	result := make([]models.ImageType, 0, len(typeStrings))
	for _, t := range typeStrings {
		result = append(result, utils.ToModelImageType(t))
	}
	return result
}

// toModelSourceTypes 将来源类型字符串转换为模型枚举切片
//
// 参数:
// - sourceTypeStrings: 请求中的镜像来源字符串列表
//
// 返回值:
// - []models.SourceType: 转换后的来源类型枚举切片，输入为空时返回 nil
//
// 处理流程:
// 1. 判空直接返回
// 2. 遍历输入并映射到模型层枚举
// 3. 返回转换结果
func toModelSourceTypes(sourceTypeStrings []string) []models.SourceType {
	if len(sourceTypeStrings) == 0 {
		return nil
	}
	result := make([]models.SourceType, 0, len(sourceTypeStrings))
	for _, st := range sourceTypeStrings {
		result = append(result, utils.ToModelSourceType(st))
	}
	return result
}

// toModelUsedFor 将用途字符串集合转换为 Bit16 掩码
//
// 参数:
// - usedFor: 请求中的用途字符串切片
//
// 返回值:
// - models.Bit16: 转换后的用途位掩码
// - bool: 标识是否存在有效输入，输入为空时为 false
//
// 处理流程:
// 1. 判空返回默认值
// 2. 调用工具函数生成用途掩码
// 3. 返回掩码与标识位
func toModelUsedFor(usedFor []string) (models.Bit16, bool) {
	if len(usedFor) == 0 {
		return 0, false
	}
	return utils.ToModelUsedFor(usedFor), true
}

// toModelStatuses 将状态字符串转换为模型枚举切片
//
// 参数:
// - statusStrings: 请求中的状态字符串列表
//
// 返回值:
// - []models.Status: 转换后的状态枚举切片，输入为空时返回 nil
//
// 处理流程:
// 1. 判空直接返回
// 2. 遍历输入并调用工具方法完成转换
// 3. 返回转换结果
func toModelStatuses(statusStrings []string) []models.Status {
	if len(statusStrings) == 0 {
		return nil
	}
	result := make([]models.Status, 0, len(statusStrings))
	for _, st := range statusStrings {
		result = append(result, utils.ToModelStatus(st))
	}
	return result
}

// toLabelKeys 过滤并返回有效的标签键集合
//
// 参数:
// - keys: 请求中的标签键列表
//
// 返回值:
// - []string: 清洗后的标签键切片，输入为空或无有效键时返回 nil
//
// 处理流程:
// 1. 判空直接返回
// 2. 遍历输入并跳过空字符串
// 3. 返回过滤后的结果
func toLabelKeys(keys []string) []string {
	if len(keys) == 0 {
		return nil
	}
	cleaned := make([]string, 0, len(keys))
	for _, key := range keys {
		if key == "" {
			continue
		}
		cleaned = append(cleaned, key)
	}
	if len(cleaned) == 0 {
		return nil
	}
	return cleaned
}

// toLabelExact 过滤并返回有效的标签精确匹配条件
//
// 参数:
// - exact: 请求中的标签精确匹配键值对
//
// 返回值:
// - map[string]string: 清洗后的键值映射，输入为空或无有效键时返回 nil
//
// 处理流程:
// 1. 判空直接返回
// 2. 遍历输入并跳过空键
// 3. 返回过滤后的映射
func toLabelExact(exact map[string]string) map[string]string {
	if len(exact) == 0 {
		return nil
	}
	cleaned := make(map[string]string, len(exact))
	for key, value := range exact {
		if key == "" {
			continue
		}
		cleaned[key] = value
	}
	if len(cleaned) == 0 {
		return nil
	}
	return cleaned
}

// toModelOwnerTypes 将拥有者类型字符串转换为模型枚举切片
//
// 参数:
// - ownerTypeStrings: 请求中的拥有者类型字符串列表
//
// 返回值:
// - []types.OwnerType: 转换后的拥有者类型枚举切片，输入为空时返回 nil
//
// 处理流程:
// 1. 判空直接返回
// 2. 遍历输入并转为模型枚举
// 3. 返回转换结果
func toModelOwnerTypes(ownerTypeStrings []string) []types.OwnerType {
	if len(ownerTypeStrings) == 0 {
		return nil
	}
	result := make([]types.OwnerType, 0, len(ownerTypeStrings))
	for _, ownerTypeStr := range ownerTypeStrings {
		result = append(result, utils.ToModelOwnerType(ownerTypeStr))
	}
	return result
}

// applyListModeFilters 根据查询模式调整过滤条件
// 支持用户、管理员与控制台三种模式
//
// 参数:
// - filter: 已初始化的镜像过滤器
// - mode: 查询模式标识
// - userID: 调用者用户 ID
// - projectID: 调用者所属项目 ID
// - organizationID: 调用者所属组织 ID
// - inManagementMode: 是否处于管理模式
// - orgUnitIDNameMap: 调用者可访问的组织单元映射
//
// 返回值:
// - error: 参数非法或模式不支持时返回错误，成功时为 nil
//
// 处理流程:
// 1. 根据 mode 区分控制台、管理员或用户视角
// 2. 按视角填充 OwnerTypes、OwnerIDs 及 ID 过滤条件
// 3. 返回过滤器调整结果
func (h *Service) applyListModeFilters(
	ctx context.Context,
	filter *repositories.ImageFilter,
	mode string,
	userID int64,
	projectID types.UUID,
	organizationID types.UUID,
	inManagementMode bool,
	orgUnitIDNameMap map[string]string,
	adminScope projectInternalAPI.AdminScope,
	lang string,
) error {
	requestedOwnerTypes := append([]types.OwnerType(nil), filter.OwnerTypes...)
	filter.OwnerTypes = nil
	filter.AdminScope = nil
	ownerTypesAllowed := func(allowed []types.OwnerType) {
		if len(requestedOwnerTypes) > 0 {
			filter.OwnerTypes = intersectOwnerTypes(requestedOwnerTypes, allowed)
			if len(filter.OwnerTypes) == 0 && len(allowed) > 0 {
				filter.EmptyResultNoSQL = true
			}
		} else {
			filter.OwnerTypes = allowed
		}
	}

	switch mode {
	case types.ListModeConsole:
		return h.applyConsoleModeFilters(
			ctx,
			filter,
			userID,
			projectID,
			organizationID,
			inManagementMode,
			orgUnitIDNameMap,
			ownerTypesAllowed,
			lang,
		)
	case types.ListModeAdmin:
		return h.applyAdminModeFilters(ctx, filter, projectID, organizationID, userID, adminScope, ownerTypesAllowed)
	default:
		return h.applyUserModeFilters(
			ctx,
			filter,
			userID,
			projectID,
			organizationID,
			inManagementMode,
			requestedOwnerTypes,
			lang,
		)
	}
}

// applyConsoleModeFilters 给 Console 中台类列表请求赋与适当的作用域硬束缚
//
// 参数:
// - header: 基本头部携带的信息
// - req: 传递来的需要增加控制的结构筛选参数
// - filter: 根据参数被推敲出来预备丢给 DB 的过滤组件
//
// 返回值:
// - error: 包含越界访问异常等信息
//
// 处理流程:
// 1. 校对与填补所请求机构、工程是否落在请求者可获取下
// 2. 按控制台特性（展示特定公开型镜像或平台级）增补进过滤件
func (h *Service) applyConsoleModeFilters(
	ctx context.Context,
	filter *repositories.ImageFilter,
	userID int64,
	projectID types.UUID,
	organizationID types.UUID,
	inManagementMode bool,
	orgUnitIDNameMap map[string]string,
	ownerTypesAllowed func([]types.OwnerType),
	lang string,
) error {
	switch {
	case !projectID.IsEmpty():
		warnMsg := fmt.Sprintf(
			"skip list images in project %s: user lacks ViewSharedImage in console mode",
			projectID.String(),
		)
		if err := h.ensureProjectViewPermission(ctx, filter, userID, projectID, inManagementMode, warnMsg, lang); err != nil {
			return err
		}
		if filter.EmptyResultNoSQL {
			return nil
		}
		ownerTypesAllowed([]types.OwnerType{types.OwnerTypeUser, types.OwnerTypeProject})
		filter.ProjectIDs = []types.UUID{projectID}
		filter.OwnerIDs = []string{strconv.FormatInt(userID, 10), projectID.String()}
	case !organizationID.IsEmpty():
		warnMsg := fmt.Sprintf(
			"skip list images in organization %s: user lacks ViewSharedImage in console mode",
			organizationID.String(),
		)
		if err := h.ensureOrganizationViewPermission(ctx, filter, userID, organizationID, inManagementMode, warnMsg, lang); err != nil {
			return err
		}
		if filter.EmptyResultNoSQL {
			return nil
		}
		ownerTypesAllowed([]types.OwnerType{
			types.OwnerTypeUser,
			types.OwnerTypeProject,
			types.OwnerTypeOrganization,
		})
		filter.OwnerIDs = []string{strconv.FormatInt(userID, 10)}
		for id := range orgUnitIDNameMap {
			filter.OwnerIDs = append(filter.OwnerIDs, id)
		}
		filter.OwnerIDs = append(filter.OwnerIDs, organizationID.String())
		filter.OrganizationID = organizationID
	default:
		ownerTypesAllowed([]types.OwnerType{
			types.OwnerTypeUser,
			types.OwnerTypeProject,
			types.OwnerTypeOrganization,
			types.OwnerTypePlatform,
		})
		filter.OwnerIDs = []string{strconv.FormatInt(userID, 10)}
		for id := range orgUnitIDNameMap {
			filter.OwnerIDs = append(filter.OwnerIDs, id)
		}
		filter.OwnerIDs = append(filter.OwnerIDs, api.GetPlatformID().String())
	}
	return nil
}

// applyUserModeFilters 定制常规类角色请求自己及组织下私域公开镜像的数据过滤集合
//
// 参数:
// - header: 请求者上下文身份
// - req: 需要的资源拉取要求
// - filter: 目前过滤容器状态
//
// 返回值:
// - error: 包含受保护资料区鉴权问题
//
// 处理流程:
// 1. 判断其要求的组、团队范围，鉴权有效可见性并施加到条件
// 2. 加设强制返回归属与本身份下或是平台分享的限制组
func (h *Service) applyUserModeFilters(
	ctx context.Context,
	filter *repositories.ImageFilter,
	userID int64,
	projectID types.UUID,
	organizationID types.UUID,
	inManagementMode bool,
	requestedOwnerTypes []types.OwnerType,
	lang string,
) error {
	if projectID.IsEmpty() || organizationID.IsEmpty() {
		return localerrors.NewRPCError(
			codes.InvalidArguments,
			i18n.T(lang, i18n.ImageProjectOrgRequired.ID),
		)
	}

	warnMsg := fmt.Sprintf(
		"skip list images in project %s: user lacks ViewSharedImage",
		projectID.String(),
	)
	if err := h.ensureProjectViewPermission(ctx, filter, userID, projectID, inManagementMode, warnMsg, lang); err != nil {
		return err
	}
	if filter.EmptyResultNoSQL {
		return nil
	}

	filter.ProjectIDs = append(filter.ProjectIDs, projectID)
	filter.OwnerIDs = append(
		filter.OwnerIDs,
		strconv.FormatInt(userID, 10),
		projectID.String(),
		organizationID.String(),
		api.GetPlatformID().String(),
	)
	if len(requestedOwnerTypes) > 0 {
		filter.OwnerTypes = requestedOwnerTypes
	}
	return nil
}

// ensureProjectViewPermission 防御性卡口，判断会话主身对指定组内可否具有读取数据列权限
//
// 参数:
// - header: 承载该操作用户与归属权限配置
// - targetProjectID: 他要视察之项目 ID
//
// 返回值:
// - error: 未经允许访问返回相关禁语错误
//
// 处理流程:
// 1. 基于 IAM 组件探测对方针对指定 Target 是否持有列出查阅关联操作权力
// 2. 返回拦截或通过许可
func (h *Service) ensureProjectViewPermission(
	ctx context.Context,
	filter *repositories.ImageFilter,
	userID int64,
	projectID types.UUID,
	inManagementMode bool,
	warnMessage string,
	lang string,
) error {
	if h.iamClient == nil {
		return nil
	}

	hasPermission, err := h.iamClient.CanViewSharedImage(
		userID,
		projectID,
		types.ProjectLevel,
		inManagementMode,
		false,
	)
	if err != nil {
		trace.GetLogger(ctx).Errorf(
			"failed to verify ViewSharedImage permission for project %s: %v",
			projectID.String(),
			err,
		)
		return localerrors.NewRPCError(
			codes.ImageOperationFailed,
			i18n.TWithData(
				lang,
				i18n.ImageOperationFailed.ID,
				map[string]interface{}{"err": err.Error()},
			),
		)
	}
	if !hasPermission {
		trace.GetLogger(ctx).Warnf("%s", warnMessage)
		filter.EmptyResultNoSQL = true
	}
	return nil
}

// ensureOrganizationViewPermission 保障机构界域查询受限于具备资质的群体成员或管理员
//
// 参数:
// - header: 认证解析获得的基态
// - targetOrganizationID: 要刺探查询的组机构
//
// 返回值:
// - error: 当无查询权力会返回无权限警告
//
// 处理流程:
// 1. 通过 IAM 服务客户端检验查看机构的合法职能凭证
// 2. 将最终放行或截断信息传递返回
func (h *Service) ensureOrganizationViewPermission(
	ctx context.Context,
	filter *repositories.ImageFilter,
	userID int64,
	organizationID types.UUID,
	inManagementMode bool,
	warnMessage string,
	lang string,
) error {
	if h.iamClient == nil {
		return nil
	}

	hasPermission, err := h.iamClient.CanViewSharedImage(
		userID,
		organizationID,
		types.OrganizationLevel,
		inManagementMode,
		false,
	)
	if err != nil {
		trace.GetLogger(ctx).Errorf(
			"failed to verify ViewSharedImage permission for organization %s: %v",
			organizationID.String(),
			err,
		)
		return localerrors.NewRPCError(
			codes.ImageOperationFailed,
			i18n.TWithData(
				lang,
				i18n.ImageOperationFailed.ID,
				map[string]interface{}{"err": err.Error()},
			),
		)
	}
	if !hasPermission {
		trace.GetLogger(ctx).Warnf("%s", warnMessage)
		filter.EmptyResultNoSQL = true
	}
	return nil
}

// applyAdminModeFilters 应用管理员模式下的镜像过滤逻辑
// 根据项目、组织与平台管理员权限拼接可见范围
//
// 参数:
// - ctx: 请求上下文，用于记录调试日志
// - filter: 镜像过滤器，写入管理员范围条件
// - projectID: Header 中的项目 ID
// - organizationID: Header 中的组织 ID
// - userID: 管理员用户 ID
// - adminScope: 管理员可见范围信息
// - ownerTypesAllowed: 设置允许的 OwnerType 回调
//
// 返回值:
// - error: 范围校验失败时返回错误
//
// 处理流程:
// 1. 若指定项目则校验权限并限定项目镜像
// 2. 若指定组织则校验权限并合并组织与项目镜像
// 3. 平台无上下文时需平台管理员方可查看
// 4. 汇总平台范围的项目、组织及平台镜像
func (h *Service) applyAdminModeFilters(
	ctx context.Context,
	filter *repositories.ImageFilter,
	projectID types.UUID,
	organizationID types.UUID,
	userID int64,
	adminScope projectInternalAPI.AdminScope,
	ownerTypesAllowed func([]types.OwnerType),
) error {
	logger := trace.GetLogger(ctx)

	if !projectID.IsEmpty() {
		if adminScope == nil || !adminScope.HasProject(projectID) {
			logger.Debugf("skip list images in project %s: user lacks admin permission", projectID.String())
			filter.EmptyResultNoSQL = true
			return nil
		}
		ownerTypesAllowed([]types.OwnerType{types.OwnerTypeUser, types.OwnerTypeProject})
		filter.AdminScope = &repositories.AdminScopeFilter{
			ProjectIDs: []types.UUID{projectID},
		}
		return nil
	}

	if !organizationID.IsEmpty() {
		if adminScope == nil {
			logger.Warnf("skip list images in organization %s: adminScope is nil", organizationID.String())
			filter.EmptyResultNoSQL = true
			return nil
		}
		ownerTypesAllowed([]types.OwnerType{
			types.OwnerTypeUser,
			types.OwnerTypeProject,
			types.OwnerTypeOrganization,
		})
		adminFilter := &repositories.AdminScopeFilter{
			OrganizationIDs: []types.UUID{organizationID},
		}
		if projects := adminScope.ProjectsForOrg(organizationID); len(projects) > 0 {
			adminFilter.ProjectIDs = append(adminFilter.ProjectIDs, projects...)
		}
		filter.AdminScope = adminFilter
		return nil
	}

	isGlobalAdmin := false
	if h.iamClient != nil && userID > 0 {
		isGlobalAdmin = h.iamClient.IsGlobalAdmin(userID)
	}

	if !isGlobalAdmin { // 不是平台管理员，不能管理平台镜像
		logger.Debugf("skip list platform images: user lacks platform admin permission")
		ownerTypesAllowed([]types.OwnerType{
			types.OwnerTypeUser,
			types.OwnerTypeProject,
			types.OwnerTypeOrganization,
		})
	} else {
		ownerTypesAllowed([]types.OwnerType{
			types.OwnerTypeUser,
			types.OwnerTypeProject,
			types.OwnerTypeOrganization,
			types.OwnerTypePlatform,
		})
	}

	adminFilter := &repositories.AdminScopeFilter{IncludePlatform: true}
	if adminScope != nil {
		if orgIDs := adminScope.OrganizationIDs(); len(orgIDs) > 0 {
			adminFilter.OrganizationIDs = append(adminFilter.OrganizationIDs, orgIDs...)
		}
		if projectIDs := adminScope.ProjectIDs(); len(projectIDs) > 0 {
			adminFilter.ProjectIDs = append(adminFilter.ProjectIDs, projectIDs...)
		}
	}
	filter.AdminScope = adminFilter
	return nil
}

// intersectOwnerTypes 取出请求包含的所有者类型与容许上限的数学交集用于缩小检索层宽
//
// 参数:
// - requested: 用户自发过滤想查看类型群
// - allowed: 系统依据用户等阶开放出的极限种类群
//
// 返回值:
// - []types.OwnerType: 二者的真实汇集相交部位群内数组
//
// 处理流程:
// 1. 将允许层转换为集合去重判断字典
// 2. 测试所有请求体，落在字典即加合送返
func intersectOwnerTypes(requested, allowed []types.OwnerType) []types.OwnerType {
	if len(requested) == 0 {
		return nil
	}
	if len(allowed) == 0 {
		return append([]types.OwnerType(nil), requested...)
	}
	allowedSet := make(map[types.OwnerType]struct{}, len(allowed))
	for _, ot := range allowed {
		allowedSet[ot] = struct{}{}
	}
	result := make([]types.OwnerType, 0, len(requested))
	for _, ot := range requested {
		if _, ok := allowedSet[ot]; ok {
			result = append(result, ot)
		}
	}
	return result
}

// fetchUserDisplayNames 批量获取相关用户的展示名称
// 通过 IAM 客户端减少重复调用
//
// 参数:
// - images: 镜像实体列表，用于收集相关用户 ID
//
// 返回值:
// - map[int64]string: 用户 ID 到展示名的映射
// - error: IAM 查询失败时返回错误，成功时为 nil
//
// 处理流程:
// 1. 收集镜像创建者与拥有者的用户 ID
// 2. 调用 IAM 客户端获取展示名
// 3. 返回结果映射
func (h *Service) fetchUserDisplayNames(images []*models.Image) (map[int64]string, error) {
	if h.iamClient == nil || len(images) == 0 {
		return nil, nil
	}

	userIDs := collectImageUserIDs(images)
	if len(userIDs) == 0 {
		return nil, nil
	}

	displayNames, err := h.iamClient.GetUserDisplayNameMap(userIDs)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch user names: %w", err)
	}

	return displayNames, nil
}

// collectImageUserIDs 收集镜像涉及的用户 ID 集合
// 用于批量查询用户名
//
// 参数:
// - images: 镜像实体列表
//
// 返回值:
// - []int64: 去重后的用户 ID 列表
//
// 处理流程:
// 1. 遍历镜像收集创建者与拥有者 ID
// 2. 过滤非法或重复的 ID
// 3. 返回结果切片
func collectImageUserIDs(images []*models.Image) []int64 {
	if len(images) == 0 {
		return nil
	}

	userIDSet := make(map[int64]struct{}, len(images))
	for _, img := range images {
		if img == nil {
			continue
		}
		if img.CreatorID > 0 {
			userIDSet[img.CreatorID] = struct{}{}
		}
		if img.OwnerType != types.OwnerTypeUser {
			continue
		}
		ownerID, err := strconv.ParseInt(img.OwnerID, 10, 64)
		if err != nil || ownerID <= 0 {
			continue
		}
		userIDSet[ownerID] = struct{}{}
	}

	if len(userIDSet) == 0 {
		return nil
	}

	userIDs := make([]int64, 0, len(userIDSet))
	for id := range userIDSet {
		userIDs = append(userIDs, id)
	}
	return userIDs
}

// populateOwnerName 补全镜像拥有者的显示名称
// 根据镜像归属类型选择组织或用户名称
//
// 参数:
// - pbImg: protobuf 镜像对象
// - img: 镜像模型对象
// - orgUnitNames: 组织单元名称映射
// - userNames: 用户名称映射
//
// 返回值:
// - 无
//
// 处理流程:
// 1. 判断镜像归属类型
// 2. 平台或组织镜像使用 orgUnitNames
// 3. 用户镜像使用 userNames
// 4. 设置显示名称
func populateOwnerName(
	pbImg *proto.Img,
	img *models.Image,
	orgUnitNames map[string]string,
	userNames map[int64]string,
) {
	switch img.OwnerType {
	case types.OwnerTypeProject, types.OwnerTypeOrganization:
		if name, ok := orgUnitNames[img.OwnerID]; ok {
			pbImg.OwnerName = name
		}
	case types.OwnerTypeUser:
		ownerID, err := strconv.ParseInt(img.OwnerID, 10, 64)
		if err != nil {
			return
		}
		if name, ok := userNames[ownerID]; ok {
			pbImg.OwnerName = name
		}
	default:
		// no owner name mapping available for remaining owner types
	}
}

// populateImageDetailNames 补全镜像详情中的展示名称
// 在不影响主流程的情况下填充创建者、拥有者、项目和组织的名称
//
// 参数:
// - logger: 日志记录器
// - header: 请求头快照，包含用户与范围
// - reqHeader: 原始请求头，用于提取上下文名称
// - image: 镜像模型对象
// - pbImage: 镜像详情的 protobuf 对象
// - inManagementMode: 是否处于管理模式
//
// 返回值:
// - 无
//
// 处理流程:
// 1. 若镜像或返回体为空，则直接返回
// 2. 构建组织及项目名称映射
// 3. 回填项目与组织名称
// 4. 获取用户名称并填充创建者名称
// 5. 若拥有者名称为空则补充显示名称
func (h *Service) populateImageDetailNames(
	logger *zap.SugaredLogger,
	header headerSnapshot,
	reqHeader *pbcommon.Header,
	image *models.Image,
	pbImage *proto.Image,
	inManagementMode bool,
) {
	if image == nil || pbImage == nil {
		return
	}

	orgUnitNames := h.buildOrgUnitNameMapForImage(logger, header, reqHeader, inManagementMode)
	h.fillProjectOrgNames(pbImage, orgUnitNames)

	userNames := h.fetchUserNamesForImage(logger, image)
	if creator := userNames[image.CreatorID]; creator != "" {
		pbImage.CreatorName = creator
	}

	if pbImage.OwnerName != "" {
		return
	}

	if owner := h.resolveOwnerDisplayName(logger, image, userNames, orgUnitNames); owner != "" {
		pbImage.OwnerName = owner
	}
}

// buildOrgUnitNameMapForImage 构建镜像关联的组织单元名称映射
// 结合 IAM 查询结果与请求头上下文补全项目和组织名称
//
// 参数:
// - logger: 日志记录器
// - header: 请求头快照
// - reqHeader: 原始请求头
// - inManagementMode: 是否处于管理模式
//
// 返回值:
// - map[string]string: 组织单元 ID 到名称的映射
//
// 处理流程:
// 1. 调用 IAM 客户端获取可见组织/项目名称
// 2. 合并请求上下文中的组织/项目名称
// 3. 返回合并后的名称映射
func (h *Service) buildOrgUnitNameMapForImage(
	logger *zap.SugaredLogger,
	header headerSnapshot,
	reqHeader *pbcommon.Header,
	inManagementMode bool,
) map[string]string {
	orgUnitNames := map[string]string{}
	names, err := h.fetchOrgUnitNameMap(logger, header.userID, inManagementMode, header.Language)
	if err != nil {
		logger.Warnf("failed to fetch org unit names for image %s: %v", header.projectID.String(), err)
	} else {
		for id, name := range names {
			orgUnitNames[id] = name
		}
	}

	h.enrichOrgUnitNamesFromContext(orgUnitNames, header, reqHeader)
	return orgUnitNames
}

// fillProjectOrgNames 回填镜像详情中的项目与组织名称
// 使用名称映射填充 protobuf 对象中的 ProjectName 和 OrganizationName
//
// 参数:
// - pbImage: 镜像详情的 protobuf 对象
// - orgUnitNames: 组织单元名称映射
//
// 返回值:
// - 无
//
// 处理流程:
// 1. 若映射为空则直接返回
// 2. 根据 project_id 设置项目名称
// 3. 根据 organization_id 设置组织名称
func (h *Service) fillProjectOrgNames(pbImage *proto.Image, orgUnitNames map[string]string) {
	if pbImage == nil || len(orgUnitNames) == 0 {
		return
	}

	if projectID := strings.TrimSpace(pbImage.GetProjectId()); projectID != "" {
		if name := strings.TrimSpace(orgUnitNames[projectID]); name != "" {
			pbImage.ProjectName = name
		}
	}

	if orgID := strings.TrimSpace(pbImage.GetOrganizationId()); orgID != "" {
		if name := strings.TrimSpace(orgUnitNames[orgID]); name != "" {
			pbImage.OrganizationName = name
		}
	}
}

// fetchUserNamesForImage 查询镜像相关用户的展示名称
// 通过 IAM 客户端获取创建者与用户拥有者的显示名
//
// 参数:
// - logger: 日志记录器
// - image: 镜像模型对象
//
// 返回值:
// - map[int64]string: 用户 ID 到显示名的映射
//
// 处理流程:
// 1. 调用 IAM 客户端查询镜像涉及的用户名称
// 2. 若查询失败则记录日志并返回空映射
func (h *Service) fetchUserNamesForImage(
	logger *zap.SugaredLogger,
	image *models.Image,
) map[int64]string {
	userNames, err := h.fetchUserDisplayNames([]*models.Image{image})
	if err != nil {
		logger.Warnf("failed to fetch user display names for image %s: %v", image.ID.String(), err)
		return map[int64]string{}
	}
	return userNames
}

// resolveOwnerDisplayName 解析镜像拥有者的展示名称
// 按拥有者类型从用户或组织名称映射中选择显示名称
//
// 参数:
// - logger: 日志记录器
// - image: 镜像模型对象
// - userNames: 用户名称映射
// - orgUnitNames: 组织单元名称映射
//
// 返回值:
// - string: 拥有者展示名称，若无法解析则为空字符串
//
// 处理流程:
// 1. 拥有者为用户时解析用户 ID 并返回用户名称
// 2. 拥有者为项目或组织时返回对应的组织单元名称
// 3. 其它类型返回空字符串
func (h *Service) resolveOwnerDisplayName(
	logger *zap.SugaredLogger,
	image *models.Image,
	userNames map[int64]string,
	orgUnitNames map[string]string,
) string {
	switch image.OwnerType {
	case types.OwnerTypeUser:
		ownerID, err := strconv.ParseInt(image.OwnerID, 10, 64)
		if err != nil {
			logger.Warnf(
				"failed to parse owner id %s for image %s: %v",
				image.OwnerID,
				image.ID.String(),
				err,
			)
			return ""
		}
		return userNames[ownerID]
	case types.OwnerTypeProject, types.OwnerTypeOrganization:
		return orgUnitNames[image.OwnerID]
	default:
		return ""
	}
}

// resolveNameTag 解析分享请求中的名称与标签
// 若请求未提供则回退到原镜像值
//
// 参数:
// - req: ShareImage 请求体
// - originImage: 原始镜像实体
//
// 返回值:
// - name: 目标镜像名称
// - tag: 目标镜像标签
//
// 处理流程:
// 1. 优先使用请求中的 name 与 tag
// 2. 未提供时使用原镜像的值
// 3. 返回解析结果
func resolveNameTag(
	req *proto.ShareImageRequest,
	originImage *models.Image,
) (name string, tag string) {
	name = req.Name
	if name == "" {
		name = originImage.Name
	}
	tag = req.Tag
	if tag == "" {
		tag = originImage.Tag
	}
	return name, tag
}

// mergeLabels 合并原镜像与请求标签
// 支持通过空值删除原标签
//
// 参数:
// - originLabels: 原镜像标签列表
// - override: 请求中提供的标签覆盖列表
//
// 返回值:
// - []*models.ImageLabel: 合并后的标签集合
//
// 处理流程:
// 1. 使用 map 保存原标签键值
// 2. 应用覆盖标签，空值表示删除
// 3. 重新构造标签切片并返回
func mergeLabels(
	originLabels []*models.ImageLabel,
	override []*proto.ImageLabel,
) []*models.ImageLabel {
	labelMap := make(map[string]string)
	for _, l := range originLabels {
		labelMap[l.Key] = l.Value
	}
	for _, l := range override {
		if l.Value == "" {
			delete(labelMap, l.Key)
		} else {
			labelMap[l.Key] = l.Value
		}
	}
	newLabels := make([]*models.ImageLabel, 0, len(labelMap))
	for k, v := range labelMap {
		newLabels = append(newLabels, &models.ImageLabel{Key: k, Value: v})
	}
	return newLabels
}

// resolveSharedQuotaEntity 解析共享镜像对应的配额实体信息
// 为项目、组织或平台镜像提供对应的实体 ID
//
// 参数:
// - image: 共享镜像实体
//
// 返回值:
// - string: 配额实体ID
// - types.OwnerType: 配额实体所属类型
// - error: 参数缺失或不支持的 ownerType 时返回错误
//
// 处理流程:
// 1. 断言镜像实体存在
// 2. 按归属类型提取项目、组织或平台ID
// 3. 返回实体ID和类型，若不支持则返回错误
func resolveSharedQuotaEntity(image *models.Image, lang string) (string, types.OwnerType, error) {
	if image == nil {
		return "", types.OwnerType(0), localerrors.NewRPCError(
			codes.InvalidArguments,
			i18n.T(lang, i18n.ImageInvalidOwnerID.ID),
		)
	}

	switch image.OwnerType {
	case types.OwnerTypeProject:
		if image.ProjectID == nil || image.ProjectID.IsEmpty() {
			return "", types.OwnerTypeProject, localerrors.NewRPCError(
				codes.ImageOperationFailed,
				i18n.T(lang, i18n.ImageOperationFailed.ID),
			)
		}
		return image.ProjectID.String(), types.OwnerTypeProject, nil
	case types.OwnerTypeOrganization:
		if image.OrganizationID == nil || image.OrganizationID.IsEmpty() {
			return "", types.OwnerTypeOrganization, localerrors.NewRPCError(
				codes.ImageOperationFailed,
				i18n.T(lang, i18n.ImageOperationFailed.ID),
			)
		}
		return image.OrganizationID.String(), types.OwnerTypeOrganization, nil
	case types.OwnerTypePlatform:
		return api.GetPlatformID().String(), types.OwnerTypePlatform, nil
	default:
		return "", image.OwnerType, localerrors.NewRPCError(
			codes.InvalidArguments,
			i18n.T(lang, i18n.ImageInvalidOwnerID.ID),
		)
	}
}

// buildSharedImage 基于原镜像生成分享目标镜像
// 复制原镜像属性并根据目标范围更新归属信息
//
// 参数:
// - ctx: 请求上下文
// - originImage: 原始镜像实体
// - name: 新镜像名称
// - tag: 新镜像标签
// - newRepoName: 新镜像仓库名
// - req: 分享请求体
// - iamClient: IAM 客户端，可为 nil
//
// 返回值:
// - *models.Image: 构造完成的镜像实体
//
// 处理流程:
// 1. 克隆原始镜像并替换名称、标签、仓库
// 2. 根据 ownerType 设置项目或组织信息
// 3. 返回新的镜像对象
func buildSharedImage(
	ctx context.Context,
	originImage *models.Image,
	name string,
	tag string,
	newRepoName string,
	req *proto.ShareImageRequest,
	targetOwnerType types.OwnerType,
	iamClient IAMPermissionChecker,
) *models.Image {
	logger := trace.GetLogger(ctx)

	newImage := originImage.Clone()
	newImage.OwnerType = targetOwnerType
	newImage.OwnerID = req.OwnerId
	newImage.Name = name
	newImage.Tag = tag
	newImage.Fqin = newRepoName // 使用新的 repo 名避免唯一约束冲突
	if req.Description != "" {
		newImage.Description = req.Description
	}
	populateSharedImageOwnership(logger, newImage, targetOwnerType, req, iamClient)

	return newImage
}

// populateSharedImageOwnership 根据分享目标填充镜像归属信息
// 处理平台、组织与项目三种类型
//
// 参数:
// - logger: 日志记录器
// - newImage: 新构建的镜像实体
// - req: 分享请求体
// - iamClient: IAM 客户端，可为 nil
//
// 返回值:
// - 无
//
// 处理流程:
// 1. 解析分享目标类型
// 2. 设置平台或组织镜像的归属字段
// 3. 项目镜像调用 populateProjectOwnership 填充信息
func populateSharedImageOwnership(
	logger *zap.SugaredLogger,
	newImage *models.Image,
	targetOwnerType types.OwnerType,
	req *proto.ShareImageRequest,
	iamClient IAMPermissionChecker,
) {
	switch targetOwnerType {
	case types.OwnerTypePlatform:
		platformID := api.GetPlatformID()
		newImage.OwnerID = platformID.String()
		newImage.OrganizationID = nil
		newImage.ProjectID = nil
	case types.OwnerTypeOrganization:
		orgID := types.MustParseUUID(req.OwnerId)
		newImage.OrganizationID = &orgID
		newImage.ProjectID = nil
	case types.OwnerTypeProject:
		populateProjectOwnership(logger, newImage, req, iamClient)
	default:
		// leave ownership unchanged for unsupported owner types
	}
}

// populateProjectOwnership 填充项目范围共享镜像的归属
// 结合 IAM 查询补全组织信息
//
// 参数:
// - logger: 日志记录器
// - newImage: 新构建的镜像实体
// - req: 分享请求体
// - iamClient: IAM 客户端，可为 nil
//
// 返回值:
// - 无
//
// 处理流程:
// 1. 若可用则调用 IAM 查询项目所属组织
// 2. 设置镜像的组织与项目字段
// 3. 处理查询失败时的默认值与日志输出
func populateProjectOwnership(
	logger *zap.SugaredLogger,
	newImage *models.Image,
	req *proto.ShareImageRequest,
	iamClient IAMPermissionChecker,
) {
	if iamClient != nil {
		orgID, err := iamClient.GetOrgIDForProject(types.MustParseUUID(req.OwnerId))
		if err == nil {
			newImage.OrganizationID = &orgID
		} else {
			logger.Errorf("failed to get organization ID for project %s: %v", req.OwnerId, err)
			newImage.OrganizationID = &types.UUID{}
		}
	} else {
		newImage.OrganizationID = &types.UUID{}
	}
	projectID := types.MustParseUUID(req.OwnerId)
	newImage.ProjectID = &projectID
}

// publishShareMessage 发布镜像分享 MQ 消息
// 通知 imageworker 执行镜像复制任务
//
// 参数:
// - ctx: 请求上下文
// - originImage: 源镜像实体
// - newImage: 新镜像实体
// - originID: 源镜像 ID
// - operationID: 分享操作 ID
// - traceID: 链路追踪 ID
//
// 返回值:
// - error: 发送失败时返回错误
//
// 处理流程:
// 1. 生成源与目标的 FQIN
// 2. 构造 MQ 消息载荷并序列化
// 3. 发送消息至 MQ，并记录失败日志
func (h *Service) publishShareMessage(
	ctx context.Context,
	originImage *models.Image,
	newImage *models.Image,
	originID types.UUID,
	operationID string,
	traceID string,
) error {
	logger := trace.GetLogger(ctx)
	infoWithTrace(
		ctx,
		logger,
		"publish share image message",
		"origin_image_id", originID.String(),
		"new_image_id", newImage.ID.String(),
		"operation_id", operationID,
	)
	originFqin := utils.GenerateFQIN(
		originImage.Type,
		originImage.Fqin,
		&config.GetConfig().Image,
	)
	newFullFqin := utils.GenerateFQIN(
		newImage.Type,
		newImage.Fqin,
		&config.GetConfig().Image,
	)

	shareMsg := &utils.ImageShareMessage{
		OriginImageID: originID.String(),
		NewImageID:    newImage.ID.String(),
		OriginFQIN:    originFqin,
		NewFQIN:       newFullFqin,
		OperationID:   operationID,
		OperationType: "share",
		TraceID:       traceID,
	}
	message, err := json.Marshal(shareMsg)
	if err != nil {
		logger.Errorf("failed to marshal share message: %v", err)
		return err
	}
	if err := utils.SendMessage(h.mqClient, message); err != nil {
		logger.Errorf("failed to send share message to mq: %v", err)
		return err
	}
	return nil
}

// validateGetStatisticsRequest 校验统计目标参数合法性
// 确保目标类型及必要参数已填写
//
// 参数:
// - targetType: 统计范围类型
// - targetID: 统计目标 ID
//
// 返回值:
// - error: 参数缺失或非法时返回错误，成功时为 nil
//
// 处理流程:
// 1. 检查 target_type 是否填写
// 2. 对需要 target_id 的类型执行非空校验
// 3. 校验通过返回 nil
func validateGetStatisticsRequest(targetType, targetID string, lang string) error {
	if targetType == "" {
		return localerrors.NewRPCError(codes.InvalidArguments, i18n.T(lang, i18n.ImageTargetTypeRequired.ID))
	}
	if requiresTargetID(targetType) && targetID == "" {
		return localerrors.NewRPCError(
			codes.InvalidArguments,
			i18n.T(lang, i18n.ImageInvalidTargetType.ID),
		)
	}
	return nil
}

// requiresTargetID 判断统计目标类型是否需要 target_id
//
// 参数:
// - targetType: 统计目标类型字符串
//
// 返回值:
// - bool: true 表示需要 target_id
//
// 处理流程:
// 1. 判断 targetType 是否为项目或组织
// 2. 返回对应布尔值
func requiresTargetID(targetType string) bool {
	ownerType, ok := utils.ParseProtoOwnerType(targetType)
	if !ok {
		return false
	}
	return ownerType == types.OwnerTypeProject || ownerType == types.OwnerTypeOrganization
}

// newOwnerIDSet 初始化包含用户 ID 的 owner 集合
//
// 参数:
// - userID: 调用者用户 ID
//
// 返回值:
// - map[string]struct{}: 包含用户 ID 的集合
//
// 处理流程:
// 1. 创建空 map
// 2. 将用户 ID 字符串作为键写入
func newOwnerIDSet(userID int64) map[string]struct{} {
	ownerIDs := make(map[string]struct{})
	ownerIDs[strconv.FormatInt(userID, 10)] = struct{}{}
	return ownerIDs
}

// addOwnerID 向 owner 集合中插入 ID
//
// 参数:
// - ownerIDs: owner ID 集合
// - id: 待插入的 ID 字符串
//
// 返回值:
// - 无
//
// 处理流程:
// 1. 忽略空字符串
// 2. 向 map 中写入键
func addOwnerID(ownerIDs map[string]struct{}, id string) {
	if id == "" {
		return
	}
	ownerIDs[id] = struct{}{}
}

// addOwnerIDsFromMap 将组织单元映射中的键加入 owner 集合
//
// 参数:
// - ownerIDs: owner ID 集合
// - orgUnitIDNameMap: 组织单元 ID 到名称的映射
//
// 返回值:
// - 无
//
// 处理流程:
// 1. 遍历映射键
// 2. 调用 addOwnerID 写入集合
func addOwnerIDsFromMap(ownerIDs map[string]struct{}, orgUnitIDNameMap map[string]string) {
	for id := range orgUnitIDNameMap {
		addOwnerID(ownerIDs, id)
	}
}

// ownerIDSlice 将 owner 集合转换为切片
//
// 参数:
// - ownerIDs: owner ID 集合
//
// 返回值:
// - []string: 去重后的 owner ID 列表
//
// 处理流程:
// 1. 若集合为空返回 nil
// 2. 遍历 map 生成切片
func ownerIDSlice(ownerIDs map[string]struct{}) []string {
	if len(ownerIDs) == 0 {
		return nil
	}
	ids := make([]string, 0, len(ownerIDs))
	for id := range ownerIDs {
		ids = append(ids, id)
	}
	return ids
}

// fetchAccessibleOrgUnits 获取调用者可访问的组织单元
// 仅在组织或平台范围统计时读取
//
// 参数:
// - targetType: 统计目标类型
// - userID: 调用者用户 ID
// - inManagementMode: 是否处于管理模式
//
// 返回值:
// - map[string]string: 组织单元映射
// - error: IAM 查询失败时返回错误，成功时为 nil
//
// 处理流程:
// 1. 判断目标类型是否需要组织单元信息
// 2. 调用 IAM 客户端获取可访问列表
// 3. 返回结果或错误
func (h *Service) fetchAccessibleOrgUnits(
	targetType string,
	userID int64,
	inManagementMode bool,
	lang string,
) (map[string]string, error) {
	targetTypeEnum, ok := utils.ParseProtoOwnerType(targetType)
	if !ok {
		return nil, nil
	}
	if targetTypeEnum != types.OwnerTypeOrganization && targetTypeEnum != types.OwnerTypePlatform {
		return nil, nil
	}
	if h.iamClient == nil {
		return nil, nil
	}
	orgUnitIDNameMap, err := h.iamClient.GetOrgUnitIDNameMap(userID, inManagementMode)
	if err != nil {
		return nil, localerrors.NewRPCError(
			codes.GetImageListFailed,
			i18n.TWithData(
				lang,
				i18n.ImageGetImageListFailed.ID,
				map[string]interface{}{"err": err.Error()},
			),
		)
	}
	return orgUnitIDNameMap, nil
}

// applyStatisticsTargetFilter 根据统计目标设置过滤条件
// 结合目标范围及组织单元信息限制镜像集合
//
// 参数:
// - targetType: 统计目标类型
// - targetID: 统计目标 ID
// - filter: 镜像过滤器，将被原地修改
// - orgUnitIDNameMap: 可访问组织单元映射
// - ownerIDs: 用于收集 owner ID 的集合
//
// 返回值:
// - error: 参数非法时返回错误，成功时为 nil
//
// 处理流程:
// 1. 区分项目、组织与平台三种范围
// 2. 解析目标 ID 并填充过滤条件
// 3. 更新 owner ID 集合作为统计依据
func (h *Service) applyStatisticsTargetFilter(
	targetType string,
	targetID string,
	filter *repositories.ImageFilter,
	orgUnitIDNameMap map[string]string,
	ownerIDs map[string]struct{},
	lang string,
) error {
	targetTypeEnum, ok := utils.ParseProtoOwnerType(targetType)
	if !ok {
		return localerrors.NewRPCError(codes.InvalidArguments, i18n.T(lang, i18n.ImageInvalidTargetType.ID))
	}

	switch targetTypeEnum {
	case types.OwnerTypeProject:
		projectID, err := types.ParseUUID(targetID)
		if err != nil {
			return localerrors.NewRPCError(
				codes.InvalidArguments,
				i18n.T(lang, i18n.ImageInvalidTargetType.ID),
			)
		}
		filter.OwnerTypes = []types.OwnerType{types.OwnerTypeUser, types.OwnerTypeProject}
		filter.ProjectIDs = []types.UUID{projectID}
		addOwnerID(ownerIDs, projectID.String())
	case types.OwnerTypeOrganization:
		orgID, err := types.ParseUUID(targetID)
		if err != nil {
			return localerrors.NewRPCError(
				codes.InvalidArguments,
				i18n.T(lang, i18n.ImageInvalidTargetType.ID),
			)
		}
		filter.OwnerTypes = []types.OwnerType{
			types.OwnerTypeUser,
			types.OwnerTypeProject,
			types.OwnerTypeOrganization,
		}
		filter.OrganizationID = orgID
		addOwnerID(ownerIDs, orgID.String())
		addOwnerIDsFromMap(ownerIDs, orgUnitIDNameMap)
	case types.OwnerTypePlatform:
		filter.OwnerTypes = []types.OwnerType{
			types.OwnerTypeUser,
			types.OwnerTypeProject,
			types.OwnerTypeOrganization,
			types.OwnerTypePlatform,
		}
		addOwnerIDsFromMap(ownerIDs, orgUnitIDNameMap)
		addOwnerID(ownerIDs, api.GetPlatformID().String())
	default:
		return localerrors.NewRPCError(codes.InvalidArguments, i18n.T(lang, i18n.ImageInvalidTargetType.ID))
	}
	return nil
}

// listImagesForCleanup 根据范围筛选待清理镜像
// 支持平台、组织、项目以及移除成员场景
//
// 参数:
// - scopeType: 清理范围类型
// - scopeID: 清理范围标识
// - userID: 关联用户 ID
// - isRemoveMember: 是否因移除成员触发
//
// 返回值:
// - images: 待清理的镜像列表
// - err: 查询失败时返回错误
//
// 处理流程:
// 1. 根据范围类型选择不同分支
// 2. 结合 isRemoveMember 决定查询用户或共享镜像
// 3. 调用 internal service 拉取结果并返回
func (h *Service) listImagesForCleanup(
	scopeType pbcommon.ScopeType,
	scopeID string,
	userID int64,
	isRemoveMember bool,
	lang string,
) ([]*models.Image, error) {
	switch scopeType {
	case pbcommon.ScopeType_SCOPE_PLATFORM:
		if isRemoveMember {
			return h.internalService.ListImagesByOwner(
				utils.ToProtoOwnerType(types.OwnerTypeUser),
				strconv.FormatInt(userID, 10),
				utils.ToProtoOwnerType(types.OwnerTypePlatform),
				scopeID,
			)
		}
		return h.internalService.ListPlatformCustomImages()
	case pbcommon.ScopeType_SCOPE_ORGANIZATION:
		if isRemoveMember {
			return h.internalService.ListImagesByOwner(
				utils.ToProtoOwnerType(types.OwnerTypeUser),
				strconv.FormatInt(userID, 10),
				utils.ToProtoOwnerType(types.OwnerTypeOrganization),
				scopeID,
			)
		}
		return h.internalService.ListImagesByOwner(
			utils.ToProtoOwnerType(types.OwnerTypeOrganization),
			scopeID,
			utils.ToProtoOwnerType(types.OwnerTypeOrganization),
			scopeID,
		)
	case pbcommon.ScopeType_SCOPE_PROJECT:
		if isRemoveMember {
			return h.internalService.ListImagesByOwner(
				utils.ToProtoOwnerType(types.OwnerTypeUser),
				strconv.FormatInt(userID, 10),
				utils.ToProtoOwnerType(types.OwnerTypeProject),
				scopeID,
			)
		}
		return h.internalService.ListImagesByOwner(
			utils.ToProtoOwnerType(types.OwnerTypeProject),
			scopeID,
			utils.ToProtoOwnerType(types.OwnerTypeProject),
			scopeID,
		)
	default:
		return nil, localerrors.NewRPCError(codes.InvalidArguments, i18n.T(lang, i18n.ImageUnsupportedScopeType.ID))
	}
}

// deleteImageAndNotify 删除镜像并发布 MQ 通知
// 用于批量清理场景下的单镜像处理
//
// 参数:
// - ctx: 请求上下文
// - img: 待删除的镜像实体
// - traceID: 链路追踪 ID
//
// 返回值:
// - err: 删除失败或通知失败时返回错误
//
// 处理流程:
// 1. 生成内部 FQIN 并调用删除接口
// 2. 发布删除消息到 MQ（通过 retryhandler 异步执行）
// 3. 返回删除结果或错误
func (h *Service) deleteImageAndNotify(
	ctx context.Context,
	img *models.Image,
	traceID string,
	lang string,
) error {
	if img == nil {
		return nil
	}

	ctx = trace.SetTraceInfo(ctx, traceID, img.CreatorID)
	logger := trace.GetLogger(ctx)

	internalFqin := utils.GenerateFQIN(img.Type, img.Fqin, &config.GetConfig().Image)
	operationID, code, err := h.internalService.DeleteImage(img.ID, true)
	if err != nil {
		logger.Errorf("failed to delete image with image ID: %s, error: %v", img.ID, err)
		return localerrors.NewRPCError(
			code,
			i18n.TWithData(
				lang,
				i18n.ImageOperationFailed.ID,
				map[string]interface{}{
					"err": fmt.Sprintf(
						"failed to delete image with image ID: %s, error: %v",
						img.ID,
						err,
					),
				},
			),
		)
	}

	deleteMsg := &utils.ImageDeleteMessage{
		ImageID:       img.ID.String(),
		OperationID:   operationID,
		InternalFQIN:  internalFqin,
		OperationType: "delete",
		TraceID:       traceID,
	}
	h.enqueueDeleteMessage(img.CreatorID, deleteMsg)
	return nil
}

// publishDeleteMessage 发布镜像删除 MQ 消息
// 通知 imageworker 执行后台删除
//
// 参数:
// - ctx: 请求上下文
// - msg: 删除消息载荷
//
// 返回值:
// - error: 发送失败时返回错误
//
// 处理流程:
// 1. 构造删除消息载荷
// 2. 序列化并发送至 MQ
// 3. 记录发送失败日志
func (h *Service) publishDeleteMessage(
	ctx context.Context,
	msg *utils.ImageDeleteMessage,
) error {
	logger := trace.GetLogger(ctx)
	infoWithTrace(
		ctx,
		logger,
		"publish delete image message",
		"image_id", msg.ImageID,
		"operation_id", msg.OperationID,
	)
	payload, err := json.Marshal(msg)
	if err != nil {
		logger.Errorf("failed to marshal delete message: %v", err)
		return err
	}
	if err := utils.SendMessage(h.mqClient, payload); err != nil {
		logger.Errorf("failed to send delete message to mq: %v", err)
		return err
	}
	return nil
}

// publishSaveMessage 利用 MQ 将从运行实例保存至仓库的行为通报后端处理微服务
//
// 参数:
// - ctx: 背景流控制上下文
// - logger: 已建立好标签及键的追溯用记录器
// - opReq: 具体描述源地到新版产出地址的投送模型单据
// - lang: 发送报错返回的多言支持标志
//
// 返回值:
// - error: 网络断开等不达时报出该错误信息
//
// 处理流程:
// 1. 结构化一条特定路由投递规则的包
// 2. 调用实际 Client 发布通道发送落信
func (h *Service) publishSaveMessage(
	ctx context.Context,
	image *models.Image,
	operationID string,
	traceID string,
	excludePaths []string,
) error {
	logger := trace.GetLogger(ctx)
	infoWithTrace(
		ctx,
		logger,
		"publish save message",
		"image_id", image.ID.String(),
		"operation_id", operationID,
		"source_id", image.SourceFrom,
	)
	internalFqin := utils.GenerateFQIN(
		image.Type,
		utils.GenerateRepoName(image.OwnerType, image.OwnerID, image.Name, image.Tag),
		&config.GetConfig().Image,
	)
	payload := utils.ImageSaveMessage{
		ImageID:       image.ID.String(),
		OperationID:   operationID,
		SourceID:      image.SourceFrom,
		ExcludePaths:  excludePaths,
		OperationType: "save",
		TraceID:       traceID,
		TargetImage:   internalFqin,
	}
	message, err := json.Marshal(payload)
	if err != nil {
		logger.Errorf("failed to marshal save message: %v", err)
		return err
	}
	if err := utils.SendMessage(h.mqClient, message); err != nil {
		logger.Errorf("failed to send message to mq: %v", err)
		return err
	}
	return nil
}

// enqueueSaveMessage 管理任务运行实体另存成为静态持久化镜像包时产生的控制操作
//
// 参数:
// - ctx: 主控制与生命时效文脉
// - image: 入库后处于 pending/saving 等前期状态的对象表达集
// - sourceID: 表征所从属的原实体（任务、Notebook 等 ID）
// - lang: 显示语言
//
// 返回值:
// - string: 归案成功给回之执行事件工单 ID
// - error: 若生成或推送操作抛锚反馈出的异常
//
// 处理流程:
// 1. 给 internal DB 创建出对映这种特型的保存追踪轨迹及挂载源
// 2. 转调下发该异步行事并送达作业处理端开始工作
func (h *Service) enqueueSaveMessage(
	header headerSnapshot,
	image *models.Image,
	operationID string,
	traceID string,
	excludePaths []string,
) {
	retryKey := fmt.Sprintf("image-save-%s", image.ID.String())
	userID := header.userID

	retryhandler.AddReq(retryhandler.Apply(func() error {
		retryCtx := trace.SetTraceInfo(context.Background(), traceID, userID)
		err := h.publishSaveMessage(retryCtx, image, operationID, traceID, excludePaths)
		if err != nil {
			trace.GetLogger(retryCtx).Errorf(
				"failed to publish save message for image %s: %v",
				image.ID.String(),
				err,
			)
		}
		return err
	},
		retryhandler.Attempts(0),
		retryhandler.Type(retryhandler.ImageMQRetryType),
		retryhandler.Key(retryKey),
	))
}
