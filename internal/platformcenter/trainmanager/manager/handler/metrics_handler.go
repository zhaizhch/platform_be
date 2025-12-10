// Package handler implements the gRPC service for managing training tasks.
package handler

import (
	"context"
	"encoding/json"

	commonCodes "gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api/entity"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/manager"
	commonpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/trainmanager"

	"go.uber.org/zap"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"
	"gorm.io/gorm"
)

// MetricsHandler 处理训练指标相关的业务逻辑
type MetricsHandler struct {
	taskMgr manager.TrainTaskManagerInterface
	db      *gorm.DB
}

// NewMetricsHandler 创建一个新的训练指标处理器实例
func NewMetricsHandler(taskMgr manager.TrainTaskManagerInterface, db *gorm.DB) *MetricsHandler {
	return &MetricsHandler{
		taskMgr: taskMgr,
		db:      db,
	}
}

// CreateMetrics 创建训练指标
func (h *MetricsHandler) CreateMetrics(
	ctx context.Context,
	req *pb.CreateMetricsRequest,
) (*commonpb.SuccessResponse, error) {
	// 1 鉴权 使用taskAPIKey
	checkResult, err := manager.CheckHeaderAndManagementPermissions(
		ctx,
		h.db,
		req.Header,
		api.JobTypeTrainings,
	)
	if err != nil {
		return nil, err
	}
	ctx = checkResult.Context
	logger := checkResult.Logger
	logger.Infof("[train-service] %d begin to CreateMetrics : %+v ", req.GetHeader().GetUser().GetId(), req.GetList())
	// 2，构建指标实体列表
	metricsList := make([]entity.TrainMetricsDetailEntity, 0, len(req.GetList()))
	for _, metric := range req.GetList() {
		metricsJSON, err := json.Marshal(metric.GetMetrics())
		if err != nil {
			zap.S().Errorf("marshal metrics failed: %v", err)
			return nil, errors.NewRPCErrorf(commonCodes.InvalidArguments, "failed to marshal metrics: %v", err)
		}
		// 构建指标详情JSON
		metricDetail := entity.TrainMetricsDetailEntity{
			ProjectID:     types.MustParseUUIDContainEmptyStr(metric.GetMeta().GetProjectId()),
			UserID:        metric.GetMeta().GetUserId(),
			TrainID:       types.MustParseUUIDContainEmptyStr(metric.GetMeta().GetTrainId()),
			Step:          metric.Step,
			MetricsDetail: metricsJSON,
		}
		metricsList = append(metricsList, metricDetail)
	}

	// 3，调用manager层创建指标
	if err := h.taskMgr.CreateMetrics(ctx, &metricsList); err != nil {
		zap.S().Errorf("create metrics failed: %v", err)
		return nil, errors.NewRPCErrorf(commonCodes.CreateMetricsFailed, "failed to create metrics: %v", err)
	}

	zap.S().Infof("metrics created successfully, count: %d", len(metricsList))
	return &commonpb.SuccessResponse{}, nil
}

// GetTrainMetrics 获取训练指标
func (h *MetricsHandler) GetTrainMetrics(
	ctx context.Context,
	req *pb.GetTrainMetricsRequest,
) (*pb.GetTrainMetricsResponse, error) {
	// 1 & 2, 校验并解析请求对象，同时进行权限验证
	checkResult, err := manager.CheckHeaderAndManagementPermissions(
		ctx,
		h.db,
		req.Header,
		api.JobTypeTrainings,
	)
	if err != nil {
		return nil, err
	}
	ctx = checkResult.Context
	logger := checkResult.Logger

	// 3. 获取训练
	trainID := types.MustParseUUID(req.GetTrainId())
	_train, err := h.taskMgr.GetTrainDetailLite(ctx, trainID)
	if err != nil {
		return nil, errors.NewRPCErrorf(commonCodes.GetTrainDetailFailed, "failed to get train :%v", err)
	}

	// 4. 调用manager层获取指标数据
	if req.Limit == 0 {
		req.Limit = 10
	}
	metrics, err := h.taskMgr.GetTrainMetrics(ctx, trainID, req.Limit)
	if err != nil {
		logger.Errorf("get train metrics failed: %v", err)
		return nil, errors.NewRPCErrorf(commonCodes.GetTrainMetricsFailed,
			"failed to get train metrics: %v", err)
	}

	resp, err := h.MetricsDataHandler(metrics, types.StatusToString(types.State(_train.TrainStatus)))
	if err != nil {
		logger.Errorf("metrics data handle failed: %v", err)
		return nil, err
	}
	logger.Debugf("train metrics retrieved successfully, count: %+v", resp)

	return resp, nil
}

