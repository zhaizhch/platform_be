package auth

import "testing"

func TestAppAuthHandler_Match(t *testing.T) {
	h := &AppAuthHandler{}

	tests := []struct {
		name      string
		path      string
		wantID    string
		wantMatch bool
	}{
		{"basic app path", "/apps/abc-123/some/page", "abc-123", true},
		{"app root with trailing slash", "/apps/task-uuid/", "task-uuid", true},
		{"app root no trailing slash", "/apps/task-uuid", "task-uuid", true},
		{"no segment after /apps/", "/apps/", "", false},
		{"inference path", "/serving/model-a/v1/predict", "", false},
		{"inference legacy path", "/apps/serving/model-a/v1/predict", "serving", true},
		{"unrelated path", "/v1/chat/completions", "", false},
		{"empty path", "", "", false},
		{"just /apps", "/apps", "", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotID, gotMatch := h.Match(tt.path)
			if gotMatch != tt.wantMatch {
				t.Errorf("Match(%q) matched=%v, want %v", tt.path, gotMatch, tt.wantMatch)
			}
			if gotID != tt.wantID {
				t.Errorf("Match(%q) id=%q, want %q", tt.path, gotID, tt.wantID)
			}
		})
	}
}

func TestAppAuthHandler_Name(t *testing.T) {
	h := NewAppAuthHandler(nil)
	if h.Name() != "app" {
		t.Errorf("Name() = %q, want %q", h.Name(), "app")
	}
}
