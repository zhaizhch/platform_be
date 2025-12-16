// Package platformctl
package main

import (
	"context"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/env"

	"github.com/google/uuid"
)

// ModelCommand 内置模型管理命令
type ModelCommand struct {
	BaseURL    string
	Username   string
	Password   string
	APIKey     string
	ModelID    string
	RevisionID string
	ConfigPath string
	Watch      bool
	MaxWait    int
	SubCommand string // list, download, status
}

const (
	stateImporting      = "IMPORTING"
	stateRevImporting   = "REVISION_IMPORTING"
	stateAvailable      = "AVAILABLE"
	stateRevAvailable   = "REVISION_AVAILABLE"
	stateUnavailable    = "UNAVAILABLE"
	stateRevUnavailable = "REVISION_UNAVAILABLE"
	cmdList             = "list"
	cmdDownload         = "download"
	cmdStatus           = "status"
)

// 辅助函数：安全地将 interface{} 转换为 string
func toString(v interface{}) string {
	return fmt.Sprintf("%v", v)
}

// 辅助函数：检查状态是否为导入中
func isImportingState(state string) bool {
	return state == stateRevImporting || state == stateImporting
}

// 辅助函数：检查状态是否为可用
func isAvailableState(state string) bool {
	return state == stateRevAvailable || state == stateAvailable
}

// 辅助函数：检查状态是否为不可用
func isUnavailableState(state string) bool {
	return state == stateRevUnavailable || state == stateUnavailable
}

// 辅助函数：检查状态是否为可下载（非可用且非导入中）
func isDownloadableState(state string) bool {
	return !isAvailableState(state) && !isImportingState(state)
}

// 辅助函数：执行权限检查
func (c *ModelCommand) checkPermission(client *ModelClient) error {
	isAdmin, permErr := client.checkIsPlatformAdmin()
	if permErr != nil {
		return fmt.Errorf("permission check failed: %w", permErr)
	}
	if !isAdmin {
		return fmt.Errorf("permission denied: only platform admin can run this command")
	}
	return nil
}

// getPasswordFromEnv 从环境变量获取密码
func getPasswordFromEnv() string {
	return env.GetEnvOrDefault("PLATFORM_PASSWORD", "")
}

// 辅助函数：打印下载提示信息
func printDownloadHint(modelID, revisionID string) {
	fmt.Printf("\n💡 提示: 使用以下命令查看下载状态:\n")
	fmt.Printf(
		"   platformctl model status --base-url <BASE_URL> --username <USERNAME> --password <PASSWORD> --model-id %s --revision-id %s\n",
		modelID,
		revisionID,
	)
}

// Name 返回命令名称，实现 Command 接口
func (c *ModelCommand) Name() string { return "model" }

// Description 返回命令描述，实现 Command 接口
func (c *ModelCommand) Description() string { return "Manage built-in models (list, download, status)" }

