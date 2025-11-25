package types

import (
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"fmt"

	"github.com/pkg/errors"
)

type (
	// ReplicaStatus 副本状况
	ReplicaStatus struct {
		// ReadyReplicas 就续副本数量(为了向前兼容，ReadyReplicas定义在了别处)
		// ReadyReplicas int
		// 角色状况列表
		RoleStatuses []RoleStatus
	}
	// RoleStatus 角色状况
	RoleStatus struct {
		// Name 角色名称
		Name string
		// ReadyReplicas 就续副本数量
		ReadyReplicas int32
	}
)

var (
	_ sql.Scanner  = new(ReplicaStatus)
	_ driver.Value = new(ReplicaStatus)
)

// Scan scan value into Jsonb, implements sql.Scanner interface
func (rs *ReplicaStatus) Scan(value interface{}) error {
	bytes, ok := value.([]byte)
	if !ok {
		return errors.New(fmt.Sprint("Failed to cast ReplicaStatus value:", value))
	}
	if len(bytes) == 0 {
		return nil
	}

	result := ReplicaStatus{}
	err := json.Unmarshal(bytes, &result)
	if err != nil {
		return errors.New(fmt.Sprint("Failed to unmarshal ReplicaStatus value:", value))
	}
	*rs = result
	return nil
}

// Value return json value, implement driver.Valuer interface
func (rs ReplicaStatus) Value() (driver.Value, error) {
	return json.Marshal(rs)
}
