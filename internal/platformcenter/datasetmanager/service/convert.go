package service

import (
	"encoding/json"
	"fmt"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/config"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/business"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/infra/client/workerclient"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/datasetmanager/utils"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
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

	// 从计算配额中提取priority字段
	priority, err := extractPriorityFromQuota(job.ComputingQuotaItem)
	if err != nil {
		return nil, err
	}

	// 设置priority字段到listItem
	listItem.Priority = priority

	var jobDescription string
	if job.JobDescription != nil {
		jobDescription = *job.JobDescription
	}

	result := &pb.PreprocessJob{
		PreprocessJobListItem: listItem,
		QueueId:               job.QueueID.String(), // 使用新的 QueueID 字段
		JobStatus:             types.StatusToString(job.JobStatus),
		PreprocessMsg:         job.PreprocessMsg,
		Category:              job.Category.ToProtobuf(), // 使用枚举类型转换
		Format:                job.Format.ToProtobuf(),   // 使用枚举类型转换
		ComputingQuota:        computingQuota,
		QueueName:             jobWithNames.QueueName,
		JobDescription:        jobDescription,
	}

	return result, nil
}

// convertQuotaToProto 将JSON格式的计算资源配额项转换为 ComputingQuotaItem 结构
func convertQuotaToProto(computingQuotaItem datatypes.JSON) (*pbcommon.ComputingQuotaItem, error) {
	if len(computingQuotaItem) == 0 || string(computingQuotaItem) == "null" {
		return nil, nil
	}

	// 创建一个空的 ComputingQuotaItem 结构
	quotaItem := &pbcommon.ComputingQuotaItem{}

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

// extractPriorityFromQuota 从计算配额中提取priority字段
func extractPriorityFromQuota(computingQuotaItem datatypes.JSON) (string, error) {
	quotaItem, err := convertQuotaToProto(computingQuotaItem)
	if err != nil {
		return "", err
	}
	return quotaItem.GetPriority(), nil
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
	category := convertDatasetCategory(request.Dataset.Category)
	supportsFineTuning := request.Dataset.SupportsFineTuning

	if supportsFineTuning && category == types.DatasetCategoryOthers {
		category = types.DatasetCategoryContinuePreTraining
	}

	if err := checkCategoryAndFineTuningParams(supportsFineTuning, category); err != nil {
		return nil, err
	}

	dataset := &api.Dataset{
		BaseModel: types.BaseModel{
			ID:        types.NewUUID(),
			CreatedAt: time.Now(),
			UpdatedAt: time.Now(),
		},
		Name:            request.Dataset.Name,
		Status:          types.DatasetStateUnavailable,
		Category:        category,
		Format:          convertDatasetFormat(request.Dataset.Format),
		Purpose:         convertPurposeFromPB(request.Dataset.Purpose),
		SourceName:      request.Dataset.SourceName,
		OwnerType:       types.OwnerTypeUser,
		IsForAnnotation: request.Dataset.IsForAnnotation,
	}

	// Validate dataset format based on category
	if err := validateDatasetFormatByCategory(dataset.Category, dataset.Format); err != nil {
		return nil, err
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

// validateDatasetFormatByCategory validates that the dataset format is appropriate for the given category
func validateDatasetFormatByCategory(category types.DatasetCategory, format types.DatasetFormat) error {
	switch category {
	case types.DatasetCategorySFT:
		// For LLM fine-tuning, format must be ALPACA_FT, SHAREGPT_FT, or OPENAI_FT
		if format != types.DatasetFormatAlpacaFT &&
			format != types.DatasetFormatShareGPTFT &&
			format != types.DatasetFormatOpenAIFT {
			return fmt.Errorf(
				"for SFT category, format must be ALPACA_FT, SHAREGPT_FT, or OPENAI_FT, got %s",
				format,
			)
		}
	case types.DatasetCategoryContinuePreTraining:
		// For CONTINUE_PRETRAINING, format must be ALPACA_PT
		if format != types.DatasetFormatAlpacaPT {
			return fmt.Errorf("for CONTINUE_PRETRAINING category, format must be ALPACA_PT, got %s", format)
		}
	case types.DatasetCategoryOthers:
		// For others, format must be OTHERS
		if format != types.DatasetFormatOthers {
			return fmt.Errorf("for OTHERS category, format must be OTHERS, got %s", format)
		}
	default:
		// For any other category, return an error
		return fmt.Errorf("unsupported dataset category: %s", category)
	}
	return nil
}

// convertVersionModel converts protobuf version to business model
// 转换protobuf版本模型到业务层模型
func convertVersionModel(request *pb.CreateDatasetRequest) *api.DatasetVersion {
	version := &api.DatasetVersion{
		BaseModel: types.BaseModel{
			ID:        types.NewUUID(),
			CreatedAt: time.Now(),
			UpdatedAt: time.Now(),
		},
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

	if version.ImportMethod == types.DatasetImportMethodSaveAs {
		version.SaveasStoragePath = utils.ExtractBasePath(request.Version.SaveasStoragePath, &config.GetConfig().Common)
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
	case pb.ImportMethod_SAVE_AS:
		return types.DatasetImportMethodSaveAs
	default:
		return types.DatasetImportMethodUnspecified
	}
}

func checkCategoryAndFineTuningParams(supportsFineTuning bool, category types.DatasetCategory) error {
	if supportsFineTuning {
		if category != types.DatasetCategorySFT && category != types.DatasetCategoryContinuePreTraining {
			return fmt.Errorf(
				"when fine tuning is supported, category must be SFT or CONTINUE_PRETRAINING, got %s",
				category,
			)
		}
	} else {
		if category != types.DatasetCategoryOthers {
			return fmt.Errorf("when fine tuning is not supported, category must be OTHERS, got %s", category)
		}
	}
	return nil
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
	case types.DatasetImportMethodSaveAs:
		return pb.ImportMethod_SAVE_AS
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
func convertDatasetResultToProto(result *business.DatasetDetailResult, includeVersions bool) (*pb.Dataset, error) {
	tags := make(map[string]string)
	if len(result.Dataset.Tags) > 0 {
		_ = json.Unmarshal(result.Dataset.Tags, &tags)
	}
	response := &pb.Dataset{
		DatasetItem: &pb.DatasetListItem{
			Id:              result.Dataset.ID.String(),
			Name:            result.Dataset.Name,
			CreatorId:       result.Dataset.CreatorID,
			OrganizationId:  result.Dataset.OrganizationID.String(),
			ProjectId:       result.Dataset.ProjectID.String(),
			CreatedAt:       result.Dataset.CreatedAt.Format(time.RFC3339),
			UpdatedAt:       result.Dataset.UpdatedAt.Format(time.RFC3339),
			Ownership:       pbcommon.Ownership(result.Dataset.OwnerType),
			Category:        convertDatasetCategoryToProto(result.Dataset.Category),
			Format:          convertDatasetFormatToProto(result.Dataset.Format),
			Purpose:         convertPurposeToProto(result.Dataset.Purpose),
			SourceName:      result.Dataset.SourceName,
			Tags:            tags,
			IsForAnnotation: result.Dataset.IsForAnnotation, // 添加是否用于标注字段
		},
	}

	// Add description if it exists
	if result.Dataset.Description != nil {
		response.DatasetItem.Description = *result.Dataset.Description
	}

	// Add available at if it exists
	if result.Dataset.AvailableAt != nil {
		response.DatasetItem.AvailableAt = result.Dataset.AvailableAt.Format(time.RFC3339)
	}

	// Convert tags if they exist
	if len(result.Dataset.Tags) > 0 && string(result.Dataset.Tags) != "null" {
		tags := make(map[string]string)
		if err := json.Unmarshal(result.Dataset.Tags, &tags); err != nil {
			return nil, fmt.Errorf(
				"failed to unmarshal dataset tags for dataset %s: %w",
				result.Dataset.ID.String(),
				err,
			)
		}
		response.DatasetItem.Tags = tags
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
				TotalSizeBytes: version.TotalSizeBytes,
				CreatedAt:      version.CreatedAt.Format(time.RFC3339),
				UpdatedAt:      version.UpdatedAt.Format(time.RFC3339),
				Status:         convertDatasetVersionStatusToProto(version.Status),
				ImportMethod:   convertImportMethodToProto(version.ImportMethod),
				StoragePath:    version.StoragePath,
			}

			// Add available at if it exists
			if version.AvailableAt != nil {
				response.VersionItems[i].AvailableAt = version.AvailableAt.Format(time.RFC3339)
			}
		}
	}

	return response, nil
}

// versionStatusToProtoMap provides mapping from types.DatasetVersionState to pb.DatasetVersionStatus
var versionStatusToProtoMap = map[types.DatasetVersionState]pb.DatasetVersionStatus{
	types.DatasetVersionStateEmpty:              pb.DatasetVersionStatus_VERSION_EMPTY,
	types.DatasetVersionStateUploading:          pb.DatasetVersionStatus_VERSION_UPLOADING,
	types.DatasetVersionStateAvailable:          pb.DatasetVersionStatus_VERSION_AVAILABLE,
	types.DatasetVersionStateCompleting:         pb.DatasetVersionStatus_VERSION_COMPLETING,
	types.DatasetVersionStateCompleteFailed:     pb.DatasetVersionStatus_VERSION_COMPLETE_FAILED,
	types.DatasetVersionStateInputQuotaPending:  pb.DatasetVersionStatus_VERSION_INPUT_QUOTA_PENDING,
	types.DatasetVersionStateQuotaPending:       pb.DatasetVersionStatus_VERSION_QUOTA_PENDING,
	types.DatasetVersionStatePreCalculated:      pb.DatasetVersionStatus_VERSION_PRE_CALCULATED,
	types.DatasetVersionStateDeleting:           pb.DatasetVersionStatus_VERSION_DELETING,
	types.DatasetVersionStateFilesDeleted:       pb.DatasetVersionStatus_VERSION_FILES_DELETED,
	types.DatasetVersionStatePreprocessFailed:   pb.DatasetVersionStatus_VERSION_PREPROCESS_FAILED,
	types.DatasetVersionStatePreprocessComplete: pb.DatasetVersionStatus_VERSION_PREPROCESS_COMPLETE,
	types.DatasetVersionStateCalculating:        pb.DatasetVersionStatus_VERSION_CALCULATING,
	types.DatasetVersionStateCalculated:         pb.DatasetVersionStatus_VERSION_CALCULATED,
	types.DatasetVersionStateCalculateFailed:    pb.DatasetVersionStatus_VERSION_CALCULATE_FAILED,
}

// protoStatusToTypeMap provides mapping from pb.DatasetVersionStatus to types.DatasetVersionState
var protoStatusToTypeMap = map[pb.DatasetVersionStatus]types.DatasetVersionState{
	pb.DatasetVersionStatus_VERSION_EMPTY:               types.DatasetVersionStateEmpty,
	pb.DatasetVersionStatus_VERSION_UPLOADING:           types.DatasetVersionStateUploading,
	pb.DatasetVersionStatus_VERSION_AVAILABLE:           types.DatasetVersionStateAvailable,
	pb.DatasetVersionStatus_VERSION_COMPLETING:          types.DatasetVersionStateCompleting,
	pb.DatasetVersionStatus_VERSION_COMPLETE_FAILED:     types.DatasetVersionStateCompleteFailed,
	pb.DatasetVersionStatus_VERSION_INPUT_QUOTA_PENDING: types.DatasetVersionStateInputQuotaPending,
	pb.DatasetVersionStatus_VERSION_QUOTA_PENDING:       types.DatasetVersionStateQuotaPending,
	pb.DatasetVersionStatus_VERSION_PRE_CALCULATED:      types.DatasetVersionStatePreCalculated,
	pb.DatasetVersionStatus_VERSION_DELETING:            types.DatasetVersionStateDeleting,
	pb.DatasetVersionStatus_VERSION_FILES_DELETED:       types.DatasetVersionStateFilesDeleted,
	pb.DatasetVersionStatus_VERSION_PREPROCESS_FAILED:   types.DatasetVersionStatePreprocessFailed,
	pb.DatasetVersionStatus_VERSION_PREPROCESS_COMPLETE: types.DatasetVersionStatePreprocessComplete,
	pb.DatasetVersionStatus_VERSION_CALCULATING:         types.DatasetVersionStateCalculating,
	pb.DatasetVersionStatus_VERSION_CALCULATED:          types.DatasetVersionStateCalculated,
	pb.DatasetVersionStatus_VERSION_CALCULATE_FAILED:    types.DatasetVersionStateCalculateFailed,
}

// convertDatasetVersionStatusToProto converts types.DatasetVersionState to pb.DatasetVersionStatus
func convertDatasetVersionStatusToProto(status types.DatasetVersionState) pb.DatasetVersionStatus {
	if pbStatus, ok := versionStatusToProtoMap[status]; ok {
		return pbStatus
	}
	return pb.DatasetVersionStatus_DATASET_VERSION_STATUS_UNSPECIFIED
}

// ConvertProtoToDatasetVersionState converts pb.DatasetVersionStatus to types.DatasetVersionState
func ConvertProtoToDatasetVersionState(status pb.DatasetVersionStatus) types.DatasetVersionState {
	if typeStatus, ok := protoStatusToTypeMap[status]; ok {
		return typeStatus
	}
	return types.DatasetVersionStateUnspecified
}

// convertDatasetVersionToProto converts a DatasetVersion to a protobuf DatasetVersion response
func convertDatasetVersionToProto(version *api.DatasetVersion) *pb.DatasetVersion {
	if version == nil {
		return nil
	}

	// 格式化存储路径
	storagePath := utils.ConstructFullStoragePath(version.StoragePath, &config.GetConfig().Common)
	response := &pb.DatasetVersion{
		VersionItem: &pb.DatasetVersionListItem{
			Id:             version.ID.String(),
			DatasetId:      version.DatasetID.String(),
			Name:           version.Name,
			InputSizeBytes: version.InputSizeBytes,
			TotalSizeBytes: version.TotalSizeBytes,
			CreatedAt:      version.CreatedAt.Format(time.RFC3339),
			UpdatedAt:      version.UpdatedAt.Format(time.RFC3339),
			Status:         convertDatasetVersionStatusToProto(version.Status),
			ImportMethod:   convertImportMethodToProto(version.ImportMethod),
			StoragePath:    storagePath,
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

// convertDatasetCategoryToProto converts types.DatasetCategory to pb.DatasetCategory
func convertDatasetCategoryToProto(category types.DatasetCategory) pb.DatasetCategory {
	switch category {
	case types.DatasetCategorySFT:
		return pb.DatasetCategory_SFT
	case types.DatasetCategoryOthers:
		return pb.DatasetCategory_CAT_OTHERS
	case types.DatasetCategoryContinuePreTraining:
		return pb.DatasetCategory_CONTINUE_PRETRAINING
	default:
		return pb.DatasetCategory_CAT_OTHERS
	}
}

// convertDatasetFormatToProto converts types.DatasetFormat to pb.DatasetFormat
func convertDatasetFormatToProto(format types.DatasetFormat) pb.DatasetFormat {
	switch format {
	case types.DatasetFormatAlpacaFT:
		return pb.DatasetFormat_ALPACA_FT
	case types.DatasetFormatShareGPTFT:
		return pb.DatasetFormat_SHAREGPT_FT
	case types.DatasetFormatOpenAIFT:
		return pb.DatasetFormat_OPENAI_FT
	case types.DatasetFormatAlpacaPT:
		return pb.DatasetFormat_ALPACA_PT
	case types.DatasetFormatOthers:
		return pb.DatasetFormat_FMT_OTHERS
	default:
		return pb.DatasetFormat_FMT_OTHERS
	}
}

// convertPurposeToProto converts types.DatasetPurpose to pb.DatasetPurpose
func convertPurposeToProto(purpose types.DatasetPurpose) pb.DatasetPurpose {
	switch purpose {
	case types.DatasetPurposeRaw:
		return pb.DatasetPurpose_RAW
	case types.DatasetPurposeCleaned:
		return pb.DatasetPurpose_CLEANED
	case types.DatasetPurposeAnnotated:
		return pb.DatasetPurpose_ANNOTATED
	case types.DatasetPurposeFeature:
		return pb.DatasetPurpose_FEATURE
	case types.DatasetPurposeAugmented:
		return pb.DatasetPurpose_AUGMENTED
	case types.DatasetPurposeInference:
		return pb.DatasetPurpose_INFERENCE
	default:
		return pb.DatasetPurpose_RAW // 默认返回 RAW
	}
}

// convertDatasetCategory 转换数据集类别
func convertDatasetCategory(pbCategory pb.DatasetCategory) types.DatasetCategory {
	switch pbCategory {
	case pb.DatasetCategory_SFT:
		return types.DatasetCategorySFT
	case pb.DatasetCategory_CONTINUE_PRETRAINING:
		return types.DatasetCategoryContinuePreTraining
	case pb.DatasetCategory_CAT_OTHERS:
		return types.DatasetCategoryOthers
	default:
		return types.DatasetCategoryOthers
	}
}

// convertDatasetFormat 转换数据集格式
func convertDatasetFormat(pbFormat pb.DatasetFormat) types.DatasetFormat {
	switch pbFormat {
	case pb.DatasetFormat_ALPACA_FT:
		return types.DatasetFormatAlpacaFT
	case pb.DatasetFormat_SHAREGPT_FT:
		return types.DatasetFormatShareGPTFT
	case pb.DatasetFormat_OPENAI_FT:
		return types.DatasetFormatOpenAIFT
	case pb.DatasetFormat_ALPACA_PT:
		return types.DatasetFormatAlpacaPT
	case pb.DatasetFormat_FMT_OTHERS:
		return types.DatasetFormatOthers
	default:
		return types.DatasetFormatOthers
	}
}

// convertOwnership 转换所有权类型
func convertOwnership(pbOwnership pbcommon.Ownership) types.OwnerType {
	switch pbOwnership {
	case pbcommon.Ownership_platform:
		return types.OwnerTypePlatform
	case pbcommon.Ownership_organization:
		return types.OwnerTypeOrganization
	case pbcommon.Ownership_project:
		return types.OwnerTypeProject
	case pbcommon.Ownership_user:
		return types.OwnerTypeUser
	default:
		return types.OwnerTypeUser // 默认值
	}
}

// convertPurposeFromPB 转换数据集用途从protobuf格式
func convertPurposeFromPB(purpose pb.DatasetPurpose) types.DatasetPurpose {
	switch purpose {
	case pb.DatasetPurpose_RAW:
		return types.DatasetPurposeRaw
	case pb.DatasetPurpose_CLEANED:
		return types.DatasetPurposeCleaned
	case pb.DatasetPurpose_ANNOTATED:
		return types.DatasetPurposeAnnotated
	case pb.DatasetPurpose_FEATURE:
		return types.DatasetPurposeFeature
	case pb.DatasetPurpose_AUGMENTED:
		return types.DatasetPurposeAugmented
	case pb.DatasetPurpose_INFERENCE:
		return types.DatasetPurposeInference
	default:
		return types.DatasetPurposeRaw // 默认返回 RAW
	}
}

// convertAddVersionRequest converts AddVersionRequest to business model
// 转换AddVersionRequest到业务层模型
func convertAddVersionRequest(request *pb.AddVersionRequest) *api.DatasetVersion {
	version := &api.DatasetVersion{
		BaseModel: types.BaseModel{
			ID:        types.NewUUID(),
			CreatedAt: time.Now(),
			UpdatedAt: time.Now(),
		},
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

	// For SAVE_AS import method, set the storage path to the saveas_storage_path
	if request.Version.ImportMethod == pb.ImportMethod_SAVE_AS {
		version.SaveasStoragePath = utils.ExtractBasePath(request.Version.SaveasStoragePath, &config.GetConfig().Common)
	}

	return version
}

// convertPreprocessJobListItemToProto 转换预处理任务列表项为protobuf格式
func (s *DatasetManagerService) convertPreprocessJobListItemToProto(
	item *business.PreprocessJobListItem,
) *pb.PreprocessJobListItem {
	// 从计算配额中提取priority字段
	priority, _ := extractPriorityFromQuota(item.PreprocessJob.ComputingQuotaItem)

	return &pb.PreprocessJobListItem{
		PreprocessId:       item.PreprocessJob.ID.String(),
		Name:               item.PreprocessJob.Name,
		CreatedAt:          item.PreprocessJob.CreatedAt.Format(time.RFC3339),
		CreatorId:          item.PreprocessJob.CreatorID,
		CreatorName:        item.CreatorName,
		OrganizationId:     item.PreprocessJob.OrganizationID.String(),
		OrganizationName:   item.OrganizationName,
		ProjectId:          item.PreprocessJob.ProjectID.String(),
		ProjectName:        item.ProjectName,
		DatasetId:          item.PreprocessJob.DatasetID.String(),
		DatasetName:        item.DatasetName,
		VersionId:          item.PreprocessJob.VersionID.String(),
		VersionName:        item.VersionName,
		TargetVersionId:    item.PreprocessJob.TargetVersionID.String(),
		TargetVersionName:  item.TargetVersionName,
		Status:             types.StatusToString(item.PreprocessJob.Status),
		EstimatedSizeBytes: item.PreprocessJob.InputSizeBytes,
		ActualSizeBytes: func() int64 {
			if item.PreprocessJob.TotalSizeBytes != nil {
				return *item.PreprocessJob.TotalSizeBytes
			}
			return 0
		}(),
		StartedAt: func() string {
			if item.PreprocessJob.StartedAt != nil {
				return item.PreprocessJob.StartedAt.Format(time.RFC3339)
			}
			return ""
		}(),
		CompletedAt: func() string {
			if item.PreprocessJob.CompletedAt != nil {
				return item.PreprocessJob.CompletedAt.Format(time.RFC3339)
			}
			return ""
		}(),
		Priority: priority, // 添加priority字段
	}
}

// convertDatasetVersionListItemToPB converts a business layer DatasetVersionListItem to protobuf format
func convertDatasetVersionListItemToPB(version *business.DatasetVersionListItem) *pb.DatasetVersionListItem {
	// Convert ImportMethod string to enum

	return &pb.DatasetVersionListItem{
		Id:             version.ID.String(),
		DatasetId:      version.DatasetID.String(),
		Name:           version.Name,
		InputSizeBytes: version.InputSizeBytes,
		TotalSizeBytes: version.TotalSizeBytes,
		CreatedAt:      version.CreatedAt,
		AvailableAt:    version.AvailableAt,
		UpdatedAt:      version.UpdatedAt,
		Status:         convertDatasetVersionStatusToProto(version.Status),
		ImportMethod:   convertImportMethodToProto(version.ImportMethod),
		StoragePath:    version.StoragePath,
	}
}

// convertUploadResultToProto converts worker upload result to proto response
func convertUploadResultToProto(result *workerclient.UploadFilesResult) *pb.UploadVersionFileResponse {
	// Convert success files
	successFiles := make([]*pb.UploadFileInfo, len(result.SuccessFiles))
	for i, file := range result.SuccessFiles {
		successFiles[i] = &pb.UploadFileInfo{
			Name:       file.Name,
			Size:       file.Size,
			CreatedAt:  file.CreatedAt,
			ModifiedAt: file.ModifiedAt,
		}
	}

	// Convert failed files
	failedFiles := make([]*pb.UploadInvalidFile, len(result.FailedFiles))
	for i, file := range result.FailedFiles {
		failedFiles[i] = &pb.UploadInvalidFile{
			Name:  file.Name,
			Error: file.Error,
		}
	}

	return &pb.UploadVersionFileResponse{
		Status: result.Status,
		Summary: &pb.UploadSummary{
			Total:     int32(result.Summary.Total),   //nolint:gosec // safe: file count is bounded by filesystem limits
			Success:   int32(result.Summary.Success), //nolint:gosec // safe: file count is bounded by filesystem limits
			Failed:    int32(result.Summary.Failed),  //nolint:gosec // safe: file count is bounded by filesystem limits
			TotalSize: result.Summary.TotalSize,
		},
		SuccessFiles: successFiles,
		FailedFiles:  failedFiles,
	}
}
