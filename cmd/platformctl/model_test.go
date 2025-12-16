package main

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestParseFlagsMissingBaseURL(t *testing.T) {
	cmd := &ModelCommand{}
	err := cmd.ParseFlags([]string{"list"})
	if err == nil || !strings.Contains(err.Error(), "missing required flag: --base-url") {
		t.Fatalf("expected missing base-url error, got %v", err)
	}
}

func TestParseFlagsMissingAuthStatus(t *testing.T) {
	cmd := &ModelCommand{}
	err := cmd.ParseFlags([]string{"status", "--base-url", "http://localhost:8080"})
	if err == nil || !strings.Contains(err.Error(), "missing authentication") {
		t.Fatalf("expected missing authentication error, got %v", err)
	}
}

func TestParseFlagsStatusMissingModelID(t *testing.T) {
	cmd := &ModelCommand{}
	err := cmd.ParseFlags([]string{"status", "--base-url", "http://localhost:8080", "--api-key", "k"})
	if err == nil || !strings.Contains(err.Error(), "missing required flag: --model-id") {
		t.Fatalf("expected missing model-id error, got %v", err)
	}
}

func TestParseFlagsBaseURLNormalize(t *testing.T) {
	cmd := &ModelCommand{}
	if err := cmd.ParseFlags([]string{"list", "--base-url", "localhost:1234"}); err != nil {
		t.Fatalf("parse failed: %v", err)
	}
	if cmd.BaseURL != "http://localhost:1234" {
		t.Fatalf("expected normalized baseURL, got %s", cmd.BaseURL)
	}
}

func TestCheckIsPlatformAdminUnauthorized(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer ts.Close()

	client := NewModelClient(ts.URL, "", "", "")
	ok, err := client.checkIsPlatformAdmin()
	if ok {
		t.Fatalf("expected not admin")
	}
	if err == nil || !strings.Contains(err.Error(), "unauthenticated") {
		t.Fatalf("expected unauthenticated error, got %v", err)
	}
}

func TestRunStatusShowsProgressOnce(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v2/models/m1", func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `{"model":{"name":"m1","state":"IMPORTING","type":"LLM","revisions":[{"id":"rev1","name":"v1.0.0","state":"REVISION_IMPORTING","created_at":"2025-01-01T00:00:00Z","updated_at":"2025-01-01T00:00:00Z"}]}}`)
	})
	mux.HandleFunc("/api/v2/models/m1/revisions/rev1", func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `{"revision":{"id":"rev1","name":"v1.0.0","state":"REVISION_IMPORTING","total_size":10000,"file_mount_path":"/mnt/model"}}`)
	})
	mux.HandleFunc("/api/v2/models/m1/revisions/rev1/download-progress", func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `{"progress":0.42,"currentSize":4200,"totalSize":10000}`)
	})
	ts := httptest.NewServer(mux)
	defer ts.Close()

	cmd := &ModelCommand{
		ModelID:    "m1",
		RevisionID: "rev1",
		Watch:      false,
	}
	client := NewModelClient(ts.URL, "", "", "dummy")

	output := captureOutput(func() {
		if err := cmd.runStatus(client); err != nil {
			t.Fatalf("runStatus failed: %v", err)
		}
	})

	if !strings.Contains(output, "进度: 42.0%") {
		t.Fatalf("expected progress output, got: %s", output)
	}
	if !strings.Contains(output, "已下载/总大小") {
		t.Fatalf("expected size output, got: %s", output)
	}
}

func TestParseFlagsListNoAuth(t *testing.T) {
	cmd := &ModelCommand{}
	err := cmd.ParseFlags([]string{"list", "--base-url", "http://localhost:8080"})
	if err != nil {
		t.Fatalf("list should not require auth, got error: %v", err)
	}
	if cmd.SubCommand != "list" {
		t.Fatalf("expected subcommand list, got %s", cmd.SubCommand)
	}
}

