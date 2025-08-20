package domain

import (
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
)

type (
	// todo: 改为使用internal/api里的struct
	JobQuotaRequest struct {
		SubJobCount int32
		QuotaItems  []ComputingQuotaItem
	}
	// todo: 改为使用internal/api里的struct
	ComputingQuotaItem struct {
		Replica               int32
		ComputingResourceSpec ComputingResourceSpec
	}
	// todo: 改为使用internal/api里的struct
	ComputingResourceSpec struct {
		MachineModel     string
		AcceleratorCount int32
		CpuCores         int32
		HostMemMib       int64
	}
)

var _ sql.Scanner = new(JobQuotaRequest)
var _ driver.Value = new(JobQuotaRequest)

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
func (qr *JobQuotaRequest) Value() (driver.Value, error) {
	return json.Marshal(qr)
}
