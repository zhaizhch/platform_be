// Package business implements the business logic helpers for label task operations.
// This includes permission checking, validation, and other shared utilities.
package business

import (
	"context"
	"encoding/base64"
	stderrors "errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/common/util"
	authAPI "gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/internalapi"
	labelapi "gitlab.bjuci.io/platform-be/internal/platformcenter/labelmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/labelmanager/repo"
	projectAPI "gitlab.bjuci.io/platform-be/internal/projectcommon/internalapi"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pbdataset "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/datasetmanager"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/labelmanager"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

// sessionCacheEntry represents a cached session with expiration time.
type sessionCacheEntry struct {
	sessionCookie string
	expiresAt     time.Time
}

// labelTaskBusiness implements the LabelTaskBusiness interface.
type labelTaskBusiness struct {
	db            *gorm.DB
	labelTaskRepo repo.LabelTaskRepoInterface
	datasetClient pbdataset.DatasetManagerServiceClient

	// sessionCache stores session cookies keyed by endpointURL+email
	sessionCache sync.Map // map[string]*sessionCacheEntry
}

// NewLabelTaskBusiness creates a new LabelTaskBusiness instance.
func NewLabelTaskBusiness(
	db *gorm.DB,
	labelTaskRepo repo.LabelTaskRepoInterface,
	datasetClient pbdataset.DatasetManagerServiceClient,
) LabelTaskBusiness {
	return &labelTaskBusiness{
		db:            db,
		labelTaskRepo: labelTaskRepo,
		datasetClient: datasetClient,
		sessionCache:  sync.Map{},
	}
}

// batchFetchNames 批量获取标注任务相关的名称信息（用户、组织单元、数据集版本）
func (b *labelTaskBusiness) batchFetchNames(
	ctx context.Context,
	uniqueIDs *UniqueIDs,
) (map[int64]string, map[string]*projectAPI.OrgUnitInTree, map[string]*pbdataset.DatasetVersionInfo) {
	logger := trace.GetLogger(ctx)

	// Batch fetch usernames
	userNames, err := b.getUserNames(ctx, uniqueIDs.UserIDs)
	if err != nil {
		logger.Errorf("failed to get usernames: %v", err)
	}

	// Batch fetch org, project and queue names
	orgUnitMap, err := b.getOrgUnitNames(ctx, uniqueIDs.OrgIDs, uniqueIDs.ProjectIDs, uniqueIDs.QueueIDs)
	if err != nil {
		logger.Errorf("failed to get organization, project and queue names: %v", err)
	}

	// Batch fetch dataset and version names
	datasetVersionMap, err := b.getDatasetVersionNames(ctx, uniqueIDs.DatasetIDs, uniqueIDs.VersionIDs)
	if err != nil {
		logger.Errorf("failed to get dataset and version names: %v", err)
	}

	return userNames, orgUnitMap, datasetVersionMap
}

// GetLabelTask returns the detail of a single label task.
func (b *labelTaskBusiness) GetLabelTask(ctx context.Context, id types.UUID) (*pb.GetLabelTaskDetailResponse, error) {
	// Query from database
	task, err := b.labelTaskRepo.Get(ctx, b.db, id)
	if err != nil {
		return nil, fmt.Errorf("failed to get label task: %w", err)
	}

	// Batch fetch names for the single task
	uniqueIDs := &UniqueIDs{
		DatasetIDs: []types.UUID{task.DatasetID},
		OrgIDs:     []types.UUID{task.OrganizationID},
		ProjectIDs: []types.UUID{task.ProjectID},
		QueueIDs:   []types.UUID{task.QueueID},
		UserIDs:    []int64{task.UserID},
		VersionIDs: []types.UUID{task.DatasetVersionID},
	}
	userNames, orgUnitMap, datasetVersionMap := b.batchFetchNames(ctx, uniqueIDs)

	// Convert PO to response with names
	response, err := b.convertToGetLabelTaskDetailResponseWithNames(task, userNames, orgUnitMap, datasetVersionMap)
	if err != nil {
		return nil, err
	}
	return response, nil
}

// ListLabelTasks returns a paginated list of label tasks matching the given filters.
func (b *labelTaskBusiness) ListLabelTasks(
	ctx context.Context,
	params *labelapi.LabelTaskQueryParams,
) (*pb.ListLabelTasksResponse, error) {
	// Query from database
	tasks, total, err := b.labelTaskRepo.List(ctx, b.db, params)
	if err != nil {
		return nil, fmt.Errorf("failed to list label tasks: %w", err)
	}
	if total == 0 {
		return &pb.ListLabelTasksResponse{
			Paging: &pbcommon.PagingInfo{
				PageSize: params.PageSize,
				Page:     params.Page,
				Total:    0,
			},
		}, nil
	}

	// Collect unique IDs for batch queries
	uniqueIDs := b.collectUniqueIDs(tasks)

	// Batch fetch names using common method
	userNames, orgUnitMap, datasetVersionMap := b.batchFetchNames(ctx, uniqueIDs)

	// Convert POs to response items with names
	items := make([]*pb.LabelTaskListItem, 0, total)
	for _, task := range tasks {
		item, err := b.convertToListItemWithNames(task, userNames, orgUnitMap, datasetVersionMap)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}

	// Build paging info
	pagingInfo := &pbcommon.PagingInfo{
		PageSize: params.PageSize,
		Page:     params.Page,
		Total:    total,
	}

	response := &pb.ListLabelTasksResponse{
		Paging: pagingInfo,
		List:   items,
	}

	return response, nil
}

// Login generates a session cookie and redirect URL for accessing LabelStudio.
func (b *labelTaskBusiness) Login(
	ctx context.Context,
	id types.UUID,
) (*pb.LoginResponse, error) {
	logger := trace.GetLogger(ctx)

	// Step 1: Query label task from database
	task, err := b.labelTaskRepo.Get(ctx, b.db, id)
	if err != nil {
		if stderrors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.NewRPCErrorf(codes.LabelTaskNotFound, "label task not found: %s", id.String())
		}
		logger.Errorf("failed to get label task: %v", err)
		return nil, errors.NewRPCErrorf(codes.GetLabelTaskFailed, "failed to get label task: %v", err)
	}

	// Step 2: Check if task is in available state
	if labelapi.LabelTaskStatus(task.Status) != labelapi.LabelTaskStatusAvailable {
		return nil, errors.NewRPCErrorf(
			codes.LabelTaskStateConflict,
			"label task is not available for annotation, current status: %s",
			labelapi.LabelTaskStatus(task.Status).String(),
		)
	}

	// Step 3: Extract LabelStudio credentials from config
	config := task.LabelServiceConfig
	if config.EndpointURL == "" || config.LSPassword == "" || config.LSEmail == "" {
		logger.Errorf("label studio configuration is incomplete for task %s", id.String())
		return nil, errors.NewRPCErrorf(codes.LabelTaskExternalServiceError,
			"label studio configuration is incomplete")
	}

	// Step 4: Decode password (stored as base64 in database)
	passwordBytes, err := base64.StdEncoding.DecodeString(config.LSPassword)
	if err != nil {
		logger.Errorf("failed to decode LS password for task %s: %v", id.String(), err)
		return nil, errors.NewRPCErrorf(codes.LabelTaskExternalServiceError, "failed to decode credentials")
	}
	password := string(passwordBytes)

	// Step 5: Try to get session from cache first
	// Cache key includes endpointURL, email, and decoded password to ensure different credentials have separate cache entries
	cacheKey := fmt.Sprintf("%s:%s:%s", config.EndpointURL, config.LSEmail, password)
	if cached, ok := b.getSessionFromCache(cacheKey); ok {
		logger.Infof("Using cached session for task_id=%s, user_email=%s", id.String(), config.LSEmail)

		// Step 6: Build redirect URL to LabelStudio project data page
		redirectURL := fmt.Sprintf("%s/projects/%d/data", config.EndpointURL, config.LSInternalID)

		logger.Infof("Login success (cached): task_id=%s, user_email=%s, redirect_url=%s",
			id.String(), config.LSEmail, redirectURL)

		return &pb.LoginResponse{
			EndpointUrl:   config.EndpointURL,
			SessionCookie: cached,
			RedirectUrl:   redirectURL,
			TaskId:        id.String(),
		}, nil
	}

	// Step 7: Cache miss or expired, call LabelStudio login API to get session cookie
	sessionCookie, cookieExpiry, err := b.loginToLabelStudio(ctx, config.EndpointURL, config.LSEmail, password)
	if err != nil {
		logger.Errorf("failed to login to label studio for task %s: %v", id.String(), err)
		return nil, errors.NewRPCErrorf(
			codes.LabelTaskExternalServiceError,
			"failed to authenticate with label studio: %v", err)
	}

	// Step 8: Cache the new session with actual cookie expiry time
	b.setSessionToCache(cacheKey, sessionCookie, cookieExpiry)

	// Step 9: Build redirect URL to LabelStudio project data page
	redirectURL := fmt.Sprintf("%s/projects/%d/data", config.EndpointURL, config.LSInternalID)

	logger.Infof("Login success: task_id=%s, user_email=%s, redirect_url=%s",
		id.String(), config.LSEmail, redirectURL)

	return &pb.LoginResponse{
		EndpointUrl:   config.EndpointURL,
		SessionCookie: sessionCookie,
		RedirectUrl:   redirectURL,
		TaskId:        id.String(),
	}, nil
}

