// Package api defines the database models and shared data structures for the label manager module.
// The LabelTask PO defined here is shared by both APIServer and Controller sides.
package api

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
)

// LabelTaskStatus defines the integer status codes for label tasks.
type LabelTaskStatus int

const (
	// LabelTaskStatusInit is the initial state after creation.
	LabelTaskStatusInit LabelTaskStatus = 0
	// LabelTaskStatusPending indicates the task has been submitted and is waiting to deploy.
	LabelTaskStatusPending LabelTaskStatus = 1
	// LabelTaskStatusDeploying indicates the serving task is being deployed.
	LabelTaskStatusDeploying LabelTaskStatus = 2
	// LabelTaskStatusImporting indicates data is being imported into LabelStudio.
	LabelTaskStatusImporting LabelTaskStatus = 3
	// LabelTaskStatusAvailable indicates the task is running and available for annotation.
	LabelTaskStatusAvailable LabelTaskStatus = 4
	// LabelTaskStatusUnavailable indicates the task is temporarily unavailable (e.g. crash-loop).
	LabelTaskStatusUnavailable LabelTaskStatus = 5
	// LabelTaskStatusStopping indicates a stop has been requested.
	LabelTaskStatusStopping LabelTaskStatus = 6
	// LabelTaskStatusStopped indicates the task has been stopped successfully.
	LabelTaskStatusStopped LabelTaskStatus = 7
	// LabelTaskStatusFailed indicates the task has failed unrecoverably.
	LabelTaskStatusFailed LabelTaskStatus = 8
	// LabelTaskStatusDeleting indicates the task is being deleted (transitional state).
	LabelTaskStatusDeleting LabelTaskStatus = 9
)

// String returns the string representation of LabelTaskStatus.
func (s LabelTaskStatus) String() string {
	switch s {
	case LabelTaskStatusInit:
		return "INIT"
	case LabelTaskStatusPending:
		return "PENDING"
	case LabelTaskStatusDeploying:
		return "DEPLOYING"
	case LabelTaskStatusImporting:
		return "IMPORTING"
	case LabelTaskStatusAvailable:
		return "AVAILABLE"
	case LabelTaskStatusUnavailable:
		return "UNAVAILABLE"
	case LabelTaskStatusStopping:
		return "STOPPING"
	case LabelTaskStatusStopped:
		return "STOPPED"
	case LabelTaskStatusFailed:
		return "FAILED"
	default:
		return fmt.Sprintf("UNKNOWN(%d)", s)
	}
}

// CreateLabelTaskAuthContext holds the extracted authentication context for creating label tasks.
// This is used by the service layer to perform permission validation.
type CreateLabelTaskAuthContext struct {
	Header   *pbcommon.Header // Original request header for permission checks
	UserID   int64
	ProjID   types.UUID
	QueueID  types.UUID
	MgmtMode bool
	Priority string // Queue priority level for permission check
}

// DeleteLabelTaskAuthContext holds the extracted authentication context for deleting label tasks.
// This is used by the service layer to perform permission validation.
type DeleteLabelTaskAuthContext struct {
	Header   *pbcommon.Header // Original request header for permission checks
	UserID   int64
	ProjID   types.UUID
	TaskID   types.UUID
	MgmtMode bool
}

// StartLabelTaskAuthContext holds the extracted authentication context for starting label tasks.
// This is used by the service layer to perform permission validation.
type StartLabelTaskAuthContext struct {
	Header   *pbcommon.Header // Original request header for permission checks
	UserID   int64
	ProjID   types.UUID
	TaskID   types.UUID
	MgmtMode bool
}

// StopLabelTaskAuthContext holds the extracted authentication context for stopping label tasks.
// This is used by the service layer to perform permission validation.
type StopLabelTaskAuthContext struct {
	Header   *pbcommon.Header // Original request header for permission checks
	UserID   int64
	ProjID   types.UUID
	TaskID   types.UUID
	MgmtMode bool
}

// LabelMode defines the annotation mode for a label task.
type LabelMode = string

const (
	// LabelModeManual is human-only annotation.
	LabelModeManual LabelMode = "manual"
	// LabelModeOCR uses OCR pre-annotation before import.
	LabelModeOCR LabelMode = "ocr"
	// LabelModeInteractive supports AI-assisted interactive annotation.
	LabelModeInteractive LabelMode = "interactive"
)

