// utils 包包含模型与 proto 之间的转换工具函数。
package utils

import (
	"fmt"
	"strconv"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/imagemanager/models"
	proto "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/imagemanager"
)

// ToProtoImage 将内部 models.Image 与标签列表转换为 protobuf 定义的 Image。
//   - 对可选字段（如 ClusterID/ProjectID/OrganizationID/DeletedAt）做了 nil 校验，
//     以防止运行时解引用空指针导致 panic。
func ToProtoImage(image *models.Image, labels []*models.ImageLabel) *proto.Image {
	if image == nil {
		return nil
	}

	// 为可选的指针字段提供安全赋值
	var clusterIDStr, projectIDStr, organizationIDStr string
	if image.ClusterID != nil {
		clusterIDStr = image.ClusterID.String()
	}
	if image.ProjectID != nil {
		projectIDStr = image.ProjectID.String()
	}
	if image.OrganizationID != nil {
		organizationIDStr = image.OrganizationID.String()
	}

	pbImage := &proto.Image{
		Id:             image.ID.String(),
		Name:           image.Name,
		Tag:            image.Tag,
		Description:    image.Description,
		Size:           image.Size,
		CreatorId:      image.CreatorID,
		OwnerId:        image.OwnerID,
		OwnerType:      toProtoOwnerType(image.OwnerType),
		ClusterId:      clusterIDStr,
		ProjectId:      projectIDStr,
		OrganizationId: organizationIDStr,
		SourceType:     toProtoSourceType(image.SourceType),
		From:           image.SourceFrom,
		CreatedAt:      image.CreatedAt.Format(time.RFC3339),
		UpdatedAt:      image.UpdatedAt.Format(time.RFC3339),
	}

	if image.DeletedAt != nil {
		pbImage.DeletedAt = image.DeletedAt.Format(time.RFC3339)
	}

	// 转换镜像类型枚举为字符串
	switch image.Type {
	case models.Stock:
		pbImage.Type = "stock"
	case models.Custom:
		pbImage.Type = "custom"
	}

	// 转换镜像状态为字符串（可根据需要补全更多状态映射）
	switch image.Status {
	case models.Active:
		pbImage.Status = "active"
	case models.Importing:
		pbImage.Status = "importing"
	case models.Building:
		pbImage.Status = "building"
	case models.Saving:
		pbImage.Status = "saving"
	case models.Copying:
		pbImage.Status = "copying"
	case models.Deleting:
		pbImage.Status = "deleting"
	case models.Deleted:
		pbImage.Status = "deleted"
	case models.Failed:
		pbImage.Status = "failed"
	case models.Deprecated:
		pbImage.Status = "deprecated"
	case models.Obsolete:
		pbImage.Status = "obsolete"
	default:
		pbImage.Status = "unknown"
	}

	// 转换用途位掩码为字符串列表
	pbImage.UsedFor = toProtoUsedFor(image.UsedFor)

	// 转换标签列表
	for _, label := range labels {
		if label == nil {
			continue
		}
		pbImage.Labels = append(pbImage.Labels, &proto.ImageLabel{
			Key:   label.Key,
			Value: label.Value,
		})
	}

	return pbImage
}

// toProtoOwnerType 将内部 OwnerType 枚举转换为 proto 中的字符串表示。
func toProtoOwnerType(ot types.OwnerType) string {
	switch ot {
	case types.OwnerTypeUser:
		return "user"
	case types.OwnerTypeProject:
		return "project"
	case types.OwnerTypeOrganization:
		return "organization"
	case types.OwnerTypePlatform:
		return "platform"
	default:
		return ""
	}
}

// toProtoSourceType 将内部 SourceType 枚举转换为 proto 中的字符串表示。
func toProtoSourceType(st models.SourceType) string {
	switch st {
	case models.Import:
		return "import"
	case models.Build:
		return "build"
	case models.Save:
		return "save"
	case models.Copy:
		return "copy"
	default:
		return ""
	}
}

// toProtoUsedFor 将位掩码（uint16/byte）转换为用途字符串列表，
// 位定义（LSB -> MSB）：common, inference, training, data_preprocess, development。
func toProtoUsedFor(bit models.Bit16) []string {
	var usedFor []string
	if bit&(1<<0) != 0 {
		usedFor = append(usedFor, "common")
	}
	if bit&(1<<1) != 0 {
		usedFor = append(usedFor, "inference")
	}
	if bit&(1<<2) != 0 {
		usedFor = append(usedFor, "training")
	}
	if bit&(1<<3) != 0 {
		usedFor = append(usedFor, "data_preprocess")
	}
	if bit&(1<<4) != 0 {
		usedFor = append(usedFor, "development")
	}
	return usedFor
}

// CheckImageOwnerPermission 检查当前请求主体（userID / organizationID / projectID）是否有权限访问指定镜像。
// 返回 nil 表示有权限，返回 error 表示无权限并包含可直接展示给上层的错误信息。
func CheckImageOwnerPermission(image *models.Image, userID int64, organizationID, projectID types.UUID) error {
	if image == nil {
		return fmt.Errorf("image is nil")
	}

	switch image.OwnerType {
	case types.OwnerTypeUser:
		ownerIDInt64, err := strconvParseIntSafe(image.OwnerID)
		if err != nil || ownerIDInt64 != userID {
			return fmt.Errorf("you do not have permission to access image %s", image.ID)
		}
	case types.OwnerTypeProject:
		if image.ProjectID == nil || projectID != *image.ProjectID {
			return fmt.Errorf("you do not have permission to access image %s", image.ID)
		}
	case types.OwnerTypeOrganization:
		if image.OrganizationID == nil || organizationID != *image.OrganizationID {
			return fmt.Errorf("you do not have permission to access image %s", image.ID)
		}
	default:
		// 平台共享，无需鉴权
		return nil
	}
	return nil
}

// strconvParseIntSafe is a tiny helper to parse string->int64.
func strconvParseIntSafe(s string) (int64, error) {
	if s == "" {
		return 0, fmt.Errorf("empty id")
	}
	return strconv.ParseInt(s, 10, 64)
}
