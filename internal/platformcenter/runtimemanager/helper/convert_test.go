package helper

import (
	"testing"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/runtimemanager/api"
	pbcenter "gitlab.bjuci.io/platform-be/proto/platform/v2/platformcenter/runtimemanager"

	"google.golang.org/protobuf/encoding/protojson"
	"gorm.io/datatypes"
)

func TestRuntimePOFromSchema(t *testing.T) {
	t.Run("normal case", func(t *testing.T) {
		rtdef := &pbcenter.RuntimeDefinition{
			Name:        "test-runtime",
			DisplayName: "Test-Runtime",
			Description: "A test runtime",
			RuntimeType: "python",
			Author:      "tester",
			Builtin:     false,
			Deprecated:  false,
			ProjectId:   "proj-1",
			Definition:  &pbcenter.RuntimeSpec{Image: "python:3.8"},
		}
		po, err := RuntimePOFromSchema(rtdef)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if po.Name != rtdef.Name || po.DisplayName != rtdef.DisplayName {
			t.Errorf("fields not copied correctly")
		}
		if string(po.Definition) == "" {
			t.Errorf("definition not marshaled")
		}
	})

	t.Run("with id and timestamps", func(t *testing.T) {
		rtdef := &pbcenter.RuntimeDefinition{
			Id:          "12345678-1234-1234-1234-123456789abc",
			Name:        "test-runtime-with-id",
			DisplayName: "Test-Runtime-With-ID",
			Description: "A test runtime with ID and timestamps",
			RuntimeType: "python",
			Author:      "tester",
			Builtin:     true,
			Deprecated:  false,
			ProjectId:   "proj-1",
			CreatedAt:   "2023-01-01T12:00:00Z",
			UpdatedAt:   "2023-01-02T12:00:00Z",
			Definition:  &pbcenter.RuntimeSpec{Image: "python:3.8"},
		}
		po, err := RuntimePOFromSchema(rtdef)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		// 验证 ID 转换
		expectedID := types.MustParseUUID("12345678-1234-1234-1234-123456789abc")
		if po.ID != expectedID {
			t.Errorf("ID not converted correctly: expected %v, got %v", expectedID, po.ID)
		}

		// 验证时间戳转换
		expectedCreatedAt := time.Date(2023, 1, 1, 12, 0, 0, 0, time.UTC)
		if !po.CreatedAt.Equal(expectedCreatedAt) {
			t.Errorf("CreatedAt not converted correctly: expected %v, got %v", expectedCreatedAt, po.CreatedAt)
		}

		expectedUpdatedAt := time.Date(2023, 1, 2, 12, 0, 0, 0, time.UTC)
		if !po.UpdatedAt.Equal(expectedUpdatedAt) {
			t.Errorf("UpdatedAt not converted correctly: expected %v, got %v", expectedUpdatedAt, po.UpdatedAt)
		}

		// 验证其他字段
		if po.Name != rtdef.Name {
			t.Errorf("Name not converted correctly: expected %s, got %s", rtdef.Name, po.Name)
		}
		if po.Builtin != rtdef.Builtin {
			t.Errorf("Builtin not converted correctly: expected %v, got %v", rtdef.Builtin, po.Builtin)
		}
	})

	t.Run("nil input", func(t *testing.T) {
		_, err := RuntimePOFromSchema(nil)
		if err == nil {
			t.Error("expected error for nil input")
		}
	})

	t.Run("nil definition", func(t *testing.T) {
		rtdef := &pbcenter.RuntimeDefinition{Name: "no-def"}
		po, err := RuntimePOFromSchema(rtdef)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if string(po.Definition) == "" {
			t.Errorf("definition should not be empty")
		}
	})

	t.Run("invalid uuid", func(t *testing.T) {
		rtdef := &pbcenter.RuntimeDefinition{
			Id:   "invalid-uuid",
			Name: "test-runtime",
		}
		_, err := RuntimePOFromSchema(rtdef)
		if err == nil {
			t.Error("expected error for invalid UUID")
		}
	})

	t.Run("invalid timestamp", func(t *testing.T) {
		rtdef := &pbcenter.RuntimeDefinition{
			Name:      "test-runtime",
			CreatedAt: "invalid-timestamp",
		}
		_, err := RuntimePOFromSchema(rtdef)
		if err == nil {
			t.Error("expected error for invalid timestamp")
		}
	})

	t.Run("empty timestamps", func(t *testing.T) {
		rtdef := &pbcenter.RuntimeDefinition{
			Name:        "test-runtime-empty-time",
			DisplayName: "Test-Runtime-Empty-Time",
			Description: "A test runtime with empty timestamps",
			RuntimeType: "python",
			Author:      "tester",
			Builtin:     true,
			Deprecated:  false,
			ProjectId:   "proj-1",
			CreatedAt:   "", // 空字符串
			UpdatedAt:   "", // 空字符串
			Definition:  &pbcenter.RuntimeSpec{Image: "python:3.8"},
		}
		po, err := RuntimePOFromSchema(rtdef)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		// 验证时间戳字段为零值
		if !po.CreatedAt.IsZero() {
			t.Errorf("CreatedAt should be zero time for empty string, got %v", po.CreatedAt)
		}
		if !po.UpdatedAt.IsZero() {
			t.Errorf("UpdatedAt should be zero time for empty string, got %v", po.UpdatedAt)
		}

		// 验证其他字段正常转换
		if po.Name != rtdef.Name {
			t.Errorf("Name not converted correctly: expected %s, got %s", rtdef.Name, po.Name)
		}
		if po.Builtin != rtdef.Builtin {
			t.Errorf("Builtin not converted correctly: expected %v, got %v", rtdef.Builtin, po.Builtin)
		}
	})
}

