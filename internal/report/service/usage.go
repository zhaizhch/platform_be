package service

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/report/db"
	"gitlab.bjuci.io/platform-be/internal/report/helper"
	"gitlab.bjuci.io/platform-be/internal/report/model"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/report/usages"

	"google.golang.org/protobuf/types/known/timestamppb"
)

// UsagesLatest action.
func (*ReportService) UsagesLatest(_ context.Context, req *pb.Latest_Request) (*pb.Latest_Response, error) {
	if ok, err := authorized(req.Header, req.ScopeId); !ok {
		return nil, err
	}
	now := model.Usages().Order("created_at DESC").Pick1("created_at").(time.Time)
	only := []string{"scope_id", "machine_id", "priority_id"}
	sums := helper.Map(factCols, func(i int) string { return "sum(" + factCols[i] + ") " + factCols[i] })
	usages, err := model.Usages().Wherekv("created_at", now).Where(params(req, only...)).Select(sums).Takes()
	if err != nil {
		return nil, errors.NewRPCError(codes.DBConnectionFailed, err.Error())
	} else if len(usages) == 0 {
		return nil, nil
	}
	pbUsage := msg[pb.Latest_Usage](usages[0])
	pbUsage.CreatedAt = timestamppb.New(now)
	pbUsage.UsedCpuCoreRatio = divide(pbUsage.UsedCpuCoreNum, pbUsage.CpuCoreNum)
	pbUsage.UsedMemRatio = divide(pbUsage.UsedMemSize, pbUsage.MemSize)
	pbUsage.UsedGpuRatio = divide(pbUsage.UsedGpuNum, pbUsage.GpuNum)
	pbUsage.UsedGpuMemRatio = divide(pbUsage.UsedGpuMemSize, pbUsage.GpuMemSize)
	pbUsage.SubCpuCoreRatio = divide(pbUsage.SubCpuCoreNum, pbUsage.CpuCoreNum)
	pbUsage.SubMemRatio = divide(pbUsage.SubMemSize, pbUsage.MemSize)
	pbUsage.SubGpuRatio = divide(pbUsage.SubGpuNum, pbUsage.GpuNum)
	pbUsage.SubGpuMemRatio = divide(pbUsage.SubGpuMemSize, pbUsage.GpuMemSize)
	pbUsage.LeafCpuCoreRatio = divide(pbUsage.LeafCpuCoreNum, pbUsage.CpuCoreNum)
	pbUsage.LeafMemRatio = divide(pbUsage.LeafMemSize, pbUsage.MemSize)
	pbUsage.LeafGpuRatio = divide(pbUsage.LeafGpuNum, pbUsage.GpuNum)
	pbUsage.LeafGpuMemRatio = divide(pbUsage.LeafGpuMemSize, pbUsage.GpuMemSize)
	return &pb.Latest_Response{Usage: pbUsage}, nil
}

// UsagesHistory action.
func (*ReportService) UsagesHistory(_ context.Context, req *pb.History_Request) (*pb.History_Response, error) {
	if ok, err := authorized(req.Header, req.ScopeId); !ok {
		return nil, err
	}
	if req.From == nil {
		req.From = timestamppb.New(time.Now().Truncate(1 * time.Hour))
	}
	if req.To == nil {
		req.To = timestamppb.New(time.Now())
	}
	if req.Interval == nil || *req.Interval <= 0 {
		req.Interval = helper.Ptr(int32(5 * 60))
	}
	if req.Query == nil {
		req.Query = helper.Ptr("")
	}
	only := []string{"scope_id", "machine_id", "priority_id"}
	relation := model.Usages().Where(params(req, only...)).Between(req.From, req.To)
	pbUsages, err := calculate(relation, *req.Interval, *req.Query)
	if err != nil {
		return nil, err
	}
	return &pb.History_Response{Usages: pbUsages}, nil
}

func calculate(relation *db.Relation[model.Usage], interval int32, query string) ([]*pb.History_Usage, error) {
	calc := func(expr string) ([]*pb.History_Usage, error) {
		s := "time_bucket('%d'::interval, created_at, CURRENT_DATE) bucket, time_weight('LOCF', created_at, %s) weight"
		relation.Group("bucket").Order("1 ASC").Select(fmt.Sprintf(s, interval, expr))
		s = `SELECT bucket created_at, interpolated_average(weight, bucket, '%d'::interval) value FROM (%s) t`
		sql, vars := relation.SQLVars()
		sql = fmt.Sprintf(s, interval, sql)
		rows, err := db.From[_Row](db.Report().Raw(sql, vars...)).Takes()
		if err != nil {
			err = errors.NewRPCError(codes.DBConnectionFailed, err.Error())
		}
		return msgs[pb.History_Usage](rows), err
	}
	parts := strings.Split(query, "-") // sample: cpu_core_num-total
	if len(parts) < 2 || !slices.Contains(queryNames, parts[0]) || !slices.Contains(queryKinds, parts[1]) {
		return nil, errors.NewRPCError(codes.InvalidArguments, "the query expression is malformed")
	}
	name := parts[0]
	kind := parts[1]
	switch kind {
	case "total":
		return calc(name)
	case "used", "sub", "leaf":
		return calc(kind + "_" + name)
	case "used_ratio", "sub_ratio", "leaf_ratio":
		s := strings.Split(kind, "_")[0] + "_" + name + " / " + name
		return calc("CASE WHEN " + name + " > 0 THEN " + s + " ELSE 0 END")
	default:
		return nil, errors.NewRPCError(codes.InvalidArguments, "the query expression is unknown")
	}
}

type _Row struct {
	CreatedAt time.Time `json:"created_at"`
	Value     float64   `json:"value,omitempty"`
}

var factCols = []string{
	"cpu_core_num", "mem_size", "gpu_num", "gpu_mem_size",
	"used_cpu_core_num", "used_mem_size", "used_gpu_num", "used_gpu_mem_size",
	"sub_cpu_core_num", "sub_mem_size", "sub_gpu_num", "sub_gpu_mem_size",
	"leaf_cpu_core_num", "leaf_mem_size", "leaf_gpu_num", "leaf_gpu_mem_size",
}

var queryNames = []string{
	"cpu_core_num",
	"mem_size",
	"gpu_num",
	"gpu_mem_size",
	"used_cpu_core_num",
	"used_mem_size",
	"used_gpu_num",
	"used_gpu_mem_size",
}

var queryKinds = []string{
	"total",
	"used",
	"sub",
	"leaf",
	"used_ratio",
	"sub_ratio",
	"leaf_ratio",
}
