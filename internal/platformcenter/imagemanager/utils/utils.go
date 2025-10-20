//revive:disable-next-line var-naming
package utils

import (
	"fmt"
	"path/filepath"
	"strconv"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/config"
	"gitlab.bjuci.io/platform-be/internal/common/mq"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/imagemanager/models"
	proto "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/imagemanager"
)

// ImageImportMessage 定义了镜像导入（import）消息的结构。
// 未来若需要其他操作类型（例如 copy/build），可以新增对应的消息类型。
type ImageImportMessage struct {
	ImageID       string `json:"image_id"`
	OperationID   string `json:"operation_id"`
	InternalFQIN  string `json:"internal_fqin"`
	ExternalFQIN  string `json:"external_fqin"`
	OperationType string `json:"operation_type"`
	TraceID       string `json:"trace_id"`
}

// ImageShareMessage 定义了镜像分享（share）消息的结构。
// 专用于分享操作的消息载荷，避免与导入消息混用。
type ImageShareMessage struct {
	OriginImageID string `json:"origin_image_id"`
	NewImageID    string `json:"new_image_id"`
	OriginFQIN    string `json:"origin_fqin"`
	NewFQIN       string `json:"new_fqin"`
	OperationID   string `json:"operation_id"`
	OperationType string `json:"operation_type"`
	TraceID       string `json:"trace_id"`
}

// ImageDeleteMessage 用于镜像删除操作的消息结构体
type ImageDeleteMessage struct {
	ImageID       string `json:"image_id"`
	OperationID   string `json:"operation_id"`
	InternalFQIN  string `json:"internal_fqin"`
	OperationType string `json:"operation_type"`
	TraceID       string `json:"trace_id"`
}

// ImageCleanupMessage 用于镜像清理操作的消息结构体
type ImageCleanupMessage struct {
	ImageID       string `json:"image_id"`
	FQIN          string `json:"fqin"`
	OperationType string `json:"operation_type"`
	TraceID       string `json:"trace_id"`
}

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
		OwnerType:      ToProtoOwnerType(image.OwnerType),
		ClusterId:      clusterIDStr,
		ProjectId:      projectIDStr,
		OrganizationId: organizationIDStr,
		SourceType:     ToProtoSourceType(image.SourceType),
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
		pbImage.Type = ImageTypeStock
	case models.Custom:
		pbImage.Type = ImageTypeCustom
	}

	// 转换镜像状态为字符串（可根据需要补全更多状态映射）
	pbImage.Status = ToProtoStatus(image.Status)

	// 转换用途位掩码为字符串列表
	pbImage.UsedFor = ToProtoUsedFor(image.UsedFor)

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

// ToProtoStatus 将内部 ImageStatus 枚举转换为 proto 中的字符串表示。
func ToProtoStatus(is models.Status) string {
	switch is {
	case models.Active:
		return "active"
	case models.Importing:
		return "importing"
	case models.Building:
		return "building"
	case models.Saving:
		return "saving"
	case models.Copying:
		return "copying"
	case models.Deleting:
		return "deleting"
	case models.Deleted:
		return "deleted"
	case models.Failed:
		return "failed"
	case models.Deprecated:
		return "deprecated"
	case models.Obsolete:
		return "obsolete"
	default:
		return "unknown"
	}
}

// ToModelStatus 将 proto 中的字符串表示转换为内部 ImageStatus 枚举。
func ToModelStatus(status string) models.Status {
	switch status {
	case "active":
		return models.Active
	case "importing":
		return models.Importing
	case "building":
		return models.Building
	case "saving":
		return models.Saving
	case "copying":
		return models.Copying
	case "deleting":
		return models.Deleting
	case "deleted":
		return models.Deleted
	case "failed":
		return models.Failed
	case "deprecated":
		return models.Deprecated
	case "obsolete":
		return models.Obsolete
	default:
		return models.Active
	}
}