// ParseFlags 解析命令行参数，实现 Command 接口
// 支持的子命令：list（列出内置模型）、download（下载模型）、status（查看模型状态）
// 支持的认证方式：--api-key 或 --username + --password（可通过 PLATFORM_PASSWORD 环境变量提供密码）
func (c *ModelCommand) ParseFlags(args []string) error {
	fs := flag.NewFlagSet("model", flag.ContinueOnError)

	fs.Usage = func() {
		lines := []string{
			"Usage: platformctl model <subcommand> [options]\n",
			"Subcommands:",
			"  list                   List built-in models",
			"  download               Download a built-in model (interactive if no --model-id)",
			"  status                 Show model/revision status",
			"",
			"Common options:",
			"  --base-url       API base URL (required)",
			"  --api-key        API Key for authentication (optional; or use username/password)",
			"  --username       Username for Basic auth (optional if api-key provided)",
			"  --password       Password for Basic auth (optional; can use env var PLATFORM_PASSWORD)",
			"",
			"Download options:",
			"  --model-id       Model ID to download (optional; interactive if omitted)",
			"",
			"Status options:",
			"  --model-id       Model ID (required)",
			"  --revision-id    Revision ID (optional)",
			"  --watch          Watch download progress (optional)",
			"  --max-wait       Max wait seconds when watching (optional, default 3600)",
			"",
			"Environment variables:",
			"  SKIP_TLS_VERIFY  Skip TLS certificate verification (default: true, set to false to enable verification)",
			"  PLATFORM_PASSWORD Password for Basic auth (alternative to --password flag)",
			"",
		}
		for _, ln := range lines {
			_, _ = fmt.Fprintln(fs.Output(), ln)
		}
	}

	// 子命令判定与帮助
	if len(args) == 0 {
		fs.Usage()
		return flag.ErrHelp
	}
	if args[0] == "-h" || args[0] == "--help" {
		fs.Usage()
		return flag.ErrHelp
	}

	fs.StringVar(&c.BaseURL, "base-url", "", "API base URL (required)")
	fs.StringVar(&c.Username, "username", "", "Username for Basic auth")
	fs.StringVar(
		&c.Password,
		"password",
		"",
		"Password for Basic auth (can use env var PLATFORM_PASSWORD)",
	)
	fs.StringVar(&c.APIKey, "api-key", "", "API Key for authentication")
	fs.StringVar(&c.ModelID, "model-id", "", "Model ID (for download/status)")
	fs.StringVar(&c.RevisionID, "revision-id", "", "Revision ID (for status)")
	fs.BoolVar(&c.Watch, "watch", false, "Watch download progress (for status)")
	fs.IntVar(&c.MaxWait, "max-wait", 3600, "Max wait time in seconds (default 3600)")

	c.SubCommand = args[0]

	if err := fs.Parse(args[1:]); err != nil {
		return err
	}

	// 从环境变量读取密码（如果命令行未提供）
	if c.Password == "" {
		c.Password = getPasswordFromEnv()
	}

	if err := c.validateRequiredFlags(); err != nil {
		return err
	}

	// 补全协议前缀（如果缺失）
	if !strings.HasPrefix(c.BaseURL, "http://") && !strings.HasPrefix(c.BaseURL, "https://") {
		c.BaseURL = "http://" + c.BaseURL
	}

	return nil
}

func (c *ModelCommand) validateRequiredFlags() error {
	// base-url 是必填项
	if c.BaseURL == "" {
		return fmt.Errorf("missing required flag: --base-url")
	}

	// 验证认证参数
	// list 可以无需认证
	// download 在交互式模式下（无 --model-id）也可以先列出模型，认证检查延迟到实际下载时
	// status 和 download 非交互式模式需要认证
	needsAuth := false
	if c.SubCommand == cmdStatus {
		needsAuth = true
	} else if c.SubCommand == cmdDownload && c.ModelID != "" {
		// 非交互式下载需要认证
		needsAuth = true
	}

	if needsAuth && c.APIKey == "" && (c.Username == "" || c.Password == "") {
		return fmt.Errorf("missing authentication: provide --api-key OR both --username and --password")
	}

	// 针对 status 的必填参数校验
	if c.SubCommand == cmdStatus && c.ModelID == "" {
		return fmt.Errorf("missing required flag: --model-id (for status)")
	}

	return nil
}

func (c *ModelCommand) Run() error {
	client := NewModelClient(c.BaseURL, c.Username, c.Password, c.APIKey)

	// 权限检查
	// list 命令不需要权限检查
	// download 交互式模式延迟到实际下载时检查
	// download 非交互式模式和 status 需要提前检查
	needsEarlyAuthCheck := false
	if c.SubCommand == cmdStatus {
		needsEarlyAuthCheck = true
	} else if c.SubCommand == cmdDownload && c.ModelID != "" {
		// 非交互式下载需要提前检查
		needsEarlyAuthCheck = true
	}

	if needsEarlyAuthCheck {
		if err := c.checkPermission(client); err != nil {
			return err
		}
	}

	switch c.SubCommand {
	case cmdList:
		return c.runList(client)
	case cmdDownload:
		return c.runDownload(client)
	case cmdStatus:
		return c.runStatus(client)
	default:
		return fmt.Errorf("unknown subcommand: %s (use: list, download, or status)", c.SubCommand)
	}
}

