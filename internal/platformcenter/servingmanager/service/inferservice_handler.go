package service

import (
	"context"

	"gitlab.bjuci.io/platform-be/proto/platform/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/platform/v2/platformcenter/serving"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// ListInferenceService 处理查询发布的推理服务的请求。
func (s *Service) ListInferenceService(ctx context.Context, req *pb.ListInferenceServiceRequest) (*pb.ListInferenceServiceResponse, error) {
	return nil, status.Errorf(codes.Unimplemented, "method ListInferenceService not implemented")
}

// GetInferenceService 处理发布的推理服务的详情查询请求。
func (s *Service) GetInferenceService(ctx context.Context, req *pb.InferenceResourceOpRequest) (*pb.InferenceServiceDetail, error) {
	return nil, status.Errorf(codes.Unimplemented, "method GetInferenceService not implemented")
}

// UpdateInferenceService 处理发布的推理服务的属性更新请求。
func (s *Service) UpdateInferenceService(ctx context.Context, req *pb.UpdateInferenceServiceRequest) (*common.SuccessResponse, error) {
	return nil, status.Errorf(codes.Unimplemented, "method UpdateInferenceService not implemented")
}

// DeleteInferenceService 处理发布的推理服务的删除请求。
func (s *Service) DeleteInferenceService(ctx context.Context, req *pb.InferenceResourceOpRequest) (*common.SuccessResponse, error) {
	return nil, status.Errorf(codes.Unimplemented, "method DeleteInferenceService not implemented")
}

// DeleteScopedInferenceService 处理清理某个范围内的发布服务请求。
func (s *Service) DeleteScopedInferenceService(ctx context.Context, req *pb.ScopedInferenceResourceOpRequest) (*common.SuccessResponse, error) {
	return nil, status.Errorf(codes.Unimplemented, "method DeleteScopedInferenceService not implemented")
}

// ReportScopedInferenceServices 处理某个范围内的发布服务统计请求。
func (s *Service) ReportScopedInferenceServices(ctx context.Context, req *pb.ScopedInferenceResourceOpRequest) (*pb.ScopedResourceReportResponse, error) {
	return nil, status.Errorf(codes.Unimplemented, "method ReportScopedInferenceServices not implemented")
}
