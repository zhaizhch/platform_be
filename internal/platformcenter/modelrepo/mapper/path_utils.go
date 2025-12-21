package mapper

import (
	"fmt"
	"path/filepath"
	"strings"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	commonutil "gitlab.bjuci.io/platform-be/internal/common/util"
)

// ModelPathType 模型路径类型（用于 modelrepo 业务）
type ModelPathType string

const (
	// ModelPathTypeMount 挂载路径类型 (file_mount_path)
	ModelPathTypeMount ModelPathType = "mount"
	// ModelPathTypeStorage 存储路径类型 (file_storage_path)
	ModelPathTypeStorage ModelPathType = "storage"
	// ModelPathTypeSaveAs 另存为路径类型 (saveas_storage_path)
	ModelPathTypeSaveAs ModelPathType = "saveas"
)

const (
	// SharefsMethodHostPath hostpath 方法
	SharefsMethodHostPath = "hostpath"
	// SharefsMethodLocal local 方法
	SharefsMethodLocal = "local"
	// SharefsMethodPVC PVC 方法
	SharefsMethodPVC = "pvc"
	// ProtocolHostPath hostpath 协议前缀
	ProtocolHostPath = "hostpath://"
	// ProtocolPVC PVC 协议前缀
	ProtocolPVC = "pvc://"
)

// getPathPrefix 根据路径类型获取路径前缀
// 返回 AssetsMount 一级的路径，不包含 ModelTargetsDir 或 ModelSourcesDir
func getPathPrefix(pathType ModelPathType) string {
	switch pathType {
	case ModelPathTypeMount:
		// file_mount_path: 返回到 AssetsMount 一级
		// GetAssetsMountPoint() 内部已经检查了 sharefsRoot 是否为空
		return types.GetAssetsMountPoint()
	case ModelPathTypeStorage:
		// file_storage_path: 返回到 AssetsMount 一级
		// GetAssetsMountPoint() 内部已经检查了 sharefsRoot 是否为空
		return types.GetAssetsMountPoint()
	case ModelPathTypeSaveAs:
		// saveas_storage_path: development/...
		// GetPlatformDevelopmentMountPoint() 内部已经检查了 sharefsRoot 是否为空
		return types.GetPlatformDevelopmentMountPoint()
	default:
		panic(fmt.Sprintf("unsupported path type: %s", pathType))
	}
}

// FormAbsoluteFromRelativePath 根据相对路径和路径类型构建完整路径（不带协议前缀）
// 例如: {sharefs_root}/platform-assets/models/xxx 或 {sharefs_root}/development/xxx
// 其中 {sharefs_root} 从配置中读取（types.GetSharefsRoot()）
//
// 参数:
//   - relativePath: 相对路径，例如 "models/xxx" 或 "model_storage/xxx" 或 "development/xxx"
//     注意：相对路径应该已经包含 ModelTargetsDir 或 ModelSourcesDir 目录
//   - pathType: 路径类型，用于确定前缀路径（只到 AssetsMount 一级）
//
// 返回:
//   - string: 绝对路径（不带协议前缀），例如 "{sharefs_root}/platform-assets/models/xxx"
func FormAbsoluteFromRelativePath(relativePath string, pathType ModelPathType) string {
	if relativePath == "" {
		return ""
	}

	// 规范化相对路径，去掉开头的斜杠
	relativePath = commonutil.NormalizeRelativePath(relativePath)

	// 对于 ModelPathTypeSaveAs 类型，如果相对路径已经包含 development/ 前缀，需要去掉
	// 因为 getPathPrefix 返回的路径已经包含了 development 目录
	if pathType == ModelPathTypeSaveAs {
		// 去掉开头的 development/ 前缀（如果存在）
		if strings.HasPrefix(relativePath, types.PlatformDevelopmentDir+"/") {
			relativePath = strings.TrimPrefix(relativePath, types.PlatformDevelopmentDir+"/")
		} else if relativePath == types.PlatformDevelopmentDir {
			// 如果相对路径就是 "development"，则设为空字符串
			relativePath = ""
		}
	}

	// 获取路径前缀
	prefix := getPathPrefix(pathType)

	// 构建完整路径，使用 filepath.Join 确保路径格式正确
	fullPath := filepath.Join(prefix, relativePath)
	// 使用 NormalizePath 规范化绝对路径（统一使用正斜杠，保留开头的斜杠）
	return commonutil.NormalizePath(fullPath)
}

