package calcserver

import (
	"context"
	"fmt"
	"log"
	"time"

	grpcClient "bjuci/internal/common/client"
	"bjuci/internal/common/interceptor/timeout"
	"bjuci/internal/common/server"
	"bjuci/internal/common/types"
	pb "bjuci/proto/demo/v1"

	"github.com/prometheus/client_golang/prometheus"
	"google.golang.org/grpc"
)

var _ server.AirsService = &CalcService{}

// Options struct.
type Options struct {
	AddServiceEndpoint   string
	SubServiceEndpoint   string
	MultiServiceEndpoint string
}

// CalcService struct.
type CalcService struct {
	server.AirsServiceBase

	pb.UnimplementedCalcServiceServer

	opts Options
}

// NewCalcService return new CalcService which initialized by opts.
func NewCalcService(opts Options) server.AirsService {
	return &CalcService{opts: opts}
}

// CollectMetrics just return empty for now.
func (s *CalcService) CollectMetrics() []prometheus.Collector {
	return []prometheus.Collector{}
}

// AttachToServer binds CalcService to grpc server.
func (s *CalcService) AttachToServer(server *grpc.Server) {
	pb.RegisterCalcServiceServer(server, s)
}

// ServiceName return service name
func (s *CalcService) ServiceName() string {
	return types.CalcCalcService
}

// CallAdd main add logic.
func (s *CalcService) CallAdd(ctx context.Context, trace *pb.Trace, lhs, rhs int32) (int32, error) {
	conn, err := grpc.NewClient(s.opts.AddServiceEndpoint, grpcClient.GrpcDialOptions(grpcClient.SetGrpcDialOptionParams(timeout.InfinityTimeout))...)
	if err != nil {
		log.Fatalf("did not connect: %v", err)
	}
	defer conn.Close()
	client := pb.NewAddServiceClient(conn)

	res, err := client.Add(ctx, &pb.AddRequest{Trace: trace, Lhs: lhs, Rhs: rhs})
	if err != nil {
		// return RPCError directly
		return 0, err
	}

	s.AirsServiceBase.AddDownwardClientConn("addservice", conn)

	return res.Result, nil
}

// CallSub main sub logic.
func (s *CalcService) CallSub(ctx context.Context, trace *pb.Trace, lhs, rhs int32) (int32, error) {
	conn, err := grpc.NewClient(s.opts.SubServiceEndpoint, grpcClient.GrpcDialOptions(grpcClient.SetGrpcDialOptionParams(timeout.InfinityTimeout))...)
	if err != nil {
		log.Fatalf("did not connect: %v", err)
	}
	defer conn.Close()
	client := pb.NewSubServiceClient(conn)

	res, err := client.Sub(ctx, &pb.SubRequest{Trace: trace, Lhs: lhs, Rhs: rhs})
	if err != nil {
		var fail CalcFailure
		fail.reason = fmt.Sprintf("call Sub(%v, %v) failed.", lhs, rhs)
		return 0, fail
	}

	s.AirsServiceBase.AddDownwardClientConn("subservice", conn)

	return res.Result, nil
}

// CallMultiply main multi logic.
func (s *CalcService) CallMultiply(ctx context.Context, trace *pb.Trace, lhs, rhs int32) (int32, error) {
	conn, err := grpc.NewClient(s.opts.MultiServiceEndpoint, grpcClient.GrpcDialOptions(grpcClient.SetGrpcDialOptionParams(timeout.InfinityTimeout))...)
	if err != nil {
		log.Fatalf("did not connect: %v", err)
	}
	defer conn.Close()
	client := pb.NewMultiServiceClient(conn)

	res, err := client.Multiply(ctx, &pb.MultiplyRequest{Trace: trace, Lhs: lhs, Rhs: rhs})
	if err != nil {
		var fail CalcFailure
		fail.reason = fmt.Sprintf("call Multiply(%v, %v) failed.", lhs, rhs)
		return 0, fail
	}

	s.AirsServiceBase.AddDownwardClientConn("multiservice", conn)

	return res.Result, nil
}

func (s *CalcService) getCalcFunc(traceID string) CalcFunc {
	trace := pb.Trace{Id: traceID}

	return func(op Operator, lhs int32, rhs int32) (int32, error) {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()

		switch op {
		case ADD:
			return s.CallAdd(ctx, &trace, lhs, rhs)
		case SUB:
			return s.CallSub(ctx, &trace, lhs, rhs)
		case MUL:
			return s.CallMultiply(ctx, &trace, lhs, rhs)
		}

		failReason := fmt.Sprintf("unknown operator: %v", op)
		return 0, CalcFailure{reason: failReason}
	}
}

// Calculate main logic for Calculation.
func (s *CalcService) Calculate(ctx context.Context, request *pb.CalculateRequest) (*pb.CalculateResponse, error) {
	placeholder := make(map[string]int32)
	placeholder["x"] = request.X
	placeholder["y"] = request.Y
	placeholder["z"] = request.Z

	result, err := EvalExpression(request.Expression, placeholder, s.getCalcFunc(request.Trace.Id))
	reply := pb.CalculateResponse{Result: result}

	return &reply, err
}