// getSessionFromCache retrieves a session cookie from cache if it exists and hasn't expired.
func (b *labelTaskBusiness) getSessionFromCache(key string) (string, bool) {
	if entry, ok := b.sessionCache.Load(key); ok {
		cached := entry.(*sessionCacheEntry)
		if time.Now().Before(cached.expiresAt) {
			return cached.sessionCookie, true
		}
		// Expired, remove from cache
		b.sessionCache.Delete(key)
	}
	return "", false
}

// setSessionToCache stores a session cookie in cache with expiration time.
// If cookieExpiry is zero, uses default TTL defined by DefaultSessionCacheTTLHours.
func (b *labelTaskBusiness) setSessionToCache(key, sessionCookie string, cookieExpiry time.Time) {
	var expiresAt time.Time

	if !cookieExpiry.IsZero() {
		// Use the actual cookie expiry time from LabelStudio
		expiresAt = cookieExpiry
	} else {
		// Fallback to default TTL if no expiry time provided
		expiresAt = time.Now().Add(time.Duration(labelapi.DefaultSessionCacheTTLHours) * time.Hour)
	}

	b.sessionCache.Store(key, &sessionCacheEntry{
		sessionCookie: sessionCookie,
		expiresAt:     expiresAt,
	})
}

// loginToLabelStudio calls LabelStudio's login API to obtain a session cookie with retry logic.
func (b *labelTaskBusiness) loginToLabelStudio(
	ctx context.Context,
	endpointURL,
	email,
	password string,
) (string, time.Time, error) {
	logger := trace.GetLogger(ctx)

	var lastErr error

	// Retry loop for login attempts
	for attempt := 1; attempt <= labelapi.MaxLoginRetries; attempt++ {
		if attempt > 1 {
			// Wait before retry with exponential backoff
			delay := time.Duration(labelapi.RetryDelayMilliseconds*attempt) * time.Millisecond
			logger.Infof("Retrying LabelStudio login (attempt %d/%d) after %v delay",
				attempt, labelapi.MaxLoginRetries, delay)
			select {
			case <-time.After(delay):
				// Continue with retry
			case <-ctx.Done():
				return "", time.Time{}, fmt.Errorf("context cancelled during retry: %w", ctx.Err())
			}
		}

		sessionCookie, cookieExpiry, err := b.doLoginAttempt(ctx, endpointURL, email, password)
		if err == nil {
			if attempt > 1 {
				logger.Infof("Login succeeded on attempt %d", attempt)
			}
			return sessionCookie, cookieExpiry, nil
		}

		lastErr = err
		logger.Warnf("Login attempt %d failed: %v", attempt, err)
	}

	return "", time.Time{}, fmt.Errorf("login failed after %d attempts: %w", labelapi.MaxLoginRetries, lastErr)
}