// ModelClient HTTP 客户端
type ModelClient struct {
	baseURL string
	headers map[string]string
	client  *http.Client
}

func NewModelClient(baseURL, username, password, apiKey string) *ModelClient {
	headers := make(map[string]string)
	headers["Content-Type"] = "application/json"
	headers["X-Request-ID"] = uuid.NewString()

	if apiKey != "" {
		headers["Authorization"] = "APIKey " + apiKey
	} else if username != "" && password != "" {
		auth := username + ":" + password
		encoded := base64.StdEncoding.EncodeToString([]byte(auth))
		headers["Authorization"] = "Basic " + encoded
	}

	// 检查是否跳过 TLS 证书验证（默认 true，可通过环境变量 SKIP_TLS_VERIFY=false 禁用）
	skipTLSVerify := true
	if skipEnv := env.GetEnvOrDefault("SKIP_TLS_VERIFY", ""); skipEnv != "" {
		if val, err := strconv.ParseBool(skipEnv); err == nil {
			skipTLSVerify = val
		}
	}

	client := &http.Client{
		Timeout: 30 * time.Second,
	}

	// 如果启用跳过 TLS 验证，配置 Transport（默认启用，可通过 SKIP_TLS_VERIFY=false 禁用）
	if skipTLSVerify {
		tr := &http.Transport{
			//nolint:gosec // 默认跳过证书验证（可通过环境变量 SKIP_TLS_VERIFY=false 禁用）
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
		}
		client.Transport = tr
	}

	return &ModelClient{
		baseURL: strings.TrimSuffix(baseURL, "/"),
		headers: headers,
		client:  client,
	}
}

func (mc *ModelClient) makeRequest(method, url string, body io.Reader) (*http.Response, error) {
	req, err := http.NewRequestWithContext(context.Background(), method, url, body)
	if err != nil {
		return nil, err
	}

	for k, v := range mc.headers {
		req.Header.Set(k, v)
	}

	return mc.client.Do(req)
}

// makeJSONRequest 执行 HTTP 请求并解析 JSON 响应
func (mc *ModelClient) makeJSONRequest(method, url string, body io.Reader, result interface{}) error {
	resp, err := mc.makeRequest(method, url, body)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		bodyBytes, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("status %d: %s", resp.StatusCode, string(bodyBytes))
	}

	if result != nil {
		if err := json.NewDecoder(resp.Body).Decode(result); err != nil {
			return err
		}
	}

	return nil
}

// listBuiltinModels 列出所有内置模型
func (mc *ModelClient) listBuiltinModels() ([]map[string]interface{}, error) {
	url := fmt.Sprintf(
		"%s/api/v2/models?builtin=true&include_revisions=true&paging.page_size=-1&paging.sort=created_at&paging.order=ASC",
		mc.baseURL,
	)

	var result struct {
		Models []map[string]interface{} `json:"models"`
	}
	if err := mc.makeJSONRequest("GET", url, nil, &result); err != nil {
		return nil, err
	}

	sort.Slice(result.Models, func(i, j int) bool {
		nameI := toString(result.Models[i]["name"])
		nameJ := toString(result.Models[j]["name"])
		return strings.ToLower(nameI) < strings.ToLower(nameJ)
	})

	return result.Models, nil
}

