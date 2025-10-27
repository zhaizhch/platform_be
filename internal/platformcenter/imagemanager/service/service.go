// Package service 包含 gRPC 服务的处理器实现，将 service 层暴露为 RPC。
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
	"google.golang.org/grpc"
	"gorm.io/gorm"
)

// Service 是 ImageService 的 gRPC 处理器，封装了 internalservice 层以处理业务请求。
type Service struct {
	server.PlatformServiceBase
	proto.UnimplementedImageServiceServer

	internalService internalservice.InternalService // 处理镜像相关的业务逻辑
	mqClient        mq.PlatformMQ                   // 消息队列客户端
	authClient      IAMPermissionChecker            // Auth 客户端，用于权限检查
}

// constructor variables for easier testing (can be overridden by tests)
var (
	newImageRepository     = repositories.NewImageRepository
	newOperationRepository = repositories.NewOperationRepository
	newInternalService     = internalservice.NewInternalService
	newIAMClient           = func(db *gorm.DB) IAMPermissionChecker { return clients.NewIAMClient(db) }
)

// IAMPermissionChecker 定义 IAM 权限校验所需的方法，便于测试替换。
type IAMPermissionChecker interface {
	IsProjectMember(userID int64, projectID types.UUID, failOnNonActive bool) (bool, error)
}

// NewService 创建 Service 实例，负责构建 repository 和 internalservice 的依赖。
// 传入的 db 用于创建 repository，如果任何 repository 构建失败则返回错误。
func NewService(db *gorm.DB, mq mq.PlatformMQ) (*Service, error) {
	imageRepo, err := newImageRepository(db)
	if err != nil {
		return nil, err
	}
	opRepo, err := newOperationRepository(db)
	if err != nil {
		return nil, err
	}
	authClient := newIAMClient(db)
	internalService, err := newInternalService(imageRepo, opRepo)
	if err != nil {
		return nil, err
	}
	return &Service{
		internalService: internalService,
		mqClient:        mq,
		authClient:      authClient,
	}, nil
}