// LabelTaskPO is the persistent object for the label_tasks table.
type LabelTaskPO struct {
	types.BaseModel

	// Relations
	DatasetID        types.UUID `gorm:"column:dataset_id"         json:"dataset_id"`
	DatasetVersionID types.UUID `gorm:"column:dataset_version_id" json:"dataset_version_id"`
	ServingTaskID    types.UUID `gorm:"column:serving_task_id"    json:"serving_task_id"`

	// Basic fields
	Name        string `gorm:"column:name"        json:"name"`
	Description string `gorm:"column:description" json:"description"`
	LabelMode   string `gorm:"column:label_mode"  json:"label_mode"`

	// Lifecycle
	Status           int32      `gorm:"column:status"             json:"status"`
	AgentHeartbeatAt *time.Time `gorm:"column:agent_heartbeat_at" json:"agent_heartbeat_at,omitempty"`

	// JSONB config
	LabelServiceConfig LabelServiceConfig `gorm:"column:label_service_config;type:jsonb" json:"label_service_config"`

	// Statistics
	TotalDataCount   int `gorm:"column:total_data_count"   json:"total_data_count"`
	LabeledDataCount int `gorm:"column:labeled_data_count" json:"labeled_data_count"`

	// Process progress (JSONB)
	ProcessContext *ProcessContext `gorm:"column:process_context;type:jsonb" json:"process_context,omitempty"`

	// Error info
	ErrorMessage string `gorm:"column:error_message" json:"error_message"`
	ErrorStep    string `gorm:"column:error_step"    json:"error_step"`

	// Resource & permissions
	UserID         int64      `gorm:"column:user_id"         json:"user_id"`
	ProjectID      types.UUID `gorm:"column:project_id"      json:"project_id"`
	OrganizationID types.UUID `gorm:"column:organization_id" json:"organization_id"`
	QueueID        types.UUID `gorm:"column:queue_id"        json:"queue_id"`

	// Compute config (JSONB)
	ComputeQuota ComputeQuotaConfig `gorm:"column:compute_quota_config;type:jsonb" json:"compute_quota_config"`

	EphemeralStorageLimitGiB int `gorm:"column:ephemeral_storage_limit_gib" json:"ephemeral_storage_limit_gib"`

	// Optimistic lock
	Revision int32 `gorm:"column:revision" json:"revision"`

	// Timestamps
	StartedAt *time.Time `gorm:"column:started_at" json:"started_at,omitempty"`
	StoppedAt *time.Time `gorm:"column:stopped_at" json:"stopped_at,omitempty"`
}

// LabelTaskBasicInfo contains only essential fields for validation and state checks.
// This is used to avoid loading the entire task record when only basic info is needed.
type LabelTaskBasicInfo struct {
	ID             types.UUID      `gorm:"column:id"`
	Status         LabelTaskStatus `gorm:"column:status"`
	UserID         int64           `gorm:"column:user_id"`
	ProjectID      types.UUID      `gorm:"column:project_id"`
	OrganizationID types.UUID      `gorm:"column:organization_id"`
	ServingTaskID  types.UUID      `gorm:"column:serving_task_id"`
	Revision       int32           `gorm:"column:revision"`
}

// TableName returns the database table name.
func (t *LabelTaskPO) TableName() string {
	return "label_tasks"
}

// LabelServiceConfig is the JSONB structure stored in label_service_config column.
type LabelServiceConfig struct {
	// LSInternalID is the LabelStudio project ID.
	LSInternalID int64 `json:"ls_internal_id,omitempty"`
	// EndpointURL is the LabelStudio service URL.
	EndpointURL string `json:"endpoint_url,omitempty"`
	// LSEmail is the LabelStudio email.
	LSEmail string `json:"ls_email,omitempty"`
	// LSPassword is the base64-encoded LabelStudio password.
	LSPassword string `json:"ls_password,omitempty"`
	// LSApiKey is the base64-encoded LabelStudio API key.
	LSApiKey string `json:"ls_api_key,omitempty"`
	// PreImportingInference is the inference config used before import (OCR etc.).
	PreImportingInference *InferenceConfig `json:"pre_importing_inference,omitempty"`
	// OnlineInference is the inference config for interactive AI annotation.
	OnlineInference *InferenceConfig `json:"online_inference,omitempty"`
}

// InferenceConfig holds the configuration for an inference service.
type InferenceConfig struct {
	URL    string `json:"url"`
	APIKey string `json:"api_key,omitempty"`
}

