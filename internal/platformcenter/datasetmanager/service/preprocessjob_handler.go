package service

import (
	"context"
	stderrors "errors"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/api"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/datasetmanager"

	"gorm.io/gorm"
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
	// 1. 校验并解析请求对象，获得项目ID
	if err := types.ValidateHeader(request.Header, true, true, false, true); err != nil {
		return nil, err
	}

	userID, _, _, traceID := types.GetHeaderInfo(request.Header)
	ctx = trace.SetTraceInfo(ctx, traceID, userID)

	logger := trace.GetLogger(ctx)
	logger.Infof("GetPreprocessJob request received: %+v", request)

	// TODO: wy 对project进行鉴权

	id := types.MustParseUUID(request.GetPreprocessId())
	logger.Infof("starting to get preprocess job: %v", id)

	// 3. 获取指定对象，并检查属主
	preprocessJobWithNames, err := s.preprocessJobManager.GetPreprocessJob(ctx, request.Header, id)
	if err != nil {
		logger.Error(err)
		errorCode := codes.GetPreprocessJobFailed
		switch {
		case stderrors.Is(err, gorm.ErrRecordNotFound):
			errorCode = codes.PreprocessJobNotFound
		case stderrors.Is(err, api.ErrPermissionDenied):
			errorCode = codes.PermissionDenied
		}

		return nil, errors.NewRPCErrorf(errorCode, "failed to get preprocess job: %v", err)
	}

	// 4. 转换为proto并返回
	result, err := convertPreprocessJobToProto(preprocessJobWithNames)
	if err != nil {
		logger.Error(err)
		return nil, err
	}
	return result, nil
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
