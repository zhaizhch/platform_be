package service

import (
	"errors"

	"gitlab.bjuci.io/platform-be/internal/platformcenter/runtimemanager/api/helper"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/runtimemanager"

	"google.golang.org/protobuf/proto"
)

func buildRuntimeDefinition(req *pb.CreateRuntimeRequest) (*pb.RuntimeDefinition, error) {
	if req == nil {
		return nil, errors.New("input CreateRuntimeRequest is nil")
	}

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

	rtdef := &pb.RuntimeDefinition{
		Name:        req.Name,
		DisplayName: req.DisplayName,
		Description: req.Description,
		RuntimeType: req.RuntimeType,
		Author:      req.Author,
		Builtin:     req.Builtin,
		Deprecated:  false,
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

func updateTopLevelFields(req *pb.UpdateRuntimeRequest, rtdef *pb.RuntimeDefinition) {
	if req.DisplayName != nil {
		rtdef.DisplayName = *req.DisplayName
	}
	if req.Description != nil {
		rtdef.Description = *req.Description
	}
	if req.Tags != nil {
		rtdef.Tags = req.Tags
	}
}

func updateEnvironmentFields(update *pb.RuntimeSpec, def *pb.RuntimeSpec) {
	if update.Envs != nil {
		def.Envs = update.Envs
	}
	if update.Labels != nil {
		def.Labels = update.Labels
	}
	if update.Annotations != nil {
		def.Annotations = update.Annotations
	}
}

func updateExecutionFields(update *pb.RuntimeSpec, def *pb.RuntimeSpec) {
	if update.Image != "" {
		def.Image = update.Image
	}
	if update.Launcher != "" {
		def.Launcher = update.Launcher
	}
	if update.Resources != nil {
		def.Resources = update.Resources
	}
}

func updateCondaFields(update *pb.RuntimeSpec, def *pb.RuntimeSpec) {
	if update.CondaHome != "" {
		def.CondaHome = update.CondaHome
	}
	if update.CondaEnvname != "" {
		def.CondaEnvname = update.CondaEnvname
	}
}

func updateAttributeFields(update *pb.RuntimeSpec, def *pb.RuntimeSpec) {
	if len(update.Attributes) > 0 {
		def.Attributes = update.Attributes
	}
	if len(update.DriverAttributes) > 0 {
		def.DriverAttributes = update.DriverAttributes
	}
}

func updateRuntimeSpec(update *pb.RuntimeSpec, def *pb.RuntimeSpec) {
	updateEnvironmentFields(update, def)
	updateExecutionFields(update, def)
	updateCondaFields(update, def)
	updateAttributeFields(update, def)
}

func updateRuntimeDefinition(req *pb.UpdateRuntimeRequest, rtdef *pb.RuntimeDefinition) error {
	if req == nil || rtdef == nil {
		return errors.New("input UpdateRuntimeRequest or RuntimeDefinition is nil")
	}

	updateTopLevelFields(req, rtdef)

	if req.Definition == nil {
		return helper.ValidateRuntimeDefinition(rtdef)
	}

	if rtdef.Definition == nil {
		rtdef.Definition = &pb.RuntimeSpec{}
	}

	updateRuntimeSpec(req.Definition, rtdef.Definition)

	return helper.ValidateRuntimeDefinition(rtdef)
}

func copyRuntimeDefinition(
	req *pb.CopyCreateRuntimeRequest,
	rtdef *pb.RuntimeDefinition,
) (*pb.RuntimeDefinition, error) {
	if req == nil || rtdef == nil {
		return nil, errors.New("input CopyCreateRuntimeRequest or RuntimeDefinition is nil")
	}

	newDef := &pb.RuntimeDefinition{
		Name:        req.Name,
		DisplayName: req.DisplayName,
		Description: "",
		RuntimeType: rtdef.RuntimeType,
		Author:      rtdef.Author,
		Builtin:     false,
		Deprecated:  false,
		Tags:        rtdef.Tags,
		Definition:  &pb.RuntimeSpec{},
	}

	if req.Header != nil && req.Header.Context != nil {
		newDef.ProjectId = req.Header.Context.ProjectId
	}

	if req.Description != nil {
		newDef.Description = *req.Description
	} else {
		newDef.Description = rtdef.Description
	}

	if req.Tags != nil {
		newDef.Tags = req.Tags
	}

	if rtdef.Definition != nil {
		newDef.Definition = proto.Clone(rtdef.Definition).(*pb.RuntimeSpec)
	}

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

	if err := helper.ValidateRuntimeDefinition(newDef); err != nil {
		return nil, err
	}
	return newDef, nil
}
