package workerclient

import (
	"testing"
)

func TestParseWorkerError(t *testing.T) {
	tests := []struct {
		name         string
		statusCode   int
		body         []byte
		wantContains string
	}{
		{
			name:       "valid error with message and error_code",
			statusCode: 404,
			body: []byte(`{
				"detail": {
					"message": "Directory not found: /path/to/dir",
					"error_code": "FILE_NOT_FOUND"
				}
			}`),
			wantContains: "Directory not found: /path/to/dir",
		},
		{
			name:       "valid error with only message",
			statusCode: 500,
			body: []byte(`{
				"detail": {
					"message": "Internal server error"
				}
			}`),
			wantContains: "Internal server error",
		},
		{
			name:         "invalid JSON - fallback to original format",
			statusCode:   404,
			body:         []byte(`invalid json`),
			wantContains: "request failed with status 404",
		},
		{
			name:         "empty detail - fallback to original format",
			statusCode:   403,
			body:         []byte(`{"detail": {}}`),
			wantContains: "request failed with status 403",
		},
		{
			name:       "error with error_code should include it",
			statusCode: 404,
			body: []byte(`{
				"detail": {
					"message": "Directory not found: /sharefs-root/development/test/path",
					"error_code": "FILE_NOT_FOUND"
				}
			}`),
			wantContains: "error_code: FILE_NOT_FOUND",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := parseWorkerError(tt.statusCode, tt.body)
			if err == nil {
				t.Errorf("parseWorkerError() expected error, got nil")
				return
			}

			errMsg := err.Error()
			if !contains(errMsg, tt.wantContains) {
				t.Errorf("parseWorkerError() error message = %v, want to contain %v", errMsg, tt.wantContains)
			}
		})
	}
}

// Helper function to check if a string contains a substring
func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || substr == "" ||
		(s != "" && substr != "" && containsHelper(s, substr)))
}

func containsHelper(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}

// TestParseWorkerError_RealWorldExample tests the actual error message from the issue
func TestParseWorkerError_RealWorldExample(t *testing.T) {
	// This is the actual error message from the issue
	body := []byte(`{
		"detail": {
			"message": "Directory not found: /sharefs-root/development/019aa411-2193-7e64-a01c-cdaaa3a63109/019ac8fb-d968-7e22-8ce4-5e5dc9b4b61d/79/019b35d1-ac07-7059-93b2-54caf7a9e20f/result",
			"error_code": "FILE_NOT_FOUND"
		}
	}`)

	err := parseWorkerError(404, body)
	if err == nil {
		t.Fatalf("parseWorkerError() expected error, got nil")
	}

	errMsg := err.Error()

	// Check that the error message contains the directory path
	expectedPath := "/sharefs-root/development/019aa411-2193-7e64-a01c-cdaaa3a63109/019ac8fb-d968-7e22-8ce4-5e5dc9b4b61d/79/019b35d1-ac07-7059-93b2-54caf7a9e20f/result"
	if !contains(errMsg, expectedPath) {
		t.Errorf("parseWorkerError() error message = %v, want to contain %v", errMsg, expectedPath)
	}

	// Check that the error message contains the error code
	if !contains(errMsg, "error_code: FILE_NOT_FOUND") {
		t.Errorf("parseWorkerError() error message = %v, want to contain 'error_code: FILE_NOT_FOUND'", errMsg)
	}

	// Check that the error message contains the status code
	if !contains(errMsg, "status 404") {
		t.Errorf("parseWorkerError() error message = %v, want to contain 'status 404'", errMsg)
	}

	t.Logf("Parsed error message: %v", errMsg)
}