func TestParseFlagsDownloadWithModelID(t *testing.T) {
	cmd := &ModelCommand{}
	err := cmd.ParseFlags([]string{"download", "--base-url", "http://localhost:8080", "--api-key", "key", "--model-id", "m1"})
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}
	if cmd.SubCommand != "download" || cmd.ModelID != "m1" {
		t.Fatalf("expected download with model-id m1, got subcommand=%s model-id=%s", cmd.SubCommand, cmd.ModelID)
	}
}

func TestParseFlagsDownloadInteractiveNoAuth(t *testing.T) {
	cmd := &ModelCommand{}
	// 交互式 download（无 --model-id）应该不需要提前认证
	err := cmd.ParseFlags([]string{"download", "--base-url", "http://localhost:8080"})
	if err != nil {
		t.Fatalf("interactive download should not require auth upfront, got error: %v", err)
	}
	if cmd.SubCommand != "download" || cmd.ModelID != "" {
		t.Fatalf("expected interactive download, got subcommand=%s model-id=%s", cmd.SubCommand, cmd.ModelID)
	}
}

func TestCheckIsPlatformAdminSuccess(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer ts.Close()

	client := NewModelClient(ts.URL, "", "", "key")
	ok, err := client.checkIsPlatformAdmin()
	if !ok {
		t.Fatalf("expected admin")
	}
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
}

func TestCheckIsPlatformAdminForbidden(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	defer ts.Close()

	client := NewModelClient(ts.URL, "", "", "key")
	ok, err := client.checkIsPlatformAdmin()
	if ok {
		t.Fatalf("expected not admin")
	}
	if err != nil {
		t.Fatalf("expected no error for 403, got %v", err)
	}
}

func TestRunList(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v2/models", func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `{"models":[{"id":"m1","name":"Model1","type":"LLM","state":"AVAILABLE","description":"Test model","revisions":[]}]}`)
	})
	ts := httptest.NewServer(mux)
	defer ts.Close()

	cmd := &ModelCommand{
		BaseURL:    ts.URL,
		SubCommand: cmdList,
	}
	client := NewModelClient(ts.URL, "", "", "")

	output := captureOutput(func() {
		if err := cmd.runList(client); err != nil {
			t.Fatalf("runList failed: %v", err)
		}
	})

	if !strings.Contains(output, "Model1") {
		t.Fatalf("expected model name in output, got: %s", output)
	}
}

func TestRunDownloadDirectWithRevision(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v2/models/m1", func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `{"model":{"id":"m1","name":"Model1","revisions":[{"id":"rev1","name":"v1.0.0","state":"UNAVAILABLE"}]}}`)
	})
	mux.HandleFunc("/api/v2/models/m1/revisions/rev1", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			w.WriteHeader(http.StatusOK)
		} else {
			io.WriteString(w, `{"revision":{"id":"rev1","name":"v1.0.0","state":"UNAVAILABLE"}}`)
		}
	})
	ts := httptest.NewServer(mux)
	defer ts.Close()

	cmd := &ModelCommand{
		BaseURL:    ts.URL,
		ModelID:    "m1",
		RevisionID: "rev1",
		SubCommand: cmdDownload,
	}
	client := NewModelClient(ts.URL, "", "", "key")

	output := captureOutput(func() {
		if err := cmd.runDownloadDirect(client); err != nil {
			t.Fatalf("runDownloadDirect failed: %v", err)
		}
	})

	if !strings.Contains(output, "开始下载") {
		t.Fatalf("expected download message, got: %s", output)
	}
}

func TestCreateAndDownload(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v2/models/m1", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "GET" {
			io.WriteString(w, `{"model":{"id":"m1","name":"Model1","source_website":"huggingface","source_model_id":"test/model"}}`)
		}
	})
	mux.HandleFunc("/api/v2/models/m1/revisions", func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `{"revision_id":"revision12345678"}`)
	})
	mux.HandleFunc("/api/v2/models/m1/revisions/revision12345678", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "GET" {
			io.WriteString(w, `{"revision":{"id":"revision12345678","name":"v1.0.0","state":"REVISION_IMPORTING"}}`)
		} else if r.Method == "POST" {
			w.WriteHeader(http.StatusOK)
		}
	})
	ts := httptest.NewServer(mux)
	defer ts.Close()

	cmd := &ModelCommand{
		BaseURL:    ts.URL,
		SubCommand: cmdDownload,
	}
	client := NewModelClient(ts.URL, "", "", "key")

	output := captureOutput(func() {
		if err := cmd.createAndDownload(client, "m1", "Model1"); err != nil {
			t.Fatalf("createAndDownload failed: %v", err)
		}
	})

	if !strings.Contains(output, "创建版本") {
		t.Fatalf("expected create revision message, got: %s", output)
	}
}

