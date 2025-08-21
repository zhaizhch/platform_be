package types

import (
	"context"

	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
)

// contextKey 用于在context中存储header的键类型
// 使用私有类型确保键的唯一性，避免冲突
type contextKey string

const (
	// headerContextKey header信息在context中的键
	headerContextKey contextKey = "platformRequestHeader"
)

// WithHeader 将Header信息添加到context中
//
// 这是一个高性能的解决方案，避免了创建临时对象的开销。
// 相比依赖注入方案，每次请求可以减少以下开销：
// - 对象创建开销
// - 类型断言开销
// - 垃圾回收开销
//
// 参数：
// - ctx context.Context：原始上下文
// - header *common.Header：要传递的请求头信息
//
// 返回值：
// - context.Context：包含header信息的新上下文
func WithHeader(ctx context.Context, header *common.Header) context.Context {
	return context.WithValue(ctx, headerContextKey, header)
}

// HeaderFromContext 从context中获取Header信息
//
// 这个方法提供了类型安全的header获取方式，避免了接口转换的运行时开销。
//
// 参数：
// - ctx context.Context：包含header信息的上下文
//
// 返回值：
// - *common.Header：header信息，如果不存在则返回nil
// - bool：是否成功获取到header
func HeaderFromContext(ctx context.Context) (*common.Header, bool) {
	if header, ok := ctx.Value(headerContextKey).(*common.Header); ok {
		return header, true
	}
	return nil, false
}

// MustHeaderFromContext 从context中获取Header信息，如果不存在则panic
//
// 这个方法适用于确定context中必须包含header的场景。
//
// 参数：
// - ctx context.Context：包含header信息的上下文
//
// 返回值：
// - *common.Header：header信息
//
// 异常：
// - 如果context中不包含header信息，则panic
func MustHeaderFromContext(ctx context.Context) *common.Header {
	if header, ok := HeaderFromContext(ctx); ok {
		return header
	}
	panic("header not found in context")
}