// GetTrainMetricsByStep 根据步数范围获取训练指标
func (h *MetricsHandler) GetTrainMetricsByStep(
	ctx context.Context,
	req *pb.GetTrainMetricsByStepRequest,
) (*pb.GetTrainMetricsResponse, error) {
	// 1 & 2, 校验并解析请求对象，同时进行权限验证
	checkResult, err := manager.CheckHeaderAndManagementPermissions(
		ctx,
		h.db,
		req.Header,
		api.JobTypeTrainings,
	)
	if err != nil {
		return nil, err
	}
	ctx = checkResult.Context
	logger := checkResult.Logger
	// 3. 获取训练
	trainID := types.MustParseUUID(req.GetTrainId())
	_train, err := h.taskMgr.GetTrainDetailLite(ctx, trainID)
	if err != nil {
		return nil, errors.NewRPCErrorf(commonCodes.GetTrainDetailFailed, "failed to get train :%v", err)
	}
	// 4. 调用manager层获取指标数据
	metrics, err := h.taskMgr.GetTrainMetricsByStep(ctx, types.MustParseUUID(req.GetTrainId()), req.GetMinStep(),
		req.GetMaxStep())
	if err != nil {
		logger.Errorf("get train metrics by step failed: %v", err)
		return nil, errors.NewRPCErrorf(
			commonCodes.GetTrainMetricsFailed,
			"failed to get train metrics by step: %v",
			err,
		)
	}
	// 5. 处理指标数据
	resp, err := h.MetricsDataHandler(metrics,
		types.StatusToString(types.State(_train.TrainStatus)))
	if err != nil {
		logger.Errorf("metrics data handler failed: %v", err)
		return nil, err
	}
	logger.Infof("train metrics by step retrieved successfully, count: %d", len(resp.GetItems()))

	return resp, nil
}

// MetricsDataHandler 处理指标数据
func (h *MetricsHandler) MetricsDataHandler(
	metrics *[]entity.TrainMetricsDetailEntity,
	trainStatus string,
) (*pb.GetTrainMetricsResponse, error) {
	// 构建响应数据
	resp := &pb.GetTrainMetricsResponse{
		Items: make([]*pb.MetricsDetailResponse, 0, len(*metrics)),
	}

	for i := range *metrics {
		metric := &(*metrics)[i]
		// 解析指标详情
		var metricDetail map[string]interface{}
		if err := json.Unmarshal(metric.MetricsDetail, &metricDetail); err != nil {
			zap.S().Errorf("unmarshal metric detail failed: %v", err)
			return nil, errors.NewRPCErrorf(
				commonCodes.GetTrainMetricsFailed,
				"failed to unmarshal metric detail: %v",
				err,
			)
		}
		// 构建指标详情响应
		metricResp := &pb.MetricsDetailResponse{
			Id:            metric.ID,
			CreatedAt:     timestamppb.New(metric.CreatedAt),
			ProjectId:     metric.ProjectID.String(),
			UserId:        metric.UserID,
			TrainId:       metric.TrainID.String(),
			Step:          metric.Step,
			MetricsDetail: h.getStructFromMap(metricDetail),
		}
		resp.Items = append(resp.Items, metricResp)
	}

	// 设置总数和当前最大步数
	resp.TotalCount = int64(len(resp.GetItems()))
	if len(resp.GetItems()) > 0 {
		resp.CurrentMaxStep = resp.GetItems()[len(resp.GetItems())-1].Step
	}
	resp.TrainStatus = trainStatus

	return resp, nil
}

// getStringFromMap 从map中获取string类型的值
func (h *MetricsHandler) getStringFromMap(m map[string]interface{}, key string) string {
	if v, ok := m[key]; ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}

// getFloat32FromMap 从map中获取float32类型的值
func (h *MetricsHandler) getFloat32FromMap(m map[string]interface{}, key string) float32 {
	if v, ok := m[key]; ok {
		if f, ok := v.(float64); ok {
			return float32(f)
		}
	}
	return 0
}

// getStructFromMap 将map转换为google.protobuf.Struct
func (h *MetricsHandler) getStructFromMap(m map[string]interface{}) *structpb.Struct {
	structValue, _ := structpb.NewStruct(m)
	return structValue
}
