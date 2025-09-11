package runtime

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"
)

// MockCRAdapter implements CRAdapter interface for testing
type MockCRAdapter struct {
	mock.Mock
}

func (m *MockCRAdapter) BuildCR(templateBytes []byte, params map[string]any) (any, error) {
	args := m.Called(templateBytes, params)
	return args.Get(0), args.Error(1)
}

func (m *MockCRAdapter) GetResourceType() string {
	args := m.Called()
	return args.String(0)
}

func (m *MockCRAdapter) ValidateParams(params map[string]any) error {
	args := m.Called(params)
	return args.Error(0)
}

// Test structs for CR objects
type TestDeployment struct {
	APIVersion string         `json:"apiVersion"`
	Kind       string         `json:"kind"`
	Metadata   map[string]any `json:"metadata"`
	Spec       map[string]any `json:"spec"`
}

type TestJob struct {
	APIVersion string         `json:"apiVersion"`
	Kind       string         `json:"kind"`
	Metadata   map[string]any `json:"metadata"`
	Spec       map[string]any `json:"spec"`
}

// Concrete adapter implementations for testing
type InferenceAdapter struct {
	shouldFail bool
}

func NewInferenceAdapter() *InferenceAdapter {
	return &InferenceAdapter{}
}

func NewFailingInferenceAdapter() *InferenceAdapter {
	return &InferenceAdapter{shouldFail: true}
}

func (ia *InferenceAdapter) BuildCR(templateBytes []byte, params map[string]any) (any, error) {
	if ia.shouldFail {
		return nil, errors.New("inference adapter build failed")
	}

	_ = templateBytes

	return &TestDeployment{
		APIVersion: "apps/v1",
		Kind:       "Deployment",
		Metadata: map[string]any{
			"name": params["deployment_name"],
		},
		Spec: map[string]any{
			"replicas": params["replicas"],
		},
	}, nil
}

func (ia *InferenceAdapter) GetResourceType() string {
	return "inference"
}

func (ia *InferenceAdapter) ValidateParams(params map[string]any) error {
	if ia.shouldFail {
		return errors.New("inference params validation failed")
	}

	required := []string{"model_id", "serv_id", "project_id", "user_id"}
	for _, field := range required {
		if _, exists := params[field]; !exists {
			return errors.New("missing required field: " + field)
		}
	}
	return nil
}

type TrainingAdapter struct {
	shouldFail bool
}

func NewTrainingAdapter() *TrainingAdapter {
	return &TrainingAdapter{}
}

func NewFailingTrainingAdapter() *TrainingAdapter {
	return &TrainingAdapter{shouldFail: true}
}

func (ta *TrainingAdapter) BuildCR(templateBytes []byte, params map[string]any) (any, error) {
	if ta.shouldFail {
		return nil, errors.New("training adapter build failed")
	}

	_ = templateBytes

	return &TestJob{
		APIVersion: "batch/v1",
		Kind:       "Job",
		Metadata: map[string]any{
			"name": params["job_name"],
		},
		Spec: map[string]any{
			"parallelism": params["parallelism"],
		},
	}, nil
}

func (ta *TrainingAdapter) GetResourceType() string {
	return "training"
}

func (ta *TrainingAdapter) ValidateParams(params map[string]any) error {
	if ta.shouldFail {
		return errors.New("training params validation failed")
	}

	required := []string{"train_id", "project_id", "user_id"}
	for _, field := range required {
		if _, exists := params[field]; !exists {
			return errors.New("missing required field: " + field)
		}
	}
	return nil
}

// BuildCRFailureAdapter is a test adapter that only fails during BuildCR
type BuildCRFailureAdapter struct{}

func NewBuildCRFailureAdapter() *BuildCRFailureAdapter {
	return &BuildCRFailureAdapter{}
}

func (ba *BuildCRFailureAdapter) BuildCR(templateBytes []byte, params map[string]any) (any, error) {
	_, _ = templateBytes, params

	return nil, errors.New("build CR failed")
}

func (ba *BuildCRFailureAdapter) GetResourceType() string {
	return "buildcr-failure"
}

