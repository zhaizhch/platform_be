package helper

import (
	"fmt"
	"regexp"

	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/runtimemanager"
)

var (
	// 属性键值对的正则表达式
	keyRegex = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9-_.]*$`)

	// 标签值的正则表达式 - 符合Kubernetes规范
	labelValuePattern = regexp.MustCompile(`^([a-zA-Z0-9]([-a-zA-Z0-9_.]*[a-zA-Z0-9])?)?$`)
)

// validateKeyValue 验证键值对的格式是否有效
func validateKeyValue(key string, value interface{}) error {
	if !keyRegex.MatchString(key) {
		return NewValidationError(
			"key",
			fmt.Sprintf("invalid key format: %s, must match pattern: %s", key, keyRegex.String()),
		)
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
		return NewValidationError(
			"labels",
			fmt.Sprintf("label %s value length %d exceeds maximum limit of 63 characters", label, len(value)),
		)
	}

	if !labelValuePattern.MatchString(value) {
		return NewValidationError(
			"labels",
			fmt.Sprintf("label %s contains invalid value: %s, must match pattern: %s", label, value, labelValuePattern),
		)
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
