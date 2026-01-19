package service

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/db"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/util"
	"gitlab.bjuci.io/platform-be/internal/i18n"
	"gitlab.bjuci.io/platform-be/internal/report/model"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/report/usages"

	"google.golang.org/protobuf/types/known/timestamppb"
)

// UsagesLatest action.
func (*ReportService) UsagesLatest(_ context.Context, req *pb.Latest_Request) (*pb.Latest_Response, error) {
	if err := authorized(req.Header, req.ScopeId...); err != nil {
		return nil, err
	}
	only := []string{"scope_id", "machine_id", "priority_id"}
	now, _ := model.Usages().Where(params(req, only...)).Order("created_at DESC").Pick1("created_at").(time.Time)
	sums := util.Map(factCols, func(i int) string { return "sum(" + factCols[i] + ") " + factCols[i] })
	usage, err := model.Usages().Wherekv("created_at", now).Where(params(req, only...)).Select(sums).Finds()
	if err != nil {
		return nil, errors.NewRPCError(codes.DBConnectionFailed, err.Error())
	} else if usage == nil {
		return nil, nil
	}
	pbUsage := msg[pb.Latest_Usage](usage)
	pbUsage.CreatedAt = timestamppb.New(now)
	pbUsage.UsedCpuCoreRatio = divide(pbUsage.UsedCpuCoreNum, pbUsage.LeafCpuCoreNum)
	pbUsage.UsedMemRatio = divide(pbUsage.UsedMemSize, pbUsage.LeafMemSize)
	pbUsage.UsedGpuRatio = divide(pbUsage.UsedGpuNum, pbUsage.LeafGpuNum)
	pbUsage.UsedGpuMemRatio = divide(pbUsage.UsedGpuMemSize, pbUsage.LeafGpuMemSize)
	pbUsage.LeafCpuCoreRatio = divide(pbUsage.LeafCpuCoreNum, pbUsage.CpuCoreNum)
	pbUsage.LeafMemRatio = divide(pbUsage.LeafMemSize, pbUsage.MemSize)
	pbUsage.LeafGpuRatio = divide(pbUsage.LeafGpuNum, pbUsage.GpuNum)
	pbUsage.LeafGpuMemRatio = divide(pbUsage.LeafGpuMemSize, pbUsage.GpuMemSize)
	return &pb.Latest_Response{Usage: pbUsage}, nil
}

// UsagesHistory action.
func (*ReportService) UsagesHistory(_ context.Context, req *pb.History_Request) (*pb.History_Response, error) {
	if err := authorized(req.Header, req.ScopeId...); err != nil {
		return nil, err
	}
	if req.From == nil {
		req.From = timestamppb.New(time.Now().Truncate(1 * time.Hour))
	}
	if req.To == nil {
		req.To = timestamppb.New(time.Now())
	}
	if req.Interval == nil || *req.Interval <= 0 {
		req.Interval = util.Ptr(int32(5 * 60))
	}
	if req.Query == nil {
		req.Query = util.Ptr("")
	}
	only := []string{"scope_id", "machine_id", "priority_id"}
	relation := model.Usages().Where(params(req, only...)).Between(req.From, req.To)
	pbUsages, err := calculate(relation, *req.Interval, *req.Query, req.Header)
	if err != nil {
		return nil, err
	}
	return &pb.History_Response{Usages: pbUsages}, nil
}

func calculate(
	relation *db.Relation[model.Usage], interval int32, query string, header *pbcommon.Header,
) ([]*pb.History_Usage, error) {
	calc := func(expr string, cols ...string) ([]*pb.History_Usage, error) {
		sumCols := util.Map(cols, func(i int) any { return fmt.Sprintf("sum(%s) %s", cols[i], cols[i]) })
		r1 := db.Report().Table("(?) r1", relation.Group("created_at").Select(append(sumCols, "created_at")...).Db)
		bucketCol := fmt.Sprintf("time_bucket('%d'::interval, created_at, CURRENT_DATE) bucket", interval)
		weightCol := fmt.Sprintf("time_weight('LOCF', created_at, %s) weight", expr)
		r2 := db.Report().Table("(?) r2", r1.Group("bucket").Order("1 ASC").Select(bucketCol, weightCol))
		valueCol := fmt.Sprintf("interpolated_average(weight, bucket, '%d'::interval) value", interval)
		rows := []map[string]any{}
		err := r2.Select("bucket created_at", valueCol).Find(&rows).Error
		if err != nil {
			err = errors.NewRPCError(codes.DBConnectionFailed, err.Error())
		}
		return msgs[pb.History_Usage](rows), err
	}
	parts := strings.Split(query, "-") // sample: cpu_core_num-total
	if len(parts) < 2 || !slices.Contains(queryNames, parts[0]) || !slices.Contains(queryKinds, parts[1]) {
		msg := i18n.T(header.AcceptLanguage, i18n.ReportServiceQueryMalformed.ID)
		return nil, errors.NewRPCError(codes.InvalidArguments, msg)
	}
	name := parts[0]
	kind := parts[1]
	switch kind {
	case "total":
		col := name
		return calc(col, col)
	case "used", "leaf":
		col := kind + "_" + name
		return calc(col, col)
	case "used_ratio":
		col, totalCol := "used_"+name, "leaf_"+name
		return calc("CASE WHEN "+totalCol+" > 0 THEN "+col+" / "+totalCol+"::numeric ELSE 0 END", col, totalCol)
	case "leaf_ratio":
		col, totalCol := "leaf_"+name, name
		return calc("CASE WHEN "+totalCol+" > 0 THEN "+col+" / "+totalCol+"::numeric ELSE 0 END", col, totalCol)
	default:
		msg := i18n.T(header.AcceptLanguage, i18n.ReportServiceQueryMalformed.ID)
		return nil, errors.NewRPCError(codes.InvalidArguments, msg)
	}
}

var factCols = []string{
	"cpu_core_num", "mem_size", "gpu_num", "gpu_mem_size",
	"used_cpu_core_num", "used_mem_size", "used_gpu_num", "used_gpu_mem_size",
	"leaf_cpu_core_num", "leaf_mem_size", "leaf_gpu_num", "leaf_gpu_mem_size",
}

var queryNames = []string{
	"cpu_core_num",
	"mem_size",
	"gpu_num",
	"gpu_mem_size",
}

var queryKinds = []string{
	"total",
	"used",
	"leaf",
	"used_ratio",
	"leaf_ratio",
}
