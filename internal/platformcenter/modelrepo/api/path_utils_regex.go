package api

import (
	"fmt"
	"regexp"
	"strings"

	"gitlab.bjuci.io/platform-be/internal/common/types"
)

// ==================== 类型定义 ====================

// PathType 路径类型枚举
type PathType int

// 路径类型常量定义
const (
	PathTypeLocal    PathType = iota // 本地路径
	PathTypeHostPath                 // 主机路径
	PathTypePVC                      // PVC路径
	PathTypeUnknown                  // 未知类型
)

// PathValidationResult 路径验证结果
type PathValidationResult struct {
	IsValid    bool     // 路径是否有效
	PathType   PathType // 路径类型
	ErrorMsg   string   // 错误信息（如果无效）
	Components struct {
		Protocol string // 协议类型（local, hostpath, pvc等）
		Name     string // PVC名称或主机路径
		SubPath  string // 子路径
	}
}

// ==================== 路径验证处理逻辑说明 ====================
// 使用正则表达式进行更严格的格式验证
//
// 设计理念：
// 1. 性能优先：预编译正则表达式，避免重复编译开销
// 2. 格式严格：通过正则表达式确保路径格式的严格性
// 3. 安全补充：正则表达式验证格式，额外函数验证安全性
// 4. 分层验证：格式验证 + 安全检查 + 业务规则验证
//
// 验证流程：
// 输入路径 -> 路径类型识别 -> 正则格式验证 -> 安全检查 -> 业务规则验证 -> 返回结果
//
// 支持的路径类型：
// - Local Path: 本地文件系统绝对路径，如 "/data/models"
// - HostPath: Kubernetes HostPath，如 "hostpath:///data/models:subpath"
// - PVC Path: Kubernetes PVC路径，如 "pvc://my-pvc:models/llama"
//
// 安全考虑：
// - 路径遍历攻击防护：禁止 "../" 和 "..\\" 序列
// - 危险字符过滤：禁止 "<", ">", "|", "*", "?", "\"", "\\" 等字符
// - 长度限制：主路径最大MaxFilePathLength字符，子路径最大MaxFileSubPathLength字符
// - Kubernetes命名规范：PVC名称必须符合K8s资源命名要求

/*
正则表达式详解与示例：

1. Local Path: ^/[a-zA-Z0-9/._-]+$
   - ^: 字符串开始
   - /: 必须以斜杠开头（绝对路径）
   - [a-zA-Z0-9/._-]+: 允许字母、数字、斜杠、点、下划线、连字符
   - $: 字符串结束

   示例: /data/models, /tmp/model-1.0, /var/lib/data

2. HostPath: ^hostpath://(/[a-zA-Z0-9/._-]+)(?::([a-zA-Z0-9/._-]+))?$
   - ^hostpath://: 必须以hostpath://开头
   - (/[a-zA-Z0-9/._-]+): 捕获组1，主机路径（绝对路径）
   - (?::([a-zA-Z0-9/._-]+))?: 可选的子路径
     - :: 冒号分隔符
     - ([a-zA-Z0-9/._-]+): 捕获组2，子路径
   - $: 字符串结束

   示例: hostpath:///data/models, hostpath:///data/models:llama-7b

3. PVC Path: ^pvc://([a-z0-9]([a-z0-9-]*[a-z0-9])?)(?::([a-zA-Z0-9/._-]+))?$
   - ^pvc://: 必须以pvc://开头
   - ([a-z0-9]([a-z0-9-]*[a-z0-9])?): 捕获组1，PVC名称
     - [a-z0-9]: 首字符必须是小写字母或数字
     - ([a-z0-9-]*[a-z0-9])?: 中间可以包含小写字母、数字、连字符，尾字符必须是字母或数字
   - (?::([a-zA-Z0-9/._-]+))?: 可选的子路径
   - $: 字符串结束

   示例: pvc://my-pvc, pvc://model-storage:models/llama

*/

