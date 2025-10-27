// Package service 包含了镜像管理服务的 gRPC Handlers 的实现
package service

import (
	"context"
	"encoding/json"
	libErrors "errors"
	"fmt"
	"strconv"

	"gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/config"
	localerrors "gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/mq"
	"gitlab.bjuci.io/platform-be/internal/common/server"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/imagemanager/clients"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/imagemanager/internalservice"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/imagemanager/models"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/imagemanager/repositories"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/imagemanager/utils"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	proto "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/imagemanager"

	"github.com/prometheus/client_golang/prometheus"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"gorm.io/gorm"
)

// Service 是 ImageService 的 gRPC Handler，封装了 internalservice 层以处理业务请求
type Service struct {
	server.PlatformServiceBase
	proto.UnimplementedImageServiceServer

	internalService internalservice.InternalService // 处理镜像相关的业务逻辑
	mqClient        mq.PlatformMQ                   // 消息队列客户端
	iamClient       IAMPermissionChecker            // Auth 客户端，用于权限检查
}

// NewService 创建镜像管理 Service 实例并完成依赖注入
// 该函数会在启动阶段完成 repository、internal service 与 IAM 客户端的构建
//
// 参数:
// - db: GORM 数据库句柄，作为 repository 的数据源
// - mq: 平台统一的 MQ 客户端，用于异步任务派发
//
// 返回值:
// - *Service: 构造完成的服务实例
// - error: 构造过程中遇到的错误，成功时为 nil
//
// 处理流程:
// 1. 基于 db 初始化镜像与操作的 repository
// 2. 构建 internal service，以封装业务逻辑与数据库访问
// 3. 创建 IAM 客户端并组装 Service 结构体
func NewService(db *gorm.DB, mq mq.PlatformMQ) (*Service, error) {
	zap.S().Info("initializing image manager service")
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
	return &Service{
		internalService: internalService,
		mqClient:        mq,
		iamClient:       iamClient,
	}, nil
}

// headerSnapshot 记录请求头中的常用信息，避免在多个处理器中重复解析
type headerSnapshot struct {
	userID         int64
	organizationID types.UUID
	projectID      types.UUID
	traceID        string
}

// constructor variables for easier testing (can be overridden by tests)
var (
	newImageRepository     = repositories.NewImageRepository
	newOperationRepository = repositories.NewOperationRepository
	newInternalService     = internalservice.NewInternalService
	newIAMClient           = func(db *gorm.DB) IAMPermissionChecker { return clients.NewIAMClient(db) }
)

