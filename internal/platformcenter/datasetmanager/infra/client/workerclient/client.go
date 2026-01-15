package workerclient

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/env"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	commonpb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
)

const (
	// StatusError represents a error operation status
	StatusError = "error"
	// StatusSuccess represents a successful operation status
	StatusSuccess = "success"
)

// WorkerClient represents a client for communicating with the worker service
type WorkerClient struct {
	baseURL      string
	httpClient   *http.Client
	serviceToken string
}

// Ensure WorkerClient implements WorkerClientInterface
var _ Interface = &WorkerClient{}

// NewWorkerClient creates a new WorkerClient instance
func NewWorkerClient(baseURL string) *WorkerClient {
	// If no base URL is provided, try to get it from environment variables
	if baseURL == "" {
		baseURL = env.GetEnvOrDefault("WORKER_SERVICE_URL", "http://localhost:8081")
	}

	return &WorkerClient{
		baseURL: baseURL,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
		serviceToken: env.GetServiceTokenWithPrefix(),
	}
}

func (c *WorkerClient) setCommonHeaders(req *http.Request) {
	req.Header.Set("Content-Type", "application/json")
	if c.serviceToken != "" {
		req.Header.Set("Authorization", c.serviceToken)
	}
}

// CreateDataDirectories creates data directories for dataset storage via HTTP POST request
func (c *WorkerClient) CreateDataDirectories(
	ctx context.Context,
	h *commonpb.Header,
	sourceID types.UUID,
	softLinkPath string,
) (*CreateDirectoryResult, error) {
	_ = h
	logger := trace.GetLogger(ctx)

	// Prepare the request payload
	requestData := CreateDataDirRequest{
		SourceID:     sourceID.String(),
		SoftLinkPath: softLinkPath,
	}

	// Marshal the request data to JSON
	jsonData, err := json.Marshal(requestData)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request data: %w", err)
	}

	// Log the JSON data for debugging
	logger.Debugf("Request JSON data: %s", string(jsonData))

	// Create the HTTP request
	requestURL := fmt.Sprintf("%s/internalapi/v2/datasets/createDataDir", c.baseURL)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, requestURL, bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, fmt.Errorf("failed to create HTTP request: %w", err)
	}

	// Set headers
	c.setCommonHeaders(req)

	// Execute the HTTP request
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to execute HTTP request: %w", err)
	}
	defer func() {
		if err := resp.Body.Close(); err != nil {
			// Log the error but don't return it since we've already processed the response
			logger := trace.GetLogger(ctx)
			logger.Debugf("Failed to close response body: %v", err)
		}
	}()

	// Read the response body
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response body: %w", err)
	}

	// Check for non-success status codes
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("request failed with status %d: %s", resp.StatusCode, string(body))
	}

	// Unmarshal the response
	var result CreateDirectoryResult
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("failed to unmarshal response: %w", err)
	}

	return &result, nil
}

// CleanUpDirectories cleans up data directories via HTTP POST request
func (c *WorkerClient) CleanUpDirectories(
	ctx context.Context,
	h *commonpb.Header,
	dataPath string,
	softLinkPath string,
) error {
	_ = h
	logger := trace.GetLogger(ctx)

	// Prepare the request payload
	requestData := CleanUpDataDirRequest{
		DataPath:     dataPath,
		SoftLinkPath: softLinkPath,
	}

	// Marshal the request data to JSON
	jsonData, err := json.Marshal(requestData)
	if err != nil {
		return fmt.Errorf("failed to marshal request data: %w", err)
	}

	// Create the HTTP request
	requestURL := fmt.Sprintf("%s/internalapi/v2/datasets/cleanupDataDir", c.baseURL)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, requestURL, bytes.NewBuffer(jsonData))
	if err != nil {
		return fmt.Errorf("failed to create HTTP request: %w", err)
	}

	// Set headers
	c.setCommonHeaders(req)

	// Execute the HTTP request
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("failed to execute HTTP request: %w", err)
	}
	defer func() {
		if err := resp.Body.Close(); err != nil {
			// Log the error but don't return it since we've already processed the response
			logger.Debugf("Failed to close response body: %v", err)
		}
	}()

	// Read the response body
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("failed to read response body: %w", err)
	}

	// Check for non-success status codes
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("request failed with status %d: %s", resp.StatusCode, string(body))
	}

	// For cleanup operations, we typically don't expect a response body,
	// but if there is one, and it indicates an error, we should handle it
	if len(body) > 0 {
		return c.handleCleanupResponseBody(body)
	}

	return nil
}

