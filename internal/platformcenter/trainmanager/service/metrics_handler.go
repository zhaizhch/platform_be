// Package service implements the gRPC service for managing training tasks.
package service

import (
	"context"
	"encoding/json"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/api/entity"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/trainmanager/manager"
	commonpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/trainmanager"

	"go.uber.org/zap"
	"gorm.io/datatypes"
)

// metricsHandler 处理训练指标相关的业务逻辑
type metricsHandler struct {
	taskMgr manager.TrainTaskManagerInterface
}

// newMetricsHandler 创建一个新的训练指标处理器实例
func newMetricsHandler(taskMgr manager.TrainTaskManagerInterface) *metricsHandler {
	return &metricsHandler{
		taskMgr: taskMgr,
	}
}

// createMetrics 是创建训练指标的公共方法
func (h *metricsHandler) createMetrics(
	ctx context.Context,
	req *pb.CreateMetricsRequest,
) (*commonpb.SuccessResponse, error) {
	// 1, 校验并解析请求对象
	if err := types.ValidateHeader(req.Header, true, true, false, true); err != nil {
		return nil, err
	}

	userID, _, _, traceID := types.GetHeaderInfo(req.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)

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
			zap.S().Errorf("marshal metric detail failed: %v", err)
			return nil, errors.NewRPCErrorf(codes.InvalidArguments, "failed to marshal metric detail: %v", err)
		}

		// 构建指标实体
		metricEntity := entity.TrainMetricsDetailEntity{
			TrainID:       trainID,
			Step:          int(metric.Step),
			MetricsDetail: datatypes.JSON(metricJSONBytes),
		}

		metricsList = append(metricsList, metricEntity)
	}

	// 3，调用manager层创建指标
	if err := h.taskMgr.CreateMetrics(ctx, &metricsList); err != nil {
		zap.S().Errorf("create metrics failed: %v", err)
		return nil, errors.NewRPCErrorf(codes.CreateMetricsFailed, "failed to create metrics: %v", err)
	}

	zap.S().Infof("metrics created successfully, count: %d", len(metricsList))
	return &commonpb.SuccessResponse{}, nil
}