// 预编译的正则表达式，提高性能
// 注意：预编译避免了每次验证时的正则表达式编译开销，显著提升性能
var (
	// Local Path 正则表达式
	// 格式：^/[a-zA-Z0-9/._-]+$
	// 规则：
	// - 必须以 "/" 开头（绝对路径要求）
	// - 允许字符：字母、数字、斜杠、点、下划线、连字符
	// - 不允许：路径遍历序列、危险字符、相对路径
	// 示例：/data/models, /tmp/model_v1.0, /var/lib/data
	localPathRegex = regexp.MustCompile(`^/[a-zA-Z0-9/._-]+$`)

	// HostPath 正则表达式
	// 格式：^hostpath://(/[a-zA-Z0-9/._-]+)(?::([a-zA-Z0-9/._-]+))?$
	// 规则：
	// - 必须以 "hostpath://" 开头
	// - 主机路径必须是绝对路径（以 "/" 开头）
	// - 子路径是可选的，通过 ":" 分隔
	// - 子路径必须是相对路径（不以 "/" 开头）
	// 捕获组：
	// - 组1：主机路径（必须）
	// - 组2：子路径（可选）
	// 示例：hostpath:///data/models, hostpath:///data/models:llama-7b
	hostPathRegex = regexp.MustCompile(`^hostpath://(/[a-zA-Z0-9/._-]+)(?::([a-zA-Z0-9/._-]+))?$`)

	// PVC Path 正则表达式
	// 格式：^pvc://([a-z0-9]([a-z0-9]+(-[a-z0-9]+)*)?)(?::([a-zA-Z0-9/._-]+))?$
	// 规则：
	// - 必须以 "pvc://" 开头
	// - PVC名称必须符合Kubernetes资源命名规范：
	//   * 只允许小写字母和数字
	//   * 首尾字符必须是字母或数字
	//   * 中间可以包含连字符，但不允许连续连字符
	//   * 长度1-63字符
	// - 子路径是可选的，通过 ":" 分隔
	// 捕获组：
	// - 组1：PVC名称（必须）
	// - 组2：中间部分（用于验证）
	// - 组3：子路径（可选）
	// 示例：pvc://my-pvc, pvc://model-storage:models/llama
	// 注意：此正则表达式不允许双连字符，符合Kubernetes命名规范
	pvcPathRegex = regexp.MustCompile(`^pvc://([a-z0-9]([a-z0-9]+(-[a-z0-9]+)*)?)(?::([a-zA-Z0-9/._-]+))?$`)
)

// ValidatePathWithRegex 使用正则表达式验证路径格式
// 这是对现有验证逻辑的补充，提供更严格的格式检查
//
// 验证流程：
// 1. 空值检查：确保路径不为空或仅包含空白字符
// 2. 路径类型识别：基于前缀快速识别路径类型
// 3. 格式验证：使用对应的正则表达式验证格式
// 4. 安全检查：验证路径安全性（路径遍历、危险字符等）
// 5. 业务规则验证：验证特定类型的业务规则（如K8s命名规范）
//
// 性能特点：
// - 预编译正则表达式，避免重复编译开销
// - 快速路径类型识别，减少不必要的验证
// - 分层验证，早期失败快速返回
//
// 参数：
//   - path: 待验证的路径字符串
//
// 返回：
//   - *PathValidationResult: 验证结果，包含路径类型、有效性和解析的组件
func ValidatePathWithRegex(path string) *PathValidationResult {
	result := &PathValidationResult{
		IsValid:  false,
		PathType: PathTypeUnknown,
		ErrorMsg: "",
	}

	// 步骤1：空值检查
	// 确保路径不为空或仅包含空白字符
	if strings.TrimSpace(path) == "" {
		result.ErrorMsg = "path cannot be empty"
		return result
	}

	// 步骤2：路径类型识别和路由
	// 基于路径前缀快速识别类型，避免不必要的验证
	// 优先级：HostPath > PVC > Local > Unknown

	// 尝试解析为HostPath路径
	if strings.HasPrefix(path, "hostpath://") {
		return validateHostPathWithRegex(path)
	}

	// 尝试解析为PVC路径
	if strings.HasPrefix(path, "pvc://") {
		return validatePVCPathWithRegex(path)
	}

	// 尝试解析为本地路径
	if strings.HasPrefix(path, "/") {
		return validateLocalPathWithRegex(path)
	}

	// 步骤3：未知格式处理
	// 如果路径前缀不匹配任何已知类型，返回错误
	result.ErrorMsg = "unsupported path format, expected local path, hostpath:// or pvc:// format"
	return result
}

