package types

import (
	"gitlab.bjuci.io/platform-be/internal/common/config"
)

// 文件存储路径相关常量
const (
	// PlatformDevelopmentDir 平台开发目录
	PlatformDevelopmentDir = "development"
	// PlatformAssetsDir 平台资源目录，作为所有模型相关路径的前缀
	PlatformAssetsDir = "platform-assets"
	// ModelTargetsDir 模型目标目录（用于模型挂载）
	ModelTargetsDir = "models"
	// ModelSourcesDir 模型源目录（用于模型存储）
	ModelSourcesDir = "model_storage"
	// DefaultClusterID 默认集群ID占位符
	DefaultClusterID = "1"
)

// GetSharefsRoot 获取共享文件系统根目录
// 从 configs/platform/common/common.yaml 的 common.sharefs_root 配置项读取
func GetSharefsRoot() string {
	return config.GetConfig().Common.SharefsRoot
}

// GetSharefsMethod 获取共享文件系统方法（路径类型）
// 从 configs/platform/common/common.yaml 的 common.sharefs_method 配置项读取
// 支持的值: hostpath, pvc, local
func GetSharefsMethod() string {
	return config.GetConfig().Common.SharefsMethod
}

// GetAssetsMountPoint 获取资产挂载点
// 返回 GetSharefsRoot() + "/" + PlatformAssetsDir 的组合
// 例如: /public/platform-assets
// 如果 sharefsRoot 为空，会 panic，因为这是必需的配置项
func GetAssetsMountPoint() string {
	sharefsRoot := GetSharefsRoot()
	if sharefsRoot == "" {
		panic("sharefs_root configuration is required but not set in configs/platform/common/common.yaml")
	}
	// 确保 sharefsRoot 以 / 结尾，PlatformAssetsDir 不以 / 开头
	if sharefsRoot[len(sharefsRoot)-1] == '/' {
		return sharefsRoot + PlatformAssetsDir
	}
	return sharefsRoot + "/" + PlatformAssetsDir
}

// GetPlatformDevelopmentMountPoint 获取平台开发挂载点
// 返回 GetSharefsRoot() + "/" + PlatformDevelopmentDir 的组合
// 例如: /public/development
func GetPlatformDevelopmentMountPoint() string {
	sharefsRoot := GetSharefsRoot()
	if sharefsRoot == "" {
		panic("sharefs_root configuration is required but not set in configs/platform/common/common.yaml")
	}
	// 确保 sharefsRoot 以 / 结尾，PlatformDevelopmentDir 不以 / 开头
	if sharefsRoot[len(sharefsRoot)-1] == '/' {
		return sharefsRoot + PlatformDevelopmentDir
	}
	return sharefsRoot + "/" + PlatformDevelopmentDir
}
