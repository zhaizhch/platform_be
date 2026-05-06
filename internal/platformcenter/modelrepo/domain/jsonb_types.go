// Package domain defines custom types for JSONB fields with Scanner/Valuer support
package domain

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
)

const jsonNull = "null"

// FrameworksJSONB 支持算法框架的JSONB类型，实现Scanner/Valuer接口
// 从数据库读取时自动解析为[]string，写入时自动序列化为JSON
type FrameworksJSONB []string

// Scan 实现 sql.Scanner 接口，从数据库 JSONB 转换到 []string
// 支持 []byte 和 string 类型（SQLite 可能返回 string）
func (f *FrameworksJSONB) Scan(src interface{}) error {
	if src == nil {
		*f = FrameworksJSONB{}
		return nil
	}

	var source []byte
	switch v := src.(type) {
	case []byte:
		source = v
	case string:
		source = []byte(v)
	default:
		return fmt.Errorf("invalid data type for FrameworksJSONB: got %T, expected []byte or string", src)
	}

	if len(source) == 0 || string(source) == jsonNull {
		*f = FrameworksJSONB{}
		return nil
	}

	return json.Unmarshal(source, f)
}

// Value 实现 driver.Valuer 接口，将 []string 序列化为 JSON 存入数据库
func (f FrameworksJSONB) Value() (driver.Value, error) {
	if len(f) == 0 {
		return []byte("[]"), nil
	}
	return json.Marshal(f)
}

// TagsJSONB 模型标签的JSONB类型，实现Scanner/Valuer接口
// 从数据库读取时自动解析为[]string，写入时自动序列化为JSON
type TagsJSONB []string

// Scan 实现 sql.Scanner 接口，从数据库 JSONB 转换到 []string
// 支持 []byte 和 string 类型（SQLite 可能返回 string）
func (t *TagsJSONB) Scan(src interface{}) error {
	if src == nil {
		*t = TagsJSONB{}
		return nil
	}

	var source []byte
	switch v := src.(type) {
	case []byte:
		source = v
	case string:
		source = []byte(v)
	default:
		return fmt.Errorf("invalid data type for TagsJSONB: got %T, expected []byte or string", src)
	}

	if len(source) == 0 || string(source) == jsonNull {
		*t = TagsJSONB{}
		return nil
	}

	return json.Unmarshal(source, t)
}

// Value 实现 driver.Valuer 接口，将 []string 序列化为 JSON 存入数据库
func (t TagsJSONB) Value() (driver.Value, error) {
	if len(t) == 0 {
		return []byte("[]"), nil
	}
	return json.Marshal(t)
}

// UsagesJSONB 模型用途列表的JSONB类型，实现Scanner/Valuer接口
// 语义与 TagsJSONB / FrameworksJSONB 保持一致：
// - DB NULL / "null" / 空内容 => 空切片（len==0）
// - 空切片写入 => "[]"
type UsagesJSONB []string

// Scan 实现 sql.Scanner 接口，从数据库 JSONB 转换到 []string
// 支持 []byte 和 string 类型（SQLite 可能返回 string）
func (u *UsagesJSONB) Scan(src interface{}) error {
	if src == nil {
		*u = UsagesJSONB{}
		return nil
	}

	var source []byte
	switch v := src.(type) {
	case []byte:
		source = v
	case string:
		source = []byte(v)
	default:
		return fmt.Errorf("invalid data type for UsagesJSONB: got %T, expected []byte or string", src)
	}

	if len(source) == 0 || string(source) == jsonNull {
		*u = UsagesJSONB{}
		return nil
	}

	return json.Unmarshal(source, u)
}

// Value 实现 driver.Valuer 接口，将 []string 序列化为 JSON 存入数据库
func (u UsagesJSONB) Value() (driver.Value, error) {
	if len(u) == 0 {
		return []byte("[]"), nil
	}
	return json.Marshal(u)
}

// SpecsJSONB 模型规格信息的JSONB类型，实现Scanner/Valuer接口
// 从数据库读取时自动解析为ModelSpecs，写入时自动序列化为JSON
type SpecsJSONB ModelSpecs

// Scan 实现 sql.Scanner 接口，从数据库 JSONB 转换到 ModelSpecs
// 支持 []byte 和 string 类型（SQLite 可能返回 string）
func (s *SpecsJSONB) Scan(src interface{}) error {
	if src == nil {
		*s = SpecsJSONB{}
		return nil
	}

	var source []byte
	switch v := src.(type) {
	case []byte:
		source = v
	case string:
		source = []byte(v)
	default:
		return fmt.Errorf("invalid data type for SpecsJSONB: got %T, expected []byte or string", src)
	}

	if len(source) == 0 || string(source) == jsonNull {
		*s = SpecsJSONB{}
		return nil
	}

	return json.Unmarshal(source, s)
}

// Value 实现 driver.Valuer 接口，将 ModelSpecs 序列化为 JSON 存入数据库
func (s SpecsJSONB) Value() (driver.Value, error) {
	// 检查是否为零值
	if s.IsZero() {
		return []byte("{}"), nil
	}
	return json.Marshal(s)
}

// IsZero 判断 SpecsJSONB 是否为零值
func (s SpecsJSONB) IsZero() bool {
	return s.MaxContextLength == 0 &&
		s.ModelFamily == "" &&
		!s.SupportThinking &&
		s.EmbeddingDimensions == 0 &&
		s.EmbeddingTokens == 0 &&
		s.SchemaVersion == ""
}

// ExtraInfoJSONB 扩展信息的JSONB类型，实现Scanner/Valuer接口
// 从数据库读取时自动解析为map[string]interface{}，写入时自动序列化为JSON
type ExtraInfoJSONB map[string]interface{}

// Scan 实现 sql.Scanner 接口，从数据库 JSONB 转换到 map[string]interface{}
// 支持 []byte 和 string 类型（SQLite 可能返回 string）
func (e *ExtraInfoJSONB) Scan(src interface{}) error {
	if src == nil {
		*e = ExtraInfoJSONB{}
		return nil
	}

	var source []byte
	switch v := src.(type) {
	case []byte:
		source = v
	case string:
		source = []byte(v)
	default:
		return fmt.Errorf("invalid data type for ExtraInfoJSONB: got %T, expected []byte or string", src)
	}

	if len(source) == 0 || string(source) == jsonNull {
		*e = ExtraInfoJSONB{}
		return nil
	}

	return json.Unmarshal(source, e)
}

// Value 实现 driver.Valuer 接口，将 map[string]interface{} 序列化为 JSON 存入数据库
func (e ExtraInfoJSONB) Value() (driver.Value, error) {
	if len(e) == 0 {
		return []byte("{}"), nil
	}
	return json.Marshal(e)
}