func displayModels(models []map[string]interface{}) {
	fmt.Printf("\n📋 找到 %d 个内置模型:\n\n", len(models))
	fmt.Println(strings.Repeat("=", 80))

	for idx, model := range models {
		fmt.Printf("\n[%d] %v\n", idx+1, model["name"])
		fmt.Printf("    ID: %v\n", model["id"])
		fmt.Printf("    类型: %v\n", model["type"])
		fmt.Printf("    状态: %v\n", model["state"])

		if revisions, ok := model["revisions"].([]interface{}); ok && len(revisions) > 0 {
			fmt.Printf("    版本:\n")
			for _, rev := range revisions {
				if revMap, ok := rev.(map[string]interface{}); ok {
					fmt.Printf("      - %v (ID: %v) 状态: %v\n",
						revMap["name"], revMap["id"], revMap["state"])
				}
			}
		} else {
			fmt.Printf("    版本: 无\n")
		}

		if desc, ok := model["description"].(string); ok && desc != "" {
			fmt.Printf("    描述: %s\n", desc)
		}
	}

	fmt.Println("\n" + strings.Repeat("=", 80))
}

// getModelDetails 获取模型详情
func (mc *ModelClient) getModelDetails(modelID string) (map[string]interface{}, error) {
	url := fmt.Sprintf("%s/api/v2/models/%s?include_revisions=true", mc.baseURL, modelID)

	var result struct {
		Model map[string]interface{} `json:"model"`
	}
	if err := mc.makeJSONRequest("GET", url, nil, &result); err != nil {
		return nil, err
	}

	return result.Model, nil
}

// getRevisionDetails 获取版本详情
func (mc *ModelClient) getRevisionDetails(modelID, revisionID string) (map[string]interface{}, error) {
	url := fmt.Sprintf("%s/api/v2/models/%s/revisions/%s", mc.baseURL, modelID, revisionID)

	var result struct {
		Revision map[string]interface{} `json:"revision"`
	}
	if err := mc.makeJSONRequest("GET", url, nil, &result); err != nil {
		return nil, err
	}

	return result.Revision, nil
}

// createRevision 创建新版本
func (mc *ModelClient) createRevision(modelID, revisionName string) (string, error) {
	url := fmt.Sprintf("%s/api/v2/models/%s/revisions", mc.baseURL, modelID)

	requestBody := map[string]interface{}{
		"revision_info": map[string]interface{}{
			"name":          revisionName,
			"import_method": "DOWNLOAD",
		},
	}

	jsonData, err := json.Marshal(requestBody)
	if err != nil {
		return "", err
	}

	var result struct {
		RevisionID string `json:"revision_id"`
	}
	if err := mc.makeJSONRequest("POST", url, strings.NewReader(string(jsonData)), &result); err != nil {
		return "", err
	}

	return result.RevisionID, nil
}

// downloadRevision 触发版本下载
func (mc *ModelClient) downloadRevision(modelID, revisionID string) error {
	url := fmt.Sprintf("%s/api/v2/models/%s/revisions/%s", mc.baseURL, modelID, revisionID)
	return mc.makeJSONRequest("POST", url, nil, nil)
}

// getDownloadProgress 获取下载进度
func (mc *ModelClient) getDownloadProgress(modelID, revisionID string) (map[string]interface{}, error) {
	url := fmt.Sprintf("%s/api/v2/models/%s/revisions/%s/download-progress", mc.baseURL, modelID, revisionID)

	resp, err := mc.makeRequest("GET", url, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("status %d", resp.StatusCode)
	}

	var result map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, err
	}

	return result, nil
}

// checkIsPlatformAdmin 简单权限检查：访问仅管理员可访问的接口
func (mc *ModelClient) checkIsPlatformAdmin() (bool, error) {
	endpoints := []string{
		"/api/v2/iam/permissions",
		"/api/v2/iam/roles?role_type=platform",
	}
	for _, ep := range endpoints {
		url := mc.baseURL + ep
		resp, err := mc.makeRequest("GET", url, nil)
		if err != nil {
			// 继续尝试下一个
			continue
		}
		_ = resp.Body.Close()
		if resp.StatusCode == http.StatusOK {
			return true, nil
		}
		if resp.StatusCode == http.StatusForbidden {
			return false, nil
		}
		if resp.StatusCode == http.StatusUnauthorized {
			return false, fmt.Errorf("unauthenticated: please check api-key or username/password")
		}
	}
	return false, fmt.Errorf("cannot verify admin permission (no successful admin endpoint)")
}

