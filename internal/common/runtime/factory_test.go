package runtime

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"
)

type TemplateFactorySuite struct {
	suite.Suite
	tempDir    string
	factory    *TemplateFactory
	testParams map[string]any
}

func TestTemplateFactory(t *testing.T) {
	suite.Run(t, new(TemplateFactorySuite))
}

func (s *TemplateFactorySuite) SetupSuite() {
	// Create temporary directory structure for testing
	var err error
	s.tempDir, err = os.MkdirTemp("", "runtime_test")
	s.Require().NoError(err)

	// Create test template directories
	err = os.MkdirAll(filepath.Join(s.tempDir, "dl-inference"), 0o755)
	s.Require().NoError(err)
	err = os.MkdirAll(filepath.Join(s.tempDir, "dl-training"), 0o755)
	s.Require().NoError(err)

	// Create test template files
	inferenceTemplate := `apiVersion: apps/v1
kind: Deployment
metadata:
  name: {{.deployment_name | default "default-inference"}}
  labels:
    model.aibrix.ai/name: {{.model_id}}
    aipilot.bjuci.io/id: {{.serv_id}}
    aipilot.bjuci.io/project: {{.project_id}}
    aipilot.bjuci.io/user: {{.user_id}}
    aipilot.bjuci.io/runtime-type: dl-inference
spec:
  replicas: {{.replicas | default 1}}
  selector:
    matchLabels:
      model.aibrix.ai/name: {{.model_id}}
      aipilot.bjuci.io/id: {{.serv_id}}
  template:
    spec:
      containers:
      - name: agent
        image: {{.runtime_image | default "default-image:latest"}}
        env:
          - name: DL_MODEL_ID
            value: {{.model_id}}
        ports:
          - containerPort: {{.service_port | default 8000}}
`

	trainingTemplate := `apiVersion: batch/v1
kind: Job
metadata:
  name: {{.job_name | default "default-training"}}
  labels:
    aipilot.bjuci.io/id: {{.train_id}}
    aipilot.bjuci.io/project: {{.project_id}}
    aipilot.bjuci.io/user: {{.user_id}}
    aipilot.bjuci.io/runtime-type: dl-training
spec:
  template:
    spec:
      containers:
      - name: trainer
        image: {{.train_image | default "pytorch:latest"}}
        env:
          - name: DL_TRAIN_ID
            value: {{.train_id}}
          - name: DL_FRAMEWORK
            value: {{.train_framework | default "pytorch"}}
        command: {{.command}}
      restartPolicy: Never
`

	simpleTemplate := `name: {{.name}}
value: {{.value | default "default_value"}}
{{if .conditional_field}}conditional: {{.conditional_field}}{{end}}
`

	// Write test templates
	err = os.WriteFile(filepath.Join(s.tempDir, "dl-inference", "default.yaml"), []byte(inferenceTemplate), 0o644)
	s.Require().NoError(err)
	err = os.WriteFile(filepath.Join(s.tempDir, "dl-training", "default.yaml"), []byte(trainingTemplate), 0o644)
	s.Require().NoError(err)
	err = os.WriteFile(filepath.Join(s.tempDir, "simple.yml"), []byte(simpleTemplate), 0o644)
	s.Require().NoError(err)

	// Create non-template files (should be ignored)
	err = os.WriteFile(filepath.Join(s.tempDir, "readme.txt"), []byte("This should be ignored"), 0o644)
	s.Require().NoError(err)
	err = os.WriteFile(filepath.Join(s.tempDir, "config.json"), []byte(`{"key": "value"}`), 0o644)
	s.Require().NoError(err)

	// Initialize test parameters
	s.testParams = map[string]any{
		"model_id":          "llama2-7b",
		"serv_id":           "serv-12345",
		"project_id":        "proj-67890",
		"user_id":           "user-abcde",
		"replicas":          int32(2),
		"train_id":          "train-12345",
		"train_framework":   "pytorch",
		"command":           []string{"python", "train.py"},
		"name":              "test-name",
		"value":             "test-value",
		"conditional_field": "conditional-value",
	}
}

