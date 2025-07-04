package helper

import (
	"fmt"
	"regexp"

	pb "gitlab.bjuci.io/platform-be/proto/platform/v1/platformcenter/runtimemanager"
)

var (
	// 定义display_name字段的正则表达式模式(汉字proto不支持)
	displayNamePattern = regexp.MustCompile(`^[\p{Han}a-zA-Z0-9_.-]+$`)

	// 属性键值对的正则表达式
	KeyRegex = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9-_.]*$`)

	// 标签值的正则表达式 - 符合Kubernetes规范
	labelValuePattern = regexp.MustCompile(`^([a-zA-Z0-9]([-a-zA-Z0-9_.]*[a-zA-Z0-9])?)?$`)
)

// validateDisplayName 校验display_name字段格式和长度
func validateDisplayName(displayName string) error {
	length := len(displayName)
	if length < 1 || length > 255 {
		return NewValidationError("display_name", fmt.Sprintf("display_name length must be between 1 and 255 characters, current length: %d", length))
	}
	if !displayNamePattern.MatchString(displayName) {
		return NewValidationError("display_name", "display_name must match pattern ^[\\p{Han}a-zA-Z0-9_.-]+$")
	}
	return nil
}

// validateKeyValue 验证键值对的格式是否有效
func validateKeyValue(key string, value interface{}) error {
	if !KeyRegex.MatchString(key) {
		return NewValidationError("key", fmt.Sprintf("invalid key format: %s, must match pattern: %s", key, KeyRegex.String()))
	}
	if value == nil {
		return NewValidationError("value", "value cannot be nil")
	}
	return nil
}

// validateLabel 验证标签值的格式是否符合规范
func validateLabel(label string, value string) error {
	// 检查长度限制（Kubernetes label value最大63字符）
	if len(value) > 63 {
		return NewValidationError("labels", fmt.Sprintf("label %s value length %d exceeds maximum limit of 63 characters", label, len(value)))
	}

	if !labelValuePattern.MatchString(value) {
		return NewValidationError("labels", fmt.Sprintf("label %s contains invalid value: %s, must match pattern: %s", label, value, labelValuePattern))
	}
	return nil
}

// ValidateRuntimeDefinition 验证RuntimeDefinition对象的完整性和有效性
func ValidateRuntimeDefinition(rt *pb.RuntimeDefinition) error {

	if rt == nil || rt.Definition == nil {
		return NewValidationError("RuntimeDefinition", "input object or its definition object is nil")
	}

	if err := rt.Validate(); err != nil {
		return NewValidationError("RuntimeDefinition", fmt.Sprintf("failed to validate object: %v", err))
	}
	// 验证 display_name
	if err := validateDisplayName(rt.DisplayName); err != nil {
		return err
	}

	rtdef := rt.Definition
	// 校验属性键
	if rtdef.Attributes != nil {
		for _, attr := range rtdef.Attributes {
			if err := validateKeyValue(attr.Key, attr.Value); err != nil {
				return err
			}
		}
	}

	// 校验驱动属性键
	if rtdef.DriverAttributes != nil {
		for _, attr := range rtdef.DriverAttributes {
			if err := validateKeyValue(attr.Key, attr.Value); err != nil {
				return err
			}
		}
	}

	// 验证 Labels
	if rtdef.Labels != nil {
		for key, value := range rtdef.Labels {
			if err := validateLabel(key, value); err != nil {
				return err
			}
		}
	}

	return nil
}