// watchDownloadProgress 监控下载进度
//
//nolint:nestif // 输出/分支多但直观，拆分收益低
func (c *ModelCommand) watchDownloadProgress(
	client *ModelClient,
	modelID, revisionID, modelName, revisionName string,
) error {
	fmt.Printf("\n📊 监控下载状态 (最多等待 %d 分钟)...\n", c.MaxWait/60)
	fmt.Println("   刷新间隔: 每10秒检查一次")
	fmt.Println("   显示信息: 状态、下载进度、已下载大小/总大小")
	fmt.Println("   按 Ctrl+C 可随时停止监控")

	startTime := time.Now()

	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()

	for range ticker.C {
		elapsed := int(time.Since(startTime).Seconds())
		if elapsed > c.MaxWait {
			fmt.Printf("\n⏱️  已超过最大等待时间 (%d 分钟)\n", c.MaxWait/60)
			return nil
		}

		revision, err := client.getRevisionDetails(modelID, revisionID)
		if err != nil {
			fmt.Printf("❌ 无法获取版本状态: %v\n", err)
			return err
		}

		state := toString(revision["state"])
		timestamp := time.Now().Format("15:04:05")

		infoParts := []string{fmt.Sprintf("[%s] 状态: %s", timestamp, state)}

		// 如果状态是 IMPORTING，尝试获取下载进度
		if isImportingState(state) {
			progressInfo, err := client.getDownloadProgress(modelID, revisionID)
			if err == nil {
				progress, _ := progressInfo["progress"].(float64)
				currentSize, _ := progressInfo["currentSize"].(float64)
				totalSize, _ := progressInfo["totalSize"].(float64)

				progressPercent := progress * 100
				infoParts = append(infoParts, fmt.Sprintf("进度: %.1f%%", progressPercent))

				if totalSize > 0 {
					infoParts = append(infoParts, fmt.Sprintf("%s/%s",
						formatSize(int64(currentSize)), formatSize(int64(totalSize))))
				}
			}
		} else {
			infoParts = append(infoParts, "非IMPORTING状态，进度不可用")
			// 尝试显示总大小
			if totalSize, ok := revision["total_size"].(float64); ok && totalSize > 0 {
				infoParts = append(infoParts, fmt.Sprintf("总大小: %s", formatSize(int64(totalSize))))
			}
		}

		// 每10秒固定输出一行
		fmt.Println(strings.Join(infoParts, " | "))

		// 检查是否完成
		if isAvailableState(state) {
			fmt.Printf("\n✅ 下载完成！模型 '%s' 版本 '%s' 已可用\n", modelName, revisionName)
			if totalSize, ok := revision["total_size"].(float64); ok && totalSize > 0 {
				fmt.Printf("   总大小: %s\n", formatSize(int64(totalSize)))
			}
			if mountPath, ok := revision["file_mount_path"].(string); ok && mountPath != "" {
				fmt.Printf("   挂载路径: %s\n", mountPath)
			}
			return nil
		} else if isUnavailableState(state) {
			fmt.Printf("\n❌ 下载失败！模型 '%s' 版本 '%s' 状态为不可用\n", modelName, revisionName)
			return fmt.Errorf("download failed")
		}
	}

	return nil
}

// runList 列出所有内置模型
func (c *ModelCommand) runList(client *ModelClient) error {
	models, err := client.listBuiltinModels()
	if err != nil {
		return fmt.Errorf("failed to list models: %w", err)
	}

	displayModels(models)
	return nil
}

// runDownload 下载模型
func (c *ModelCommand) runDownload(client *ModelClient) error {
	if c.ModelID == "" {
		// 交互式选择模型
		return c.runDownloadInteractive(client)
	}
	// 非交互式下载指定模型
	return c.runDownloadDirect(client)
}

