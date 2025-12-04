package env

import (
	"os"
	"testing"
)

func TestGetServiceToken(t *testing.T) {
	// 清理环境变量
	os.Unsetenv("SERVICE_TOKEN")
	os.Unsetenv("PLATFORM_SERVICE_TOKEN")

	// 测试没有环境变量时返回空字符串
	token := GetServiceToken()
	if token != "" {
		t.Errorf("Expected empty string, got %s", token)
	}

	// 测试从 SERVICE_TOKEN 获取
	os.Setenv("SERVICE_TOKEN", "test-token-1")
	token = GetServiceToken()
	if token != "test-token-1" {
		t.Errorf("Expected 'test-token-1', got %s", token)
	}

	// 测试从 PLATFORM_SERVICE_TOKEN 获取（当 SERVICE_TOKEN 不存在时）
	os.Unsetenv("SERVICE_TOKEN")
	os.Setenv("PLATFORM_SERVICE_TOKEN", "test-token-2")
	token = GetServiceToken()
	if token != "test-token-2" {
		t.Errorf("Expected 'test-token-2', got %s", token)
	}

	// 清理
	os.Unsetenv("SERVICE_TOKEN")
	os.Unsetenv("PLATFORM_SERVICE_TOKEN")
}

func TestGetServiceTokenWithPrefix(t *testing.T) {
	// 清理环境变量
	os.Unsetenv("SERVICE_TOKEN")
	os.Unsetenv("PLATFORM_SERVICE_TOKEN")

	// 测试没有环境变量时返回空字符串
	token := GetServiceTokenWithPrefix()
	if token != "" {
		t.Errorf("Expected empty string, got %s", token)
	}

	// 测试自动添加Bearer前缀
	os.Setenv("SERVICE_TOKEN", "test-token")
	token = GetServiceTokenWithPrefix()
	expected := "Bearer test-token"
	if token != expected {
		t.Errorf("Expected '%s', got %s", expected, token)
	}

	// 测试已有Basic前缀的情况
	os.Setenv("SERVICE_TOKEN", "Basic existing-token")
	token = GetServiceTokenWithPrefix()
	expected = "Basic existing-token"
	if token != expected {
		t.Errorf("Expected '%s', got %s", expected, token)
	}

	// 测试已有Bearer前缀的情况
	os.Setenv("SERVICE_TOKEN", "Bearer existing-token")
	token = GetServiceTokenWithPrefix()
	expected = "Bearer existing-token"
	if token != expected {
		t.Errorf("Expected '%s', got %s", expected, token)
	}

	// 清理
	os.Unsetenv("SERVICE_TOKEN")
	os.Unsetenv("PLATFORM_SERVICE_TOKEN")
}

func TestGetEnvOrDefault(t *testing.T) {
	// 清理环境变量
	os.Unsetenv("TEST_VAR")

	// 测试不存在的环境变量返回默认值
	value := GetEnvOrDefault("TEST_VAR", "default-value")
	if value != "default-value" {
		t.Errorf("Expected 'default-value', got %s", value)
	}

	// 测试存在的环境变量返回实际值
	os.Setenv("TEST_VAR", "actual-value")
	value = GetEnvOrDefault("TEST_VAR", "default-value")
	if value != "actual-value" {
		t.Errorf("Expected 'actual-value', got %s", value)
	}

	// 清理
	os.Unsetenv("TEST_VAR")
}

func TestGetEnv(t *testing.T) {
	// 清理环境变量
	os.Unsetenv("TEST_VAR")

	// 测试不存在的环境变量返回空字符串
	value := GetEnv("TEST_VAR")
	if value != "" {
		t.Errorf("Expected empty string, got %s", value)
	}

	// 测试存在的环境变量返回实际值
	os.Setenv("TEST_VAR", "actual-value")
	value = GetEnv("TEST_VAR")
	if value != "actual-value" {
		t.Errorf("Expected 'actual-value', got %s", value)
	}

	// 清理
	os.Unsetenv("TEST_VAR")
}

func TestGetEnvRequired(t *testing.T) {
	// 清理环境变量
	os.Unsetenv("REQUIRED_VAR")

	// 测试不存在的环境变量会panic
	defer func() {
		if r := recover(); r == nil {
			t.Errorf("Expected panic for missing required environment variable")
		}
	}()

	GetEnvRequired("REQUIRED_VAR")
}

func TestGetServiceTokenPriority(t *testing.T) {
	// 清理环境变量
	os.Unsetenv("SERVICE_TOKEN")
	os.Unsetenv("PLATFORM_SERVICE_TOKEN")

	// 测试SERVICE_TOKEN优先级高于PLATFORM_SERVICE_TOKEN
	os.Setenv("PLATFORM_SERVICE_TOKEN", "platform-token")
	os.Setenv("SERVICE_TOKEN", "service-token")

	token := GetServiceToken()
	if token != "service-token" {
		t.Errorf("Expected 'service-token', got %s", token)
	}

	// 清理
	os.Unsetenv("SERVICE_TOKEN")
	os.Unsetenv("PLATFORM_SERVICE_TOKEN")
}

func TestGetServiceTokenWithPrefixCaseInsensitive(t *testing.T) {
	// 清理环境变量
	os.Unsetenv("SERVICE_TOKEN")

	// 测试大小写不敏感的Bearer前缀检测
	testCases := []struct {
		input    string
		expected string
	}{
		{"bearer token", "bearer token"},      // 已经有bearer前缀，直接返回
		{"BEARER token", "BEARER token"},      // 已经有BASIC前缀，直接返回
		{"Bearer token", "Bearer token"},      // 已经有Bearer前缀，直接返回
		{"BeAreR token", "BeAreR token"},      // 已经有BeAreR前缀，直接返回
		{"token", "Bearer token"},             // 没有bearer前缀，添加Bearer前缀
		{"other token", "Bearer other token"}, // 没有bearer前缀，添加Bearer前缀
	}

	for _, tc := range testCases {
		os.Setenv("SERVICE_TOKEN", tc.input)
		token := GetServiceTokenWithPrefix()
		if token != tc.expected {
			t.Errorf("For input '%s', expected '%s', got '%s'", tc.input, tc.expected, token)
		}
	}

	// 清理
	os.Unsetenv("SERVICE_TOKEN")
}

func TestGetServiceTokenWithPrefixEmptyToken(t *testing.T) {
	// 清理环境变量
	os.Unsetenv("SERVICE_TOKEN")
	os.Unsetenv("PLATFORM_SERVICE_TOKEN")

	// 测试空token的情况
	token := GetServiceTokenWithPrefix()
	if token != "" {
		t.Errorf("Expected empty string for missing token, got %s", token)
	}

	// 测试空字符串token
	os.Setenv("SERVICE_TOKEN", "")
	token = GetServiceTokenWithPrefix()
	if token != "" {
		t.Errorf("Expected empty string for empty token, got %s", token)
	}

	// 清理
	os.Unsetenv("SERVICE_TOKEN")
	os.Unsetenv("PLATFORM_SERVICE_TOKEN")
}