// handleCleanupResponseBody processes the response body from cleanup operations
// and extracts error information if present
func (c *WorkerClient) handleCleanupResponseBody(body []byte) error {
	var result map[string]interface{}
	if err := json.Unmarshal(body, &result); err != nil {
		// If we can't unmarshal the response, it's not necessarily an error
		return nil
	}

	// Check if the response indicates an error status
	status, ok := result["status"]
	if !ok {
		// No status field, not necessarily an error
		return nil
	}

	if status != "error" {
		// Status is not an error, so this is a successful response
		return nil
	}

	// Status is error, try to extract the error message
	if message, ok := result["message"]; ok {
		return fmt.Errorf("cleanup failed: %s", message)
	}

	return fmt.Errorf("cleanup failed with status: %s", status)
}

// DeleteDatasetAsync asynchronously deletes dataset versions via HTTP POST request
func (c *WorkerClient) DeleteDatasetAsync(
	ctx context.Context,
	h *commonpb.Header,
	req *AsyncDeleteRequest,
) error {
	_ = h

	// Marshal the request data to JSON
	jsonData, err := json.Marshal(req)
	if err != nil {
		return fmt.Errorf("failed to marshal request data: %w", err)
	}

	// Create the HTTP request
	requestURL := fmt.Sprintf("%s/internalapi/v2/datasets/deleteAsync", c.baseURL)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, requestURL, bytes.NewBuffer(jsonData))
	if err != nil {
		return fmt.Errorf("failed to create HTTP request: %w", err)
	}

	// Set headers
	c.setCommonHeaders(httpReq)

	// Execute the HTTP request
	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return fmt.Errorf("failed to execute HTTP request: %w", err)
	}
	defer func() {
		if err := resp.Body.Close(); err != nil {
			// Log the error but don't return it since we've already processed the response
			logger := trace.GetLogger(ctx)
			logger.Debugf("Failed to close response body: %v", err)
		}
	}()

	// Read the response body
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("failed to read response body: %w", err)
	}

	// Check for non-success status codes
	// 202 Accepted is the expected success response
	if resp.StatusCode != http.StatusAccepted && resp.StatusCode != http.StatusInternalServerError {
		return fmt.Errorf("request failed with status %d: %s", resp.StatusCode, string(body))
	}

	// For 500 Internal Server Error, return the error details
	if resp.StatusCode == http.StatusInternalServerError {
		return c.handleInternalServerError(body, resp.StatusCode)
	}

	// For 202 Accepted, the request was accepted for processing
	// No specific response body is expected
	return nil
}

// handleInternalServerError processes Internal Server Error responses and extracts detailed error messages
func (c *WorkerClient) handleInternalServerError(body []byte, statusCode int) error {
	var errorResponse map[string]interface{}
	if err := json.Unmarshal(body, &errorResponse); err != nil {
		return fmt.Errorf("request failed with status %d: %s", statusCode, string(body))
	}

	// Try to extract a detailed error message
	if detail, ok := errorResponse["detail"]; ok {
		if detailMap, ok := detail.(map[string]interface{}); ok {
			if message, ok := detailMap["message"]; ok {
				return fmt.Errorf("delete failed: %s", message)
			}
		}
	}

	// Return generic error if a detailed message not found
	return fmt.Errorf("request failed with status %d: %s", statusCode, string(body))
}