// runDownloadInteractive 交互式下载
//
//nolint:gocyclo // 交互流程分支多，拆分会弱化可读性
func (c *ModelCommand) runDownloadInteractive(client *ModelClient) error {
	// 列出所有模型
	models, err := client.listBuiltinModels()
	if err != nil {
		// 如果是因为认证问题，提示需要认证
		errStr := err.Error()
		if strings.Contains(errStr, "401") ||
			strings.Contains(errStr, "Unauthorized") ||
			strings.Contains(errStr, "unauthenticated") {
			return fmt.Errorf(
				"authentication required: %w\n   Please provide --api-key OR both --username and --password",
				err,
			)
		}
		return err
	}

	// 显示模型列表（复用 list 的输出，含状态/版本）
	displayModels(models)

	// 选择模型
	fmt.Print("\n请选择模型 (输入编号，或 'q' 退出): ")
	var choice string
	if _, err := fmt.Scanln(&choice); err != nil {
		return err
	}
	if choice == "q" {
		return nil
	}

	var modelIdx int
	if _, err := fmt.Sscanf(choice, "%d", &modelIdx); err != nil || modelIdx < 1 || modelIdx > len(models) {
		return fmt.Errorf("无效的选择")
	}

	selectedModel := models[modelIdx-1]
	modelID := toString(selectedModel["id"])
	modelName := toString(selectedModel["name"])

	// 在实际下载前检查权限
	if err := c.checkPermission(client); err != nil {
		return err
	}

	// 检查版本
	revisions, _ := selectedModel["revisions"].([]interface{})
	if len(revisions) == 0 {
		// 创建新版本
		return c.createAndDownload(client, modelID, modelName)
	}

	// 选择版本或创建新版本
	fmt.Printf("\n模型 '%s' 有 %d 个版本:\n", modelName, len(revisions))
	for idx, rev := range revisions {
		if revMap, ok := rev.(map[string]interface{}); ok {
			fmt.Printf("  [%d] %v - 状态: %v\n", idx+1, revMap["name"], revMap["state"])
		}
	}
	fmt.Print("\n请选择版本 (输入编号，或 'n' 创建新版本): ")
	var revChoice string
	if _, err := fmt.Scanln(&revChoice); err != nil {
		return err
	}

	if revChoice == "n" {
		return c.createAndDownload(client, modelID, modelName)
	}

	var revIdx int
	if _, err := fmt.Sscanf(revChoice, "%d", &revIdx); err != nil || revIdx < 1 || revIdx > len(revisions) {
		return fmt.Errorf("无效的选择")
	}

	revMap := revisions[revIdx-1].(map[string]interface{})
	revisionID := toString(revMap["id"])
	revisionName := toString(revMap["name"])

	// 触发下载
	fmt.Printf("\n🚀 开始下载模型 '%s' 版本 '%s'...\n", modelName, revisionName)
	if err := client.downloadRevision(modelID, revisionID); err != nil {
		return fmt.Errorf("下载任务启动失败: %w", err)
	}
	fmt.Println("✅ 下载任务已启动")
	printDownloadHint(modelID, revisionID)
	return nil
}

// runDownloadDirect 非交互式下载
func (c *ModelCommand) runDownloadDirect(client *ModelClient) error {
	model, err := client.getModelDetails(c.ModelID)
	if err != nil {
		return err
	}

	modelName := toString(model["name"])
	revisions, _ := model["revisions"].([]interface{})

	// 如果指定了 revision-id，直接使用该版本
	if c.RevisionID != "" {
		for _, rev := range revisions {
			revMap := rev.(map[string]interface{})
			if toString(revMap["id"]) == c.RevisionID {
				fmt.Printf("\n🚀 开始下载模型 '%s' 版本 '%v'...\n", modelName, revMap["name"])
				if err := client.downloadRevision(c.ModelID, c.RevisionID); err != nil {
					return fmt.Errorf("下载任务启动失败: %w", err)
				}
				fmt.Println("✅ 下载任务已启动")
				printDownloadHint(c.ModelID, c.RevisionID)
				return nil
			}
		}
		return fmt.Errorf("revision %s not found for model %s", c.RevisionID, c.ModelID)
	}

	if len(revisions) == 0 {
		// 创建新版本
		return c.createAndDownload(client, c.ModelID, modelName)
	}

	// 选择第一个可下载的版本
	for _, rev := range revisions {
		revMap := rev.(map[string]interface{})
		revState := toString(revMap["state"])
		if isDownloadableState(revState) {
			revisionID := toString(revMap["id"])
			revisionName := toString(revMap["name"])
			fmt.Printf("\n🚀 开始下载模型 '%s' 版本 '%s'...\n", modelName, revisionName)
			if err := client.downloadRevision(c.ModelID, revisionID); err != nil {
				return fmt.Errorf("下载任务启动失败: %w", err)
			}
			fmt.Println("✅ 下载任务已启动")
			printDownloadHint(c.ModelID, revisionID)
			return nil
		}
	}

	// 所有版本都已下载完成或正在下载中，创建新版本
	return c.createAndDownload(client, c.ModelID, modelName)
}