func TestCreateAndDownloadAPIError(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v2/models/m1/revisions", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		io.WriteString(w, `{"error":"invalid request"}`)
	})
	ts := httptest.NewServer(mux)
	defer ts.Close()

	cmd := &ModelCommand{
		BaseURL:    ts.URL,
		SubCommand: cmdDownload,
	}
	client := NewModelClient(ts.URL, "", "", "key")

	err := cmd.createAndDownload(client, "m1", "Model1")
	if err == nil {
		t.Fatalf("expected error, got nil")
	}
	if !strings.Contains(err.Error(), "创建版本失败") {
		t.Fatalf("expected create revision error, got: %v", err)
	}
}

func TestFormatSize(t *testing.T) {
	tests := []struct {
		size     int64
		expected string
	}{
		{0, "0 B"},
		{1023, "1023.00 B"},
		{1024, "1.00 KB"},
		{1024 * 1024, "1.00 MB"},
		{1024 * 1024 * 1024, "1.00 GB"},
		{1024 * 1024 * 1024 * 1024, "1.00 TB"},
	}

	for _, tt := range tests {
		result := formatSize(tt.size)
		if !strings.HasPrefix(result, tt.expected) {
			t.Errorf("formatSize(%d) = %s, expected prefix %s", tt.size, result, tt.expected)
		}
	}
}

func TestRunStatusWithAvailableRevision(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v2/models/m1", func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `{"model":{"name":"m1","state":"AVAILABLE","type":"LLM","revisions":[{"id":"rev1","name":"v1.0.0","state":"REVISION_AVAILABLE","created_at":"2025-01-01T00:00:00Z","updated_at":"2025-01-01T00:00:00Z"}]}}`)
	})
	mux.HandleFunc("/api/v2/models/m1/revisions/rev1", func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `{"revision":{"id":"rev1","name":"v1.0.0","state":"REVISION_AVAILABLE","total_size":10000,"file_mount_path":"/mnt/model"}}`)
	})
	ts := httptest.NewServer(mux)
	defer ts.Close()

	cmd := &ModelCommand{
		ModelID:    "m1",
		RevisionID: "rev1",
		Watch:      false,
	}
	client := NewModelClient(ts.URL, "", "", "dummy")

	output := captureOutput(func() {
		if err := cmd.runStatus(client); err != nil {
			t.Fatalf("runStatus failed: %v", err)
		}
	})

	if !strings.Contains(output, "REVISION_AVAILABLE") {
		t.Fatalf("expected available status, got: %s", output)
	}
	if !strings.Contains(output, "总大小") {
		t.Fatalf("expected total size, got: %s", output)
	}
}

func TestListBuiltinModels(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v2/models", func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `{"models":[{"id":"m2","name":"Model2"},{"id":"m1","name":"Model1"}]}`)
	})
	ts := httptest.NewServer(mux)
	defer ts.Close()

	client := NewModelClient(ts.URL, "", "", "")
	models, err := client.listBuiltinModels()
	if err != nil {
		t.Fatalf("listBuiltinModels failed: %v", err)
	}
	if len(models) != 2 {
		t.Fatalf("expected 2 models, got %d", len(models))
	}
	// 验证排序
	if models[0]["name"] != "Model1" || models[1]["name"] != "Model2" {
		t.Fatalf("expected sorted models, got %v and %v", models[0]["name"], models[1]["name"])
	}
}

func captureOutput(f func()) string {
	orig := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w

	f()

	_ = w.Close()
	os.Stdout = orig

	var buf bytes.Buffer
	_, _ = io.Copy(&buf, r)
	return buf.String()
}