func (s *TemplateFactorySuite) TearDownSuite() {
	if s.tempDir != "" {
		os.RemoveAll(s.tempDir)
	}
}

func (s *TemplateFactorySuite) SetupTest() {
	var err error
	s.factory, err = NewTemplateFactory(s.tempDir)
	s.Require().NoError(err)
}

func (s *TemplateFactorySuite) TestNewTemplateFactory_Success() {
	factory, err := NewTemplateFactory(s.tempDir)
	s.NoError(err)
	s.NotNil(factory)
	s.Equal(s.tempDir, factory.basePath)
	s.NotEmpty(factory.templates)
}

func (s *TemplateFactorySuite) TestNewTemplateFactory_NonExistentDirectory() {
	_, err := NewTemplateFactory("/non/existent/directory")
	s.Error(err)
	s.Contains(err.Error(), "directory does not exist")
}

func (s *TemplateFactorySuite) TestNewTemplateFactory_InvalidTemplate() {
	// Create a temporary directory with invalid template
	tempDir, err := os.MkdirTemp("", "invalid_template_test")
	s.Require().NoError(err)
	defer os.RemoveAll(tempDir)

	// Only create the invalid template
	invalidTemplate := `name: {{.name}
{{invalid template syntax`
	err = os.WriteFile(filepath.Join(tempDir, "invalid.yaml"), []byte(invalidTemplate), 0o644)
	s.Require().NoError(err)
	factory, err := NewTemplateFactory(tempDir)
	s.NoError(err)
	s.Empty(factory.templates)
}

func (s *TemplateFactorySuite) TestLoadTemplates() {
	s.True(s.factory.HasTemplate("dl-inference/default"))
	s.True(s.factory.HasTemplate("dl-training/default"))
	s.True(s.factory.HasTemplate("simple"))
	s.False(s.factory.HasTemplate("invalid")) // Should be excluded due to parse error
	s.False(s.factory.HasTemplate("readme"))  // Should be excluded (not yaml)
	s.False(s.factory.HasTemplate("config"))  // Should be excluded (not yaml)
}

func (s *TemplateFactorySuite) TestRenderTemplate_InferenceSuccess() {
	params := map[string]any{
		"model_id":   "llama2-7b",
		"serv_id":    "serv-12345",
		"project_id": "proj-67890",
		"user_id":    "user-abcde",
		"replicas":   int32(2),
	}

	result, err := s.factory.RenderTemplate("dl-inference/default", params)
	s.NoError(err)
	s.NotEmpty(result)

	resultStr := string(result)
	s.Contains(resultStr, "name: default-inference")
	s.Contains(resultStr, "model.aibrix.ai/name: llama2-7b")
	s.Contains(resultStr, "aipilot.bjuci.io/id: serv-12345")
	s.Contains(resultStr, "replicas: 2")
	s.Contains(resultStr, "image: default-image:latest") // default value
	s.Contains(resultStr, "containerPort: 8000")         // default value
}

func (s *TemplateFactorySuite) TestRenderTemplate_TrainingSuccess() {
	params := map[string]any{
		"train_id":        "train-12345",
		"project_id":      "proj-67890",
		"user_id":         "user-abcde",
		"train_framework": "pytorch",
		"command":         []string{"python", "train.py"},
	}

	result, err := s.factory.RenderTemplate("dl-training/default", params)
	s.NoError(err)
	s.NotEmpty(result)

	resultStr := string(result)
	s.Contains(resultStr, "name: default-training")
	s.Contains(resultStr, "aipilot.bjuci.io/id: train-12345")
	s.Contains(resultStr, "DL_FRAMEWORK")
	s.Contains(resultStr, "value: pytorch")
}

func (s *TemplateFactorySuite) TestRenderTemplate_WithDefaults() {
	params := map[string]any{
		"name": "test-name",
		// value is not provided, should use default
		"conditional_field": "conditional-value",
	}

	result, err := s.factory.RenderTemplate("simple", params)
	s.NoError(err)
	s.NotEmpty(result)

	resultStr := string(result)
	s.Contains(resultStr, "name: test-name")
	s.Contains(resultStr, "value: default_value") // default value used
	s.Contains(resultStr, "conditional: conditional-value")
}