// doLoginAttempt performs a single login attempt to LabelStudio.
func (b *labelTaskBusiness) doLoginAttempt(
	ctx context.Context,
	endpointURL,
	email,
	password string,
) (string, time.Time, error) {
	logger := trace.GetLogger(ctx)

	// Step 1: GET /user/login/ to obtain CSRF token and initial cookies
	csrfToken, cookies, err := b.fetchCSRFToken(ctx, endpointURL)
	if err != nil {
		return "", time.Time{}, err
	}

	logger.Debugf("extracted CSRF token: %s", csrfToken)

	// Step 2: POST /user/login/ with credentials and CSRF token
	sessionCookie, cookieExpiry, err := b.submitLoginCredentials(ctx, endpointURL, email, password, csrfToken, cookies)
	if err != nil {
		return "", time.Time{}, err
	}

	logger.Info("successfully obtained session cookie from LabelStudio")
	return sessionCookie, cookieExpiry, nil
}

// fetchCSRFToken retrieves the CSRF token and initial cookies from the login page.
func (b *labelTaskBusiness) fetchCSRFToken(ctx context.Context, endpointURL string) (string, []*http.Cookie, error) {
	logger := trace.GetLogger(ctx)

	// Create HTTP client with timeout
	client := &http.Client{
		Timeout: time.Duration(labelapi.HTTPTimeoutSeconds) * time.Second,
	}

	// GET /user/login/ to obtain CSRF token
	loginPageURL := fmt.Sprintf("%s%s", endpointURL, labelapi.LoginPath)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, loginPageURL, http.NoBody)
	if err != nil {
		return "", nil, fmt.Errorf("failed to create GET request: %w", err)
	}

	resp, err := client.Do(req)
	if err != nil {
		return "", nil, fmt.Errorf("failed to call LabelStudio login page: %w", err)
	}
	defer func() {
		if err := resp.Body.Close(); err != nil {
			logger.Warnf("failed to close response body: %v", err)
		}
	}()

	if resp.StatusCode != http.StatusOK {
		return "", nil, fmt.Errorf("unexpected status code from login page: %d", resp.StatusCode)
	}

	// Extract CSRF token from response body (read only necessary bytes to limit memory usage)
	body, err := io.ReadAll(io.LimitReader(resp.Body, labelapi.CSRFTokenBufferSize))
	if err != nil {
		return "", nil, fmt.Errorf("failed to read login page body: %w", err)
	}

	csrfToken := extractCSRFToken(string(body))
	if csrfToken == "" {
		// Provide more detailed error information for debugging
		bodySize := len(body)
		if bodySize >= int(labelapi.CSRFTokenBufferSize) {
			return "", nil, fmt.Errorf(
				"failed to extract CSRF token from login page (body truncated at %d bytes, may exceed buffer size)",
				labelapi.CSRFTokenBufferSize)
		}
		return "", nil, fmt.Errorf(
			"failed to extract CSRF token from login page (body size: %d bytes)",
			bodySize)
	}

	// Collect cookies from response
	cookies := resp.Cookies()
	return csrfToken, cookies, nil
}

