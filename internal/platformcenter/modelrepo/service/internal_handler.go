// Package service provides the gRPC service implementation for model repository.
package service

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/platformcenter/modelrepo/api"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/modelrepo"
)

// DeleteProjectModels 删除项目下的模型
func (s *ModelRepoService) DeleteProjectModels(
	_ context.Context,
	_ *pb.DeleteProjectModelsRequest,
) (*pb.DeleteProjectModelsResponse, error) {
	// TODO: 转换protobuf请求到API请求
	apiReq := &api.DeleteProjectModelsRequest{
		// 实现字段映射
	}

	// TODO: 调用业务逻辑
	_ = apiReq

	// TODO: 转换API响应到protobuf响应
	return &pb.DeleteProjectModelsResponse{}, nil
}

// UpdateJobStatus 更新作业状态
func (s *ModelRepoService) UpdateJobStatus(
	_ context.Context,
	_ *pb.UpdateJobStatusRequest,
) (*common.SuccessResponse, error) {
	// TODO: 转换protobuf请求到API请求
	apiReq := &api.UpdateJobStatusRequest{
		// 实现字段映射
	}

	// TODO: 调用业务逻辑
	_ = apiReq

	// TODO: 转换API响应到protobuf响应
	return &common.SuccessResponse{}, nil
}