// IAMPermissionChecker 定义了 IAM 权限检查客户端的接口，便于测试
type IAMPermissionChecker interface {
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
	if err := types.ValidateHeader(req.Header, true, false, true, true); err != nil {
		return nil, err
	}

	ctx, header := h.prepareContext(ctx, req.Header)
	logger := trace.GetLogger(ctx)
	inManagementMode := isManagementMode(req.Header)

	if err := h.ensureMembership(ctx, header.userID, header.projectID, types.OwnerTypeProject, inManagementMode); err != nil {
		return nil, err
	}

	// TODO: senwang 验证用户的配额是否满足

	if req.SourceType != "import" {
		logger.Errorf("invalid source type: %s", req.SourceType)
		return nil, localerrors.NewRPCError(
			codes.InvalidArguments,
			"only import source type is supported currently",
		)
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

	// 检查 repo 名是否已存在（DB 中的 Fqin 存的是 repo 名）
	if exist, err := h.internalService.ExistsByFQIN(newRepoName); err != nil {
		return nil, localerrors.NewRPCError(
			codes.ImageOperationFailed,
			fmt.Sprintf("failed to check FQIN existence: %v", err),
		)
	} else if exist {
		return nil, localerrors.NewRPCError(codes.ImageAlreadyExists, "image already exists in the target")
	}

	createReq := buildCreateImageRequest(req, header.userID, header.organizationID, header.projectID)

	// 在数据库中创建镜像记录和操作记录
	image, operationID, err := h.internalService.CreateImage(createReq)
	if err != nil {
		if localerrors.IsUniqueConstraintViolation(err) {
			logger.Errorf("image already exists: %v", err)
			return nil, localerrors.NewRPCError(
				codes.ImageAlreadyExists,
				"image already exists in the target",
			)
		}
		logger.Errorf("failed to insert new image to database: %v", err)
		return nil, localerrors.NewRPCError(codes.ImageOperationFailed,
			fmt.Sprintf("failed to insert new image to database: %v", err))
	}

	// 发送消息给Worker，开始异步导入镜像
	h.publishImportMessage(ctx, image, operationID, header.traceID)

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

	// 获取原镜像
	originID := types.MustParseUUID(req.Id)
	originImage, originLabels, err := h.internalService.GetImage(originID)
	if err != nil {
		logger.Errorf("failed to get image details: %v", err)
		if libErrors.Is(err, gorm.ErrRecordNotFound) {
			return nil, localerrors.NewRPCError(
				codes.ImageNotFound,
				fmt.Sprintf("image not found: %s", req.Id),
			)
		}
		return nil, localerrors.NewRPCError(
			codes.ImageShareFailed,
			fmt.Sprintf("failed to retrieve image details: %v", err),
		)
	}

	// 平台镜像不能被分享
	if originImage.OwnerType == types.OwnerTypePlatform {
		return nil, localerrors.NewRPCError(
			codes.ImagePermissionDenied,
			"platform images cannot be shared",
		)
	}

	// 确保用户对原镜像具有所有权
	err = h.ensureOwnership(ctx, header.userID, originImage)
	if err != nil {
		logger.Errorf("failed to ensure ownership: %v", err)
		return nil, err
	}

	// 确保用户在目标项目/组织/平台中具有 PermissionCreateSharedImage 权限
	err = h.ensureSharePermission(ctx, header.userID, req.OwnerId, req.OwnerType, inManagementMode)
	if err != nil {
		logger.Errorf("failed to ensure share permission: %v", err)
		return nil, err
	}

	// 计算新镜像的名称、标签与仓库名
	name, tag := resolveNameTag(req, originImage)
	newRepoName := utils.GenerateRepoName(
		utils.ToModelOwnerType(req.OwnerType),
		req.OwnerId,
		name,
		tag,
	)

	// 检查 repo 名是否已存在（DB 中的 Fqin 存的是 repo 名）
	if exist, err := h.internalService.ExistsByFQIN(newRepoName); err != nil {
		return nil, localerrors.NewRPCError(
			codes.ImageOperationFailed,
			fmt.Sprintf("failed to check FQIN existence: %v", err),
		)
	} else if exist {
		return nil, localerrors.NewRPCError(codes.ImageAlreadyExists, "image already exists in the target")
	}

	// 合并标签
	newLabels := mergeLabels(originLabels, req.Labels)

	// 构造新镜像对象
	newImage := buildSharedImage(ctx, originImage, name, tag, newRepoName, req, h.iamClient)

	// 创建镜像和操作记录
	image, operationID, err := h.internalService.CreateImageFromShare(newImage, newLabels, originID)
	if err != nil {
		if localerrors.IsUniqueConstraintViolation(err) {
			return nil, localerrors.NewRPCError(
				codes.ImageAlreadyExists,
				"image already exists in the target",
			)
		}
		return nil, localerrors.NewRPCError(
			codes.ImageOperationFailed,
			fmt.Sprintf("failed to create shared image: %v", err),
		)
	}

	// MQ 通知 imageworker 复制镜像内容
	h.sendShareMessage(ctx, originImage, newImage, originID, operationID, header.traceID)

	return &proto.ShareImageResponse{Id: image.ID.String()}, nil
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
	if err := types.ValidateHeader(req.Header, true, false, false, false); err != nil {
		return nil, err
	}
	imageID := types.MustParseUUID(req.Id)

	ctx, header := h.prepareContext(ctx, req.Header)
	logger := trace.GetLogger(ctx)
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
				fmt.Sprintf("image not found: %s", req.Id),
			)
		}
		return nil, localerrors.NewRPCError(
			codes.GetImageFailed,
			fmt.Sprintf("failed to retrieve image details: %v", err),
		)
	}

	imageOwnerTypeStr := utils.ToProtoOwnerType(image.OwnerType)
	if imageOwnerTypeStr != utils.ToProtoOwnerType(types.OwnerTypePlatform) { // 平台镜像（包括内置镜像及平台共享镜像）无需鉴权
		err := h.ensureVisibility(ctx, image, header.userID, inManagementMode)
		if err != nil {
			logger.Errorf("failed to ensure visibility: %v", err)
			return nil, err
		}
	}

	pbImage := utils.ToProtoImage(image, labels)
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
func (h *Service) ListImages(
	ctx context.Context,
	req *proto.ListImagesRequest,
) (*proto.ListImagesResponse, error) {
	ctx, header := h.prepareContext(ctx, req.Header)
	logger := trace.GetLogger(ctx)

	limit, page, offset := resolvePaging(req.Paging)
	filter := buildImageFilterFromRequest(req)

	inManagementMode := isManagementMode(req.Header)

	mode := req.Mode
	if mode == "" {
		mode = "user" // 默认为用户模式
		if inManagementMode {
			mode = "admin" // 如果Header中指定了InManagementMode=true，则为管理员模式
		}
	}

	infoWithTrace(
		ctx,
		logger,
		"received list images request",
		"mode", mode,
		"user_id", header.userID,
		"page", page,
		"page_size", limit,
	)

	var orgUnitIDNameMap map[string]string
	if h.iamClient != nil {
		var fetchErr error
		orgUnitIDNameMap, fetchErr = h.iamClient.GetOrgUnitIDNameMap(header.userID, inManagementMode)
		if fetchErr != nil {
			logger.Errorf("failed to fetch accessible org units: %v", fetchErr)
			return nil, localerrors.NewRPCError(
				codes.GetImageListFailed,
				fmt.Sprintf("failed to fetch accessible org units: %v", fetchErr),
			)
		}
	}

	if err := h.applyListModeFilters(
		filter,
		mode,
		header.userID,
		header.projectID,
		header.organizationID,
		orgUnitIDNameMap,
	); err != nil {
		logger.Errorf("failed to apply list mode %s: %v", mode, err)
		return nil, localerrors.NewRPCError(
			codes.GetImageListFailed,
			fmt.Sprintf("failed to apply list mode %s: %v", mode, err),
		)
	}

	images, total, err := h.internalService.ListImages(filter, offset, int(limit))
	if err != nil {
		logger.Errorf("failed to list images: %v", err)
		return nil, localerrors.NewRPCError(codes.GetImageListFailed, err.Error())
	}

	if orgUnitIDNameMap == nil {
		orgUnitIDNameMap = map[string]string{}
	}

	userDisplayNameMap, nameErr := h.fetchUserDisplayNames(images)
	if nameErr != nil {
		logger.Errorf("failed to fetch user names: %v", nameErr)
		return nil, localerrors.NewRPCError(
			codes.GetImageListFailed,
			fmt.Sprintf("failed to fetch user names: %v", nameErr),
		)
	}

	// 组装响应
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

	return &proto.ListImagesResponse{
		Paging: &pbcommon.PagingInfo{
			PageSize: limit,
			Page:     page,
			Total:    int64(total),
		},
		Images: pbImages,
	}, nil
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
	logger := trace.GetLogger(ctx)
	infoWithTrace(
		ctx,
		logger,
		"received get image statistics request",
		"target_type", req.TargetType,
		"target_id", req.TargetId,
		"user_id", header.userID,
	)

	// 参数校验
	if err := validateGetStatisticsRequest(req); err != nil {
		return nil, err
	}

	filter := &repositories.ImageFilter{}
	inManagementMode := isManagementMode(req.Header)

	ownerIDs := newOwnerIDSet(header.userID)

	orgUnitIDNameMap, err := h.fetchAccessibleOrgUnits(req.TargetType, header.userID, inManagementMode)
	if err != nil {
		logger.Errorf("failed to fetch accessible org units: %v", err)
		return nil, err
	}

	if err := h.applyStatisticsTargetFilter(req, filter, orgUnitIDNameMap, ownerIDs); err != nil {
		logger.Errorf("failed to apply target filter for %s: %v", req.TargetType, err)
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
				fmt.Sprintf("image not found: %s", req.Id),
			)
		}
		return nil, localerrors.NewRPCError(
			codes.GetImageFailed,
			fmt.Sprintf("failed to get image info: %v", err),
		)
	}
	logger.Info("successfully retrieved image info for update")

	if image.Type == models.Stock { // 平台内置镜像不能被更新
		return nil, localerrors.NewRPCError(codes.ImagePermissionDenied, "permission denied")
	}

	// 鉴权
	switch image.OwnerType {
	case types.OwnerTypeUser:
		// 普通用户只能更新自己创建的镜像
		if oID, err := strconv.ParseInt(image.OwnerID, 10, 64); err != nil || oID != header.userID {
			return nil, localerrors.NewRPCError(codes.ImagePermissionDenied, "permission denied")
		}
	case types.OwnerTypeProject:
		// 项目镜像需要检查用户是否有修改项目范围共享镜像元数据的权限
		projectID := types.MustParseUUID(image.OwnerID)
		if h.iamClient == nil {
			return nil, localerrors.NewRPCError(codes.ImagePermissionDenied, "permission denied")
		}
		ok, err := h.iamClient.CanModifySharedImageMeta(
			header.userID,
			projectID,
			utils.ToProtoOwnerType(types.OwnerTypeProject),
			inManagementMode,
			true,
		)
		if err != nil || !ok {
			logger.Errorf(
				"user %d cannot modify shared image meta in project %s: %v",
				header.userID,
				projectID,
				err,
			)
			return nil, localerrors.NewRPCError(codes.ImagePermissionDenied, "permission denied")
		}
	case types.OwnerTypeOrganization:
		// 组织镜像需要检查用户是否有修改组织范围共享镜像元数据的权限
		orgID := types.MustParseUUID(image.OwnerID)
		if h.iamClient == nil {
			return nil, localerrors.NewRPCError(codes.ImagePermissionDenied, "permission denied")
		}
		ok, err := h.iamClient.CanModifySharedImageMeta(
			header.userID,
			orgID,
			utils.ToProtoOwnerType(types.OwnerTypeOrganization),
			inManagementMode,
			true,
		)
		if err != nil || !ok {
			logger.Errorf(
				"user %d cannot modify shared image meta in organization %s: %v",
				header.userID,
				orgID,
				err,
			)
			return nil, localerrors.NewRPCError(codes.ImagePermissionDenied, "permission denied")
		}
	default:
		// 平台镜像需要平台范围的修改权限
		platformID := api.GetPlatformID()
		if h.iamClient == nil {
			return nil, localerrors.NewRPCError(codes.ImagePermissionDenied, "permission denied")
		}
		ok, err := h.iamClient.CanModifySharedImageMeta(
			header.userID,
			platformID,
			utils.ToProtoOwnerType(types.OwnerTypePlatform),
			inManagementMode,
			true,
		)
		if err != nil || !ok {
			logger.Errorf(
				"user %d cannot modify shared image meta in platform %s: %v",
				header.userID,
				platformID,
				err,
			)
			return nil, localerrors.NewRPCError(codes.ImagePermissionDenied, "permission denied")
		}
	}

	labels := make([]*models.ImageLabel, 0, len(req.Labels))
	for _, pbLabel := range req.Labels {
		labels = append(labels, &models.ImageLabel{
			Key:   pbLabel.Key,
			Value: pbLabel.Value,
		})
	}

	if err := h.internalService.UpdateImageMetadata(imageID, req.Description, labels); err != nil {
		logger.Errorf("failed to update image metadata: %v", err)
		if libErrors.Is(err, gorm.ErrRecordNotFound) {
			return nil, localerrors.NewRPCError(
				codes.ImageNotFound,
				fmt.Sprintf("image not found: %s", req.Id),
			)
		}
		return nil, localerrors.NewRPCError(
			codes.ImageOperationFailed,
			fmt.Sprintf("failed to update image metadata: %v", err),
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

	if err := h.ensureDeletePermission(ctx, header.userID, image, inManagementMode); err != nil {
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
	deleteMsg := utils.ImageDeleteMessage{
		ImageID:       req.Id,
		OperationID:   operationID,
		InternalFQIN:  internalFqin,
		OperationType: "delete",
		TraceID:       header.traceID,
	}
	message, _ := json.Marshal(deleteMsg)
	err = utils.SendMessage(h.mqClient, message)
	if err != nil {
		logger.Errorf("failed to send delete message to mq: %v", err)
	}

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
	// TODO: senwang 验证是否 Service Token，依赖拦截器实现

	if err := types.ValidateHeader(req.Header, true, false, false, false); err != nil {
		return nil, err
	}

	imageID := types.MustParseUUID(req.Id)
	ctx, header := h.prepareContext(ctx, req.Header)
	logger := trace.GetLogger(ctx)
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
				fmt.Sprintf("image not found: %s", req.Id),
			)
		}
		return nil, localerrors.NewRPCError(
			codes.GetFQINFailed,
			fmt.Sprintf("failed to retrieve image details: %v", err),
		)
	}

	// 确保镜像不能跨项目、跨组织使用
	switch image.OwnerType {
	case types.OwnerTypeProject:
		projectID := *image.ProjectID
		if projectID != header.projectID {
			logger.Warnf(
				"image %s belongs to project %s, but requester in project %s",
				imageID,
				projectID,
				header.projectID,
			)
			return nil, localerrors.NewRPCError(
				codes.ImagePermissionDenied,
				"permission denied",
			)
		}
	case types.OwnerTypeOrganization:
		orgID := *image.OrganizationID
		if orgID != header.organizationID {
			logger.Warnf(
				"image %s belongs to organization %s, but requester in organization %s",
				imageID,
				orgID,
				header.organizationID,
			)
			return nil, localerrors.NewRPCError(
				codes.ImagePermissionDenied,
				"permission denied",
			)
		}
	}

	// 确保调用者对镜像有可见性权限
	if utils.ToProtoOwnerType(image.OwnerType) != utils.ToProtoOwnerType(types.OwnerTypePlatform) {
		if err := h.ensureVisibility(ctx, image, header.userID, inManagementMode); err != nil {
			logger.Errorf("failed to ensure visibility before returning FQIN: %v", err)
			return nil, err
		}
	}

	if image.Status != models.Active {
		logger.Warnf(
			"image %s status is not active, current status: %s",
			imageID,
			utils.ToProtoStatus(image.Status),
		)
		return nil, localerrors.NewRPCError(
			codes.ImageNotInActiveOrFailedState,
			"image status is not active",
		)
	}

	fullFqin := utils.GenerateFQIN(image.Type, image.Fqin, &config.GetConfig().Image)
	debugWithTrace(
		ctx,
		logger,
		"returning image FQIN",
		"image_id", imageID.String(),
		"fqin", fullFqin,
	)
	return &proto.GetImageFQINResponse{Fqin: fullFqin}, nil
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
	// TODO: senwang 验证是否 Service Token，依赖拦截器实现
	// TODO: Quota归还
	if req.Header == nil {
		return nil, localerrors.NewRPCError(codes.InvalidArguments, "header is required")
	}
	types.FillHeader(req.Header)

	ctx, header := h.prepareContext(ctx, req.Header)
	logger := trace.GetLogger(ctx)
	if header.userID <= 0 {
		return nil, localerrors.NewRPCError(codes.ImagePermissionDenied, "permission denied")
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

	var imagesToDelete []*models.Image
	var err error

	switch scopeType {
	case pbcommon.ScopeType_SCOPE_PLATFORM:
		if isRemoveMember {
			// 平台下仅删除 owner_type=user, owner_id=userID 的镜像
			imagesToDelete, err = h.internalService.ListImagesByOwner(
				"user",
				strconv.FormatInt(userID, 10),
				"platform",
				scopeID,
			)
		} else {
			// 删除 type=custom, owner_type=platform 的所有镜像
			imagesToDelete, err = h.internalService.ListPlatformCustomImages()
		}
	case pbcommon.ScopeType_SCOPE_ORGANIZATION:
		if isRemoveMember {
			// 组织下仅删除 owner_type=user, owner_id=userID, organization_id=scopeID 的镜像
			imagesToDelete, err = h.internalService.ListImagesByOwner(
				"user",
				strconv.FormatInt(userID, 10),
				"organization",
				scopeID,
			)
		} else {
			// 删除 owner_id=scopeID, owner_type=organization 的所有镜像
			imagesToDelete, err = h.internalService.ListImagesByOwner(
				"organization",
				scopeID,
				"organization",
				scopeID,
			)
		}
	case pbcommon.ScopeType_SCOPE_PROJECT:
		if isRemoveMember {
			// 项目下仅删除 owner_type=user, owner_id=userID, project_id=scopeID 的镜像
			imagesToDelete, err = h.internalService.ListImagesByOwner(
				"user",
				strconv.FormatInt(userID, 10),
				"project",
				scopeID,
			)
		} else {
			// 删除 owner_id=scopeID, owner_type=project 的所有镜像
			imagesToDelete, err = h.internalService.ListImagesByOwner(
				"project",
				scopeID,
				"project",
				scopeID,
			)
		}
	default:
		return nil, localerrors.NewRPCError(codes.InvalidArguments, "unsupported scope type")
	}
	if err != nil {
		logger.Errorf("failed to list images for cleanup: %v", err)
		return nil, localerrors.NewRPCError(
			codes.ImageOperationFailed,
			"failed to list images for cleanup",
		)
	}

	// 删除数据库中的镜像
	for _, img := range imagesToDelete {
		if img == nil {
			continue
		}
		internalFqin := utils.GenerateFQIN(img.Type, img.Fqin, &config.GetConfig().Image)
		operationID, code, delErr := h.internalService.DeleteImage(img.ID, true)
		if delErr != nil {
			logger.Errorf("failed to delete image with image ID: %s, error: %v", img.ID, delErr)
			return nil, localerrors.NewRPCError(code,
				fmt.Sprintf("failed to delete image with image ID: %s, error: %v", img.ID, delErr))
		}
		// 发送 MQ 通知 imageworker
		// 发送消息队列通知，通知镜像删除操作已发起
		deleteMsg := utils.ImageDeleteMessage{
			ImageID:       img.ID.String(),
			OperationID:   operationID,
			InternalFQIN:  internalFqin,
			OperationType: "delete",
			TraceID:       traceID,
		}
		message, _ := json.Marshal(deleteMsg)
		err = utils.SendMessage(h.mqClient, message)
		if err != nil {
			logger.Errorf("failed to send delete message to mq: %v", err)
		}
	}

	return &pbcommon.SuccessResponse{}, nil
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

// ==== 工具函数 ====

func infoWithTrace(ctx context.Context, logger *zap.SugaredLogger, msg string, keyValues ...interface{}) {
	if info, ok := trace.GetTraceInfo(ctx); ok && info.ID != "" {
		keyValues = append(keyValues, "trace_id", info.ID)
	}
	logger.Infow(msg, keyValues...)
}

func debugWithTrace(ctx context.Context, logger *zap.SugaredLogger, msg string, keyValues ...interface{}) {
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
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	return ctx, headerSnapshot{
		userID:         userID,
		organizationID: organizationID,
		projectID:      projectID,
		traceID:        traceID,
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
				"failed to check image visibility",
			)
		}
		if !ok {
			return localerrors.NewRPCError(codes.ImagePermissionDenied, "permission denied")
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
				"failed to check image visibility",
			)
		}
		if !ok {
			trace.GetLogger(ctx).
				Errorf("user %d is not allowed to view shared image %s", userID, image.ID.String())
			return localerrors.NewRPCError(codes.ImagePermissionDenied, "permission denied")
		}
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
func (h *Service) ensureOwnership(ctx context.Context, userID int64, image *models.Image) error {
	switch image.OwnerType {
	case types.OwnerTypeUser:
		ownerID, err := strconv.ParseInt(image.OwnerID, 10, 64)
		if err != nil || ownerID != userID {
			return localerrors.NewRPCError(codes.ImagePermissionDenied, "permission denied")
		}
	case types.OwnerTypeProject:
		projectID := types.MustParseUUID(image.OwnerID)
		if err := h.ensureAdmin(ctx, userID, projectID, types.OwnerTypeProject); err != nil {
			return err
		}
	case types.OwnerTypeOrganization:
		orgID := types.MustParseUUID(image.OwnerID)
		if err := h.ensureAdmin(ctx, userID, orgID, types.OwnerTypeOrganization); err != nil {
			return err
		}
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
		return localerrors.NewRPCError(codes.ImagePermissionDenied, "permission denied")
	}

	if !ok || err != nil {
		trace.GetLogger(ctx).Errorf(
			"user %d is not an admin of %s %s or IAM check failed: %v",
			userID,
			scopeStr,
			targetID,
			err,
		)
		return localerrors.NewRPCError(codes.ImagePermissionDenied, "permission denied")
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
		return localerrors.NewRPCError(codes.ImagePermissionDenied, "permission denied")
	}

	if !ok || err != nil {
		trace.GetLogger(ctx).Errorf(
			"user %d is not a member of %s %s or IAM check failed: %v",
			userID,
			scopeStr,
			targetID,
			err,
		)
		return localerrors.NewRPCError(codes.ImagePermissionDenied, "permission denied")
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
func (h *Service) ensureSharePermission(
	ctx context.Context,
	userID int64,
	ownerID string,
	ownerType string,
	inManagementMode bool,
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
		return localerrors.NewRPCError(codes.ImagePermissionDenied, "permission denied")
	}

	ownerTypeStr := utils.ToProtoOwnerType(ownerTypeEnum)

	switch ownerTypeEnum {
	case types.OwnerTypeUser:
		return localerrors.NewRPCError(
			codes.InvalidArguments,
			"cannot share image to user owner type",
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
			return localerrors.NewRPCError(codes.InvalidArguments, "invalid owner id")
		}
	case types.OwnerTypePlatform:
		targetID = api.GetPlatformID()
	default:
		trace.GetLogger(ctx).Errorf("unsupported owner type %v for share permission", ownerTypeEnum)
		return localerrors.NewRPCError(codes.ImagePermissionDenied, "permission denied")
	}

	if ok, err := h.iamClient.CanShareImage(userID, targetID, ownerTypeStr, inManagementMode, true); err != nil {
		trace.GetLogger(ctx).Errorf(
			"failed to check share permission for user %d on %s %s: %v",
			userID,
			ownerTypeStr,
			ownerID,
			err,
		)
		return localerrors.NewRPCError(codes.ImagePermissionDenied, "permission denied")
	} else if !ok {
		trace.GetLogger(ctx).Warnf(
			"user %d does not have share permission on %s %s",
			userID,
			ownerTypeStr,
			ownerID,
		)
		return localerrors.NewRPCError(codes.ImagePermissionDenied, "permission denied")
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
) error {
	logger := trace.GetLogger(ctx)

	switch image.OwnerType {
	case types.OwnerTypeUser:
		ownerID, err := strconv.ParseInt(image.OwnerID, 10, 64)
		if err != nil || ownerID != userID {
			return localerrors.NewRPCError(codes.ImagePermissionDenied, "permission denied")
		}
		return nil
	case types.OwnerTypeProject:
		return h.ensureDeleteSharedImagePermission(
			ctx,
			userID,
			image.OwnerID,
			types.OwnerTypeProject,
			inManagementMode,
		)
	case types.OwnerTypeOrganization:
		return h.ensureDeleteSharedImagePermission(
			ctx,
			userID,
			image.OwnerID,
			types.OwnerTypeOrganization,
			inManagementMode,
		)
	case types.OwnerTypePlatform:
		return h.ensureDeleteSharedImagePermission(
			ctx,
			userID,
			api.GetPlatformID().String(),
			types.OwnerTypePlatform,
			inManagementMode,
		)
	default:
		logger.Errorf("unsupported owner type %v for image %s", image.OwnerType, image.ID)
		return localerrors.NewRPCError(codes.ImagePermissionDenied, "permission denied")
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
) error {
	if h.iamClient == nil {
		return localerrors.NewRPCError(codes.ImagePermissionDenied, "permission denied")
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
			return localerrors.NewRPCError(codes.ImagePermissionDenied, "permission denied")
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
		return localerrors.NewRPCError(codes.ImagePermissionDenied, "permission denied")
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
) *internalservice.CreateImageRequest {
	return &internalservice.CreateImageRequest{
		Name:           req.Name,
		Tag:            req.Tag,
		From:           req.From,
		UsedFor:        req.UsedFor,
		Description:    req.Description,
		Labels:         convertProtoLabels(req.Labels),
		SourceType:     utils.ToModelSourceType(req.SourceType),
		CreatorID:      userID,
		OwnerID:        strconv.FormatInt(userID, 10),
		OwnerType:      utils.ToModelOwnerType("user"),
		ProjectID:      projectID,
		OrganizationID: organizationID,
		ClusterID:      types.UUID{},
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
// - 无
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
) {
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
	message, _ := json.Marshal(payload)
	if err := utils.SendMessage(h.mqClient, message); err != nil {
		logger.Errorf("failed to send message to mq: %v", err)
	}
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
	if req.Type != "" {
		filter.Type = utils.ToModelImageType(req.Type)
	}
	if req.SourceType != "" {
		filter.SourceType = utils.ToModelSourceType(req.SourceType)
	}
	if req.UsedFor != "" {
		filter.UsedFor = utils.ToModelUsedFor([]string{req.UsedFor})
	}
	if req.Status != "" {
		filter.Status = utils.ToModelStatus(req.Status)
	}
	for _, lf := range req.Labels {
		match := repositories.Exists
		if lf.Match == proto.LabelMatchType_LABEL_MATCH_TYPE_EXACT {
			match = repositories.Exact
		}
		filter.Labels = append(filter.Labels, repositories.LabelFilter{
			Key:   lf.Key,
			Value: lf.Value,
			Match: match,
		})
	}
	return filter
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
	filter *repositories.ImageFilter,
	mode string,
	userID int64,
	projectID types.UUID,
	organizationID types.UUID,
	orgUnitIDNameMap map[string]string,
) error {
	switch mode {
	case "console": // 个人工作台模式
		if !projectID.IsEmpty() { // 项目范围
			filter.OwnerTypes = []types.OwnerType{types.OwnerTypeUser, types.OwnerTypeProject}
			filter.ProjectIDs = []types.UUID{projectID}
			filter.OwnerIDs = []string{strconv.FormatInt(userID, 10), projectID.String()}
		} else if !organizationID.IsEmpty() { // 组织范围
			filter.OwnerTypes = []types.OwnerType{types.OwnerTypeUser, types.OwnerTypeProject, types.OwnerTypeOrganization}
			filter.OwnerIDs = []string{strconv.FormatInt(userID, 10)}
			for id := range orgUnitIDNameMap {
				filter.OwnerIDs = append(filter.OwnerIDs, id)
			}
			filter.OwnerIDs = append(filter.OwnerIDs, organizationID.String())
			filter.OrganizationID = organizationID // 过滤掉不属于该组织的项目镜像
		} else { // 平台范围
			filter.OwnerTypes = []types.OwnerType{types.OwnerTypeUser, types.OwnerTypeProject, types.OwnerTypeOrganization, types.OwnerTypePlatform}
			filter.OwnerIDs = []string{strconv.FormatInt(userID, 10)}
			for id := range orgUnitIDNameMap {
				filter.OwnerIDs = append(filter.OwnerIDs, id)
			}
			filter.OwnerIDs = append(filter.OwnerIDs, api.GetPlatformID().String())
		}
	case "admin": // 管理员模式
		if !projectID.IsEmpty() { // 项目范围
			filter.OwnerTypes = []types.OwnerType{types.OwnerTypeUser, types.OwnerTypeProject}
			filter.ProjectIDs = append(filter.ProjectIDs, projectID)
		} else if !organizationID.IsEmpty() { // 组织范围
			filter.OwnerTypes = []types.OwnerType{types.OwnerTypeOrganization}
			filter.OwnerIDs = append(filter.OwnerIDs, organizationID.String())
		} else { // 平台范围
			filter.OwnerTypes = []types.OwnerType{types.OwnerTypePlatform}
		}
	default: // 用户模式（上下文为项目）
		if projectID.IsEmpty() || organizationID.IsEmpty() {
			return localerrors.NewRPCError(
				codes.InvalidArguments,
				"project ID and organization ID are required in user mode",
			)
		}
		filter.ProjectIDs = append(filter.ProjectIDs, projectID)
		filter.OwnerIDs = append(
			filter.OwnerIDs,
			strconv.FormatInt(userID, 10),
			projectID.String(),
			organizationID.String(),
			api.GetPlatformID().String(),
		)
	}
	return nil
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
	iamClient IAMPermissionChecker,
) *models.Image {
	logger := trace.GetLogger(ctx)

	newImage := originImage.Clone()
	newImage.OwnerType = utils.ToModelOwnerType(req.OwnerType)
	newImage.OwnerID = req.OwnerId
	newImage.Name = name
	newImage.Tag = tag
	newImage.Fqin = newRepoName // 使用新的 repo 名避免唯一约束冲突
	if req.Description != "" {
		newImage.Description = req.Description
	}
	if req.OwnerType == "platform" {
		newImage.OwnerID = api.GetPlatformID().String()
		newImage.OrganizationID = &types.UUID{}
		newImage.ProjectID = &types.UUID{}
	} else if req.OwnerType == "organization" {
		orgID := types.MustParseUUID(req.OwnerId)
		newImage.OrganizationID = &orgID
		newImage.ProjectID = &types.UUID{}
	} else if req.OwnerType == "project" {
		// iamClient may be nil in tests or some environments; check before calling.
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

	return newImage
}

// sendShareMessage 发布镜像分享 MQ 消息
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
// - 无
//
// 处理流程:
// 1. 生成源与目标的 FQIN
// 2. 构造 MQ 消息载荷并序列化
// 3. 发送消息至 MQ，并记录失败日志
func (h *Service) sendShareMessage(
	ctx context.Context,
	originImage *models.Image,
	newImage *models.Image,
	originID types.UUID,
	operationID string,
	traceID string,
) {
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

	shareMsg := utils.ImageShareMessage{
		OriginImageID: originID.String(),
		NewImageID:    newImage.ID.String(),
		OriginFQIN:    originFqin,
		NewFQIN:       newFullFqin,
		OperationID:   operationID,
		OperationType: "share",
		TraceID:       traceID,
	}
	message, _ := json.Marshal(shareMsg)
	if err := utils.SendMessage(h.mqClient, message); err != nil {
		logger.Errorf("failed to send share message to mq: %v", err)
	}
}

// validateGetStatisticsRequest 校验统计请求参数合法性
// 确保目标类型及必要参数已填写
//
// 参数:
// - req: GetStatistics 请求体
//
// 返回值:
// - error: 参数缺失或非法时返回错误，成功时为 nil
//
// 处理流程:
// 1. 检查 target_type 是否填写
// 2. 对需要 target_id 的类型执行非空校验
// 3. 校验通过返回 nil
func validateGetStatisticsRequest(req *proto.GetStatisticsRequest) error {
	if req.TargetType == "" {
		return localerrors.NewRPCError(codes.InvalidArguments, "target_type is required")
	}
	if requiresTargetID(req.TargetType) && req.TargetId == "" {
		return localerrors.NewRPCError(
			codes.InvalidArguments,
			"target_id is required for project/organization scope",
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
			fmt.Sprintf("failed to fetch accessible org units: %v", err),
		)
	}
	return orgUnitIDNameMap, nil
}

// applyStatisticsTargetFilter 根据统计目标设置过滤条件
// 结合目标范围及组织单元信息限制镜像集合
//
// 参数:
// - req: GetStatistics 请求体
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
	req *proto.GetStatisticsRequest,
	filter *repositories.ImageFilter,
	orgUnitIDNameMap map[string]string,
	ownerIDs map[string]struct{},
) error {
	targetTypeEnum, ok := utils.ParseProtoOwnerType(req.TargetType)
	if !ok {
		return localerrors.NewRPCError(codes.InvalidArguments, "invalid target_type")
	}

	switch targetTypeEnum {
	case types.OwnerTypeProject:
		projectID, err := types.ParseUUID(req.TargetId)
		if err != nil {
			return localerrors.NewRPCError(
				codes.InvalidArguments,
				"invalid target_id for project scope",
			)
		}
		filter.OwnerTypes = []types.OwnerType{types.OwnerTypeUser, types.OwnerTypeProject}
		filter.ProjectIDs = []types.UUID{projectID}
		addOwnerID(ownerIDs, projectID.String())
	case types.OwnerTypeOrganization:
		orgID, err := types.ParseUUID(req.TargetId)
		if err != nil {
			return localerrors.NewRPCError(
				codes.InvalidArguments,
				"invalid target_id for organization scope",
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
		return localerrors.NewRPCError(codes.InvalidArguments, "invalid target_type")
	}
	return nil
}