// submitLoginCredentials submits login credentials to LabelStudio and extracts session cookie.
func (b *labelTaskBusiness) submitLoginCredentials(
	ctx context.Context,
	endpointURL,
	email,
	password,
	csrfToken string,
	cookies []*http.Cookie,
) (string, time.Time, error) {
	logger := trace.GetLogger(ctx)

	// Create HTTP client with timeout
	client := &http.Client{
		Timeout: time.Duration(labelapi.HTTPTimeoutSeconds) * time.Second,
	}

	// Prepare login form data
	loginPageURL := fmt.Sprintf("%s%s", endpointURL, labelapi.LoginPath)
	loginData := url.Values{
		labelapi.CSRFTokenFieldName:      {csrfToken},
		labelapi.EmailFieldName:          {email},
		labelapi.PasswordFieldName:       {password},
		labelapi.PersistSessionFieldName: {"true"},
	}

	// Create POST request
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, loginPageURL, strings.NewReader(loginData.Encode()))
	if err != nil {
		return "", time.Time{}, fmt.Errorf("failed to create POST request: %w", err)
	}

	req.Header.Set(labelapi.HeaderContentType, labelapi.ContentTypeFormURLEncoded)
	req.Header.Set(labelapi.HeaderXCSRFToken, csrfToken)

	// Attach cookies from first request
	for _, cookie := range cookies {
		req.AddCookie(cookie)
	}

	// Submit login request
	resp, err := client.Do(req)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("failed to call LabelStudio login API: %w", err)
	}
	defer func() {
		if err := resp.Body.Close(); err != nil {
			logger.Warnf("failed to close response body: %v", err)
		}
	}()

	if resp.StatusCode != http.StatusOK {
		return "", time.Time{}, fmt.Errorf("login failed with status code: %d", resp.StatusCode)
	}

	// Extract session cookie from response
	return b.extractSessionCookie(resp.Cookies(), logger)
}

// extractSessionCookie extracts the session cookie and its expiry time from response cookies.
func (b *labelTaskBusiness) extractSessionCookie(
	cookies []*http.Cookie,
	logger *zap.SugaredLogger,
) (string, time.Time, error) {
	var sessionCookie string
	var cookieExpiry time.Time

	for _, cookie := range cookies {
		if cookie.Name == labelapi.SessionCookieName {
			sessionCookie = cookie.String()
			// Extract the actual expiry time from the cookie if available
			if !cookie.Expires.IsZero() {
				cookieExpiry = cookie.Expires
				logger.Debugf("session cookie expires at: %v", cookieExpiry)
			}
			break
		}
	}

	if sessionCookie == "" {
		return "", time.Time{}, fmt.Errorf("session cookie not found in login response")
	}

	return sessionCookie, cookieExpiry, nil
}

