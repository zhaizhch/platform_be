package service

import (
	"errors"

	"gitlab.bjuci.io/platform-be/internal/platformcenter/runtimemanager/api/helper"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/runtimemanager"

	"google.golang.org/protobuf/proto"
)

// BuildRuntimeDefinition 将 CreateRuntimeRequest 转换为 RuntimeDefinition，并实施校验。
// 参数：
//
//	req - 创建运行时的请求对象
//
// 返回值：
//
//	*pb.RuntimeDefinition - 构建的运行时定义对象
//	error - 转换过程中发生的错误
func buildRuntimeDefinition(req *pb.CreateRuntimeRequest) (*pb.RuntimeDefinition, error) {
	if req == nil {
		return nil, errors.New("input CreateRuntimeRequest is nil")
	}

	// 构建 RuntimeSpec
	spec := &pb.RuntimeSpec{
		Envs:             req.Envs,
		Labels:           req.Labels,
		Annotations:      req.Annotations,
		Image:            req.Image,
		Launcher:         req.Launcher,
		CondaHome:        req.CondaHome,
		CondaEnvname:     req.CondaEnvname,
		Resources:        req.Resources,
		Attributes:       req.Attributes,
		DriverAttributes: req.DriverAttributes,
	}

	// 构建 RuntimeDefinition
	rtdef := &pb.RuntimeDefinition{
		Name:        req.Name,
		DisplayName: req.DisplayName,
		Description: req.Description,
		RuntimeType: req.RuntimeType,
		Author:      req.Author,
		Builtin:     req.Builtin,
		Deprecated:  false, // 新建的运行时默认不是过期的
		Tags:        req.Tags,
		Definition:  spec,
	}
	if req.Header != nil && req.Header.Context != nil {
		rtdef.ProjectId = req.Header.Context.ProjectId
	}
	err := helper.ValidateRuntimeDefinition(rtdef)
	if err != nil {
		return nil, err
	}
	return rtdef, nil
}

// updateRuntimeDefinition 将 UpdateRuntimeRequest 转换为 RuntimeDefinition，并实施校验。
// 参数：
//
//	req - 更新运行时的请求对象
//	rtdef - 被更新的运行时定义对象
//
// 返回值：
//
//	error - 转换过程中发生的错误
func updateRuntimeDefinition(req *pb.UpdateRuntimeRequest, rtdef *pb.RuntimeDefinition) error {
	if req == nil || rtdef == nil {
		return errors.New("input UpdateRuntimeRequest or RuntimeDefinition is nil")
	}
	// 顶层字段
	if req.DisplayName != nil {
		rtdef.DisplayName = *req.DisplayName
	}
	if req.Description != nil {
		rtdef.Description = *req.Description
	}
	if req.Tags != nil {
		rtdef.Tags = req.Tags
	}

	// Definition 细粒度合并
	if req.Definition != nil {
		if rtdef.Definition == nil {
			rtdef.Definition = &pb.RuntimeSpec{}
		}
		def := rtdef.Definition
		update := req.Definition

		if update.Envs != nil {
			def.Envs = update.Envs
		}
		if update.Labels != nil {
			def.Labels = update.Labels
		}
		if update.Annotations != nil {
			def.Annotations = update.Annotations
		}
		if update.Image != "" {
			def.Image = update.Image
		}
		if update.Launcher != "" {
			def.Launcher = update.Launcher
		}
		if update.CondaHome != "" {
			def.CondaHome = update.CondaHome
		}
		if update.CondaEnvname != "" {
			def.CondaEnvname = update.CondaEnvname
		}
		if update.Resources != nil {
			def.Resources = update.Resources
		}
		if len(update.Attributes) > 0 {
			def.Attributes = update.Attributes
		}
		if len(update.DriverAttributes) > 0 {
			def.DriverAttributes = update.DriverAttributes
		}
	}

	err := helper.ValidateRuntimeDefinition(rtdef)
	if err != nil {
		return err
	}
	return nil
}

// copyRuntimeDefinition 将 UpdateRuntimeRequest 转换为 RuntimeDefinition，并实施校验。
// 参数：
//
//	req - 拷贝创建运行时的请求对象
//	rtdef - 被拷贝的运行时定义对象
//
// 返回值：
//
//	*pb.RuntimeDefinition - 构建的运行时定义对象
//	error - 转换过程中发生的错误
func copyRuntimeDefinition(
	req *pb.CopyCreateRuntimeRequest,
	rtdef *pb.RuntimeDefinition,
) (*pb.RuntimeDefinition, error) {
	if req == nil || rtdef == nil {
		return nil, errors.New("input CopyCreateRuntimeRequest or RuntimeDefinition is nil")
	}
	// 新建一个 RuntimeDefinition
	newDef := &pb.RuntimeDefinition{
		// id 不拷贝
		Name:        req.Name,
		DisplayName: req.DisplayName,
		Description: "",
		RuntimeType: rtdef.RuntimeType,
		Author:      rtdef.Author,
		Builtin:     false, // 拷贝创建通常不是内置
		Deprecated:  false,
		Tags:        rtdef.Tags,
		Definition:  &pb.RuntimeSpec{},
	}

	if req.Header != nil && req.Header.Context != nil {
		newDef.ProjectId = req.Header.Context.ProjectId
	}

	// Description 优先用 req
	if req.Description != nil {
		newDef.Description = *req.Description
	} else {
		newDef.Description = rtdef.Description
	}

	// Tags 优先用 req
	if req.Tags != nil {
		newDef.Tags = req.Tags
	}

	// Definition 细粒度合并
	if rtdef.Definition != nil {
		// 先拷贝父的 definition
		newDef.Definition = proto.Clone(rtdef.Definition).(*pb.RuntimeSpec)
	}
	// 再用 req 覆盖
	if req.Envs != nil {
		newDef.Definition.Envs = req.Envs
	}
	if req.Image != nil {
		newDef.Definition.Image = req.GetImage()
	}
	if req.Launcher != nil {
		newDef.Definition.Launcher = req.GetLauncher()
	}
	if req.CondaHome != nil {
		newDef.Definition.CondaHome = req.GetCondaHome()
	}
	if req.CondaEnvname != nil {
		newDef.Definition.CondaEnvname = req.GetCondaEnvname()
	}
	if req.Resources != nil {
		newDef.Definition.Resources = req.Resources
	}

	// 校验
	if err := helper.ValidateRuntimeDefinition(newDef); err != nil {
		return nil, err
	}
	return newDef, nil
}
