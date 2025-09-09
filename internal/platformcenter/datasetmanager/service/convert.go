package service

import (
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/types"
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
		Status:             types.StatusToString(types.State(job.Status)),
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
