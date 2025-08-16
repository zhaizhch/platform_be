package trace

import (
	"context"

	"go.uber.org/zap"
)

type contextKey string

const traceInfoKey = contextKey("traceInfo")

// TraceInfo 结构体
type TraceInfo struct {
	ID   string
	User int64
}

// SetTraceInfo 将包含 TraceID 和 User 的结构体存入 context
func SetTraceInfo(ctx context.Context, traceID string, traceUser int64) context.Context {
	info := TraceInfo{
		ID:   traceID,
		User: traceUser,
	}
	return context.WithValue(ctx, traceInfoKey, info)
}

// GetLogger 从 context 中提取追踪信息，并返回一个带有这些字段的 logger
func GetLogger(ctx context.Context) *zap.SugaredLogger {
	logger := zap.S()

	if value := ctx.Value(traceInfoKey); value != nil {
		if info, ok := value.(TraceInfo); ok {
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
		}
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
