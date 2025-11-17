package service

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/report/model"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/report/priorities"
)

// PrioritiesIndex action.
func (*ReportService) PrioritiesIndex(_ context.Context, req *pb.Index_Request) (*pb.Index_Response, error) {
	priorities, err := model.Priorities().Match(req.Q).Where().Order().Takes()
	if err != nil {
		return nil, errors.NewRPCError(codes.DBConnectionFailed, err.Error())
	}
	return &pb.Index_Response{Priorities: msgs[pb.Index_Priority](priorities)}, nil
}

// PrioritiesShow action.
func (*ReportService) PrioritiesShow(_ context.Context, req *pb.Show_Request) (*pb.Show_Response, error) {
	priority, err := model.Priorities().Finds(req.Id)
	if err != nil {
		return nil, errors.NewRPCError(codes.DBConnectionFailed, err.Error())
	}
	return &pb.Show_Response{Priority: msg[pb.Show_Priority](priority)}, nil
}
