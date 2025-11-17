package service

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/report/model"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/report/machines"
)

// MachinesIndex action.
func (*ReportService) MachinesIndex(_ context.Context, req *pb.Index_Request) (*pb.Index_Response, error) {
	machines, err := model.Machines().Match(req.Q).Order().Takes()
	if err != nil {
		return nil, errors.NewRPCError(codes.DBConnectionFailed, err.Error())
	}
	return &pb.Index_Response{Machines: msgs[pb.Index_Machine](machines)}, nil
}

// MachinesShow action.
func (*ReportService) MachinesShow(_ context.Context, req *pb.Show_Request) (*pb.Show_Response, error) {
	machine, err := model.Machines().Finds(req.Id)
	if err != nil {
		return nil, errors.NewRPCError(codes.DBConnectionFailed, err.Error())
	}
	return &pb.Show_Response{Machine: msg[pb.Show_Machine](machine)}, nil
}