// FormatProtocolPathForAPI 将相对路径格式化为完整路径（用于接口返回）
// 根据 types.GetSharefsMethod() 的值来格式化路径：
// - hostpath: hostpath:///sharefs-root/platform-assets/models/...
// - local: /sharefs-root/platform-assets/models/...
// TODO: 待配置文件支持 pvc， 格式: pvc://pvc-name:platform-assets/models/...
//
// 参数:
//   - relativePath: 相对路径，例如 "models/xxx" 或 "model_storage/xxx"
//     注意：相对路径应该已经包含 ModelTargetsDir 或 ModelSourcesDir 目录
//   - pathType: 路径类型，用于确定前缀路径（只到 AssetsMount 一级）
//
// 返回:
//   - string: 格式化后的完整路径
func FormatProtocolPathForAPI(relativePath string, pathType ModelPathType) string {
	if relativePath == "" {
		return ""
	}

	// 构建完整路径（不带协议前缀）
	absolutePath := FormAbsoluteFromRelativePath(relativePath, pathType)

	// 根据 sharefsMethod 格式化路径
	sharefsMethod := types.GetSharefsMethod()
	switch sharefsMethod {
	case SharefsMethodHostPath:
		// 返回 hostpath:///sharefs-root/platform-assets/models/...
		return ProtocolHostPath + absolutePath
	case SharefsMethodLocal:
		// 返回/sharefs-root/platform-assets/models/...
		return absolutePath
	default:
		// 默认使用 local 格式
		return absolutePath
	}
}

// ParsePathFromAPI 从完整路径解析出相对路径（用于数据库存储）
// 支持解析 hostpath://、pvc:// 和 local 格式的路径
//
// 支持的路径格式：
//   - hostpath:///sharefs-root/platform-assets/models/xxx
//   - hostpath:///sharefs-root/platform-assets/model_storage/xxx
//   - hostpath:///sharefs-root/development/xxx
//   - pvc://pvc-name:platform-assets/models/xxx
//   - pvc://pvc-name:platform-assets/model_storage/xxx
//   - pvc://pvc-name:development/xxx
//   - /sharefs-root/platform-assets/models/xxx (local 格式)
//
// 参数:
//   - fullPath: 完整路径，例如 "hostpath://{sharefs_root}/platform-assets/models/xxx" 或 "pvc://my-pvc:platform-assets/models/xxx"
//     其中 {sharefs_root} 从配置中读取（types.GetSharefsRoot()）
//   - pathType: 路径类型，用于确定如何解析路径
//
// 返回:
//   - string: 相对路径，例如 "models/xxx" 或 "model_storage/xxx" 或 "development/xxx"
//     注意：返回的相对路径包含 ModelTargetsDir 或 ModelSourcesDir 目录
//   - error: 解析错误
func ParsePathFromAPI(fullPath string, pathType ModelPathType) (string, error) {
	if fullPath == "" {
		return "", fmt.Errorf("path cannot be empty")
	}

	var path string

	// 解析 hostpath:// 格式
	if strings.HasPrefix(fullPath, ProtocolHostPath) {
		path = strings.TrimPrefix(fullPath, ProtocolHostPath)
	} else if strings.HasPrefix(fullPath, ProtocolPVC) {
		// 解析 pvc:// 格式
		// 格式: pvc://pvc-name:platform-assets/models/xxx
		// 不依赖配置，直接从路径中解析 PVC 名称和路径部分
		pathWithoutPrefix := strings.TrimPrefix(fullPath, ProtocolPVC)
		// 使用 : 分割，第一部分是 PVC 名称，第二部分是路径
		parts := strings.SplitN(pathWithoutPrefix, ":", 2)
		if len(parts) != 2 {
			return "", fmt.Errorf("invalid pvc path format: %s, expected format: pvc://pvc-name:path", fullPath)
		}
		// parts[1] 是路径部分，例如 "platform-assets/models/xxx"
		// 注意：pvc 格式中的路径不包含 sharefs-root 前缀，直接是 platform-assets 或 development
		path = parts[1]
	} else {
		// 解析 local 格式（绝对路径）
		path = fullPath
	}

	// 使用指定的路径类型解析相对路径
	return parseRelativePath(path, pathType)
}

