// Package handler implements the gRPC service for managing training tasks.
package handler

import (
	"context"
	"encoding/json"

	commonCodes "gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api/common"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api/entity"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/manager"
	commonpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/trainmanager"

	"go.uber.org/zap"
	"google.golang.org/protobuf/types/known/structpb"
	"gorm.io/datatypes"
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
	// 1 & 2, 校验并解析请求对象，同时进行权限验证
	checkResult, err := manager.CheckHeaderAndManagementPermissions(
		ctx,
		h.db,
		req.Header,
		common.JobTypeTrainings,
	)
	if err != nil {
		return nil, err
	}
	ctx = checkResult.Context
	logger := checkResult.Logger

	// 2，构建指标实体列表
	metricsList := make([]entity.TrainMetricsDetailEntity, 0, len(req.Metrics))
	for _, metric := range req.Metrics {
		// 解析训练ID
		trainID := types.MustParseUUID(metric.TrainId)

		// 构建指标详情JSON
		metricDetail := map[string]interface{}{
			"name":      metric.Name,
			"value":     metric.Value,
			"step":      metric.Step,
			"meta":      metric.Meta,
			"timestamp": metric.Timestamp,
		}

		metricJSONBytes, err := json.Marshal(metricDetail)
		if err != nil {
			logger.Errorf("marshal metric detail failed: %v", err)
			return nil, errors.NewRPCErrorf(commonCodes.InvalidArguments, "failed to marshal metric detail: %v", err)
		}

		// 构建指标实体
		metricEntity := entity.TrainMetricsDetailEntity{
			TrainID:       trainID,
			Step:          metric.Step,
			MetricsDetail: datatypes.JSON(metricJSONBytes),
		}

		metricsList = append(metricsList, metricEntity)
	}

	// 3，调用manager层创建指标
	if err := h.taskMgr.CreateMetrics(ctx, &metricsList); err != nil {
		logger.Errorf("create metrics failed: %v", err)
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
	// todo 暂时先使用统一的token进行验证
	checkResult, err := manager.CheckHeaderAndManagementPermissions(
		ctx,
		h.db,
		req.Header,
		common.JobTypeTrainings,
	)
	if err != nil {
		return nil, err
	}
	ctx = checkResult.Context
	logger := checkResult.Logger

	_id := types.MustParseUUID(req.GetTrainId())
	logger.Infof("starting to get metrics: %v", _id)

	// 3. 解析训练ID
	trainID := types.MustParseUUID(req.TrainId)

	// 4. 调用manager层获取指标数据
	metrics, err := h.taskMgr.GetTrainMetrics(ctx, trainID, req.Limit)
	if err != nil {
		logger.Errorf("get train metrics failed: %v", err)
		return nil, errors.NewRPCErrorf(commonCodes.GetTrainMetricsFailed, "failed to get train metrics: %v", err)
	}

	resp, err := h.MetricsDataHandler(metrics)
	if err != nil {
		logger.Errorf("metrics data handle failed: %v", err)
		return nil, err
	}

	logger.Infof("train metrics retrieved successfully, count: %d", len(resp.List))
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
		common.JobTypeTrainings,
	)
	if err != nil {
		return nil, err
	}
	ctx = checkResult.Context
	logger := checkResult.Logger

	_id := types.MustParseUUID(req.GetTrainId())
	logger.Infof("starting to get metrics: %v", _id)

	// 3. 解析训练ID
	trainID := types.MustParseUUID(req.TrainId)

	// 4. 调用manager层获取指标数据
	metrics, err := h.taskMgr.GetTrainMetricsByStep(ctx, trainID, req.MinStep, req.MaxStep)
	if err != nil {
		logger.Errorf("get train metrics by step failed: %v", err)
		return nil, errors.NewRPCErrorf(
			commonCodes.GetTrainMetricsFailed,
			"failed to get train metrics by step: %v",
			err,
		)
	}

	resp, err := h.MetricsDataHandler(metrics)
	if err != nil {
		logger.Errorf("metrics data handler failed: %v", err)
		return nil, err
	}

	logger.Infof("train metrics by step retrieved successfully, count: %d", len(resp.List))
	return resp, nil
}

// MetricsDataHandler 处理指标数据
func (h *MetricsHandler) MetricsDataHandler(
	metrics *[]entity.TrainMetricsDetailEntity,
) (*pb.GetTrainMetricsResponse, error) {
	// 5. 构建响应数据
	resp := &pb.GetTrainMetricsResponse{
		List: make([]*pb.MetricsDetailResponse, 0, len(*metrics)),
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
			Id:        metric.ID,
			TrainId:   metric.TrainID.String(),
			Name:      h.getStringFromMap(metricDetail, "name"),
			Value:     h.getFloat32FromMap(metricDetail, "value"),
			Step:      metric.Step,
			Meta:      h.getStructFromMap(metricDetail, "meta"),
			CreatedAt: metric.CreatedAt.Format("2006-01-02 15:04:05"),
		}

		resp.List = append(resp.List, metricResp)
	}

	// 设置总数和当前最大步数
	resp.TotalCount = int64(len(resp.List))
	if len(resp.List) > 0 {
		resp.CurrentMaxStep = resp.List[len(resp.List)-1].Step
	}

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

// getStructFromMap 从map中获取google.protobuf.Struct类型的值
func (h *MetricsHandler) getStructFromMap(m map[string]interface{}, key string) *structpb.Struct {
	if v, ok := m[key]; ok {
		if s, ok := v.(map[string]interface{}); ok {
			structValue, _ := structpb.NewStruct(s)
			return structValue
		}
	}
	return nil
}