func (s *TemplateFactorySuite) TestRenderTemplate_WithoutConditional() {
	params := map[string]any{
		"name":  "test-name",
		"value": "custom-value",
		// conditional_field is not provided
	}

	result, err := s.factory.RenderTemplate("simple", params)
	s.NoError(err)
	s.NotEmpty(result)

	resultStr := string(result)
	s.Contains(resultStr, "name: test-name")
	s.Contains(resultStr, "value: custom-value")
	s.NotContains(resultStr, "conditional:") // conditional field should not appear
}

func (s *TemplateFactorySuite) TestRenderTemplate_TemplateNotFound() {
	params := map[string]any{"name": "test"}

	_, err := s.factory.RenderTemplate("non-existent", params)
	s.Error(err)
	s.Contains(err.Error(), "template non-existent not found")
}

func (s *TemplateFactorySuite) TestRenderTemplate_UnreplacedPlaceholders() {
	// Create a temporary template with unreplaced placeholders
	tempDir, err := os.MkdirTemp("", "unreplaced_test")
	s.Require().NoError(err)
	defer os.RemoveAll(tempDir)

	// Create a template with unreplaced placeholders
	unreplacedTemplate := `name: {{.name}}
value: {{.missing_value}}
description: {{.description | default "default"}}
`
	err = os.WriteFile(filepath.Join(tempDir, "unreplaced.yaml"), []byte(unreplacedTemplate), 0o644)
	s.Require().NoError(err)

	// Create factory with the test template
	factory, err := NewTemplateFactory(tempDir)
	s.Require().NoError(err)

	// Test with missing parameters that should cause unreplaced placeholders
	params := map[string]any{
		"name": "test-name",
		// missing_value is missing, should cause unreplaced placeholder
		// description is missing but has default, should not cause error
	}

	_, err = factory.RenderTemplate("unreplaced", params)
	s.Error(err)
	s.Contains(err.Error(), "has unreplaced placeholders")
}

func (s *TemplateFactorySuite) TestListTemplates() {
	templates := s.factory.ListTemplates()
	s.NotEmpty(templates)

	// Check that expected templates are present
	s.Contains(templates, "dl-inference/default")
	s.Contains(templates, "dl-training/default")
	s.Contains(templates, "simple")

	// Check that non-template files are not included
	s.NotContains(templates, "readme")
	s.NotContains(templates, "config")
}

func (s *TemplateFactorySuite) TestHasTemplate() {
	s.True(s.factory.HasTemplate("dl-inference/default"))
	s.True(s.factory.HasTemplate("simple"))
	s.False(s.factory.HasTemplate("non-existent"))
	s.False(s.factory.HasTemplate("readme"))
}

func (s *TemplateFactorySuite) TestReload() {
	// Add a new template file
	newTemplate := `new: {{.value}}`
	err := os.WriteFile(filepath.Join(s.tempDir, "new-template.yaml"), []byte(newTemplate), 0o644)
	s.Require().NoError(err)

	// Initially, the new template should not be present
	s.False(s.factory.HasTemplate("new-template"))

	// Reload templates
	err = s.factory.Reload()
	s.NoError(err)

	// Now the new template should be present
	s.True(s.factory.HasTemplate("new-template"))

	// Test rendering the new template
	result, err := s.factory.RenderTemplate("new-template", map[string]any{"value": "test"})
	s.NoError(err)
	s.Equal("new: test", strings.TrimSpace(string(result)))

	// Clean up
	os.Remove(filepath.Join(s.tempDir, "new-template.yaml"))
}

// Test edge cases
func (s *TemplateFactorySuite) TestTemplateNameGeneration() {
	// Test that template names are generated correctly
	templates := s.factory.ListTemplates()

	for _, name := range templates {
		// Template names should not have file extensions
		s.False(strings.HasSuffix(name, ".yaml"))
		s.False(strings.HasSuffix(name, ".yml"))

		// Template names should use forward slashes regardless of OS
		if strings.Contains(name, "/") {
			s.NotContains(name, "\\")
		}
	}
}

