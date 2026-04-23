//revive:disable-next-line var-naming
package utils

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/config"
	"gitlab.bjuci.io/platform-be/internal/common/mq"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/imagemanager/models"
	proto "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/imagemanager"
)

// ImageImportMessage 定义了镜像导入（import）消息的结构
// 未来若需要其他操作类型（例如 copy/build），可以新增对应的消息类型
type ImageImportMessage struct {
	ImageID       string `json:"image_id"`
	OperationID   string `json:"operation_id"`
	InternalFQIN  string `json:"internal_fqin"`
	ExternalFQIN  string `json:"external_fqin"`
	OperationType string `json:"operation_type"`
	TraceID       string `json:"trace_id"`
}

// ImageSaveMessage 镜像保存消息结构体
type ImageSaveMessage struct {
	ImageID       string   `json:"image_id"`
	OperationID   string   `json:"operation_id"`
	SourceID      string   `json:"source_id"`
	ExcludePaths  []string `json:"exclude_paths"`
	OperationType string   `json:"operation_type"`
	TraceID       string   `json:"trace_id"`
	TargetImage   string   `json:"target_image"`
}

// ImageShareMessage 定义了镜像分享（share）消息的结构
// 专用于分享操作的消息载荷，避免与导入消息混用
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

// ToProtoImage 将内部镜像模型转换为 protobuf Image
// 支持安全处理可选字段并附带标签集合
//
// 参数:
// - image: 内部镜像实体，允许为 nil
// - labels: 镜像标签列表，可为空
//
// 返回值:
// - *proto.Image: 转换后的 protobuf 镜像结构
//
// 处理流程:
// 1. 校验输入镜像是否存在
// 2. 逐项填充基础字段并转换可选指针
// 3. 映射枚举、用途与标签后返回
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
		pbImage.Type = types.ImageTypeStock
	case models.Custom:
		pbImage.Type = types.ImageTypeCustom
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

// UUIDToString 安全地将 UUID 指针转换为字符串
//
// 参数:
// - id: 类型包装 UUID 的指针
//
// 返回值:
// - string: 非空且非零值时返回对应字符串，否则返回空串
func UUIDToString(id *types.UUID) string {
	if id == nil || id.IsEmpty() {
		return ""
	}
	return id.String()
}

// ToProtoStatus 将内部镜像状态转换为字符串
//
// 参数:
// - is: 内部状态枚举
//
// 返回值:
// - string: 对应的 protobuf 状态字符串
//
// 处理流程:
// 1. 使用 switch 匹配内部状态
// 2. 返回预定义的字符串常量，未知状态映射为 unknown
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

// ToModelStatus 将字符串状态转换为内部枚举
//
// 参数:
// - status: protobuf 状态字符串
//
// 返回值:
// - models.Status: 对应的内部状态枚举
//
// 处理流程:
// 1. 按字符串分支映射状态常量
// 2. 未匹配到时返回默认的 Active 状态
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

// ToProtoOwnerType 将拥有者类型枚举转换为字符串
//
// 参数:
// - ot: 内部 OwnerType 枚举值
//
// 返回值:
// - string: 对应的 protobuf 拥有者类型字符串
//
// 处理流程:
// 1. 根据枚举值匹配具体字符串
// 2. 未知类型返回空字符串
func ToProtoOwnerType(ot types.OwnerType) string {
	for key, value := range types.StringToOwnerTypeMap {
		if value == ot {
			return key
		}
	}
	return ""
}

// ParseProtoOwnerType 将 protobuf OwnerType 字符串解析为内部枚举
//
// 参数:
// - ot: protobuf 所使用的拥有者类型字符串
//
// 返回值:
// - types.OwnerType: 匹配的内部枚举值
// - bool: 是否解析成功
//
// 处理流程:
// 1. 统一转换为小写以复用 StringToOwnerTypeMap
// 2. 命中映射时返回对应枚举和 true，否则返回 false
func ParseProtoOwnerType(ot string) (types.OwnerType, bool) {
	if ot == "" {
		return 0, false
	}
	ownerType, ok := types.StringToOwnerTypeMap[strings.ToLower(ot)]
	return ownerType, ok
}

// ToModelOwnerType 将字符串类型转换为 OwnerType
//
// 参数:
// - ot: protobuf 拥有者类型字符串
//
// 返回值:
// - types.OwnerType: 匹配的内部枚举值
//
// 处理流程:
// 1. 根据字符串匹配对应的枚举常量
// 2. 未匹配到时默认返回用户类型
func ToModelOwnerType(ot string) types.OwnerType {
	if ownerType, ok := ParseProtoOwnerType(ot); ok {
		return ownerType
	}
	return types.OwnerTypeUser
}

// ToProtoSourceType 将镜像来源枚举转换为字符串
//
// 参数:
// - st: 内部 SourceType 枚举
//
// 返回值:
// - string: 对应的 protobuf 来源类型
//
// 处理流程:
// 1. 按照来源类型返回固定字符串
// 2. 默认返回空字符串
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
	case models.StockSource:
		return "stock"
	default:
		return ""
	}
}

// ToModelSourceType 将字符串来源转换为枚举
//
// 参数:
// - st: protobuf 来源类型字符串
//
// 返回值:
// - models.SourceType: 对应的内部来源枚举
//
// 处理流程:
// 1. 根据输入字符串匹配来源类型
// 2. 未匹配时默认返回 Import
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
	case "stock":
		return models.StockSource
	default:
		return models.Import
	}
}