// validateLocalPathWithRegex 使用正则表达式验证本地路径
//
// 验证逻辑：
// 1. 空值检查：确保路径不为空
// 2. 格式验证：使用localPathRegex验证路径格式
// 3. 安全检查：验证路径安全性（路径遍历、危险字符、长度限制）
//
// 本地路径规则：
// - 必须是绝对路径（以 "/" 开头）
// - 允许字符：字母、数字、斜杠、点、下划线、连字符
// - 禁止路径遍历攻击（"../" 和 "..\\"）
// - 禁止危险字符（"<", ">", "|", "*", "?", "\"", "\\"）
// - 最大长度：MaxFilePathLength字符
//
// 参数：
//   - path: 待验证的本地路径字符串
//
// 返回：
//   - *PathValidationResult: 验证结果
func validateLocalPathWithRegex(path string) *PathValidationResult {
	result := &PathValidationResult{
		IsValid:  false,
		PathType: PathTypeLocal,
		ErrorMsg: "",
	}

	// 步骤1：基础检查
	// 确保路径不为空（虽然主函数已检查，但这里提供更具体的错误信息）
	if strings.TrimSpace(path) == "" {
		result.ErrorMsg = "local path cannot be empty"
		return result
	}

	// 步骤2：格式验证
	// 使用预编译的正则表达式验证路径格式
	// 正则表达式确保：绝对路径 + 允许的字符集
	if !localPathRegex.MatchString(path) {
		result.ErrorMsg = "local path format invalid, expected: /path/to/directory"
		return result
	}

	// 步骤3：安全检查
	// 虽然正则表达式已经限制了字符集，但仍需进行安全检查
	// 因为正则表达式可能无法捕获所有安全威胁
	if err := validatePathSecurity(path); err != nil {
		result.ErrorMsg = err.Error()
		return result
	}

	// 步骤4：验证通过
	// 所有检查都通过，构建成功结果
	result.IsValid = true
	result.Components.Protocol = "local"
	result.Components.Name = path
	result.Components.SubPath = ""
	return result
}

// validateHostPathWithRegex 使用正则表达式验证HostPath
//
// 验证逻辑：
// 1. 格式解析：使用hostPathRegex解析路径组件
// 2. 主机路径验证：验证主机路径的安全性和格式
// 3. 子路径验证：如果存在子路径，验证其安全性
//
// HostPath规则：
// - 格式：hostpath://<绝对主机路径>[:<相对子路径>]
// - 主机路径必须是绝对路径（以 "/" 开头）
// - 子路径是可选的，必须是相对路径（不以 "/" 开头）
// - 禁止路径遍历攻击和危险字符
// - 长度限制：主机路径MaxFilePathLength字符，子路径MaxFileSubPathLength字符
//
// 参数：
//   - path: 待验证的HostPath字符串
//
// 返回：
//   - *PathValidationResult: 验证结果，包含解析的组件
func validateHostPathWithRegex(path string) *PathValidationResult {
	result := &PathValidationResult{
		IsValid:  false,
		PathType: PathTypeHostPath,
		ErrorMsg: "",
	}

	// 步骤1：格式解析
	// 使用正则表达式解析HostPath格式
	// 捕获组1：主机路径（必须）
	// 捕获组2：子路径（可选）
	matches := hostPathRegex.FindStringSubmatch(path)
	if len(matches) < 2 {
		result.ErrorMsg = "invalid HostPath format, expected: hostpath:///path/to/directory[:subpath]"
		return result
	}

	// 提取解析的组件
	hostPath := matches[1] // 主机路径（绝对路径）
	subPath := matches[2]  // 子路径（相对路径，可选）

	// 步骤2：主机路径验证
	// 验证主机路径的安全性和格式
	// 注意：正则表达式已经确保主机路径是绝对路径
	if err := validatePathSecurity(hostPath); err != nil {
		result.ErrorMsg = "host path: " + err.Error()
		return result
	}

	// 步骤3：子路径验证（如果存在）
	// 子路径是可选的，如果存在则进行验证
	if subPath != "" {
		if err := validateSubPathSecurity(subPath); err != nil {
			result.ErrorMsg = "host path sub-path: " + err.Error()
			return result
		}
	}

	// 步骤4：验证通过
	// 所有检查都通过，构建成功结果
	result.IsValid = true
	result.Components.Protocol = "hostpath"
	result.Components.Name = hostPath
	result.Components.SubPath = subPath
	return result
}