// ListFiles lists files in a dataset version directory via HTTP GET request
func (c *WorkerClient) ListFiles(
	ctx context.Context,
	h *commonpb.Header,
	datasetID string,
	versionID string,
	req *ListFilesRequest,
) (*ListFilesResponse, error) {
	_ = h
	logger := trace.GetLogger(ctx)

	// Build request body for storage_path and relative_path
	requestBody := struct {
		StoragePath  string `json:"storage_path,omitempty"`
		RelativePath string `json:"relative_path,omitempty"`
		Page         int    `json:"page"`
		PageSize     int    `json:"page_size"`
		IsCache      bool   `json:"is_cache,omitempty"`
	}{
		StoragePath:  req.StoragePath,
		RelativePath: req.RelativePath,
		Page:         req.Page,
		PageSize:     req.PageSize,
		IsCache:      req.IsCache,
	}

	// Marshal a request body to JSON
	jsonBody, err := json.Marshal(requestBody)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request body: %w", err)
	}

	// Log the request body for debugging
	logger.Debugf("ListFiles request body: %s", string(jsonBody))

	// Create the HTTP request with query parameters and body
	requestURL := fmt.Sprintf(
		"%s/internalapi/v2/datasets/%s/versions/%s",
		c.baseURL,
		datasetID,
		versionID,
	)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, requestURL, bytes.NewBuffer(jsonBody))
	if err != nil {
		return nil, fmt.Errorf("failed to create HTTP request: %w", err)
	}

	// Set headers
	c.setCommonHeaders(httpReq)

	// Execute the HTTP request
	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("failed to execute HTTP request: %w", err)
	}
	defer func() {
		if err := resp.Body.Close(); err != nil {
			// Log the error but don't return it since we've already processed the response
			logger.Debugf("Failed to close response body: %v", err)
		}
	}()

	// Read the response body
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response body: %w", err)
	}

	// Check for non-success status codes
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("request failed with status %d: %s", resp.StatusCode, string(body))
	}

	// Parse the response
	var listFilesResponse ListFilesResponse
	if err := json.Unmarshal(body, &listFilesResponse); err != nil {
		return nil, fmt.Errorf("failed to unmarshal response: %w", err)
	}

	// Check if the status is success
	if listFilesResponse.Status != StatusSuccess {
		return nil, fmt.Errorf("request failed with status: %s", listFilesResponse.Status)
	}

	return &listFilesResponse, nil
}

// GetDirectorySize gets the size of a directory via HTTP POST request
func (c *WorkerClient) GetDirectorySize(
	ctx context.Context,
	h *commonpb.Header,
	req *GetDirectorySizeRequest,
) (*DirectorySizeResult, error) {
	_ = h
	logger := trace.GetLogger(ctx)

	// Build request body
	requestBody := struct {
		StoragePath string `json:"storage_path"`
	}{
		StoragePath: req.StoragePath,
	}

	// Marshal the request body to JSON
	jsonBody, err := json.Marshal(requestBody)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request body: %w", err)
	}

	// Log the request body for debugging
	logger.Debugf("GetDirectorySize request body: %s", string(jsonBody))

	// Create the HTTP request
	requestURL := fmt.Sprintf("%s/internalapi/v2/datasets/datasize", c.baseURL)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, requestURL, bytes.NewBuffer(jsonBody))
	if err != nil {
		return nil, fmt.Errorf("failed to create HTTP request: %w", err)
	}

	// Set headers
	c.setCommonHeaders(httpReq)

	// Execute the HTTP request
	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("failed to execute HTTP request: %w", err)
	}
	defer func() {
		if err := resp.Body.Close(); err != nil {
			// Log the error but don't return it since we've already processed the response
			logger.Debugf("Failed to close response body: %v", err)
		}
	}()

	// Read the response body
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response body: %w", err)
	}

	// Check for non-success status codes
	if resp.StatusCode != http.StatusOK {
		return nil, parseWorkerError(resp.StatusCode, body)
	}

	// Parse the response
	var directorySizeResponse DirectorySizeResult
	if err := json.Unmarshal(body, &directorySizeResponse); err != nil {
		return nil, fmt.Errorf("failed to unmarshal response: %w", err)
	}

	return &directorySizeResponse, nil
}

// httpRequestHelper is a generic helper function to make HTTP requests and parse responses
func (c *WorkerClient) httpRequestHelper(
	ctx context.Context,
	method string,
	url string,
	jsonBody []byte,
	response interface{},
) error {
	logger := trace.GetLogger(ctx)
	// Create the HTTP request
	httpReq, err := http.NewRequestWithContext(ctx, method, url, bytes.NewBuffer(jsonBody))
	if err != nil {
		return fmt.Errorf("failed to create HTTP request: %w", err)
	}

	// Set headers
	c.setCommonHeaders(httpReq)

	// Execute the HTTP request
	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return fmt.Errorf("failed to execute HTTP request: %w", err)
	}
	defer func() {
		if err := resp.Body.Close(); err != nil {
			// Log the error but don't return it since we've already processed the response
			logger.Debugf("Failed to close response body: %v", err)
		}
	}()

	// Read the response body
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("failed to read response body: %w", err)
	}

	// Check for non-success status codes
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("request failed with status %d: %s", resp.StatusCode, string(body))
	}

	// Parse the response
	if err := json.Unmarshal(body, response); err != nil {
		return fmt.Errorf("failed to unmarshal response: %w", err)
	}

	return nil
}

