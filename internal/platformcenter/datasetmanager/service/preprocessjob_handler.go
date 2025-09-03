package service

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/datasetmanager"
)

// CreatePreprocessJob 创建预处理任务
func (s *DatasetManagerService) CreatePreprocessJob(
	ctx context.Context,
	request *pb.CreatePreprocessJobRequest,
) (*pb.CreatePreprocessJobResponse, error) {
	_, _ = ctx, request
	return nil, errors.NewRPCError(codes.Unimplemented, "method CreatePreprocessJob not implemented")
}

// GetPreprocessJob 获取预处理任务详情
func (s *DatasetManagerService) GetPreprocessJob(
	ctx context.Context,
	request *pb.GetPreprocessJobRequest,
) (*pb.PreprocessJob, error) {
	_, _ = ctx, request
	return nil, errors.NewRPCError(codes.Unimplemented, "method GetPreprocessJob not implemented")
}

// ListPreprocessJobs 获取预处理任务列表
func (s *DatasetManagerService) ListPreprocessJobs(
	ctx context.Context,
	request *pb.ListPreprocessJobsRequest,
) (*pb.ListPreprocessJobsResponse, error) {
	_, _ = ctx, request
	return nil, errors.NewRPCError(codes.Unimplemented, "method ListPreprocessJobs not implemented")
}

// BatchCancelPreprocess 批量取消预处理任务
func (s *DatasetManagerService) BatchCancelPreprocess(
	ctx context.Context,
	request *pb.BatchPreprocessJobsRequest,
) (*pb.BatchPreprocessOpResponse, error) {
	_, _ = ctx, request
	return nil, errors.NewRPCError(codes.Unimplemented, "method BatchCancelPreprocess not implemented")
}

// BatchDeletePreprocess 批量删除预处理任务
func (s *DatasetManagerService) BatchDeletePreprocess(
	ctx context.Context,
	request *pb.BatchPreprocessJobsRequest,
) (*pb.BatchPreprocessOpResponse, error) {
	_, _ = ctx, request
	return nil, errors.NewRPCError(codes.Unimplemented, "method BatchDeletePreprocess not implemented")
}

// CountPreprocessJobs 按数量统计scope内的预处理任务
func (s *DatasetManagerService) CountPreprocessJobs(
	ctx context.Context,
	request *pb.CountByScopeRequest,
) (*pb.ScopedCountPreprocessResponse, error) {
	_, _ = ctx, request
	return nil, errors.NewRPCError(codes.Unimplemented, "method CountPreprocessJobs not implemented")
}