// validatePVCPathWithRegex 使用正则表达式验证PVC路径
//
// 验证逻辑：
// 1. 格式解析：使用pvcPathRegex解析路径组件
// 2. PVC名称验证：验证Kubernetes资源命名规范
// 3. 子路径验证：如果存在子路径，验证其安全性
//
// PVC路径规则：
// - 格式：pvc://<pvc-name>[:<相对子路径>]
// - PVC名称必须符合Kubernetes资源命名规范：
//   - 只允许小写字母和数字
//   - 首尾字符必须是字母或数字
//   - 中间可以包含连字符
//   - 长度1-63字符
//
// - 子路径是可选的，必须是相对路径
// - 禁止路径遍历攻击和危险字符
//
// 参数：
//   - path: 待验证的PVC路径字符串
//
// 返回：
//   - *PathValidationResult: 验证结果，包含解析的组件
func validatePVCPathWithRegex(path string) *PathValidationResult {
	result := &PathValidationResult{
		IsValid:  false,
		PathType: PathTypePVC,
		ErrorMsg: "",
	}

	// 步骤1：格式解析
	// 使用正则表达式解析PVC路径格式
	// 捕获组1：PVC名称（必须）
	// 捕获组2：中间部分（用于验证）
	// 捕获组3：子路径（可选）
	matches := pvcPathRegex.FindStringSubmatch(path)
	if len(matches) < 2 {
		result.ErrorMsg = "invalid PVC path format, expected: pvc://pvc-name[:subpath]"
		return result
	}

	// 提取解析的组件
	pvcName := matches[1] // PVC名称
	subPath := matches[4] // 子路径（可选）

	// 步骤2：PVC名称验证
	// 正则表达式已经验证了Kubernetes命名规范的基本要求：
	// - 只允许小写字母和数字
	// - 首尾字符必须是字母或数字
	// - 中间可以包含连字符
	// 但仍需进行额外的长度检查
	if len(pvcName) > 63 {
		result.ErrorMsg = "PVC name too long (max 63 characters)"
		return result
	}

	// 步骤3：子路径验证（如果存在）
	// 子路径是可选的，如果存在则进行验证
	if subPath != "" {
		if err := validateSubPathSecurity(subPath); err != nil {
			result.ErrorMsg = "PVC sub-path: " + err.Error()
			return result
		}
	}

	// 步骤4：验证通过
	// 所有检查都通过，构建成功结果
	result.IsValid = true
	result.Components.Protocol = "pvc"
	result.Components.Name = pvcName
	result.Components.SubPath = subPath
	return result
}