// createAndDownload 创建新版本并下载
func (c *ModelCommand) createAndDownload(client *ModelClient, modelID, modelName string) error {
	fmt.Printf("📦 正在为模型 '%s' 创建版本 'v1.0.0'...\n", modelName)
	revisionID, err := client.createRevision(modelID, "v1.0.0")
	if err != nil {
		return fmt.Errorf("创建版本失败: %w", err)
	}
	fmt.Printf("✅ 版本 'v1.0.0' 创建成功 (ID: %s...)\n", revisionID[:8])

	// 等待状态更新
	time.Sleep(1 * time.Second)

	revision, err := client.getRevisionDetails(modelID, revisionID)
	if err == nil { //nolint:nestif // 保持就近处理状态与输出，拆分收益低
		state := toString(revision["state"])
		if isImportingState(state) {
			fmt.Printf("✅ 下载任务已自动启动（状态: %s）\n", state)
		} else if isAvailableState(state) {
			fmt.Printf("✅ 版本已可用（状态: %s）\n", state)
		} else {
			fmt.Printf("ℹ️  版本状态: %s\n", state)
			fmt.Printf("🚀 尝试触发下载...\n")
			if err := client.downloadRevision(modelID, revisionID); err != nil {
				return fmt.Errorf("下载任务启动失败: %w", err)
			}
			fmt.Println("✅ 下载任务已启动")
		}
	}

	printDownloadHint(modelID, revisionID)
	return nil
}