// parseRelativePath 从完整路径中提取相对路径（使用指定的路径类型）
// 该函数处理已去掉协议前缀的路径，支持以下两种格式：
//  1. 包含 sharefs-root 的完整路径（hostpath 和 local 格式）：
//     - /sharefs-root/platform-assets/models/xxx
//     - /sharefs-root/platform-assets/model_storage/xxx
//     - /sharefs-root/development/xxx
//  2. 不包含 sharefs-root 的路径（pvc 格式）：
//     - platform-assets/models/xxx
//     - platform-assets/model_storage/xxx
//     - development/xxx
//
// 函数会：
//  1. 规范化路径格式（统一使用正斜杠）
//  2. 如果路径包含 sharefs-root 前缀，则去掉该前缀
//  3. 复用 getPathPrefix 获取指定路径类型的前缀（只到 AssetsMount 一级，不包含 ModelTargetsDir 或 ModelSourcesDir）
//  4. 提取相对路径部分并规范化（返回包含 models/ 或 model_storage/ 的相对路径）
//
// 参数:
//   - fullPath: 完整路径（已去掉协议前缀），例如 "{sharefs_root}/platform-assets/models/xxx" 或 "platform-assets/models/xxx"
//     其中 {sharefs_root} 从配置中读取（types.GetSharefsRoot()）
//   - pathType: 路径类型，用于确定如何解析路径
//
// 返回:
//   - string: 相对路径，例如 "models/xxx" 或 "model_storage/xxx" 或 "development/xxx"
//   - error: 解析错误，如果路径格式不正确或无法匹配指定的路径类型
//
// removeSharefsRootPrefix 去掉路径中的 sharefs-root 前缀
// 注意：path 参数应该已经通过 normalizePathForMatching 处理过（去掉开头的斜杠）
func removeSharefsRootPrefix(path string) string {
	sharefsRoot := types.GetSharefsRoot()
	if sharefsRoot == "" {
		return path
	}
	// 规范化 sharefsRoot 路径
	sharefsRoot = commonutil.NormalizePath(sharefsRoot)
	// 去掉开头的斜杠，便于字符串匹配
	sharefsRoot = strings.TrimPrefix(sharefsRoot, "/")

	// 检查路径是否以 sharefsRoot 开头（带或不带斜杠）
	if strings.HasPrefix(path, sharefsRoot+"/") {
		return strings.TrimPrefix(path, sharefsRoot+"/")
	}
	if path == sharefsRoot {
		return ""
	}
	// 如果路径以 sharefsRoot 开头但没有斜杠（这种情况不应该发生，但为了容错）
	if strings.HasPrefix(path, sharefsRoot) && len(path) > len(sharefsRoot) {
		return strings.TrimPrefix(path, sharefsRoot)
	}
	return path
}

// normalizePathForMatching 规范化路径以便匹配（去掉开头的斜杠）
func normalizePathForMatching(path string) string {
	path = commonutil.NormalizePath(path)
	return strings.TrimPrefix(path, "/")
}

func parseRelativePath(fullPath string, pathType ModelPathType) (string, error) {
	// 规范化路径以便匹配
	fullPath = normalizePathForMatching(fullPath)
	// 去掉 sharefs-root 前缀（如果存在）
	fullPath = removeSharefsRootPrefix(fullPath)

	// 获取指定路径类型的前缀
	prefix := getPathPrefix(pathType)
	prefix = normalizePathForMatching(prefix)
	// 去掉 sharefs-root 前缀（如果存在）
	prefix = removeSharefsRootPrefix(prefix)

	// 检查路径是否匹配该前缀
	if prefix != "" && strings.HasPrefix(fullPath, prefix+"/") {
		// 去掉前缀，获取相对路径
		// 注意：prefix 是 platform-assets（去掉 sharefs-root 后），
		// 去掉 prefix 后得到的是 models/1/... 或 model_storage/xxx，这已经是相对路径了
		relativePath := strings.TrimPrefix(fullPath, prefix+"/")

		// 对于 ModelPathTypeMount 和 ModelPathTypeStorage，验证路径类型是否正确
		// 因为 getPathPrefix 只返回到 AssetsMount 一级，无法通过 prefix 区分这两种类型
		// 需要通过检查路径中是否包含 ModelTargetsDir 或 ModelSourcesDir 来验证
		switch pathType {
		case ModelPathTypeMount:
			// 验证路径是否包含 ModelTargetsDir
			if !strings.HasPrefix(relativePath, types.ModelTargetsDir+"/") && relativePath != types.ModelTargetsDir {
				return "", fmt.Errorf(
					"path does not match mount path type: expected path to start with %s",
					types.ModelTargetsDir,
				)
			}
		case ModelPathTypeStorage:
			// 验证路径是否包含 ModelSourcesDir
			if !strings.HasPrefix(relativePath, types.ModelSourcesDir+"/") && relativePath != types.ModelSourcesDir {
				return "", fmt.Errorf(
					"path does not match storage path type: expected path to start with %s",
					types.ModelSourcesDir,
				)
			}
		case ModelPathTypeSaveAs:
			// 对于 ModelPathTypeSaveAs，需要添加 PlatformDevelopmentDir 前缀
			// 因为 getPathPrefix 返回的是 GetPlatformDevelopmentMountPoint()，去掉 sharefs-root 后是 development
			// 去掉 prefix 后得到的是 test-project/model，需要添加 development 前缀
			relativePath = types.PlatformDevelopmentDir + "/" + relativePath
		}
		// 返回规范化后的相对路径
		return commonutil.NormalizeRelativePath(relativePath), nil
	}
	if prefix != "" && fullPath == prefix {
		// 路径正好等于前缀
		// 对于 ModelPathTypeSaveAs，返回 PlatformDevelopmentDir
		// 对于其他类型，返回空字符串（表示根路径）
		if pathType == ModelPathTypeSaveAs {
			return types.PlatformDevelopmentDir, nil
		}
		return "", nil
	}

	return "", fmt.Errorf(
		"unable to parse path with type %s from: %s (fullPath after normalization: %s, prefix after normalization: %s)",
		pathType,
		fullPath,
		fullPath,
		prefix,
	)
}