// CompleteUpload completes the dataset upload process by moving files from cache to final directory
func (c *WorkerClient) CompleteUpload(
	ctx context.Context,
	h *commonpb.Header,
	datasetID string,
	versionID string,
	req *CompleteUploadRequest,
) (*CompleteUploadResponse, error) {
	_ = h
	logger := trace.GetLogger(ctx)

	// Marshal a request body to JSON
	jsonBody, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request body: %w", err)
	}

	// Log the request body for debugging
	logger.Debugf("CompleteUpload request body: %s", string(jsonBody))

	// Create the HTTP request URL
	requestURL := fmt.Sprintf(
		"%s/internalapi/v2/datasets/%s/versions/%s/uploadCompleted",
		c.baseURL,
		datasetID,
		versionID,
	)

	// Create response object
	var response CompleteUploadResponse

	// Make the HTTP request
	if err := c.httpRequestHelper(ctx, http.MethodPost, requestURL, jsonBody, &response); err != nil {
		return nil, err
	}

	// Check if the status is success
	if response.Status != StatusSuccess {
		return nil, fmt.Errorf("request failed with status: %s", response.Status)
	}

	return &response, nil
}

// UploadFiles uploads dataset files based on the provided request information
func (c *WorkerClient) UploadFiles(
	ctx context.Context,
	h *commonpb.Header,
	datasetID string,
	versionID string,
	req *UploadFilesRequest,
) (*UploadFilesResult, error) {
	_ = h
	logger := trace.GetLogger(ctx)

	// Marshal a request body to JSON
	jsonBody, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request body: %w", err)
	}

	// Log the request body for debugging
	logger.Debugf("UploadFiles request body: %s", string(jsonBody))

	// Create the HTTP request URL
	requestURL := fmt.Sprintf(
		"%s/internalapi/v2/datasets/%s/versions/%s/upload",
		c.baseURL,
		datasetID,
		versionID,
	)

	// Create response object
	var response UploadFilesResult

	// Make the HTTP request
	if err := c.httpRequestHelper(ctx, http.MethodPost, requestURL, jsonBody, &response); err != nil {
		return nil, err
	}

	// Check if the status is success
	if response.Status != StatusSuccess {
		return nil, fmt.Errorf("request failed with status: %s", response.Status)
	}

	return &response, nil
}

// DeleteFiles deletes files from a dataset version directory via HTTP PUT request
func (c *WorkerClient) DeleteFiles(
	ctx context.Context,
	h *commonpb.Header,
	datasetID string,
	versionID string,
	req *DeleteFilesRequest,
) (*DeleteFilesResult, error) {
	_ = h
	logger := trace.GetLogger(ctx)

	// Marshal a request body to JSON
	jsonBody, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request body: %w", err)
	}

	// Log the request body for debugging
	logger.Debugf("DeleteFiles request body: %s", string(jsonBody))

	// Create the HTTP request URL
	requestURL := fmt.Sprintf(
		"%s/internalapi/v2/datasets/%s/versions/%s",
		c.baseURL,
		datasetID,
		versionID,
	)

	// Create response object
	var response DeleteFilesResult

	// Make the HTTP request
	if err := c.httpRequestHelper(ctx, http.MethodPut, requestURL, jsonBody, &response); err != nil {
		return nil, err
	}

	// Check if the status is success
	if response.Status != StatusSuccess {
		return nil, fmt.Errorf("request failed with status: %s", response.Status)
	}

	return &response, nil
}

// parseWorkerError attempts to parse the worker service error response
// and returns a more descriptive error. If parsing fails, it returns the original error.
func parseWorkerError(statusCode int, body []byte) error {
	// Try to parse as WorkerErrorResponse
	var workerErr WorkerErrorResponse
	if err := json.Unmarshal(body, &workerErr); err != nil {
		// If parsing fails, return the original error format
		return fmt.Errorf("request failed with status %d: %s", statusCode, string(body))
	}

	// If we successfully parsed the error response, construct a more descriptive error
	if workerErr.Detail.Message != "" {
		if workerErr.Detail.ErrorCode != "" {
			return fmt.Errorf("request failed with status %d: %s (error_code: %s)",
				statusCode, workerErr.Detail.Message, workerErr.Detail.ErrorCode)
		}
		return fmt.Errorf("request failed with status %d: %s",
			statusCode, workerErr.Detail.Message)
	}

	// Fallback to original format
	return fmt.Errorf("request failed with status %d: %s", statusCode, string(body))
}