// ComputeQuotaConfig is the JSONB structure for compute_quota_config.
type ComputeQuotaConfig struct {
	MachineModel     string `json:"machine_model"`
	AcceleratorCount int32  `json:"accelerator_count"`
	CPUCores         int32  `json:"cpu_cores"`
	HostMemMiB       int64  `json:"host_mem_mib"`
	Replica          int32  `json:"replica"`
	Priority         string `json:"priority"`
}

// ProcessContext is the JSONB structure for process_context column.
type ProcessContext struct {
	CurrentStep string                      `json:"current_step,omitempty"`
	Steps       map[string]*ProcessStepInfo `json:"steps,omitempty"`
	StartedAt   string                      `json:"started_at,omitempty"`
	CompletedAt string                      `json:"completed_at,omitempty"`
}

// ProcessStepInfo holds progress information for a single processing step.
type ProcessStepInfo struct {
	Status      string     `json:"status"`
	Progress    int32      `json:"progress"`
	StartedAt   string     `json:"started_at,omitempty"`
	CompletedAt string     `json:"completed_at,omitempty"`
	BatchInfo   *BatchInfo `json:"batch_info,omitempty"`
}

// BatchInfo holds batch processing details for a step.
type BatchInfo struct {
	CurrentBatch          int32 `json:"current_batch"`
	TotalBatch            int32 `json:"total_batch"`
	BatchSize             int32 `json:"batch_size"`
	CurrentBatchProcessed int32 `json:"current_batch_processed"`
}

// --- JSONB Scanner/Valuer implementations ---

// Value implements driver.Valuer for LabelServiceConfig.
func (c *LabelServiceConfig) Value() (driver.Value, error) {
	b, err := json.Marshal(c)
	return string(b), err
}

// Scan implements sql.Scanner for LabelServiceConfig.
func (c *LabelServiceConfig) Scan(src any) error {
	return scanJSON(src, c)
}

// Value implements driver.Valuer for ComputeQuotaConfig.
func (c ComputeQuotaConfig) Value() (driver.Value, error) {
	b, err := json.Marshal(c)
	return string(b), err
}

// Scan implements sql.Scanner for ComputeQuotaConfig.
func (c *ComputeQuotaConfig) Scan(src any) error {
	return scanJSON(src, c)
}

// Value implements driver.Valuer for ProcessContext.
func (c ProcessContext) Value() (driver.Value, error) {
	b, err := json.Marshal(c)
	return string(b), err
}

// Scan implements sql.Scanner for ProcessContext.
func (c *ProcessContext) Scan(src any) error {
	return scanJSON(src, c)
}

func scanJSON(src any, dst any) error {
	switch v := src.(type) {
	case string:
		return json.Unmarshal([]byte(v), dst)
	case []byte:
		return json.Unmarshal(v, dst)
	case nil:
		return nil
	default:
		return fmt.Errorf("unsupported type: %T", src)
	}
}

// --- Query Parameters ---

// LabelTaskQueryParams defines the filter parameters for querying label tasks.
type LabelTaskQueryParams struct {
	types.Paging

	// Filter by project
	ProjectIDs     []types.UUID
	OrganizationID types.UUID

	// Optional filters
	DatasetID        types.UUID
	DatasetVersionID types.UUID
	QueueIDs         []types.UUID // Queue ID list for filtering
	Priorities       []string     // Priority filter list (e.g. ["low", "medium", "high"])
	UserID           int64
	Name             string   // fuzzy match
	LabelModes       []string // e.g. ["manual", "ocr"]
	Statuses         []LabelTaskStatus
}

// ParseLabelTaskStatus converts status string to LabelTaskStatus.
func ParseLabelTaskStatus(status string) LabelTaskStatus {
	switch status {
	case "INIT":
		return LabelTaskStatusInit
	case "PENDING":
		return LabelTaskStatusPending
	case "DEPLOYING":
		return LabelTaskStatusDeploying
	case "IMPORTING":
		return LabelTaskStatusImporting
	case "AVAILABLE":
		return LabelTaskStatusAvailable
	case "UNAVAILABLE":
		return LabelTaskStatusUnavailable
	case "STOPPING":
		return LabelTaskStatusStopping
	case "STOPPED":
		return LabelTaskStatusStopped
	case "FAILED":
		return LabelTaskStatusFailed
	default:
		return LabelTaskStatusInit
	}
}
