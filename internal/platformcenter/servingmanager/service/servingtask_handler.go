package service

import (
	"context"

	"gitlab.bjuci.io/platform-be/proto/platform/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/platform/v2/platformcenter/serving"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// CreateServingTask 处理创建推理任务的请求。
func (s *Service) CreateServingTask(ctx context.Context, req *pb.CreateServingTaskRequest) (*common.SuccessResponse, error) {
	// 用于临时的本地功能验证测试（localfvt）。否则返回未实现错误。
	// 如果请求的 name 字段为 "localfvt-serving-task"，则生成一个 UUID 并返回，
	if req.GetName() == "localfvt-serving-task" {
		id, err := s.taskMgr.CreateServingTask(ctx, nil)
		if err != nil {
			return nil, err
		}
		return &common.SuccessResponse{Id: id.String()}, nil
	}
	return nil, status.Errorf(codes.Unimplemented, "method CreateServingTask not implemented")
}

// ListServingTask 处理查询推理任务的请求。
func (s *Service) ListServingTask(context.Context, *pb.ListServingTaskRequest) (*pb.ListServingTaskResponse, error) {
	return nil, status.Errorf(codes.Unimplemented, "method ListServingTask not implemented")
}

// GetServingTask 处理单个推理任务的详情查询请求。
func (s *Service) GetServingTask(context.Context, *pb.InferenceResourceOpRequest) (*pb.ServingTask, error) {
	return nil, status.Errorf(codes.Unimplemented, "method GetServingTask not implemented")
}

// DeleteServingTask 处理删除单个推理任务的请求。
func (s *Service) DeleteServingTask(context.Context, *pb.InferenceResourceOpRequest) (*common.SuccessResponse, error) {
	return nil, status.Errorf(codes.Unimplemented, "method DeleteServingTask not implemented")
}

// DeleteScopedServingTask 处理清理某个范围内推理任务的请求。
func (s *Service) DeleteScopedServingTask(context.Context, *pb.ScopedInferenceResourceOpRequest) (*common.SuccessResponse, error) {
	return nil, status.Errorf(codes.Unimplemented, "method DeleteScopedServingTask not implemented")
}

// UpdateServingTask 处理单个推理任务的编辑请求。
func (s *Service) UpdateServingTask(context.Context, *pb.UpdateServingTaskRequest) (*common.SuccessResponse, error) {
	return nil, status.Errorf(codes.Unimplemented, "method UpdateServingTask not implemented")
}

// ScaleServingTask 处理单个推理任务扩缩容的请求。
func (s *Service) ScaleServingTask(context.Context, *pb.ScaleServingTaskRequest) (*common.SuccessResponse, error) {
	return nil, status.Errorf(codes.Unimplemented, "method ScaleServingTask not implemented")
}

// ScaleServingTask 处理单个推理任务取消扩缩容的请求。
func (s *Service) CancelScaleServingTask(context.Context, *pb.InferenceResourceOpRequest) (*common.SuccessResponse, error) {
	return nil, status.Errorf(codes.Unimplemented, "method CancelScaleServingTask not implemented")
}

// StartServingTask 处理单个推理任务的启动请求。
func (s *Service) StartServingTask(context.Context, *pb.InferenceResourceOpRequest) (*common.SuccessResponse, error) {
	return nil, status.Errorf(codes.Unimplemented, "method StartServingTask not implemented")
}

// StopServingTask 处理单个推理任务的停止请求。
func (s *Service) StopServingTask(context.Context, *pb.InferenceResourceOpRequest) (*common.SuccessResponse, error) {
	return nil, status.Errorf(codes.Unimplemented, "method StopServingTask not implemented")
}

// ReportScopedServingTaskByState 处理推理任务按状态统计的请求。
func (s *Service) ReportScopedServingTaskByState(context.Context, *pb.ScopedInferenceResourceOpRequest) (*pb.ScopedResourceReportResponse, error) {
	return nil, status.Errorf(codes.Unimplemented, "method ReportScopedServingTaskByState not implemented")
}

// PublishServingTask 处理推理任务的服务发布请求。
func (s *Service) PublishServingTask(context.Context, *pb.PublishServingTaskRequest) (*common.SuccessResponse, error) {
	return nil, status.Errorf(codes.Unimplemented, "method PublishServingTask not implemented")
}