// extractCSRFToken extracts CSRF token from HTML content.
func extractCSRFToken(html string) string {
	// Regex-like extraction for CSRF token
	// Looking for: name="csrfmiddlewaretoken" value="TOKEN"
	startMarker := `name="csrfmiddlewaretoken"`
	valueMarker := `value="`

	startIdx := strings.Index(html, startMarker)
	if startIdx == -1 {
		return ""
	}

	valueIdx := strings.Index(html[startIdx:], valueMarker)
	if valueIdx == -1 {
		return ""
	}

	tokenStart := startIdx + valueIdx + len(valueMarker)
	tokenEnd := strings.Index(html[tokenStart:], `"`)
	if tokenEnd == -1 {
		return ""
	}

	return html[tokenStart : tokenStart+tokenEnd]
}

// convertToLabelTaskConfig converts internal config to proto config.
func convertToLabelTaskConfig(
	labelMode string,
	serviceConfig *labelapi.LabelServiceConfig,
	computeConfig *labelapi.ComputeQuotaConfig,
	ephemeralStorageGiB int,
) (*pb.LabelTaskConfig, error) {
	ephemeralStorage, err := safeInt32Conversion(ephemeralStorageGiB)
	if err != nil {
		return nil, fmt.Errorf("failed to convert ephemeral storage: %w", err)
	}
	config := &pb.LabelTaskConfig{
		LabelMode:                labelMode,
		EphemeralStorageLimitGib: ephemeralStorage,
	}

	if serviceConfig != nil {
		if serviceConfig.PreImportingInference != nil {
			config.PreImportingInference = &pb.InferenceConfig{
				Url:    serviceConfig.PreImportingInference.URL,
				ApiKey: serviceConfig.PreImportingInference.APIKey,
			}
		}

		if serviceConfig.OnlineInference != nil {
			config.OnlineInference = &pb.InferenceConfig{
				Url:    serviceConfig.OnlineInference.URL,
				ApiKey: serviceConfig.OnlineInference.APIKey,
			}
		}
	}

	if computeConfig != nil {
		config.ComputeQuotaConfig = &pbcommon.ComputingQuotaItem{
			ComputingResourceSpec: &pbcommon.ComputingResourceSpec{
				MachineModel:     computeConfig.MachineModel,
				CpuCores:         computeConfig.CPUCores,
				HostMemMib:       computeConfig.HostMemMiB,
				AcceleratorCount: computeConfig.AcceleratorCount,
			},
			Replica:  computeConfig.Replica,
			Priority: computeConfig.Priority,
		}
	}

	return config, nil
}

// convertToProcessContext converts internal process context to proto process context.
func convertToProcessContext(ctx *labelapi.ProcessContext) *pb.ProcessContext {
	if ctx == nil {
		return &pb.ProcessContext{}
	}

	protoCtx := &pb.ProcessContext{
		CurrentStep: ctx.CurrentStep,
		StartedAt:   ctx.StartedAt,
		CompletedAt: ctx.CompletedAt,
		Steps:       make(map[string]*pb.ProcessStepInfo),
	}

	if ctx.Steps != nil {
		for stepName, stepInfo := range ctx.Steps {
			protoCtx.Steps[stepName] = convertToProcessStepInfo(stepInfo)
		}
	}

	return protoCtx
}

// convertToProcessStepInfo converts internal step info to proto step info.
func convertToProcessStepInfo(info *labelapi.ProcessStepInfo) *pb.ProcessStepInfo {
	if info == nil {
		return &pb.ProcessStepInfo{}
	}

	step := &pb.ProcessStepInfo{
		Status:      info.Status,
		Progress:    info.Progress,
		StartedAt:   info.StartedAt,
		CompletedAt: info.CompletedAt,
	}

	if info.BatchInfo != nil {
		step.BatchInfo = &pb.BatchInfo{
			CurrentBatch:          info.BatchInfo.CurrentBatch,
			TotalBatch:            info.BatchInfo.TotalBatch,
			BatchSize:             info.BatchInfo.BatchSize,
			CurrentBatchProcessed: info.BatchInfo.CurrentBatchProcessed,
		}
	}

	return step
}

// UniqueIDs 批量查询所需的唯一 ID 集合
type UniqueIDs struct {
	UserIDs    []int64
	OrgIDs     []types.UUID
	ProjectIDs []types.UUID
	QueueIDs   []types.UUID
	DatasetIDs []types.UUID
	VersionIDs []types.UUID
}