func TestRuntimePOToSchema(t *testing.T) {
	t.Run("normal case", func(t *testing.T) {
		spec := &pbcenter.RuntimeSpec{Image: "python:3.8"}
		jsonBytes, _ := protojson.Marshal(spec)
		po := &api.RuntimePO{
			Name:        "test-runtime",
			DisplayName: "Test-Runtime",
			Description: "A test runtime",
			RuntimeType: "python",
			Author:      "tester",
			Builtin:     false,
			Deprecated:  false,
			ProjectID:   "proj-1",
			Definition:  datatypes.JSON(jsonBytes),
		}
		// 设置一个测试ID和时间戳
		po.ID = types.MustParseUUID("12345678-1234-1234-1234-123456789abc")
		po.CreatedAt = time.Date(2023, 1, 1, 12, 0, 0, 0, time.UTC)
		po.UpdatedAt = time.Date(2023, 1, 2, 12, 0, 0, 0, time.UTC)

		rtdef, err := RuntimePOToSchema(po)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if rtdef.Name != po.Name || rtdef.Definition.Image != "python:3.8" {
			t.Errorf("fields not converted correctly")
		}
		// 验证ID字段是否正确转换
		if rtdef.Id != po.ID.String() {
			t.Errorf("ID field not converted correctly: expected %s, got %s", po.ID.String(), rtdef.Id)
		}
		// 验证时间戳字段是否正确转换
		expectedCreatedAt := "2023-01-01T12:00:00Z"
		if rtdef.CreatedAt != expectedCreatedAt {
			t.Errorf("CreatedAt field not converted correctly: expected %s, got %s", expectedCreatedAt, rtdef.CreatedAt)
		}
		expectedUpdatedAt := "2023-01-02T12:00:00Z"
		if rtdef.UpdatedAt != expectedUpdatedAt {
			t.Errorf("UpdatedAt field not converted correctly: expected %s, got %s", expectedUpdatedAt, rtdef.UpdatedAt)
		}
	})

	t.Run("nil input", func(t *testing.T) {
		_, err := RuntimePOToSchema(nil)
		if err == nil {
			t.Error("expected error for nil input")
		}
	})

	t.Run("empty definition", func(t *testing.T) {
		po := &api.RuntimePO{Name: "empty-def", Definition: datatypes.JSON([]byte{})}
		rtdef, err := RuntimePOToSchema(po)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if rtdef.Definition == nil {
			t.Errorf("definition should not be nil")
		}
	})

	t.Run("empty timestamps", func(t *testing.T) {
		spec := &pbcenter.RuntimeSpec{Image: "python:3.8"}
		jsonBytes, _ := protojson.Marshal(spec)
		po := &api.RuntimePO{
			Name:        "test-runtime-empty-time",
			DisplayName: "Test-Runtime-Empty-Time",
			Description: "A test runtime with empty timestamps",
			RuntimeType: "python",
			Author:      "tester",
			Builtin:     false,
			Deprecated:  false,
			ProjectID:   "proj-1",
			Definition:  datatypes.JSON(jsonBytes),
		}
		// 设置一个测试ID，但时间戳保持为零值
		po.ID = types.MustParseUUID("12345678-1234-1234-1234-123456789abc")
		// CreatedAt 和 UpdatedAt 保持为零值（time.Time{}）

		rtdef, err := RuntimePOToSchema(po)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		// 验证时间戳字段为空字符串
		if rtdef.CreatedAt != "" {
			t.Errorf("CreatedAt should be empty string for zero time, got %s", rtdef.CreatedAt)
		}
		if rtdef.UpdatedAt != "" {
			t.Errorf("UpdatedAt should be empty string for zero time, got %s", rtdef.UpdatedAt)
		}

		// 验证其他字段正常转换
		if rtdef.Name != po.Name {
			t.Errorf("Name not converted correctly: expected %s, got %s", po.Name, rtdef.Name)
		}
		if rtdef.Id != po.ID.String() {
			t.Errorf("ID not converted correctly: expected %s, got %s", po.ID.String(), rtdef.Id)
		}
	})

	t.Run("partial empty timestamps", func(t *testing.T) {
		spec := &pbcenter.RuntimeSpec{Image: "python:3.8"}
		jsonBytes, _ := protojson.Marshal(spec)
		po := &api.RuntimePO{
			Name:        "test-runtime-partial-time",
			DisplayName: "Test-Runtime-Partial-Time",
			Description: "A test runtime with partial timestamps",
			RuntimeType: "python",
			Author:      "tester",
			Builtin:     false,
			Deprecated:  false,
			ProjectID:   "proj-1",
			Definition:  datatypes.JSON(jsonBytes),
		}
		// 设置一个测试ID，只有 CreatedAt 有值，UpdatedAt 为零值
		po.ID = types.MustParseUUID("12345678-1234-1234-1234-123456789abc")
		po.CreatedAt = time.Date(2023, 1, 1, 12, 0, 0, 0, time.UTC)
		// UpdatedAt 保持为零值

		rtdef, err := RuntimePOToSchema(po)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		// 验证 CreatedAt 有值
		expectedCreatedAt := "2023-01-01T12:00:00Z"
		if rtdef.CreatedAt != expectedCreatedAt {
			t.Errorf("CreatedAt should be %s, got %s", expectedCreatedAt, rtdef.CreatedAt)
		}

		// 验证 UpdatedAt 为空
		if rtdef.UpdatedAt != "" {
			t.Errorf("UpdatedAt should be empty string for zero time, got %s", rtdef.UpdatedAt)
		}
	})
}

