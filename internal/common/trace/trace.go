// Package trace provides trace information for the request.
package trace

import (
	"context"

	"go.uber.org/zap"
)

// contextKey is the key for the trace information in the context.
type contextKey string

// traceInfoKey is the key for the trace information in the context.
const (
	traceInfoKey contextKey = "traceInfo"
)

// TraceInfo is the structure for the trace information.
type TraceInfo struct { //nolint:revive // name is fine
	ID   string
	User int64
}

// SetTraceInfo sets the trace information in the context.
func SetTraceInfo(ctx context.Context, traceID string, userID int64) context.Context {
	info := TraceInfo{
		ID:   traceID,
		User: userID,
	}
	return context.WithValue(ctx, traceInfoKey, info)
}

// GetLogger gets the trace information from the context and returns a logger with these fields.
func GetLogger(ctx context.Context) *zap.SugaredLogger {
	logger := zap.S()

	if value := ctx.Value(traceInfoKey); value != nil {
		if info, ok := value.(TraceInfo); ok {
			logger = addTraceFieldsToLogger(logger, info)
		}
	}
	return logger
}

func addTraceFieldsToLogger(logger *zap.SugaredLogger, info TraceInfo) *zap.SugaredLogger {
	fields := make([]interface{}, 0, 2)
	if info.ID != "" {
		fields = append(fields, zap.String("trace_id", info.ID))
	}

	// 使用 zap.Int64，并且只在 User ID 有效时（>0）才添加到日志中
	if info.User > 0 {
		fields = append(fields, zap.Int64("user_id", info.User))
	}

	if len(fields) > 0 {
		logger = logger.With(fields...)
	}
	return logger
}

// GetTraceInfo 辅助函数，现在返回的 TraceInfo 结构体中 User 是 int64 类型
func GetTraceInfo(ctx context.Context) (TraceInfo, bool) {
	if value := ctx.Value(traceInfoKey); value != nil {
		if info, ok := value.(TraceInfo); ok {
			return info, true
		}
	}
	return TraceInfo{}, false
}
