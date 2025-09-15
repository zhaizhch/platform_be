// Package helper provides the runtime manager helper functions.
package helper

import (
	"errors"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/runtimemanager/api"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/runtimemanager"

	"google.golang.org/protobuf/encoding/protojson"
	"gorm.io/datatypes"
)

// RuntimePOFromSchema 将 protobuf 的 RuntimeDefinition 转换为数据库持久化对象 RuntimePO。
// 参数：
//
//	rtdef - protobuf 定义的运行时对象
//
// 返回值：
//
//	*api.RuntimePO - 数据库存储对象
//	error - 转换过程中发生的错误
func RuntimePOFromSchema(rtdef *pb.RuntimeDefinition) (*api.RuntimePO, error) {
	if rtdef == nil {
		return nil, errors.New("input RuntimeDefinition is nil")
	}
	def := rtdef.Definition
	if def == nil {
		def = &pb.RuntimeSpec{}
	}
	defBytes, err := protojson.Marshal(def)
	if err != nil {
		return nil, err
	}

	var tagsBytes []byte
	if rtdef.Tags != nil {
		tagsBytes, err = protojson.Marshal(rtdef.Tags)
		if err != nil {
			return nil, err
		}
	}

	// 创建 RuntimePO 对象
	runtimePO := &api.RuntimePO{
		Name:        rtdef.Name,
		DisplayName: rtdef.DisplayName,
		Description: rtdef.Description,
		RuntimeType: rtdef.RuntimeType,
		Author:      rtdef.Author,
		Builtin:     rtdef.Builtin,
		Deprecated:  rtdef.Deprecated,
		ProjectID:   rtdef.ProjectId,
		Tags:        datatypes.JSON(tagsBytes),
		Definition:  datatypes.JSON(defBytes),
	}

	// 处理 ID 字段
	if rtdef.Id != "" {
		id, err := types.ParseUUID(rtdef.Id)
		if err != nil {
			return nil, err
		}
		runtimePO.ID = id
	}

	// 处理时间戳字段
	if rtdef.CreatedAt != "" {
		createdAt, err := time.Parse(time.RFC3339, rtdef.CreatedAt)
		if err != nil {
			return nil, err
		}
		runtimePO.CreatedAt = createdAt
	}

	if rtdef.UpdatedAt != "" {
		updatedAt, err := time.Parse(time.RFC3339, rtdef.UpdatedAt)
		if err != nil {
			return nil, err
		}
		runtimePO.UpdatedAt = updatedAt
	}

	return runtimePO, nil
}

// RuntimePOToSchema 将数据库持久化对象 RuntimePO 转换为 protobuf 的 RuntimeDefinition。
// 参数：
//
//	po - 数据库存储对象
//
// 返回值：
//
//	*pb.RuntimeDefinition - protobuf 定义的运行时对象
//	error - 转换过程中发生的错误
func RuntimePOToSchema(po *api.RuntimePO) (*pb.RuntimeDefinition, error) {
	if po == nil {
		return nil, errors.New("input RuntimePO is nil")
	}
	spec := &pb.RuntimeSpec{}
	if len(po.Definition) > 0 && string(po.Definition) != "null" {
		if err := protojson.Unmarshal(po.Definition, spec); err != nil {
			return nil, err
		}
	}

	tags := &pb.RuntimeTags{}
	if len(po.Tags) > 0 && string(po.Tags) != "null" {
		if err := protojson.Unmarshal(po.Tags, tags); err != nil {
			return nil, err
		}
	}

	// 处理时间戳字段，如果为空则返回空字符串
	var createdAt, updatedAt string
	if !po.CreatedAt.IsZero() {
		createdAt = po.CreatedAt.Format(time.RFC3339)
	}
	if !po.UpdatedAt.IsZero() {
		updatedAt = po.UpdatedAt.Format(time.RFC3339)
	}

	return &pb.RuntimeDefinition{
		Id:          po.ID.String(),
		Name:        po.Name,
		DisplayName: po.DisplayName,
		Description: po.Description,
		RuntimeType: po.RuntimeType,
		Author:      po.Author,
		Builtin:     po.Builtin,
		Deprecated:  po.Deprecated,
		ProjectId:   po.ProjectID,
		Tags:        tags,
		Definition:  spec,
		CreatedAt:   createdAt,
		UpdatedAt:   updatedAt,
	}, nil
}