// ToProtoUsedFor 将用途位掩码转换为字符串列表
//
// 参数:
// - bit: 用途位掩码
//
// 返回值:
// - []string: 解析后的用途字符串集合
//
// 处理流程:
// 1. 按位检查用途定义
// 2. 将命中的位追加到结果列表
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

// ToModelUsedFor 将用途字符串集合转换为位掩码
//
// 参数:
// - usedFor: 用途字符串数组
//
// 返回值:
// - models.Bit16: 设置完成的用途位掩码
//
// 处理流程:
// 1. 遍历所有用途字符串
// 2. 根据匹配结果设置对应的位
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

// ToModelImageType 将字符串镜像类型转换为枚举
//
// 参数:
// - t: protobuf 镜像类型字符串
//
// 返回值:
// - models.ImageType: 匹配的内部类型
//
// 处理流程:
// 1. 匹配 Stock/Custom 等字符串
// 2. 默认返回 Custom
func ToModelImageType(t string) models.ImageType {
	switch t {
	case types.ImageTypeStock:
		return models.Stock
	case types.ImageTypeCustom:
		return models.Custom
	default:
		return models.Custom
	}
}

// ToProtoImageType 将镜像类型枚举转换为字符串
//
// 参数:
// - t: 内部镜像类型枚举
//
// 返回值:
// - string: 对应的 protobuf 类型字符串
//
// 处理流程:
// 1. 匹配内部枚举常量
// 2. 默认返回 Custom 字符串
func ToProtoImageType(t models.ImageType) string {
	switch t {
	case models.Stock:
		return types.ImageTypeStock
	case models.Custom:
		return types.ImageTypeCustom
	default:
		return types.ImageTypeCustom
	}
}

// StrconvParseIntSafe 安全解析字符串为整数
//
// 参数:
// - s: 待转换的字符串
//
// 返回值:
// - int64: 解析结果
// - error: 字符串为空或格式错误时返回
//
// 处理流程:
// 1. 检查字符串是否为空
// 2. 调用 strconv.ParseInt 执行转换
func StrconvParseIntSafe(s string) (int64, error) {
	if s == "" {
		return 0, fmt.Errorf("empty id")
	}
	return strconv.ParseInt(s, 10, 64)
}

// GenerateRepoName 生成镜像仓库名称
// 根据拥有者信息拼接唯一仓库标识
//
// 参数:
// - ownerType: 拥有者类型枚举
// - ownerID: 拥有者唯一标识
// - imageName: 镜像名
// - imageTag: 镜像标签
//
// 返回值:
// - string: 生成的仓库名称
//
// 处理流程:
// 1. 根据 ownerType 决定仓库命名规则
// 2. 拼接用户、平台或自定义仓库路径
func GenerateRepoName(
	ownerType types.OwnerType,
	ownerID string,
	imageName string,
	imageTag string,
) string {
	switch ownerType {
	case types.OwnerTypeUser:
		return fmt.Sprintf("user-%s/%s:%s", ownerID, imageName, imageTag)
	case types.OwnerTypePlatform:
		return fmt.Sprintf("%s:%s", imageName, imageTag)
	}
	return fmt.Sprintf("%s/%s:%s", ownerID, imageName, imageTag)
}

// GetImageConfig 获取镜像配置
// 从全局配置中返回镜像相关设置
//
// 参数:
// - 无
//
// 返回值:
// - *config.ImageConfig: 镜像配置对象
//
// 处理流程:
// 1. 调用 config.GetConfig()
// 2. 返回其中的 Image 配置指针
func GetImageConfig() *config.ImageConfig {
	return &config.GetConfig().Image
}

// GenerateFQIN 生成镜像的 FQIN
// 按照镜像类型选择项目并拼接完整路径
//
// 参数:
// - imageType: 镜像类型枚举
// - repo: 仓库名
// - imageConfig: 镜像配置
//
// 返回值:
// - string: 完整的 FQIN
//
// 处理流程:
// 1. 从配置获取 registry 与项目
// 2. 自定义镜像使用自定义项目，其余使用 stock 项目
// 3. 使用 filepath.Join 组合路径
func GenerateFQIN(imageType models.ImageType, repo string, imageConfig *config.ImageConfig) string {
	registry := imageConfig.Common.Registry.Address
	project := imageConfig.Common.Registry.StockProject
	if imageType == models.Custom {
		project = imageConfig.Common.Registry.Project
	}
	return filepath.Join(registry, project, repo)
}

// SendMessage 发布镜像消息到 MQ
//
// 参数:
// - mqClient: MQ 客户端实现
// - message: 序列化后的消息体
//
// 返回值:
// - error: 发布失败时返回错误，成功时为 nil
//
// 处理流程:
// 1. 调用 MQ Publish 将消息发送到 image_queue
// 2. 传播发布过程中的错误
func SendMessage(mqClient mq.PlatformMQ, message []byte) error {
	err := mqClient.Publish(
		"",
		"image_queue",
		message,
		nil,
	)
	if err != nil {
		return fmt.Errorf("failed to publish message: %w", err)
	}

	return nil
}

// ParseFQIN 解析镜像 FQIN
// 拆分 registry、repository 与 tag
//
// 参数:
// - fqin: 待解析的完全限定名称
//
// 返回值:
// - registry: 镜像注册中心地址
// - repository: 仓库路径
// - tag: 镜像标签
// - err: 解析失败返回错误
//
// 处理流程:
// 1. 找到第一个斜杠拆分 registry
// 2. 在剩余部分查找冒号提取 tag
// 3. 返回解析结果或格式错误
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
