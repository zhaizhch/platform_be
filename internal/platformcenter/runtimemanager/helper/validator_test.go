package helper

import (
	"testing"

	pb "gitlab.bjuci.io/platform-be/proto/platform/v1/platformcenter/runtimemanager"
)

func TestValidateDisplayName(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		wantErr bool
	}{
		{
			name:    "valid display name",
			input:   "test-runtime",
			wantErr: false,
		},
		{
			name:    "valid display name with Chinese",
			input:   "测试运行时",
			wantErr: false,
		},
		{
			name:    "valid display name with underscore",
			input:   "test_runtime",
			wantErr: false,
		},
		{
			name:    "valid display name with dot",
			input:   "test.runtime",
			wantErr: false,
		},
		{
			name:    "empty display name",
			input:   "",
			wantErr: true,
		},
		{
			name:    "display name too long",
			input:   string(make([]byte, 256)),
			wantErr: true,
		},
		{
			name:    "invalid characters",
			input:   "test@runtime",
			wantErr: true,
		},
		{
			name:    "invalid characters with space",
			input:   "test runtime",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateDisplayName(tt.input)
			if (err != nil) != tt.wantErr {
				t.Errorf("validateDisplayName() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestValidateKeyValue(t *testing.T) {
	tests := []struct {
		name    string
		key     string
		value   interface{}
		wantErr bool
	}{
		{
			name:    "valid key value",
			key:     "test-key",
			value:   "test-value",
			wantErr: false,
		},
		{
			name:    "valid key with underscore",
			key:     "test_key",
			value:   "test-value",
			wantErr: false,
		},
		{
			name:    "valid key with dot",
			key:     "test.key",
			value:   "test-value",
			wantErr: false,
		},
		{
			name:    "invalid key starting with dash",
			key:     "-test-key",
			value:   "test-value",
			wantErr: true,
		},
		{
			name:    "invalid key with special chars",
			key:     "test@key",
			value:   "test-value",
			wantErr: true,
		},
		{
			name:    "nil value",
			key:     "test-key",
			value:   nil,
			wantErr: true,
		},
		{
			name:    "empty key",
			key:     "",
			value:   "test-value",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateKeyValue(tt.key, tt.value)
			if (err != nil) != tt.wantErr {
				t.Errorf("validateKeyValue() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestValidateLabel(t *testing.T) {
	tests := []struct {
		name    string
		label   string
		value   string
		wantErr bool
	}{
		{
			name:    "valid label value",
			label:   "app",
			value:   "test-app",
			wantErr: false,
		},
		{
			name:    "valid label with dot",
			label:   "version",
			value:   "v1.0.0",
			wantErr: false,
		},
		{
			name:    "valid label with underscore",
			label:   "environment",
			value:   "prod_env",
			wantErr: false,
		},
		{
			name:    "empty value",
			label:   "app",
			value:   "",
			wantErr: false,
		},
		{
			name:    "single character",
			label:   "app",
			value:   "a",
			wantErr: false,
		},
		{
			name:    "valid value starting with alphanumeric",
			label:   "app",
			value:   "test-app",
			wantErr: false,
		},
		{
			name:    "valid value ending with alphanumeric",
			label:   "app",
			value:   "test-app",
			wantErr: false,
		},
		{
			name:    "invalid value starting with dash",
			label:   "app",
			value:   "-test-app",
			wantErr: true,
		},
		{
			name:    "invalid value ending with dash",
			label:   "app",
			value:   "test-app-",
			wantErr: true,
		},
		{
			name:    "invalid value with special chars",
			label:   "app",
			value:   "test@app",
			wantErr: true,
		},
		{
			name:    "label value too long",
			label:   "app",
			value:   string(make([]byte, 64)), // 64 characters, exceeds 63 limit
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateLabel(tt.label, tt.value)
			if (err != nil) != tt.wantErr {
				t.Errorf("validateLabel() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestValidateRuntimeDefinition(t *testing.T) {
	tests := []struct {
		name    string
		rt      *pb.RuntimeDefinition
		wantErr bool
	}{
		{
			name:    "nil runtime definition",
			rt:      nil,
			wantErr: true,
		},
		{
			name: "nil definition",
			rt: &pb.RuntimeDefinition{
				DisplayName: "test",
				Definition:  nil,
			},
			wantErr: true,
		},
		{
			name: "invalid display name",
			rt: &pb.RuntimeDefinition{
				DisplayName: "",
				Definition:  &pb.RuntimeSpec{},
			},
			wantErr: true,
		},
		{
			name: "complete runtime definition from JSON",
			rt: &pb.RuntimeDefinition{
				Name:        "rt25.1-py3.12-cuda",
				DisplayName: "dl-training_rt25.1-py3.12-cuda",
				Description: "AI运行时25.1, 提供Python 3.12和CUDA12.4环境上的各种常用的机器/深度学习库和框架",
				RuntimeType: "dl-training",
				Author:      "UCI",
				Builtin:     true,
				Deprecated:  false,
				Tags: &pb.RuntimeTags{
					Frameworks: []string{
						"pytorch",
					},
					MachineType: []string{
						"x86_64",
					},
					GpuTypes: []string{
						"nvidia",
						"NV-H100",
						"NV-H800",
					},
				},
				Definition: &pb.RuntimeSpec{
					Image:        "hub.bjuci.io/ai-platform/aipilot-runtime-dl-rt25.1-py3.12:1.6.0-amd64",
					Launcher:     "/opt/uci/ai-platform/launcher/dlrun.sh",
					CondaHome:    "/opt/conda",
					CondaEnvname: "dlpy3",
					Envs:         map[string]string{},
					Labels:       map[string]string{},
					Annotations:  map[string]string{},
					Resources: &pb.RuntimeResources{
						Cpu:    1,
						Gpu:    1,
						Memory: 4096,
					},
				},
			},
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateRuntimeDefinition(tt.rt)
			if (err != nil) != tt.wantErr {
				t.Errorf("ValidateRuntimeDefinition() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}
