package service

import (
	"encoding/json"
	"fmt"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/business"
	commonpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/datasetmanager"

	"google.golang.org/protobuf/encoding/protojson"
	"gorm.io/datatypes"
)

// convertPreprocessJobToProto 将包含名称信息的API模型转换为协议缓冲区模型
func convertPreprocessJobToProto(jobWithNames *business.PreprocessJobWithNames) (*pb.PreprocessJob, error) {
	if jobWithNames == nil || jobWithNames.PreprocessJob == nil {
		return nil, nil
	}

	job := jobWithNames.PreprocessJob

	// 创建 PreprocessJobListItem
	listItem := &pb.PreprocessJobListItem{
		PreprocessId:       job.ID.String(),
		Name:               job.Name,
		CreatedAt:          job.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
		CreatorId:          job.CreatorID,
		OrganizationId:     job.OrganizationID.String(),
		ProjectId:          job.ProjectID.String(),
		DatasetId:          job.DatasetID.String(),
		VersionId:          job.VersionID.String(),
		TargetVersionId:    job.TargetVersionID.String(),
		EstimatedSizeBytes: job.InputSizeBytes,
		Status:             types.StatusToString(job.Status),
		// 使用从业务层获取的名称信息
		CreatorName:       jobWithNames.CreatorName,
		OrganizationName:  jobWithNames.OrganizationName,
		ProjectName:       jobWithNames.ProjectName,
		DatasetName:       jobWithNames.DatasetName,
		VersionName:       jobWithNames.VersionName,
		TargetVersionName: jobWithNames.TargetVersionName,
	}

	// 处理可选时间字段
	if job.StartedAt != nil {
		listItem.StartedAt = job.StartedAt.Format("2006-01-02T15:04:05Z07:00")
	}
	if job.CompletedAt != nil {
		listItem.CompletedAt = job.CompletedAt.Format("2006-01-02T15:04:05Z07:00")
	}
	if job.TotalSizeBytes != nil {
		listItem.ActualSizeBytes = *job.TotalSizeBytes
	}

	// 转换计算资源配额项，处理可能的错误
	computingQuota, err := convertQuotaToProto(job.ComputingQuotaItem)
	if err != nil {
		return nil, err
	}

	result := &pb.PreprocessJob{
		PreprocessJobListItem: listItem,
		QueueId:               job.QueueID.String(), // 使用新的 QueueID 字段
		JobStatus:             job.JobStatus,
		PreprocessMsg:         job.PreprocessMsg,
		Category:              job.Category.ToProtobuf(), // 使用枚举类型转换
		Format:                job.Format.ToProtobuf(),   // 使用枚举类型转换
		ComputingQuota:        computingQuota,
	}

	return result, nil
}

// convertQuotaToProto 将JSON格式的计算资源配额项转换为 ComputingQuotaItem 结构
func convertQuotaToProto(computingQuotaItem datatypes.JSON) (*commonpb.ComputingQuotaItem, error) {
	if len(computingQuotaItem) == 0 || string(computingQuotaItem) == "null" {
		return nil, nil
	}

	// 创建一个空的 ComputingQuotaItem 结构
	quotaItem := &commonpb.ComputingQuotaItem{}

	// 使用 protojson.Unmarshal 将 JSON 转换为 protobuf 结构
	if err := protojson.Unmarshal(computingQuotaItem, quotaItem); err != nil {
		// 返回错误
		return nil, errors.NewRPCErrorf(
			codes.UnknownInternalError,
			"failed to unmarshal computing_quota_item to ComputingQuotaItem: %v",
			err,
		)
	}

	return quotaItem, nil
}

// convertCreateRequest converts CreateDatasetRequest to business models
// 转换CreateDatasetRequest到业务层模型
func convertCreateRequest(
	request *pb.CreateDatasetRequest,
) (*api.Dataset, *api.DatasetVersion, error) {
	// Convert dataset model
	dataset, err := convertDatasetModel(request)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to convert dataset: %w", err)
	}

	// Convert version model
	version := convertVersionModel(request)

	return dataset, version, nil
}

// convertDatasetModel converts protobuf dataset to business model
// 转换protobuf数据集模型到业务层模型
func convertDatasetModel(request *pb.CreateDatasetRequest) (*api.Dataset, error) {
	dataset := &api.Dataset{
		Name:       request.Dataset.Name,
		Category:   request.Dataset.Category.String(),
		Format:     request.Dataset.Format.String(),
		Purpose:    request.Dataset.Purpose.String(),
		SourceName: request.Dataset.SourceName,
	}

	// Set header information
	if err := setHeaderInfo(dataset, request); err != nil {
		return nil, fmt.Errorf("failed to set header info: %w", err)
	}

	// Set optional description
	if desc := request.Dataset.Description; desc != "" {
		dataset.Description = &desc
	}

	// Convert tags if provided
	if len(request.Dataset.Tags) > 0 {
		tagsBytes, err := json.Marshal(request.Dataset.Tags)
		if err != nil {
			return nil, fmt.Errorf("failed to marshal tags: %w", err)
		}
		dataset.Tags = tagsBytes
	}

	return dataset, nil
}

// convertVersionModel converts protobuf version to business model
// 转换protobuf版本模型到业务层模型
func convertVersionModel(request *pb.CreateDatasetRequest) *api.DatasetVersion {
	version := &api.DatasetVersion{
		Name:           request.Version.Name,
		ImportMethod:   convertImportMethod(request.Version.ImportMethod),
		InputSizeBytes: request.Version.Size,
		Status:         types.DatasetVersionStateEmpty, // 初始状态
		StoragePath:    "",                             // 初始为空
	}

	// Set optional description
	if desc := request.Version.Description; desc != "" {
		version.Description = &desc
	}

	return version
}

