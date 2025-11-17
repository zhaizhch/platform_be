package service

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/report/model"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/report/scopes"
)

// ScopesIndex action.
func (svc *ReportService) ScopesIndex(_ context.Context, req *pb.Index_Request) (*pb.Index_Response, error) {
	relation := model.Scopes()
	if req.ScopeId != nil && *req.ScopeId == 0 {
		onlyLevels := []model.LevelEnum{model.PLATFORM, model.ORGANIZATION, model.PROJECT, model.QUEUE}
		relation.Wherekv("level", onlyLevels)
	} else {
		relation.Wherekv("scope_id", req.ScopeId)
	}
	scopes, err := relation.Match(req.Q).Order().Takes()
	if err != nil {
		return nil, errors.NewRPCError(codes.DBConnectionFailed, err.Error())
	}
	return &pb.Index_Response{Scopes: msgs[pb.Index_Scope](scopes)}, nil
}

// ScopesShow action.
func (svc *ReportService) ScopesShow(_ context.Context, req *pb.Show_Request) (*pb.Show_Response, error) {
	scope, err := model.Scopes().Finds(req.Id)
	if err != nil {
		return nil, errors.NewRPCError(codes.DBConnectionFailed, err.Error())
	}
	return &pb.Show_Response{Scope: msg[pb.Show_Scope](scope)}, nil
}
