// Package service 包含 gRPC 服务的处理器实现，将 service 层暴露为 RPC。
package service

import (
	"context"
	"encoding/json"
	libErrors "errors"
	"fmt"
	"path/filepath"
	"strconv"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/config"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/mq"
	"gitlab.bjuci.io/platform-be/internal/common/server"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/imagemanager/internalservice"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/imagemanager/models"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/imagemanager/repositories"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/imagemanager/utils"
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
}

// constructor variables for easier testing (can be overridden by tests)
var (
	newImageRepository     = repositories.NewImageRepository
	newOperationRepository = repositories.NewOperationRepository
	newInternalService     = internalservice.NewInternalService
)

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
	internalService, err := newInternalService(imageRepo, opRepo)
	if err != nil {
		return nil, err
	}
	return &Service{
		internalService: internalService,
		mqClient:        mq,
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

	// TODO: 验证用户是否有ViewProjectMeta权限
	// TODO: senwang 验证用户的配额是否满足
	// TODO: senwang 检查项目和组织是否冻结

	ctx = trace.SetTraceInfo(ctx, traceID, userID)
	logger := trace.GetLogger(ctx)

	if req.SourceType != "import" {
		logger.Errorf("invalid source type: %s", req.SourceType)
		return nil, errors.NewRPCError(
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

	createReq := &internalservice.CreateImageRequest{
		Name:           req.Name,
		Tag:            req.Tag,
		From:           req.From,
		UsedFor:        req.UsedFor,
		Description:    req.Description,
		SourceType:     utils.ToModelSourceType(req.SourceType),
		CreatorID:      userID,
		OwnerID:        strconv.FormatInt(userID, 10),
		OwnerType:      utils.ToModelOwnerType("user"), // 只允许普通用户创建镜像
		ProjectID:      projectID,
		OrganizationID: organizationID,
		ClusterID:      types.UUID{},
		Labels:         make([]*models.ImageLabel, 0, len(req.Labels)),
	}

	for _, pbLabel := range req.Labels {
		createReq.Labels = append(createReq.Labels, &models.ImageLabel{
			Key:   pbLabel.Key,
			Value: pbLabel.Value,
		})
	}

	// 在数据库中创建镜像记录和操作记录
	image, operationID, err := h.internalService.CreateImage(createReq)
	if err != nil {
		logger.Errorf("failed to insert new image to database: %v", err)
		return nil, errors.NewRPCError(codes.ImageOperationFailed,
			fmt.Sprintf("failed to insert new image to database: %v", err))
	}

	// 发送消息给Worker，开始异步导入镜像
	payload := map[string]interface{}{
		"image_id":     image.ID.String(),
		"operation_id": operationID,
		"internal_fqin": utils.GenerateFQIN(
			image.Type,
			filepath.Join(image.OwnerID, image.Name+":"+image.Tag),
			&config.GetConfig().Image,
		),
		"external_fqin":  image.SourceFrom,
		"operation_type": "import",
		"trace_id":       traceID,
	}

	// 发送消息给Worker，开始异步导入镜像，Worker会处理消息未发送成功的情况
	message, _ := json.Marshal(payload)
	err = utils.SendMessage(h.mqClient, message)
	if err != nil {
		logger.Errorf("failed to send message to mq: %v", err)
	}

	// 设置operation状态为Pending，等待Worker处理，Worker会处理状态更新失败的情况
	if err := h.internalService.SetOperationStatus(operationID, models.Pending, logger); err != nil {
		logger.Errorf("failed to update operation to pending: %v", err)
	}

	return &proto.CreateImageResponse{
		Id:          image.ID.String(),
		OperationId: operationID,
	}, nil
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
			return nil, errors.NewRPCError(codes.ImageNotFound, fmt.Sprintf("image not found: %s", req.Id))
		}
		return nil, errors.NewRPCError(
			codes.GetImageFailed,
			fmt.Sprintf("failed to retrieve image details: %v", err),
		)
	}

	// TODO: 实现管理员视角获取镜像详情逻辑
	// 使用 utils 中的鉴权辅助函数检查权限
	if perr := utils.CheckImageOwnerPermission(image, userID, organizationID, projectID); perr != nil {
		logger.Errorf("permission denied: %v", perr)
		return nil, errors.NewRPCError(codes.ImagePermissionDenied, perr.Error())
	}

	pbImage := utils.ToProtoImage(image, labels)
	logger.Debugf("successfully retrieved image details: %+v", pbImage)
	return &proto.GetImageResponse{Image: pbImage}, nil
}