// convertImportMethod converts protobuf ImportMethod to types.DatasetImportMethod
func convertImportMethod(pbImportMethod pb.ImportMethod) types.DatasetImportMethod {
	switch pbImportMethod {
	case pb.ImportMethod_UPLOAD:
		return types.DatasetImportMethodUpload
	case pb.ImportMethod_MANUAL_UPLOAD:
		return types.DatasetImportMethodManualUpload
	case pb.ImportMethod_PREPROCESS:
		return types.DatasetImportMethodPreprocess
	default:
		return types.DatasetImportMethodUnspecified
	}
}

// convertImportMethodToProto converts types.DatasetImportMethod to protobuf ImportMethod
func convertImportMethodToProto(importMethod types.DatasetImportMethod) pb.ImportMethod {
	switch importMethod {
	case types.DatasetImportMethodUpload:
		return pb.ImportMethod_UPLOAD
	case types.DatasetImportMethodManualUpload:
		return pb.ImportMethod_MANUAL_UPLOAD
	case types.DatasetImportMethodPreprocess:
		return pb.ImportMethod_PREPROCESS
	default:
		return pb.ImportMethod_IMPORT_METHOD_UNSPECIFIED
	}
}

// setHeaderInfo sets organization, project and user information from header
// 从请求头设置组织、项目和用户信息
func setHeaderInfo(entity *api.Dataset, request *pb.CreateDatasetRequest) error {
	if request == nil || request.Header == nil {
		return fmt.Errorf("request or header cannot be nil")
	}

	// Extract organization and project IDs
	orgID, projectID, err := types.ExtractOrgAndProjectIDs(request.Header)
	if err != nil {
		return fmt.Errorf("failed to extract organization and project IDs from header: %w", err)
	}

	// Set organization ID if present
	if !orgID.IsEmpty() {
		entity.OrganizationID = orgID
	}

	// Set project ID if present
	if !projectID.IsEmpty() {
		entity.ProjectID = projectID
	}

	// Set user information
	user := request.Header.GetUser()
	if user == nil || user.GetId() <= 0 {
		return fmt.Errorf("valid user information is required in header")
	}

	userID := user.GetId()
	entity.CreatorID = userID
	entity.OwnerID = userID

	return nil
}

// convertDatasetResultToProto converts a DatasetDetailResult to a protobuf Dataset response
func convertDatasetResultToProto(result *business.DatasetDetailResult, includeVersions bool) *pb.Dataset {
	response := &pb.Dataset{
		DatasetItem: &pb.DatasetListItem{
			Id:             result.Dataset.ID.String(),
			Name:           result.Dataset.Name,
			CreatorId:      result.Dataset.CreatorID,
			OrganizationId: result.Dataset.OrganizationID.String(),
			ProjectId:      result.Dataset.ProjectID.String(),
			CreatedAt:      result.Dataset.CreatedAt.Format(time.RFC3339),
			UpdatedAt:      result.Dataset.UpdatedAt.Format(time.RFC3339),
		},
		SourceName: result.Dataset.SourceName,
	}

	// Add description if it exists
	if result.Dataset.Description != nil {
		response.Description = *result.Dataset.Description
	}

	// Add available at if it exists
	if result.Dataset.AvailableAt != nil {
		response.DatasetItem.AvailableAt = result.Dataset.AvailableAt.Format(time.RFC3339)
	}

	// Add versions if requested and available
	if includeVersions && result.Versions != nil {
		response.VersionItems = make([]*pb.DatasetVersionListItem, len(result.Versions))
		for i, version := range result.Versions {
			response.VersionItems[i] = &pb.DatasetVersionListItem{
				Id:             version.ID.String(),
				DatasetId:      version.DatasetID.String(),
				Name:           version.Name,
				InputSizeBytes: version.InputSizeBytes,
				TotalSizeBytes: *version.TotalSizeBytes,
				CreatedAt:      version.CreatedAt.Format(time.RFC3339),
				UpdatedAt:      version.UpdatedAt.Format(time.RFC3339),
				Status:         string(version.Status),
				ImportMethod:   convertImportMethodToProto(version.ImportMethod),
				StoragePath:    version.StoragePath,
			}

			// Add available at if it exists
			if version.AvailableAt != nil {
				response.VersionItems[i].AvailableAt = version.AvailableAt.Format(time.RFC3339)
			}
		}
	}

	return response
}

// convertDatasetVersionToProto converts a DatasetVersion to a protobuf DatasetVersion response
func convertDatasetVersionToProto(version *api.DatasetVersion) *pb.DatasetVersion {
	if version == nil {
		return nil
	}

	response := &pb.DatasetVersion{
		VersionItem: &pb.DatasetVersionListItem{
			Id:             version.ID.String(),
			DatasetId:      version.DatasetID.String(),
			Name:           version.Name,
			InputSizeBytes: version.InputSizeBytes,
			TotalSizeBytes: *version.TotalSizeBytes,
			CreatedAt:      version.CreatedAt.Format(time.RFC3339),
			UpdatedAt:      version.UpdatedAt.Format(time.RFC3339),
			Status:         string(version.Status),
			ImportMethod:   convertImportMethodToProto(version.ImportMethod),
			StoragePath:    version.StoragePath,
		},
		SourceId: version.SourceID.String(),
	}

	// Add description if it exists
	if version.Description != nil {
		response.Description = *version.Description
	}

	// Add available at if it exists
	if version.AvailableAt != nil {
		response.VersionItem.AvailableAt = version.AvailableAt.Format(time.RFC3339)
	}

	return response
}