// validatePathSecurity 验证路径安全性
//
// 安全检查项目：
// 1. 路径遍历攻击防护：检测并阻止 "../" 和 "..\\" 序列
// 2. 长度限制：确保路径长度在安全范围内
// 3. 危险字符过滤：检测并阻止可能导致安全问题的字符
//
// 安全威胁：
// - 路径遍历攻击：通过 "../" 访问系统其他目录
// - 命令注入：通过特殊字符执行恶意命令
// - 缓冲区溢出：过长的路径可能导致系统问题
//
// 参数：
//   - path: 待检查的路径字符串
//
// 返回：
//   - error: 如果发现安全问题则返回错误，否则返回nil
func validatePathSecurity(path string) error {
	// 安全检查1：路径遍历攻击防护
	// 检测并阻止路径遍历攻击序列
	// 这些序列可能被恶意利用来访问系统其他目录
	if strings.Contains(path, "../") || strings.Contains(path, "..\\") {
		return fmt.Errorf("path cannot contain path traversal sequences (../)")
	}

	// 安全检查2：长度限制
	// 限制路径长度，防止缓冲区溢出和系统资源耗尽
	// 使用常量定义的最大路径长度限制
	if len(path) > types.MaxFilePathLength {
		return fmt.Errorf("path too long (max %d characters)", types.MaxFilePathLength)
	}

	// 安全检查3：危险字符过滤
	// 检测并阻止可能导致安全问题的特殊字符
	// 这些字符可能被用于命令注入或其他攻击
	dangerousChars := []string{"<", ">", "|", "*", "?", "\"", "\\"}
	for _, char := range dangerousChars {
		if strings.Contains(path, char) {
			return fmt.Errorf("path cannot contain dangerous character: %s", char)
		}
	}

	return nil
}

// validateSubPathSecurity 验证子路径安全性
//
// 子路径安全检查项目：
// 1. 路径遍历攻击防护：检测并阻止 "../" 和 "..\\" 序列
// 2. 长度限制：确保子路径长度在安全范围内
// 3. 相对路径验证：确保子路径是相对路径（不以 "/" 开头）
//
// 子路径特点：
// - 必须是相对路径，不能以 "/" 开头
// - 长度限制更严格（MaxFileSubPathLength字符）
// - 同样需要防止路径遍历攻击
//
// 参数：
//   - subPath: 待检查的子路径字符串
//
// 返回：
//   - error: 如果发现安全问题则返回错误，否则返回nil
func validateSubPathSecurity(subPath string) error {
	// 安全检查1：路径遍历攻击防护
	// 检测并阻止子路径中的路径遍历攻击序列
	if strings.Contains(subPath, "../") || strings.Contains(subPath, "..\\") {
		return fmt.Errorf("sub-path cannot contain path traversal sequences (../)")
	}

	// 安全检查2：长度限制
	// 子路径长度限制更严格，防止过长的子路径
	if len(subPath) > types.MaxFileSubPathLength {
		return fmt.Errorf("sub-path too long (max %d characters)", types.MaxFileSubPathLength)
	}

	// 安全检查3：相对路径验证
	// 子路径必须是相对路径，不能以 "/" 开头
	// 这确保了子路径不会意外地成为绝对路径
	if strings.HasPrefix(subPath, "/") {
		return fmt.Errorf("sub-path must be relative (cannot start with '/')")
	}

	return nil
}

// ==================== 辅助函数 ====================

// GetPathType 获取路径类型
// 快速判断路径的类型，不进行详细验证
//
// 参数:
//   - path: 路径字符串
//
// 返回:
//   - PathType: 路径类型
func GetPathType(path string) PathType {
	if strings.HasPrefix(path, "hostpath://") {
		return PathTypeHostPath
	}
	if strings.HasPrefix(path, "pvc://") {
		return PathTypePVC
	}
	if strings.HasPrefix(path, "/") {
		return PathTypeLocal
	}
	return PathTypeUnknown
}

// IsValidPath 快速检查路径是否有效
// 这是一个便捷函数，只返回布尔值表示路径是否有效
//
// 参数:
//   - path: 路径字符串
//
// 返回:
//   - bool: 路径是否有效
func IsValidPath(path string) bool {
	result := ValidatePathWithRegex(path)
	return result.IsValid
}

// GetPathTypeString 将PathType转换为字符串
func GetPathTypeString(pathType PathType) string {
	switch pathType {
	case PathTypeLocal:
		return "本地路径"
	case PathTypeHostPath:
		return "主机路径"
	case PathTypePVC:
		return "PVC路径"
	case PathTypeUnknown:
		return "未知类型"
	default:
		return "未知类型"
	}
}
