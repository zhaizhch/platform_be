package domain

import (
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"

	"gitlab.bjuci.io/platform-be/internal/api"
)

type (
	// JobQuotaRequest 任务配额申请
	JobQuotaRequest struct {
		JobID              string                   `json:"job_id"`
		QueueID            string                   `json:"queue_id"`
		Priority           string                   `json:"priority"`
		QuotaItems         []api.ComputingQuotaItem `json:"quota_items"`
		StorageQuotaUsages *StorageQuotaUsage       `json:"storage_quota_usages"`
	}

	// StorageQuotaUsage 存储配额使用量
	StorageQuotaUsage struct {
		UserID     int64  `json:"user_id"`
		ProjectID  string `json:"project_id"`
		AssetType  string `json:"asset_type"`
		AssetID    string `json:"asset_id"`
		UsageBytes int64  `json:"usage_gib"`
		Enforce    bool   `json:"enforce"`
	}
)

var (
	_ sql.Scanner  = new(JobQuotaRequest)
	_ driver.Value = new(JobQuotaRequest)
)

// Scan scan value into Jsonb, implements sql.Scanner interface
func (qr *JobQuotaRequest) Scan(value interface{}) error {
	bytes, ok := value.([]byte)
	if !ok {
		return errors.New(fmt.Sprint("Failed to cast JobQuotaRequest value:", value))
	}
	result := JobQuotaRequest{}
	err := json.Unmarshal(bytes, &result)
	if err != nil {
		return errors.New(fmt.Sprint("Failed to unmarshal JobQuotaRequest value:", value))
	}
	*qr = result
	return nil
}

// Value return json value, implement driver.Valuer interface
//
//nolint:gocritic // 尝试过，这里无法传指针，会导致json解析失败，因此nolint
func (qr JobQuotaRequest) Value() (driver.Value, error) {
	return json.Marshal(qr)
}