// ToProtoOwnerType 将内部 OwnerType 枚举转换为 proto 中的字符串表示。
func ToProtoOwnerType(ot types.OwnerType) string {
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

// ToModelOwnerType 将 proto 中的字符串表示转换为内部 OwnerType 枚举。
func ToModelOwnerType(ot string) types.OwnerType {
	switch ot {
	case "user":
		return types.OwnerTypeUser
	case "project":
		return types.OwnerTypeProject
	case "organization":
		return types.OwnerTypeOrganization
	case "platform":
		return types.OwnerTypePlatform
	default:
		return types.OwnerTypeUser
	}
}

// ToProtoSourceType 将内部 SourceType 枚举转换为 proto 中的字符串表示。
func ToProtoSourceType(st models.SourceType) string {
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

// ToModelSourceType 将proto中的字符串转换为内部的SourceType类型
func ToModelSourceType(st string) models.SourceType {
	switch st {
	case "import":
		return models.Import
	case "build":
		return models.Build
	case "save":
		return models.Save
	case "copy":
		return models.Copy
	default:
		return models.Import
	}
}

// ToProtoUsedFor 将位掩码（uint16/byte）转换为用途字符串列表，
// 位定义（LSB -> MSB）：common, inference, training, data_preprocess, development。
func ToProtoUsedFor(bit models.Bit16) []string {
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

// ToModelUsedFor 将用途字符串列表转换为位掩码（uint16/byte），
// 位定义（LSB -> MSB）：common, inference, training, data_preprocess, development。
func ToModelUsedFor(usedFor []string) models.Bit16 {
	var bit models.Bit16
	for _, uf := range usedFor {
		switch uf {
		case "common":
			bit |= 1 << 0
		case "inference":
			bit |= 1 << 1
		case "training":
			bit |= 1 << 2
		case "data_preprocess":
			bit |= 1 << 3
		case "development":
			bit |= 1 << 4
		}
	}
	return bit
}

// ToModelImageType 将 proto 字符串类型转换为 models.ImageType
func ToModelImageType(t string) models.ImageType {
	switch t {
	case ImageTypeStock:
		return models.Stock
	case ImageTypeCustom:
		return models.Custom
	default:
		return models.Custom
	}
}

// ToProtoImageType 将 models.ImageType 转换为 proto 字符串类型
func ToProtoImageType(t models.ImageType) string {
	switch t {
	case models.Stock:
		return ImageTypeStock
	case models.Custom:
		return ImageTypeCustom
	default:
		return ImageTypeCustom
	}
}

// CheckImageOwnerPermission 检查当前请求主体（userID / organizationID / projectID）是否有权限访问指定镜像。
// 返回 nil 表示有权限，返回 error 表示无权限并包含可直接展示给上层的错误信息。
func CheckImageOwnerPermission(image *models.Image, userID int64, organizationID, projectID types.UUID) error {
	if image == nil {
		return fmt.Errorf("image is nil")
	}

	switch image.OwnerType {
	case types.OwnerTypeUser:
		ownerIDInt64, err := StrconvParseIntSafe(image.OwnerID)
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

// StrconvParseIntSafe is a tiny helper to parse string->int64.
func StrconvParseIntSafe(s string) (int64, error) {
	if s == "" {
		return 0, fmt.Errorf("empty id")
	}
	return strconv.ParseInt(s, 10, 64)
}

// GenerateRepoName 根据ownerType及ID生成镜像的Repository name
func GenerateRepoName(ownerType types.OwnerType, ownerID string, imageName string, imageTag string) string {
	switch ownerType {
	case types.OwnerTypeUser:
		return fmt.Sprintf("user-%s/%s:%s", ownerID, imageName, imageTag)
	case types.OwnerTypePlatform:
		return fmt.Sprintf("%s:%s", imageName, imageTag)
	}
	return fmt.Sprintf("%s/%s:%s", ownerID, imageName, imageTag)
}

// GetImageConfig 获取镜像配置
func GetImageConfig() *config.ImageConfig {
	return &config.GetConfig().Image
}

// GenerateFQIN 生成镜像FQIN
func GenerateFQIN(imageType models.ImageType, repo string, imageConfig *config.ImageConfig) string {
	registry := imageConfig.Common.Registry.Address
	project := imageConfig.Common.Registry.StockProject
	if imageType == models.Custom {
		project = imageConfig.Common.Registry.Project
	}
	return filepath.Join(registry, project, repo)
}

// SendMessage 发送镜像导入消息到消息队列
func SendMessage(mqClient mq.PlatformMQ, message []byte) error {
	err := mqClient.Publish(
		"",
		"image_queue",
		message,
	)
	if err != nil {
		return fmt.Errorf("failed to publish message: %w", err)
	}

	return nil
}

// ParseFQIN 解析镜像的完全限定名称(FQIN): registry/project/repository:tag
// 返回解析出的 registry、repository 和 tag，如果格式不合法则返回错误。
func ParseFQIN(fqin string) (registry, repository, tag string, err error) {
	firstSlash := -1
	for i := 0; i < len(fqin); i++ {
		if fqin[i] == '/' {
			firstSlash = i
			break
		}
	}
	if firstSlash == -1 {
		return "", "", "", fmt.Errorf("invalid FQIN format: %s", fqin)
	}
	registry = fqin[:firstSlash]
	repoTag := fqin[firstSlash+1:]
	lastColon := -1
	for i := len(repoTag) - 1; i >= 0; i-- {
		if repoTag[i] == ':' {
			lastColon = i
			break
		}
	}
	if lastColon == -1 {
		return "", "", "", fmt.Errorf("invalid FQIN format, missing tag: %s", fqin)
	}
	repository = repoTag[:lastColon]
	tag = repoTag[lastColon+1:]
	return registry, repository, tag, nil
}