// collectUniqueIDs collects unique IDs from tasks for batch queries
func (b *labelTaskBusiness) collectUniqueIDs(tasks []*labelapi.LabelTaskPO) *UniqueIDs {
	result := &UniqueIDs{}

	userIDSet := make(map[int64]bool)
	orgIDSet := make(map[types.UUID]bool)
	projectIDSet := make(map[types.UUID]bool)
	queueIDSet := make(map[types.UUID]bool)
	datasetIDSet := make(map[types.UUID]bool)
	versionIDSet := make(map[types.UUID]bool)

	for _, task := range tasks {
		if !userIDSet[task.UserID] && task.UserID > 0 {
			userIDSet[task.UserID] = true
			result.UserIDs = append(result.UserIDs, task.UserID)
		}
		if !orgIDSet[task.OrganizationID] {
			orgIDSet[task.OrganizationID] = true
			result.OrgIDs = append(result.OrgIDs, task.OrganizationID)
		}
		if !projectIDSet[task.ProjectID] {
			projectIDSet[task.ProjectID] = true
			result.ProjectIDs = append(result.ProjectIDs, task.ProjectID)
		}
		if !queueIDSet[task.QueueID] {
			queueIDSet[task.QueueID] = true
			result.QueueIDs = append(result.QueueIDs, task.QueueID)
		}
		if !datasetIDSet[task.DatasetID] {
			datasetIDSet[task.DatasetID] = true
			result.DatasetIDs = append(result.DatasetIDs, task.DatasetID)
		}
		if !versionIDSet[task.DatasetVersionID] {
			versionIDSet[task.DatasetVersionID] = true
			result.VersionIDs = append(result.VersionIDs, task.DatasetVersionID)
		}
	}

	return result
}

// getUserNames retrieves usernames for the given user IDs
func (b *labelTaskBusiness) getUserNames(ctx context.Context, userIDs []int64) (map[int64]string, error) {
	logger := trace.GetLogger(ctx)

	if len(userIDs) == 0 {
		return make(map[int64]string), nil
	}

	// Call internal API to get usernames
	userInfoMap, err := authAPI.GetUsersSimplifiedInfo(b.db, userIDs, false)
	if err != nil {
		logger.Errorf("failed to get usernames: %v", err)
		return nil, err
	}

	// Convert to name map
	userNames := make(map[int64]string, len(userInfoMap))
	for userID, userInfo := range userInfoMap {
		userNames[userID] = userInfo.DisplayName
	}

	return userNames, nil
}

// getOrgUnitNames retrieves organization, project and queue names for the given IDs
func (b *labelTaskBusiness) getOrgUnitNames(
	ctx context.Context,
	orgIDs, projectIDs, queueIDs []types.UUID,
) (map[string]*projectAPI.OrgUnitInTree, error) {
	logger := trace.GetLogger(ctx)

	if len(orgIDs) == 0 && len(projectIDs) == 0 && len(queueIDs) == 0 {
		return make(map[string]*projectAPI.OrgUnitInTree), nil
	}

	// Build OrgUnit list for batch query
	orgUnits := make([]*projectAPI.OrgUnit, 0, len(orgIDs)+len(projectIDs)+len(queueIDs))
	for _, id := range orgIDs {
		orgUnits = append(orgUnits, &projectAPI.OrgUnit{Type: types.OrganizationLevel, ID: id})
	}
	for _, id := range projectIDs {
		orgUnits = append(orgUnits, &projectAPI.OrgUnit{Type: types.ProjectLevel, ID: id})
	}
	for _, id := range queueIDs {
		orgUnits = append(orgUnits, &projectAPI.OrgUnit{Type: types.QueueLevel, ID: id})
	}

	// Call ProjectManager API to get names
	orgUnitMap, _, err := projectAPI.GetOrgUnitsWithIDs(b.db, orgUnits, false)
	if err != nil {
		logger.Error("failed to get organization, project and queue names", err)
		return nil, err
	}

	return orgUnitMap, nil
}