// TestCompleteFieldConversion 测试所有字段都正确转换
func TestCompleteFieldConversion(t *testing.T) {
	// 创建完整的 RuntimePO
	po := &api.RuntimePO{
		Name:        "complete-runtime",
		DisplayName: "Complete-Runtime",
		Description: "A complete runtime for testing",
		RuntimeType: "python",
		Author:      "test-author",
		Builtin:     true,
		Deprecated:  false,
		ProjectID:   "test-project",
		Tags:        datatypes.JSON(`{"frameworks":["pytorch"],"machine_type":["x86_64"]}`),
		Definition:  datatypes.JSON(`{"image":"test-image:latest","launcher":"test.sh"}`),
	}
	po.ID = types.MustParseUUID("12345678-1234-1234-1234-123456789abc")
	po.CreatedAt = time.Date(2023, 1, 1, 12, 0, 0, 0, time.UTC)
	po.UpdatedAt = time.Date(2023, 1, 2, 12, 0, 0, 0, time.UTC)

	// 转换为 protobuf
	rtdef, err := RuntimePOToSchema(po)
	if err != nil {
		t.Fatalf("conversion failed: %v", err)
	}

	// 验证所有字段
	expectedFields := map[string]interface{}{
		"Id":          po.ID.String(),
		"Name":        po.Name,
		"DisplayName": po.DisplayName,
		"Description": po.Description,
		"RuntimeType": po.RuntimeType,
		"Author":      po.Author,
		"Builtin":     po.Builtin,
		"Deprecated":  po.Deprecated,
		"ProjectId":   po.ProjectID,
		"CreatedAt":   "2023-01-01T12:00:00Z",
		"UpdatedAt":   "2023-01-02T12:00:00Z",
	}

	for field, expected := range expectedFields {
		switch field {
		case "Id":
			if rtdef.Id != expected {
				t.Errorf("field %s: expected %v, got %v", field, expected, rtdef.Id)
			}
		case "Name":
			if rtdef.Name != expected {
				t.Errorf("field %s: expected %v, got %v", field, expected, rtdef.Name)
			}
		case "DisplayName":
			if rtdef.DisplayName != expected {
				t.Errorf("field %s: expected %v, got %v", field, expected, rtdef.DisplayName)
			}
		case "Description":
			if rtdef.Description != expected {
				t.Errorf("field %s: expected %v, got %v", field, expected, rtdef.Description)
			}
		case "RuntimeType":
			if rtdef.RuntimeType != expected {
				t.Errorf("field %s: expected %v, got %v", field, expected, rtdef.RuntimeType)
			}
		case "Author":
			if rtdef.Author != expected {
				t.Errorf("field %s: expected %v, got %v", field, expected, rtdef.Author)
			}
		case "Builtin":
			if rtdef.Builtin != expected {
				t.Errorf("field %s: expected %v, got %v", field, expected, rtdef.Builtin)
			}
		case "Deprecated":
			if rtdef.Deprecated != expected {
				t.Errorf("field %s: expected %v, got %v", field, expected, rtdef.Deprecated)
			}
		case "ProjectId":
			if rtdef.ProjectId != expected {
				t.Errorf("field %s: expected %v, got %v", field, expected, rtdef.ProjectId)
			}
		case "CreatedAt":
			if rtdef.CreatedAt != expected {
				t.Errorf("field %s: expected %v, got %v", field, expected, rtdef.CreatedAt)
			}
		case "UpdatedAt":
			if rtdef.UpdatedAt != expected {
				t.Errorf("field %s: expected %v, got %v", field, expected, rtdef.UpdatedAt)
			}
		}
	}

	// 验证 Tags 和 Definition 不为空
	if rtdef.Tags == nil {
		t.Error("Tags should not be nil")
	}
	if rtdef.Definition == nil {
		t.Error("Definition should not be nil")
	}
}