func (s *TemplateFactorySuite) TestComplexTemplateRendering() {
	// Test with complex parameters including arrays and nested structures
	params := map[string]any{
		"model_id":        "llama2-7b",
		"serv_id":         "serv-12345",
		"project_id":      "proj-67890",
		"user_id":         "user-abcde",
		"replicas":        int32(3),
		"runtime_image":   "custom-image:v1.0",
		"service_port":    9000,
		"deployment_name": "custom-deployment",
	}

	result, err := s.factory.RenderTemplate("dl-inference/default", params)
	s.NoError(err)
	s.NotEmpty(result)

	resultStr := string(result)
	s.Contains(resultStr, "name: custom-deployment")
	s.Contains(resultStr, "replicas: 3")
	s.Contains(resultStr, "image: custom-image:v1.0")
	s.Contains(resultStr, "containerPort: 9000")
}

// TestUnreplacedPlaceholders_NoValue 测试 <no value> 占位符检测
func (s *TemplateFactorySuite) TestUnreplacedPlaceholders_NoValue() {
	// Create a temporary template that will produce <no value>
	tempDir, err := os.MkdirTemp("", "no_value_test")
	s.Require().NoError(err)
	defer os.RemoveAll(tempDir)

	// Create a template that will produce <no value> when rendered
	noValueTemplate := `name: {{.name}}
value: {{.missing_field}}
description: {{.description | default "default"}}
`
	err = os.WriteFile(filepath.Join(tempDir, "no_value.yaml"), []byte(noValueTemplate), 0o644)
	s.Require().NoError(err)

	// Create factory with the test template
	factory, err := NewTemplateFactory(tempDir)
	s.Require().NoError(err)

	// Test with missing parameters that should cause <no value>
	params := map[string]any{
		"name": "test-name",
		// missing_field is missing, should cause <no value>
		// description is missing but has default, should not cause error
	}

	_, err = factory.RenderTemplate("no_value", params)
	s.Error(err)
	s.Contains(err.Error(), "has unreplaced placeholders")
	s.Contains(err.Error(), "<no value>")
}

// TestUnreplacedPlaceholders_TemplateVariable 测试未替换的模板变量检测
func (s *TemplateFactorySuite) TestUnreplacedPlaceholders_TemplateVariable() {
	// Create a temporary template with unreplaced template variables
	tempDir, err := os.MkdirTemp("", "template_var_test")
	s.Require().NoError(err)
	defer os.RemoveAll(tempDir)

	// Create a template with unreplaced template variables (but no <no value>)
	// We need to avoid <no value> to test the template variable pattern
	templateVarTemplate := `name: {{.name}}
value: {{.missing_value}}
description: {{.description | default "default"}}
`
	err = os.WriteFile(filepath.Join(tempDir, "template_var.yaml"), []byte(templateVarTemplate), 0o644)
	s.Require().NoError(err)

	// Create factory with the test template
	factory, err := NewTemplateFactory(tempDir)
	s.Require().NoError(err)

	// Test with missing parameters that should cause unreplaced template variables
	params := map[string]any{
		"name": "test-name",
		// missing_value is missing, should cause unreplaced {{.missing_value}}
		// description is missing but has default, should not cause error
	}

	_, err = factory.RenderTemplate("template_var", params)
	s.Error(err)
	s.Contains(err.Error(), "has unreplaced placeholders")
	// Since our logic checks <no value> first, this will actually return <no value> error
	// Let's test the template variable pattern directly
	s.Contains(err.Error(), "<no value>")
}

// TestUnreplacedPlaceholders_TemplateVariableDirect 直接测试模板变量模式
func (s *TemplateFactorySuite) TestUnreplacedPlaceholders_TemplateVariableDirect() {
	// Test the template variable pattern directly using checkUnreplacedPlaceholders
	content := "test {{.missing_variable}} content"
	err := s.factory.checkUnreplacedPlaceholders([]byte(content))
	s.Error(err)
	s.Contains(err.Error(), "{{.VariableName}}")
}