func (ba *BuildCRFailureAdapter) ValidateParams(params map[string]any) error {
	// Always pass validation
	required := []string{"model_id", "serv_id", "project_id", "user_id"}
	for _, field := range required {
		if _, exists := params[field]; !exists {
			return errors.New("missing required field: " + field)
		}
	}
	return nil
}

// Test suite for FactoryWithAdapter
type FactoryWithAdapterSuite struct {
	suite.Suite
	tempDir string
	factory *FactoryWithAdapter
}

func TestFactoryWithAdapter(t *testing.T) {
	suite.Run(t, new(FactoryWithAdapterSuite))
}

func (s *FactoryWithAdapterSuite) SetupSuite() {
	// Create temporary directory structure for testing
	var err error
	s.tempDir, err = os.MkdirTemp("", "adapter_test")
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
spec:
  replicas: {{.replicas | default 1}}
`

	trainingTemplate := `apiVersion: batch/v1
kind: Job
metadata:
  name: {{.job_name | default "default-training"}}
  labels:
    train.aibrix.ai/id: {{.train_id}}
spec:
  parallelism: {{.parallelism | default 1}}
`

	err = os.WriteFile(filepath.Join(s.tempDir, "dl-inference", "default.yaml"), []byte(inferenceTemplate), 0o644)
	s.Require().NoError(err)
	err = os.WriteFile(filepath.Join(s.tempDir, "dl-training", "default.yaml"), []byte(trainingTemplate), 0o644)
	s.Require().NoError(err)
}

func (s *FactoryWithAdapterSuite) TearDownSuite() {
	if s.tempDir != "" {
		os.RemoveAll(s.tempDir)
	}
}

func (s *FactoryWithAdapterSuite) SetupTest() {
	var err error
	s.factory, err = NewFactoryWithAdapter(s.tempDir)
	s.Require().NoError(err)
}

func (s *FactoryWithAdapterSuite) TestNewFactoryWithAdapter_Success() {
	factory, err := NewFactoryWithAdapter(s.tempDir)
	s.NoError(err)
	s.NotNil(factory)
	s.NotNil(factory.templateFactory)
	s.NotNil(factory.adapters)
	s.Empty(factory.adapters)
}

func (s *FactoryWithAdapterSuite) TestNewFactoryWithAdapter_InvalidPath() {
	_, err := NewFactoryWithAdapter("/non/existent/path")
	s.Error(err)
	s.Contains(err.Error(), "directory does not exist")
}

func (s *FactoryWithAdapterSuite) TestRegisterAdapter() {
	inferenceAdapter := NewInferenceAdapter()
	trainingAdapter := NewTrainingAdapter()

	// Register adapters
	s.factory.RegisterAdapter("inference", inferenceAdapter)
	s.factory.RegisterAdapter("training", trainingAdapter)

	// Verify adapters are registered
	s.Equal(inferenceAdapter, s.factory.adapters["inference"])
	s.Equal(trainingAdapter, s.factory.adapters["training"])
}

func (s *FactoryWithAdapterSuite) TestGenerateCR_InferenceSuccess() {
	// Register inference adapter
	s.factory.RegisterAdapter("inference", NewInferenceAdapter())

	params := map[string]any{
		"model_id":        "llama2-7b",
		"serv_id":         "serv-12345",
		"project_id":      "proj-67890",
		"user_id":         "user-abcde",
		"replicas":        int32(2),
		"deployment_name": "test-deployment",
	}

	cr, err := s.factory.GenerateCR("dl-inference/default", "inference", params)
	s.NoError(err)
	s.NotNil(cr)

	deployment, ok := cr.(*TestDeployment)
	s.True(ok)
	s.Equal("apps/v1", deployment.APIVersion)
	s.Equal("Deployment", deployment.Kind)
	s.Equal("test-deployment", deployment.Metadata["name"])
	s.Equal(int32(2), deployment.Spec["replicas"])
}

func (s *FactoryWithAdapterSuite) TestGenerateCR_TrainingSuccess() {
	// Register training adapter
	s.factory.RegisterAdapter("training", NewTrainingAdapter())

	params := map[string]any{
		"train_id":    "train-12345",
		"project_id":  "proj-67890",
		"user_id":     "user-abcde",
		"job_name":    "test-job",
		"parallelism": int32(4),
	}

	cr, err := s.factory.GenerateCR("dl-training/default", "training", params)
	s.NoError(err)
	s.NotNil(cr)

	job, ok := cr.(*TestJob)
	s.True(ok)
	s.Equal("batch/v1", job.APIVersion)
	s.Equal("Job", job.Kind)
	s.Equal("test-job", job.Metadata["name"])
	s.Equal(int32(4), job.Spec["parallelism"])
}

func (s *FactoryWithAdapterSuite) TestGenerateCR_NoAdapterRegistered() {
	params := map[string]any{
		"model_id": "llama2-7b",
	}

	_, err := s.factory.GenerateCR("dl-inference/default", "non-existent", params)
	s.Error(err)
	s.Contains(err.Error(), "no adapter registered for resource type: non-existent")
}

func (s *FactoryWithAdapterSuite) TestGenerateCR_ValidationFailure() {
	// Register adapter that will fail validation
	s.factory.RegisterAdapter("inference", NewFailingInferenceAdapter())

	params := map[string]any{
		"model_id": "llama2-7b",
		// Missing required fields
	}

	_, err := s.factory.GenerateCR("dl-inference/default", "inference", params)
	s.Error(err)
	s.Contains(err.Error(), "parameter validation failed")
}

func (s *FactoryWithAdapterSuite) TestGenerateCR_MissingRequiredParams() {
	// Register normal adapter
	s.factory.RegisterAdapter("inference", NewInferenceAdapter())

	params := map[string]any{
		"model_id": "llama2-7b",
		// Missing serv_id, project_id, user_id
	}

	_, err := s.factory.GenerateCR("dl-inference/default", "inference", params)
	s.Error(err)
	s.Contains(err.Error(), "parameter validation failed")
	s.Contains(err.Error(), "missing required field")
}

func (s *FactoryWithAdapterSuite) TestGenerateCR_TemplateNotFound() {
	s.factory.RegisterAdapter("inference", NewInferenceAdapter())

	params := map[string]any{
		"model_id":   "llama2-7b",
		"serv_id":    "serv-12345",
		"project_id": "proj-67890",
		"user_id":    "user-abcde",
	}

	_, err := s.factory.GenerateCR("non-existent/template", "inference", params)
	s.Error(err)
	s.Contains(err.Error(), "failed to render template")
}

func (s *FactoryWithAdapterSuite) TestGenerateCR_BuildCRFailure() {
	// Use the BuildCRFailureAdapter that only fails during BuildCR
	adapter := NewBuildCRFailureAdapter()
	s.factory.RegisterAdapter("inference", adapter)

	params := map[string]any{
		"model_id":   "llama2-7b",
		"serv_id":    "serv-12345",
		"project_id": "proj-67890",
		"user_id":    "user-abcde",
	}

	_, err := s.factory.GenerateCR("dl-inference/default", "inference", params)
	s.Error(err)
	s.Contains(err.Error(), "failed to build CR")
}

func (s *FactoryWithAdapterSuite) TestGetTemplateBytes() {
	params := map[string]any{
		"model_id":        "llama2-7b",
		"deployment_name": "test-deployment",
		"replicas":        int32(3),
	}

	bytes, err := s.factory.GetTemplateBytes("dl-inference/default", params)
	s.NoError(err)
	s.NotEmpty(bytes)

	content := string(bytes)
	s.Contains(content, "name: test-deployment")
	s.Contains(content, "model.aibrix.ai/name: llama2-7b")
	s.Contains(content, "replicas: 3")
}

func (s *FactoryWithAdapterSuite) TestGetTemplateBytes_TemplateNotFound() {
	params := map[string]any{"key": "value"}

	_, err := s.factory.GetTemplateBytes("non-existent", params)
	s.Error(err)
}

func (s *FactoryWithAdapterSuite) TestListTemplates() {
	templates := s.factory.ListTemplates()
	s.NotEmpty(templates)
	s.Contains(templates, "dl-inference/default")
	s.Contains(templates, "dl-training/default")
}

func (s *FactoryWithAdapterSuite) TestListAdapters() {
	// Initially no adapters
	adapters := s.factory.ListAdapters()
	s.Empty(adapters)

	// Register some adapters
	s.factory.RegisterAdapter("inference", NewInferenceAdapter())
	s.factory.RegisterAdapter("training", NewTrainingAdapter())

	adapters = s.factory.ListAdapters()
	s.Len(adapters, 2)
	s.Contains(adapters, "inference")
	s.Contains(adapters, "training")
}

func (s *FactoryWithAdapterSuite) TestMultipleAdaptersRegistration() {
	// Register multiple adapters
	inferenceAdapter := NewInferenceAdapter()
	trainingAdapter := NewTrainingAdapter()

	s.factory.RegisterAdapter("inference", inferenceAdapter)
	s.factory.RegisterAdapter("training", trainingAdapter)
	s.factory.RegisterAdapter("custom", NewInferenceAdapter()) // Same type, different name

	// Test that all adapters are registered
	adapters := s.factory.ListAdapters()
	s.Len(adapters, 3)
	s.Contains(adapters, "inference")
	s.Contains(adapters, "training")
	s.Contains(adapters, "custom")
}

func (s *FactoryWithAdapterSuite) TestAdapterOverride() {
	// Register initial adapter
	originalAdapter := NewInferenceAdapter()
	s.factory.RegisterAdapter("inference", originalAdapter)

	// Override with new adapter
	newAdapter := NewFailingInferenceAdapter()
	s.factory.RegisterAdapter("inference", newAdapter)

	// Verify the adapter was overridden
	s.Equal(newAdapter, s.factory.adapters["inference"])
	s.NotEqual(originalAdapter, s.factory.adapters["inference"])
}

// Test with mock adapter
func (s *FactoryWithAdapterSuite) TestGenerateCR_WithMock() {
	mockAdapter := new(MockCRAdapter)
	s.factory.RegisterAdapter("mock", mockAdapter)

	params := map[string]any{
		"test":            "value",
		"model_id":        "llama2-7b",
		"serv_id":         "serv-12345",
		"project_id":      "proj-67890",
		"user_id":         "user-abcde",
		"replicas":        int32(2),
		"deployment_name": "test-deployment",
	}

	expectedCR := &TestDeployment{
		APIVersion: "apps/v1",
		Kind:       "Deployment",
	}

	// Set up mock expectations
	mockAdapter.On("ValidateParams", params).Return(nil)
	mockAdapter.On("BuildCR", mock.AnythingOfType("[]uint8"), params).Return(expectedCR, nil)

	cr, err := s.factory.GenerateCR("dl-inference/default", "mock", params)
	s.NoError(err)
	s.Equal(expectedCR, cr)

	// Verify all expectations were met
	mockAdapter.AssertExpectations(s.T())
}

func (s *FactoryWithAdapterSuite) TestGenerateCR_MockValidationFailure() {
	mockAdapter := new(MockCRAdapter)
	s.factory.RegisterAdapter("mock", mockAdapter)

	params := map[string]any{
		"test": "value",
	}

	// Set up mock to return validation error
	mockAdapter.On("ValidateParams", params).Return(errors.New("mock validation error"))

	_, err := s.factory.GenerateCR("dl-inference/default", "mock", params)
	s.Error(err)
	s.Contains(err.Error(), "parameter validation failed")
	s.Contains(err.Error(), "mock validation error")

	mockAdapter.AssertExpectations(s.T())
}

func TestNewFactoryWithAdapter_EmptyDirectory(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "empty_adapter_test")
	require.NoError(t, err)
	defer os.RemoveAll(tempDir)

	factory, err := NewFactoryWithAdapter(tempDir)
	assert.NoError(t, err)
	assert.NotNil(t, factory)
	assert.Empty(t, factory.ListTemplates())
	assert.Empty(t, factory.ListAdapters())
}

func TestInferenceAdapter_ResourceType(t *testing.T) {
	adapter := NewInferenceAdapter()
	assert.Equal(t, "inference", adapter.GetResourceType())
}

func TestTrainingAdapter_ResourceType(t *testing.T) {
	adapter := NewTrainingAdapter()
	assert.Equal(t, "training", adapter.GetResourceType())
}