// runStatus 查看模型状态
//
//nolint:gocyclo,funlen // 以输出为主的分支/长度，拆分价值低；嵌套主要用于展示
func (c *ModelCommand) runStatus(client *ModelClient) error {
	if c.ModelID == "" {
		return fmt.Errorf("--model-id is required for status command")
	}

	url := fmt.Sprintf("%s/api/v2/models/%s?include_revisions=true", client.baseURL, c.ModelID)

	resp, err := client.makeRequest("GET", url, nil)
	if err != nil {
		return fmt.Errorf("failed to get model: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("failed to get model: status %d, %s", resp.StatusCode, string(body))
	}

	var result struct {
		Model map[string]interface{} `json:"model"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return fmt.Errorf("failed to decode response: %w", err)
	}

	model := result.Model
	fmt.Printf("\n📊 模型状态: %v\n", model["name"])
	fmt.Printf("   模型ID: %s\n", c.ModelID)
	fmt.Printf("   模型状态: %v\n", model["state"])
	fmt.Printf("   类型: %v\n", model["type"])

	revisions, _ := model["revisions"].([]interface{})
	if len(revisions) == 0 {
		fmt.Printf("\n   版本: 无\n")
		return nil
	}

	// 如果指定了 revision-id，则只显示该版本
	if c.RevisionID != "" {
		var filtered []interface{}
		for _, rev := range revisions {
			revMap := rev.(map[string]interface{})
			if toString(revMap["id"]) == c.RevisionID {
				filtered = append(filtered, rev)
			}
		}
		if len(filtered) == 0 {
			return fmt.Errorf("revision %s not found", c.RevisionID)
		}
		revisions = filtered
	}

	fmt.Printf("\n   版本列表 (%d 个):\n", len(revisions))
	fmt.Println("   " + strings.Repeat("=", 70))

	for idx, rev := range revisions {
		revMap := rev.(map[string]interface{})
		revID := toString(revMap["id"])
		revName := toString(revMap["name"])
		revState := toString(revMap["state"])

		fmt.Printf("\n   [%d] 版本: %s\n", idx+1, revName)
		fmt.Printf("       版本ID: %s\n", revID)
		fmt.Printf("       状态: %s\n", revState)
		fmt.Printf("       创建时间: %v\n", revMap["created_at"])
		fmt.Printf("       更新时间: %v\n", revMap["updated_at"])

		if revMap["available_at"] != nil {
			fmt.Printf("       可用时间: %v\n", revMap["available_at"])
		}

		// 获取详细版本信息
		detailURL := fmt.Sprintf("%s/api/v2/models/%s/revisions/%s", client.baseURL, c.ModelID, revID)
		detailResp, err := client.makeRequest("GET", detailURL, nil)
		if err == nil && detailResp.StatusCode == http.StatusOK { //nolint:nestif // 保持就近展示逻辑，拆分会使输出流程分散
			var detailResult struct {
				Revision map[string]interface{} `json:"revision"`
			}
			if json.NewDecoder(detailResp.Body).Decode(&detailResult) == nil {
				detail := detailResult.Revision
				if totalSize, ok := detail["total_size"].(float64); ok && totalSize > 0 {
					fmt.Printf("       总大小: %s\n", formatSize(int64(totalSize)))
				}
				if mountPath, ok := detail["file_mount_path"].(string); ok && mountPath != "" {
					fmt.Printf("       挂载路径: %s\n", mountPath)
				}

				// 如果是下载中状态，显示进度
				if isImportingState(revState) {
					fmt.Printf("       ⏳ 正在下载中...\n")
					// 非 watch 情况也尝试查询一次进度
					progressInfo, perr := client.getDownloadProgress(c.ModelID, revID)
					if perr != nil {
						// 如果获取进度失败，输出错误信息（但不影响整体流程）
						fmt.Printf("       ⚠️  无法获取下载进度: %v\n", perr)
					} else if progressInfo != nil {
						hasProgress := false
						if progress, ok := progressInfo["progress"].(float64); ok {
							fmt.Printf("       进度: %.1f%%\n", progress*100)
							hasProgress = true
						}
						if cur, okCur := progressInfo["currentSize"].(float64); okCur {
							if tot, okTot := progressInfo["totalSize"].(float64); okTot && tot > 0 {
								fmt.Printf("       已下载/总大小: %s/%s\n", formatSize(int64(cur)), formatSize(int64(tot)))
								hasProgress = true
							}
						}
						if !hasProgress {
							fmt.Printf("       ℹ️  进度信息暂不可用（可能正在初始化）\n")
						}
					} else {
						fmt.Printf("       ℹ️  进度信息暂不可用\n")
					}
					if c.Watch {
						revNameStr := toString(revMap["name"])
						modelName := toString(model["name"])
						if err := c.watchDownloadProgress(client, c.ModelID, revID, modelName, revNameStr); err != nil {
							fmt.Printf("       ⚠️  监控失败: %v\n", err)
						}
					}
				}
			}
			_ = detailResp.Body.Close()
		}
	}

	fmt.Println("   " + strings.Repeat("=", 70))
	return nil
}

func formatSize(sizeBytes int64) string {
	if sizeBytes == 0 {
		return "0 B"
	}
	units := []string{"B", "KB", "MB", "GB", "TB"}
	size := float64(sizeBytes)
	for _, unit := range units {
		if size < 1024.0 {
			return fmt.Sprintf("%.2f %s", size, unit)
		}
		size /= 1024.0
	}
	return fmt.Sprintf("%.2f PB", size)
}
