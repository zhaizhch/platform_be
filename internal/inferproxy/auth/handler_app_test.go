package auth

import "testing"

func TestAppAuthHandler_Match(t *testing.T) {
	h := &AppAuthHandler{}

	validUUID := "22222222-2222-2222-2222-222222222222"

	tests := []struct {
		name      string
		path      string
		wantID    string
		wantMatch bool
	}{
		{"basic app path", "/apps/" + validUUID + "/some/page", validUUID, true},
		{"app root with trailing slash", "/apps/" + validUUID + "/", validUUID, true},
		{"app root no trailing slash", "/apps/" + validUUID, validUUID, true},
		{"labelstudio app", "/apps/labelstudio/" + validUUID + "/x", validUUID, true},
		{"jupyter app", "/apps/jupyter/" + validUUID + "/", validUUID, true},
		{"agent app", "/apps/agent/" + validUUID + "/api", validUUID, true},
		{"invalid uuid first segment", "/apps/not-a-uuid/foo", "", false},
		{"kind segment missing task id", "/apps/labelstudio/", "", false},
		{"kind segment invalid uuid", "/apps/labelstudio/not-uuid/x", "", false},
		{"no segment after /apps/", "/apps/", "", false},
		{"inference path", "/serving/model-a/v1/predict", "", false},
		{"inference legacy path excluded", "/apps/serving/model-a/v1/predict", "", false},
		{"inference legacy root excluded", "/apps/serving/", "", false},
		{"inference legacy bare excluded", "/apps/serving/v1/models", "", false},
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