// ListImages 处理列出镜像的请求（TODO: 具体实现待完成）。
func (h *Service) ListImages(
	_ context.Context,
	_ *proto.ListImagesRequest,
) (*proto.ListImagesResponse, error) {
	// TODO: 实现获取镜像列表的逻辑
	return nil, nil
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
			return nil, errors.NewRPCError(codes.ImageNotFound, fmt.Sprintf("image not found: %s", req.Id))
		}
		return nil, errors.NewRPCError(codes.GetImageFailed, fmt.Sprintf("failed to get image info: %v", err))
	}
	logger.Info("successfully retrieved image info for update")

	if image.Type == models.Stock { // 平台内置镜像不能被更新
		return nil, errors.NewRPCError(codes.ImagePermissionDenied, "permission denied")
	}

	// 鉴权
	switch image.OwnerType {
	case types.OwnerTypeUser:
		// 普通用户只能更新自己创建的镜像
		if oID, err := strconv.ParseInt(image.OwnerID, 10, 64); err != nil || oID != userID {
			return nil, errors.NewRPCError(codes.ImagePermissionDenied, "permission denied")
		}
	case types.OwnerTypeProject:
		// 项目镜像只能被项目管理员更新
		// TODO: senwang 实现项目管理员权限检查
		return nil, errors.NewRPCError(codes.ImagePermissionDenied, "permission denied")
	case types.OwnerTypeOrganization:
		// 组织镜像只能被组织管理员更新
		// TODO: senwang 实现组织管理员权限检查
		return nil, errors.NewRPCError(codes.ImagePermissionDenied, "permission denied")
	default:
		// TODO: senwang 平台镜像只能被平台管理员更新
		return nil, errors.NewRPCError(codes.ImagePermissionDenied, "permission denied")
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
			return nil, errors.NewRPCError(codes.ImageNotFound, fmt.Sprintf("image not found: %s", req.Id))
		}
		return nil, errors.NewRPCError(
			codes.ImageOperationFailed,
			fmt.Sprintf("failed to update image metadata: %v", err),
		)
	}

	logger.Infof("successfully updated image metadata: %s", imageID.String())
	return &proto.UpdateImageMetadataResponse{
		Id: imageID.String(),
	}, nil
}

// DeleteImage 删除镜像（TODO: 具体实现待完成）。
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

	operationID, code, err := h.internalService.DeleteImage(imageID)
	if err != nil {
		logger.Errorf("failed to delete image with image ID: %s, error: %v", imageID, err)
		return nil, errors.NewRPCError(code,
			fmt.Sprintf("failed to delete image with image ID: %s, error: %v", imageID, err))
	}

	// TODO: senwang 发送消息队列通知，通知镜像删除操作已发起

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
		return nil, errors.NewRPCError(codes.GetFQINFailed, fmt.Sprintf("failed to get image FQIN: %v", err))
	}

	return &proto.GetImageFQINResponse{Fqin: fqin}, nil
}

// CleanupImages 清理指定范围的镜像（TODO: 具体实现待完成）。
func (h *Service) CleanupImages(
	_ context.Context,
	_ *proto.CleanupImagesRequest,
) (*proto.CleanupImagesResponse, error) {
	// TODO: 实现清理镜像的逻辑
	return nil, nil
}

// GetStatistics 获取镜像统计信息（TODO: 具体实现待完成）。
func (h *Service) GetStatistics(
	_ context.Context,
	_ *proto.GetStatisticsRequest,
) (*proto.GetStatisticsResponse, error) {
	// TODO: 实现获取镜像统计信息的逻辑
	return nil, nil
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