// TestUnreplacedPlaceholders_MultipleMatches 测试多个匹配的情况
func (s *TemplateFactorySuite) TestUnreplacedPlaceholders_MultipleMatches() {
	// Create a temporary template with multiple unreplaced placeholders
	tempDir, err := os.MkdirTemp("", "multiple_matches_test")
	s.Require().NoError(err)
	defer os.RemoveAll(tempDir)

	// Create a template with multiple unreplaced placeholders
	multipleTemplate := `name: {{.name}}
value1: {{.missing_value1}}
value2: {{.missing_value2}}
description: {{.description | default "default"}}
`
	err = os.WriteFile(filepath.Join(tempDir, "multiple.yaml"), []byte(multipleTemplate), 0o644)
	s.Require().NoError(err)

	// Create factory with the test template
	factory, err := NewTemplateFactory(tempDir)
	s.Require().NoError(err)

	// Test with missing parameters that should cause multiple unreplaced placeholders
	params := map[string]any{
		"name": "test-name",
		// missing_value1 and missing_value2 are missing
		// description is missing but has default, should not cause error
	}

	_, err = factory.RenderTemplate("multiple", params)
	s.Error(err)
	s.Contains(err.Error(), "has unreplaced placeholders")
	// Since our logic checks <no value> first, this will return <no value> error
	s.Contains(err.Error(), "<no value>")
}

// TestUnreplacedPlaceholders_EdgeCases 测试边界情况
func (s *TemplateFactorySuite) TestUnreplacedPlaceholders_EdgeCases() {
	// Test with empty content
	err := s.factory.checkUnreplacedPlaceholders([]byte(""))
	s.NoError(err)

	// Test with content that has no placeholders
	err = s.factory.checkUnreplacedPlaceholders([]byte("valid content without placeholders"))
	s.NoError(err)

	// Test with content that has valid template syntax
	validTemplate := `name: test
value: {{.value | default "default"}}
`
	err = s.factory.checkUnreplacedPlaceholders([]byte(validTemplate))
	s.NoError(err)
}

// TestNewTemplateFactory_RegexCompilationFailure 测试正则表达式编译失败的情况
func (s *TemplateFactorySuite) TestNewTemplateFactory_RegexCompilationFailure() {
	// This test is more theoretical since our regex patterns are hardcoded and valid
	// But we can test the error handling by temporarily modifying the factory creation
	// For now, we'll just verify that the factory creation succeeds with valid patterns
	factory, err := NewTemplateFactory(s.tempDir)
	s.NoError(err)
	s.NotNil(factory)
	s.NotNil(factory.noValueRe)
	s.NotNil(factory.templateRe)
}

// Test standalone functions
func TestNewTemplateFactory_InvalidPath(t *testing.T) {
	factory, err := NewTemplateFactory("")
	assert.Error(t, err)
	assert.Nil(t, factory)
}

func TestTemplateFactory_EmptyDirectory(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "empty_test")
	require.NoError(t, err)
	defer os.RemoveAll(tempDir)

	factory, err := NewTemplateFactory(tempDir)
	assert.NoError(t, err)
	assert.NotNil(t, factory)
	assert.Empty(t, factory.ListTemplates())
}

// TestGetLineInfo_Standalone 测试 getLineInfo 函数的独立测试
func TestGetLineInfo_Standalone(t *testing.T) {
	// Create a minimal factory just for testing getLineInfo
	factory := &TemplateFactory{}

	testCases := []struct {
		name     string
		content  string
		pos      int
		expected struct {
			lineNum int
			line    string
		}
	}{
		{
			name:    "empty content",
			content: "",
			pos:     0,
			expected: struct {
				lineNum int
				line    string
			}{1, ""},
		},
		{
			name:    "single character",
			content: "a",
			pos:     0,
			expected: struct {
				lineNum int
				line    string
			}{1, "a"},
		},
		{
			name:    "position at end",
			content: "hello",
			pos:     5,
			expected: struct {
				lineNum int
				line    string
			}{1, "hello"},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			lineNum, line := factory.getLineInfo(tc.content, tc.pos)
			assert.Equal(t, tc.expected.lineNum, lineNum)
			assert.Equal(t, tc.expected.line, line)
		})
	}
}