// CreateImage 处理 CreateImage RPC 请求
func (h *Service) CreateImage(
	ctx context.Context,
	req *proto.CreateImageRequest,
) (*proto.CreateImageResponse, error) {
	if err := types.ValidateHeader(req.Header, true, false, true, true); err != nil {
		return nil, err
	}

	userID, organizationID, projectID, traceID := types.GetHeaderInfo(req.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)

	if err := h.ensureProjectMembership(ctx, userID, projectID); err != nil {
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

	logger.Infof(
		"received a request to create image from user %d, with name: %s, tag: %s",
		userID,
		req.Name,
		req.Tag,
	)

	// 检查镜像是否已存在
	newRepoName := utils.GenerateRepoName(types.OwnerTypeUser, strconv.FormatInt(userID, 10), req.Name, req.Tag)

	// 检查 repo 名是否已存在（DB 中的 Fqin 存的是 repo 名）
	if exist, err := h.internalService.ExistsByFQIN(newRepoName); err != nil {
		return nil, localerrors.NewRPCError(
			codes.ImageOperationFailed,
			fmt.Sprintf("failed to check FQIN existence: %v", err),
		)
	} else if exist {
		return nil, localerrors.NewRPCError(codes.ImageAlreadyExists, "image already exists in the target")
	}

	createReq := buildCreateImageRequest(req, userID, organizationID, projectID)

	// 在数据库中创建镜像记录和操作记录
	image, operationID, err := h.internalService.CreateImage(createReq)
	if err != nil {
		if localerrors.IsUniqueConstraintViolation(err) {
			logger.Errorf("image already exists: %v", err)
			return nil, localerrors.NewRPCError(codes.ImageAlreadyExists, "image already exists in the target")
		}
		logger.Errorf("failed to insert new image to database: %v", err)
		return nil, localerrors.NewRPCError(codes.ImageOperationFailed,
			fmt.Sprintf("failed to insert new image to database: %v", err))
	}

	// 发送消息给Worker，开始异步导入镜像
	h.publishImportMessage(ctx, image, operationID, traceID)

	return &proto.CreateImageResponse{
		Id:          image.ID.String(),
		OperationId: operationID,
	}, nil
}

// ShareImage 处理 ShareImage RPC 请求，实现镜像分享功能。
func (h *Service) ShareImage(
	ctx context.Context,
	req *proto.ShareImageRequest,
) (*proto.ShareImageResponse, error) {
	// 设置 trace 信息，便于链路追踪
	userID, _, _, traceID := types.GetHeaderInfo(req.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	// TODO: 校验用户是否在目标项目/组织

	logger := trace.GetLogger(ctx)
	logger.Infof("received a request to share image with ID: %s", req.Id)

	// TODO: senwang 校验ownership

	// 获取原镜像
	originID := types.MustParseUUID(req.Id)
	originImage, originLabels, err := h.internalService.GetImage(originID)
	if err != nil {
		logger.Errorf("failed to get image details: %v", err)
		if libErrors.Is(err, gorm.ErrRecordNotFound) {
			return nil, localerrors.NewRPCError(codes.ImageNotFound, fmt.Sprintf("image not found: %s", req.Id))
		}
		return nil, localerrors.NewRPCError(
			codes.ImageShareFailed,
			fmt.Sprintf("failed to retrieve image details: %v", err),
		)
	}

	// 计算新镜像的名称、标签与仓库名
	name, tag := resolveNameTag(req, originImage)
	newRepoName := utils.GenerateRepoName(utils.ToModelOwnerType(req.OwnerType), req.OwnerId, name, tag)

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
	newImage := buildSharedImage(originImage, name, tag, newRepoName, req)

	// 创建镜像和操作记录
	image, operationID, err := h.internalService.CreateImageFromShare(newImage, newLabels, originID)
	if err != nil {
		if localerrors.IsUniqueConstraintViolation(err) {
			return nil, localerrors.NewRPCError(codes.ImageAlreadyExists, "image already exists in the target")
		}
		return nil, localerrors.NewRPCError(
			codes.ImageOperationFailed,
			fmt.Sprintf("failed to create shared image: %v", err),
		)
	}

	// MQ 通知 imageworker 复制镜像内容
	h.sendShareMessage(ctx, originImage, newImage, originID, operationID, traceID)

	return &proto.ShareImageResponse{Id: image.ID.String()}, nil
}

// GetImage 处理 GetImage 请求，返回镜像详情和标签列表。
func (h *Service) GetImage(
	ctx context.Context,
	req *proto.GetImageRequest,
) (*proto.GetImageResponse, error) {
	if err := types.ValidateHeader(req.Header, true, false, false, false); err != nil {
		return nil, err
	}
	// PGV 已经保证 ID 格式和非空，这里直接转换为 types.UUID
	imageID := types.MustParseUUID(req.Id)

	userID, organizationID, projectID, traceID := types.GetHeaderInfo(req.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)

	logger := trace.GetLogger(ctx)
	logger.Infof("received a request to get image details with image ID: %s", req.GetId())

	// TODO: 实现IAM鉴权逻辑

	// 调用 service 层获取镜像详情和标签列表
	image, labels, err := h.internalService.GetImage(imageID)
	if err != nil {
		logger.Errorf("failed to get image details: %v", err)
		// 区分找不到和其它错误
		if libErrors.Is(err, gorm.ErrRecordNotFound) {
			return nil, localerrors.NewRPCError(codes.ImageNotFound, fmt.Sprintf("image not found: %s", req.Id))
		}
		return nil, localerrors.NewRPCError(
			codes.GetImageFailed,
			fmt.Sprintf("failed to retrieve image details: %v", err),
		)
	}

	// TODO: 实现管理员视角获取镜像详情逻辑
	// 使用 utils 中的鉴权辅助函数检查权限
	if perr := utils.CheckImageOwnerPermission(image, userID, organizationID, projectID); perr != nil {
		logger.Errorf("permission denied: %v", perr)
		return nil, localerrors.NewRPCError(codes.ImagePermissionDenied, perr.Error())
	}

	pbImage := utils.ToProtoImage(image, labels)
	logger.Debugf("successfully retrieved image details: %+v", pbImage)
	return &proto.GetImageResponse{Image: pbImage}, nil
}

// ListImages 处理列出镜像的请求
func (h *Service) ListImages(
	ctx context.Context,
	req *proto.ListImagesRequest,
) (*proto.ListImagesResponse, error) {
	userID, organizationID, projectID, traceID := types.GetHeaderInfo(req.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)

	limit, page, offset := resolvePaging(req.Paging)
	filter := buildImageFilterFromRequest(req)

	mode := req.Mode
	if mode == "" {
		mode = "user"
	}
	if err := applyListModeFilters(filter, mode, userID, projectID, organizationID); err != nil {
		logger.Errorf("failed to apply list mode %s: %v", mode, err)
		return nil, err
	}

	images, total, err := h.internalService.ListImages(filter, offset, int(limit))
	if err != nil {
		logger.Errorf("failed to list images: %v", err)
		return nil, localerrors.NewRPCError(codes.GetImageFailed, err.Error())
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
			CreatorName:      "", // 需批量补全
			CreatorId:        img.CreatorID,
			OwnerId:          img.OwnerID,
			OwnerName:        "", // 需批量补全
			OwnerType:        utils.ToProtoOwnerType(img.OwnerType),
			ClusterId:        "",
			ProjectId:        "",
			ProjectName:      "", // 需批量补全
			OrganizationId:   "",
			OrganizationName: "", // 需批量补全
			SourceType:       utils.ToProtoSourceType(img.SourceType),
			CreatedAt:        img.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
			UpdatedAt:        img.UpdatedAt.Format("2006-01-02T15:04:05Z07:00"),
			DeletedAt:        "",
		}
		for _, label := range labels {
			pbImg.Labels = append(pbImg.Labels, &proto.ImageLabel{
				Key:   label.Key,
				Value: label.Value,
			})
		}
		pbImages = append(pbImages, pbImg)
	}

	// TODO: service 层批量调用 gRPC API 补全 creator/project/organization/owner 名称等信息

	return &proto.ListImagesResponse{
		Paging: &pbcommon.PagingInfo{
			PageSize: limit,
			Page:     page,
			Total:    int64(total),
		},
		Images: pbImages,
	}, nil
}

// UpdateImageMetadata 更新镜像的描述和标签。
func (h *Service) UpdateImageMetadata(
	ctx context.Context,
	req *proto.UpdateImageMetadataRequest,
) (*proto.UpdateImageMetadataResponse, error) {
	imageID := types.MustParseUUID(req.Id)
	userID, _, _, traceID := types.GetHeaderInfo(req.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)
	logger.Infof("received a request to update image metadata with image ID: %s", req.GetId())

	image, _, err := h.internalService.GetImage(imageID)
	if err != nil {
		logger.Errorf("failed to get image info: %v", err)
		if libErrors.Is(err, gorm.ErrRecordNotFound) {
			return nil, localerrors.NewRPCError(codes.ImageNotFound, fmt.Sprintf("image not found: %s", req.Id))
		}
		return nil, localerrors.NewRPCError(codes.GetImageFailed, fmt.Sprintf("failed to get image info: %v", err))
	}
	logger.Info("successfully retrieved image info for update")

	if image.Type == models.Stock { // 平台内置镜像不能被更新
		return nil, localerrors.NewRPCError(codes.ImagePermissionDenied, "permission denied")
	}

	// 鉴权
	switch image.OwnerType {
	case types.OwnerTypeUser:
		// 普通用户只能更新自己创建的镜像
		if oID, err := strconv.ParseInt(image.OwnerID, 10, 64); err != nil || oID != userID {
			return nil, localerrors.NewRPCError(codes.ImagePermissionDenied, "permission denied")
		}
	case types.OwnerTypeProject:
		// 项目镜像只能被项目管理员更新
		// TODO: senwang 实现项目管理员权限检查
		return nil, localerrors.NewRPCError(codes.ImagePermissionDenied, "permission denied")
	case types.OwnerTypeOrganization:
		// 组织镜像只能被组织管理员更新
		// TODO: senwang 实现组织管理员权限检查
		return nil, localerrors.NewRPCError(codes.ImagePermissionDenied, "permission denied")
	default:
		// TODO: senwang 平台镜像只能被平台管理员更新
		return nil, localerrors.NewRPCError(codes.ImagePermissionDenied, "permission denied")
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
			return nil, localerrors.NewRPCError(codes.ImageNotFound, fmt.Sprintf("image not found: %s", req.Id))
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

// DeleteImage 删除镜像
func (h *Service) DeleteImage(
	ctx context.Context,
	req *proto.DeleteImageRequest,
) (*proto.DeleteImageResponse, error) {
	imageID := types.MustParseUUID(req.Id)
	userID, _, _, traceID := types.GetHeaderInfo(req.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)
	logger.Infof("received a request to delete image with image ID: %s", imageID)

	// TODO: senwang 鉴权

	operationID, code, err := h.internalService.DeleteImage(imageID, false)
	if err != nil {
		logger.Errorf("failed to delete image with image ID: %s, error: %v", imageID, err)
		return nil, localerrors.NewRPCError(code,
			fmt.Sprintf("failed to delete image with image ID: %s, error: %v", imageID, err))
	}

	// 发送消息队列通知，通知镜像删除操作已发起
	fqin, _ := h.internalService.GetFQIN(imageID)
	deleteMsg := utils.ImageDeleteMessage{
		ImageID:       req.Id,
		OperationID:   operationID,
		InternalFQIN:  fqin,
		OperationType: "delete",
		TraceID:       traceID,
	}
	message, _ := json.Marshal(deleteMsg)
	err = utils.SendMessage(h.mqClient, message)
	if err != nil {
		logger.Errorf("failed to send delete message to mq: %v", err)
	}

	logger.Infof("successfully initiated delete operation for image ID: %s, operation ID: %s", imageID, operationID)
	return &proto.DeleteImageResponse{
		Id:          req.Id,
		OperationId: operationID,
	}, nil
}

// GetImageFQIN 返回镜像的 FQIN（全限定镜像名），TODO: 具体实现待完成。
func (h *Service) GetImageFQIN(
	ctx context.Context,
	req *proto.GetImageFQINRequest,
) (*proto.GetImageFQINResponse, error) {
	imageID := types.MustParseUUID(req.Id)
	_, _, _, traceID := types.GetHeaderInfo(req.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, 0)
	logger := trace.GetLogger(ctx)
	logger.Infof("received a request to get image FQIN with image ID: %s", req.GetId())

	fqin, err := h.internalService.GetFQIN(imageID)
	if err != nil {
		logger.Errorf("failed to get image FQIN: %v", err)
		return nil, localerrors.NewRPCError(codes.GetFQINFailed, fmt.Sprintf("failed to get image FQIN: %v", err))
	}

	return &proto.GetImageFQINResponse{Fqin: fqin}, nil
}

// CleanupImages 清理指定范围的镜像
func (h *Service) CleanupImages(
	ctx context.Context,
	req *pbcommon.DeleteWithScopeRequest,
) (*pbcommon.SuccessResponse, error) {
	// TODO: 鉴权和Quota归还
	logger := trace.GetLogger(ctx)
	scopeType := req.ScopeType
	scopeID := req.ScopeId
	isRemoveMember := req.IsRemoveMember
	userID := req.UserId
	traceID := types.NewUUID().String()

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
		return nil, localerrors.NewRPCError(codes.ImageOperationFailed, "failed to list images for cleanup")
	}

	// 删除数据库中的镜像
	for _, img := range imagesToDelete {
		operationID, code, delErr := h.internalService.DeleteImage(img.ID, true)
		if delErr != nil {
			logger.Errorf("failed to delete image with image ID: %s, error: %v", img.ID, delErr)
			return nil, localerrors.NewRPCError(code,
				fmt.Sprintf("failed to delete image with image ID: %s, error: %v", img.ID, delErr))
		}
		// 发送 MQ 通知 imageworker
		// 发送消息队列通知，通知镜像删除操作已发起
		fqin, _ := h.internalService.GetFQIN(img.ID)
		deleteMsg := utils.ImageDeleteMessage{
			ImageID:       img.ID.String(),
			OperationID:   operationID,
			InternalFQIN:  fqin,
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

// GetStatistics 获取镜像统计信息（TODO: 具体实现待完成）。
func (h *Service) GetStatistics(
	ctx context.Context,
	req *proto.GetStatisticsRequest,
) (*proto.GetStatisticsResponse, error) {
	userID, _, _, traceID := types.GetHeaderInfo(req.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)

	// 参数校验
	if req.TargetType == "" {
		return nil, localerrors.NewRPCError(codes.InvalidArguments, "target_type is required")
	}
	if (req.TargetType == "project" || req.TargetType == "organization") && req.TargetId == "" {
		return nil, localerrors.NewRPCError(
			codes.InvalidArguments,
			"target_id is required for project/organization scope",
		)
	}

	filter := &repositories.ImageFilter{}

	switch req.TargetType {
	case "project":
		filter.OwnerTypes = []types.OwnerType{types.OwnerTypeUser, types.OwnerTypeProject}
		filter.ProjectIDs = []types.UUID{types.MustParseUUID(req.TargetId)}
		filter.OwnerIDs = []string{strconv.FormatInt(userID, 10), req.TargetId}
	case "organization":
		filter.OwnerTypes = []types.OwnerType{types.OwnerTypeUser, types.OwnerTypeProject, types.OwnerTypeOrganization}
		filter.OwnerIDs = []string{strconv.FormatInt(userID, 10), req.TargetId}
		// TODO: senwang filter.OwnerIDs = append(filter.OwnerIDs, 所有用户所在项目的项目ID)
	case "platform":
		filter.OwnerTypes = []types.OwnerType{
			types.OwnerTypeUser,
			types.OwnerTypeProject,
			types.OwnerTypeOrganization,
			types.OwnerTypePlatform,
		}
		filter.OwnerIDs = []string{strconv.FormatInt(userID, 10)}
		// TODO: senwang filter.OwnerIDs = append(filter.OwnerIDs, 所有用户所在所有项目的项目ID)
		// TODO: senwang filter.OwnerIDs = append(filter.OwnerIDs, 所有用户所在所有组织的组织ID)
		filter.OwnerIDs = append(filter.OwnerIDs, api.PlatformEntityID)
	default:
		return nil, localerrors.NewRPCError(codes.InvalidArguments, "invalid target_type")
	}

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

// AttachToServer 将 ImageService 注册到给定的 gRPC 服务器上。
func (h *Service) AttachToServer(server *grpc.Server) {
	proto.RegisterImageServiceServer(server, h)
}

// CollectMetrics 返回该服务需要收集的 prometheus 指标集合。
func (h *Service) CollectMetrics() []prometheus.Collector {
	return []prometheus.Collector{}
}

// ServiceName 返回服务名，用于服务注册与识别。
func (h *Service) ServiceName() string {
	return "ImageService"
}

// GetServiceHandlerRegisterFn 返回用于将服务绑定到 grpc-gateway 的注册函数。
func (h *Service) GetServiceHandlerRegisterFn() server.ServiceHandlerRegisterFn {
	return proto.RegisterImageServiceHandler
}

func (h *Service) ensureProjectMembership(ctx context.Context, userID int64, projectID types.UUID) error {
	if h.authClient == nil {
		return nil
	}
	ok, err := h.authClient.IsProjectMember(userID, projectID, true)
	if !ok || err != nil {
		trace.GetLogger(ctx).Errorf(
			"user %d is not a member of project %s or IAM check failed: %v",
			userID,
			projectID,
			err,
		)
		return localerrors.NewRPCError(codes.ImagePermissionDenied, "permission denied")
	}
	return nil
}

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

func (h *Service) publishImportMessage(
	ctx context.Context,
	image *models.Image,
	operationID string,
	traceID string,
) {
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
		trace.GetLogger(ctx).Errorf("failed to send message to mq: %v", err)
	}
}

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

func applyListModeFilters(
	filter *repositories.ImageFilter,
	mode string,
	userID int64,
	projectID types.UUID,
	organizationID types.UUID,
) error {
	switch mode {
	case "console":
		if !projectID.IsEmpty() {
			filter.OwnerTypes = []types.OwnerType{types.OwnerTypeUser, types.OwnerTypeProject}
			filter.ProjectIDs = []types.UUID{projectID}
			filter.OwnerIDs = []string{strconv.FormatInt(userID, 10), projectID.String()}
		} else if !organizationID.IsEmpty() {
			filter.OwnerTypes = []types.OwnerType{types.OwnerTypeUser, types.OwnerTypeProject, types.OwnerTypeOrganization}
			filter.OwnerIDs = []string{strconv.FormatInt(userID, 10)}
			// TODO: senwang filter.OwnerIDs = append(filter.OwnerIDs, 所有用户所在项目的项目ID)
			filter.OwnerIDs = append(filter.OwnerIDs, organizationID.String())
		} else {
			filter.OwnerTypes = []types.OwnerType{types.OwnerTypeUser, types.OwnerTypeProject, types.OwnerTypeOrganization, types.OwnerTypePlatform}
			filter.OwnerIDs = []string{strconv.FormatInt(userID, 10)}
			// TODO: senwang filter.OwnerIDs = append(filter.OwnerIDs, 所有用户所在所有项目的项目ID)
			// TODO: senwang filter.OwnerIDs = append(filter.OwnerIDs, 所有用户所在所有组织的组织ID)
			filter.OwnerIDs = append(filter.OwnerIDs, api.PlatformEntityID)
		}
	case "admin":
		if !projectID.IsEmpty() {
			filter.OwnerTypes = []types.OwnerType{types.OwnerTypeUser, types.OwnerTypeProject}
			filter.ProjectIDs = append(filter.ProjectIDs, projectID)
		} else if !organizationID.IsEmpty() {
			filter.OwnerTypes = []types.OwnerType{types.OwnerTypeOrganization}
			filter.OwnerIDs = append(filter.OwnerIDs, organizationID.String())
		} else {
			filter.OwnerTypes = []types.OwnerType{types.OwnerTypePlatform}
		}
	default: // user mode
		if projectID.IsEmpty() || organizationID.IsEmpty() {
			return localerrors.NewRPCError(
				codes.InvalidArguments,
				"project ID or organization ID is empty in user mode",
			)
		}
		filter.ProjectIDs = append(filter.ProjectIDs, projectID)
		filter.OwnerIDs = append(
			filter.OwnerIDs,
			strconv.FormatInt(userID, 10),
			projectID.String(),
			organizationID.String(),
			api.PlatformEntityID,
		)
	}
	return nil
}

// resolveNameTag 解析分享请求中的 name 与 tag，若为空则回退到原镜像的值。
func resolveNameTag(req *proto.ShareImageRequest, originImage *models.Image) (name string, tag string) {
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

// mergeLabels 将原标签与请求中的覆盖标签合并；值为空表示删除该键。
func mergeLabels(originLabels []*models.ImageLabel, override []*proto.ImageLabel) []*models.ImageLabel {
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

// buildSharedImage 基于原镜像与分享请求构造新的镜像对象。
func buildSharedImage(
	originImage *models.Image,
	name string,
	tag string,
	newRepoName string,
	req *proto.ShareImageRequest,
) *models.Image {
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
		newImage.OwnerID = api.PlatformEntityID
	}
	return newImage
}

// sendShareMessage 通过 MQ 通知 imageworker 执行分享（复制）操作。
func (h *Service) sendShareMessage(
	ctx context.Context,
	originImage *models.Image,
	newImage *models.Image,
	originID types.UUID,
	operationID string,
	traceID string,
) {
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
		trace.GetLogger(ctx).Errorf("failed to send share message to mq: %v", err)
	}
}