// getDatasetVersionNames retrieves dataset and version names using DatasetManager gRPC service
func (b *labelTaskBusiness) getDatasetVersionNames(
	ctx context.Context,
	datasetIDs, versionIDs []types.UUID,
) (map[string]*pbdataset.DatasetVersionInfo, error) {
	logger := trace.GetLogger(ctx)

	if len(datasetIDs) == 0 || len(versionIDs) == 0 || len(datasetIDs) != len(versionIDs) {
		return make(map[string]*pbdataset.DatasetVersionInfo), nil
	}

	// Build request items
	items := make([]*pbdataset.DatasetVersionPair, 0, len(datasetIDs))
	for i := range datasetIDs {
		items = append(items, &pbdataset.DatasetVersionPair{
			DatasetId: datasetIDs[i].String(),
			VersionId: versionIDs[i].String(),
		})
	}

	// Create service header with trace information using utility function
	header := util.CreateServiceHeaderWithTrace(ctx, nil)

	// Call DatasetManager service
	resp, err := b.datasetClient.BatchGetDatasetVersionInfo(ctx, &pbdataset.BatchGetDatasetVersionInfoRequest{
		Header: header,
		Items:  items,
	})
	if err != nil {
		logger.Error("failed to get dataset and version names", err)
		return nil, err
	}

	// Build map keyed by version ID
	result := make(map[string]*pbdataset.DatasetVersionInfo, len(resp.Items))
	for _, item := range resp.Items {
		result[item.VersionId] = item
	}

	return result, nil
}

// convertToListItemWithNames converts LabelTaskPO to LabelTaskListItem with populated names
func (b *labelTaskBusiness) convertToListItemWithNames(
	task *labelapi.LabelTaskPO,
	userNames map[int64]string,
	orgUnitMap map[string]*projectAPI.OrgUnitInTree,
	datasetVersionMap map[string]*pbdataset.DatasetVersionInfo,
) (*pb.LabelTaskListItem, error) {
	if task == nil {
		return &pb.LabelTaskListItem{}, nil
	}

	item := &pb.LabelTaskListItem{
		LabelTaskId:      task.ID.String(),
		CreatedAt:        task.CreatedAt.Format(time.RFC3339),
		DatasetId:        task.DatasetID.String(),
		DatasetVersionId: task.DatasetVersionID.String(),
		Name:             task.Name,
		LabelMode:        task.LabelMode,
		Status:           labelapi.LabelTaskStatus(task.Status).String(),
		UserId:           task.UserID,
		ProjectId:        task.ProjectID.String(),
		OrganizationId:   task.OrganizationID.String(),
		QueueId:          task.QueueID.String(),
		Priority:         task.ComputeQuota.Priority,
	}
	totalDataCount, err := safeInt32Conversion(task.TotalDataCount)
	if err != nil {
		return nil, err
	}
	item.TotalDataCount = totalDataCount

	labeledDataCount, err := safeInt32Conversion(task.LabeledDataCount)
	if err != nil {
		return nil, err
	}
	item.LabeledDataCount = labeledDataCount

	// Fill in names
	if userName, ok := userNames[task.UserID]; ok {
		item.UserName = userName
	}

	if orgInfo, ok := orgUnitMap[task.OrganizationID.String()]; ok {
		item.OrganizationName = orgInfo.Name
	}

	if projInfo, ok := orgUnitMap[task.ProjectID.String()]; ok {
		item.ProjectName = projInfo.Name
	}

	if queueInfo, ok := orgUnitMap[task.QueueID.String()]; ok {
		item.QueueName = queueInfo.Name
	}

	// Fill dataset and version names
	versionKey := task.DatasetVersionID.String()
	if dvInfo, ok := datasetVersionMap[versionKey]; ok {
		item.DatasetName = dvInfo.DatasetName
		item.DatasetVersionName = dvInfo.VersionName
	}

	// Optional fields
	if task.StartedAt != nil {
		item.StartedAt = task.StartedAt.Format(time.RFC3339)
	}

	if task.StoppedAt != nil {
		item.StoppedAt = task.StoppedAt.Format(time.RFC3339)
	}

	return item, nil
}

