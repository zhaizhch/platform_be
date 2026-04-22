package codes

import (
	"net/http"

	"google.golang.org/grpc/codes"
)

var (
	/* Fault tolerance related - 150xxx 段 */

	// FaultRecordNotFound 指定的节点故障记录不存在
	FaultRecordNotFound = Factory.RegisterCode(
		"150101",
		"FaultRecordNotFound",
		codes.NotFound,
		http.StatusNotFound,
	)

	// FaultRecordDebounced 重复上报的节点故障事件被防抖规则拒绝
	FaultRecordDebounced = Factory.RegisterCode(
		"150102",
		"FaultRecordDebounced",
		codes.FailedPrecondition,
		http.StatusPreconditionFailed,
	)

	// FaultNodeStillLabeled 节点上仍存在容错屏蔽标签，无法完成归档/再次接单
	FaultNodeStillLabeled = Factory.RegisterCode(
		"150103",
		"FaultNodeStillLabeled",
		codes.FailedPrecondition,
		http.StatusPreconditionFailed,
	)

	// CreateFaultRecordFailed 故障记录写入失败
	CreateFaultRecordFailed = Factory.RegisterCode(
		"150104",
		"CreateFaultRecordFailed",
		codes.Internal,
		http.StatusInternalServerError,
	)

	// ListFaultRecordsFailed 故障记录查询失败
	ListFaultRecordsFailed = Factory.RegisterCode(
		"150105",
		"ListFaultRecordsFailed",
		codes.Internal,
		http.StatusInternalServerError,
	)
)