// TestBidirectionalConversion 测试双向转换的完整性
func TestBidirectionalConversion(t *testing.T) {
	// 创建完整的 RuntimeDefinition
	originalRtdef := &pbcenter.RuntimeDefinition{
		Id:          "12345678-1234-1234-1234-123456789abc",
		Name:        "bidirectional-runtime",
		DisplayName: "Bidirectional-Runtime",
		Description: "A runtime for testing bidirectional conversion",
		RuntimeType: "python",
		Author:      "test-author",
		Builtin:     true,
		Deprecated:  false,
		ProjectId:   "test-project",
		CreatedAt:   "2023-01-01T12:00:00Z",
		UpdatedAt:   "2023-01-02T12:00:00Z",
		Tags: &pbcenter.RuntimeTags{
			Frameworks:  []string{"pytorch", "tensorflow"},
			MachineType: []string{"x86_64"},
			GpuTypes:    []string{"nvidia"},
		},
		Definition: &pbcenter.RuntimeSpec{
			Image:        "test-image:latest",
			Launcher:     "test-launcher.sh",
			CondaHome:    "/opt/conda",
			CondaEnvname: "test-env",
			Envs: map[string]string{
				"TEST_ENV": "test_value",
			},
			Labels: map[string]string{
				"test-label": "test-value",
			},
			Annotations: map[string]string{
				"test-annotation": "test-annotation-value",
			},
			Resources: &pbcenter.RuntimeResources{
				Cpu:    4,
				Gpu:    2,
				Memory: 8192,
			},
		},
	}

	// 第一步：RuntimeDefinition -> RuntimePO
	po, err := RuntimePOFromSchema(originalRtdef)
	if err != nil {
		t.Fatalf("RuntimePOFromSchema failed: %v", err)
	}

	// 验证转换结果
	if po.ID.String() != originalRtdef.Id {
		t.Errorf("ID conversion failed: expected %s, got %s", originalRtdef.Id, po.ID.String())
	}
	if po.Name != originalRtdef.Name {
		t.Errorf("Name conversion failed: expected %s, got %s", originalRtdef.Name, po.Name)
	}
	if po.Builtin != originalRtdef.Builtin {
		t.Errorf("Builtin conversion failed: expected %v, got %v", originalRtdef.Builtin, po.Builtin)
	}

	// 第二步：RuntimePO -> RuntimeDefinition
	convertedRtdef, err := RuntimePOToSchema(po)
	if err != nil {
		t.Fatalf("RuntimePOToSchema failed: %v", err)
	}

	// 验证往返转换的完整性
	expectedFields := map[string]interface{}{
		"Id":          originalRtdef.Id,
		"Name":        originalRtdef.Name,
		"DisplayName": originalRtdef.DisplayName,
		"Description": originalRtdef.Description,
		"RuntimeType": originalRtdef.RuntimeType,
		"Author":      originalRtdef.Author,
		"Builtin":     originalRtdef.Builtin,
		"Deprecated":  originalRtdef.Deprecated,
		"ProjectId":   originalRtdef.ProjectId,
		"CreatedAt":   originalRtdef.CreatedAt,
		"UpdatedAt":   originalRtdef.UpdatedAt,
	}

	for field, expected := range expectedFields {
		switch field {
		case "Id":
			if convertedRtdef.Id != expected {
				t.Errorf("field %s: expected %v, got %v", field, expected, convertedRtdef.Id)
			}
		case "Name":
			if convertedRtdef.Name != expected {
				t.Errorf("field %s: expected %v, got %v", field, expected, convertedRtdef.Name)
			}
		case "DisplayName":
			if convertedRtdef.DisplayName != expected {
				t.Errorf("field %s: expected %v, got %v", field, expected, convertedRtdef.DisplayName)
			}
		case "Description":
			if convertedRtdef.Description != expected {
				t.Errorf("field %s: expected %v, got %v", field, expected, convertedRtdef.Description)
			}
		case "RuntimeType":
			if convertedRtdef.RuntimeType != expected {
				t.Errorf("field %s: expected %v, got %v", field, expected, convertedRtdef.RuntimeType)
			}
		case "Author":
			if convertedRtdef.Author != expected {
				t.Errorf("field %s: expected %v, got %v", field, expected, convertedRtdef.Author)
			}
		case "Builtin":
			if convertedRtdef.Builtin != expected {
				t.Errorf("field %s: expected %v, got %v", field, expected, convertedRtdef.Builtin)
			}
		case "Deprecated":
			if convertedRtdef.Deprecated != expected {
				t.Errorf("field %s: expected %v, got %v", field, expected, convertedRtdef.Deprecated)
			}
		case "ProjectId":
			if convertedRtdef.ProjectId != expected {
				t.Errorf("field %s: expected %v, got %v", field, expected, convertedRtdef.ProjectId)
			}
		case "CreatedAt":
			if convertedRtdef.CreatedAt != expected {
				t.Errorf("field %s: expected %v, got %v", field, expected, convertedRtdef.CreatedAt)
			}
		case "UpdatedAt":
			if convertedRtdef.UpdatedAt != expected {
				t.Errorf("field %s: expected %v, got %v", field, expected, convertedRtdef.UpdatedAt)
			}
		}
	}

	// 验证 Tags 和 Definition 不为空
	if convertedRtdef.Tags == nil {
		t.Error("Tags should not be nil after conversion")
	}
	if convertedRtdef.Definition == nil {
		t.Error("Definition should not be nil after conversion")
	}

	// 验证 Tags 内容
	if len(convertedRtdef.Tags.Frameworks) != 2 {
		t.Errorf("Tags.Frameworks should have 2 items, got %d", len(convertedRtdef.Tags.Frameworks))
	}
	if len(convertedRtdef.Tags.MachineType) != 1 {
		t.Errorf("Tags.MachineType should have 1 item, got %d", len(convertedRtdef.Tags.MachineType))
	}

	// 验证 Definition 内容
	if convertedRtdef.Definition.Image != "test-image:latest" {
		t.Errorf("Definition.Image should be 'test-image:latest', got %s", convertedRtdef.Definition.Image)
	}
	if convertedRtdef.Definition.Resources.Cpu != 4 {
		t.Errorf("Definition.Resources.Cpu should be 4, got %d", convertedRtdef.Definition.Resources.Cpu)
	}
}