// convertToGetLabelTaskDetailResponseWithNames converts LabelTaskPO to GetLabelTaskDetailResponse with populated names.
func (b *labelTaskBusiness) convertToGetLabelTaskDetailResponseWithNames(
	task *labelapi.LabelTaskPO,
	userNames map[int64]string,
	orgUnitMap map[string]*projectAPI.OrgUnitInTree,
	datasetVersionMap map[string]*pbdataset.DatasetVersionInfo,
) (*pb.GetLabelTaskDetailResponse, error) {
	if task == nil {
		return &pb.GetLabelTaskDetailResponse{}, nil
	}

	response := &pb.GetLabelTaskDetailResponse{
		LabelTaskId:      task.ID.String(),
		CreatedAt:        task.CreatedAt.Format(time.RFC3339),
		Name:             task.Name,
		Description:      task.Description,
		DatasetId:        task.DatasetID.String(),
		DatasetVersionId: task.DatasetVersionID.String(),
		ServingTaskId:    task.ServingTaskID.String(),
		LabelMode:        task.LabelMode,
		Status:           labelapi.LabelTaskStatus(task.Status).String(),
		UserId:           task.UserID,
		ProjectId:        task.ProjectID.String(),
		OrganizationId:   task.OrganizationID.String(),
		QueueId:          task.QueueID.String(),
		Revision:         task.Revision,
		ErrorMessage:     task.ErrorMessage,
		ErrorStep:        task.ErrorStep,
	}

	totalDataCount, err := safeInt32Conversion(task.TotalDataCount)
	if err != nil {
		return nil, err
	}
	response.TotalDataCount = totalDataCount

	labeledDataCount, err := safeInt32Conversion(task.LabeledDataCount)
	if err != nil {
		return nil, err
	}
	response.LabeledDataCount = labeledDataCount

	ephemeralStorageLimitGib, err := safeInt32Conversion(task.EphemeralStorageLimitGiB)
	if err != nil {
		return nil, err
	}
	response.EphemeralStorageLimitGib = ephemeralStorageLimitGib

	// Fill in names
	if userName, ok := userNames[task.UserID]; ok {
		response.UserName = userName
	}

	if orgInfo, ok := orgUnitMap[task.OrganizationID.String()]; ok {
		response.OrganizationName = orgInfo.Name
	}

	if projInfo, ok := orgUnitMap[task.ProjectID.String()]; ok {
		response.ProjectName = projInfo.Name
	}

	if queueInfo, ok := orgUnitMap[task.QueueID.String()]; ok {
		response.QueueName = queueInfo.Name
	}

	// Fill dataset and version names
	versionKey := task.DatasetVersionID.String()
	if dvInfo, ok := datasetVersionMap[versionKey]; ok {
		response.DatasetName = dvInfo.DatasetName
		response.DatasetVersionName = dvInfo.VersionName
	}

	// Optional fields
	if task.StartedAt != nil {
		response.StartedAt = task.StartedAt.Format(time.RFC3339)
	}

	if task.StoppedAt != nil {
		response.StoppedAt = task.StoppedAt.Format(time.RFC3339)
	}

	if task.AgentHeartbeatAt != nil {
		response.AgentHeartbeatAt = task.AgentHeartbeatAt.Format(time.RFC3339)
	}

	if !task.UpdatedAt.IsZero() {
		response.UpdatedAt = task.UpdatedAt.Format(time.RFC3339)
	}

	// Convert config
	conf, err := convertToLabelTaskConfig(
		task.LabelMode,
		&task.LabelServiceConfig,
		&task.ComputeQuota,
		task.EphemeralStorageLimitGiB,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to convert to label task config")
	}
	response.Config = conf
	// Convert process context
	if task.ProcessContext != nil {
		response.ProcessContext = convertToProcessContext(task.ProcessContext)
	}

	return response, nil
}

func safeInt32Conversion(value int) (int32, error) {
	if value > math.MaxInt32 || value < math.MinInt32 {
		return 0, fmt.Errorf("value %d is out of int32 range", value)
	}
	return int32(value), nil
}

// HeaderAndPermissionCheckResult 请求头部和权限检查结果
type HeaderAndPermissionCheckResult struct {
	Context     context.Context
	Logger      *zap.SugaredLogger
	UserID      int64
	TraceID     string
	AllowManage bool
}

// ValidateLabelTaskOwnershipAndProject validates task ownership and project affiliation.
// If allowManage is true, admin users can skip ownership validation.
func ValidateLabelTaskOwnershipAndProject(
	ctx context.Context,
	taskRepo repo.LabelTaskRepoInterface,
	db *gorm.DB,
	taskID types.UUID,
	userID int64,
	projectID types.UUID,
	allowManage bool,
) (*labelapi.LabelTaskPO, error) {
	// 1. Get task basic info from repo layer (only queries required fields)
	task, err := taskRepo.GetTaskBasicInfo(ctx, db, taskID)
	if err != nil {
		// Check if it's a not found error from repo layer
		if stderrors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.NewRPCErrorf(codes.LabelTaskNotFound, "label task %s not found", taskID)
		}
		return nil, err
	}

	// 2. Admin can skip ownership validation
	if !allowManage {
		// Validate task belongs to current project
		if task.ProjectID != projectID {
			return nil, errors.NewRPCErrorf(
				codes.LabelTaskStateConflict,
				"label task does not belong to current project")
		}

		// Validate task was created by current user
		if task.UserID != userID {
			return nil, errors.NewRPCErrorf(
				codes.PermissionDenied,
				"label task owner mismatch: current user %d, task owner %d",
				userID, task.UserID)
		}
	}

	return task, nil
}
