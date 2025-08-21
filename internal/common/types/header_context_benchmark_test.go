package types

import (
	"context"
	"testing"

	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
)

// 模拟的usecase结构体
type mockUsecase struct {
	client interface{}
}

func (m *mockUsecase) WithExternalClient(client interface{}) *mockUsecase {
	return &mockUsecase{client: client}
}

// 模拟的客户端包装器
type mockClientWrapper struct {
	baseClient interface{}
	header     *common.Header
}

func newMockClientWrapper(baseClient interface{}, header *common.Header) *mockClientWrapper {
	return &mockClientWrapper{
		baseClient: baseClient,
		header:     header,
	}
}

// BenchmarkContextApproach 测试context传递方案的性能
func BenchmarkContextApproach(b *testing.B) {
	header := &common.Header{
		Token: "test-token",
		User: &common.User{
			Id:       1001,
			Username: "test-user",
		},
		Context: &common.Context{
			OrganizationId: "org-123",
			ProjectId:      "proj-456",
		},
	}

	b.ResetTimer()
	b.ReportAllocs()

	for i := 0; i < b.N; i++ {
		ctx := context.Background()

		// 使用context传递header（推荐方案）
		ctx = WithHeader(ctx, header)

		// 模拟业务逻辑
		if h, ok := HeaderFromContext(ctx); ok {
			_ = h // 使用header
		}
	}
}

// BenchmarkDependencyInjectionApproach 测试依赖注入方案的性能
func BenchmarkDependencyInjectionApproach(b *testing.B) {
	header := &common.Header{
		Token: "test-token",
		User: &common.User{
			Id:       1001,
			Username: "test-user",
		},
		Context: &common.Context{
			OrganizationId: "org-123",
			ProjectId:      "proj-456",
		},
	}

	usecase := &mockUsecase{}
	baseClient := "mock-client"

	b.ResetTimer()
	b.ReportAllocs()

	for i := 0; i < b.N; i++ {
		// 创建临时客户端和usecase（原方案）
		clientWithHeader := newMockClientWrapper(baseClient, header)
		tempUsecase := usecase.WithExternalClient(clientWithHeader)

		// 模拟业务逻辑
		_ = tempUsecase
	}
}

// TestHeaderContext 验证header context功能的正确性
func TestHeaderContext(t *testing.T) {
	header := &common.Header{
		Token: "test-token",
		User: &common.User{
			Id:       1001,
			Username: "test-user",
		},
		Context: &common.Context{
			OrganizationId: "org-123",
			ProjectId:      "proj-456",
		},
	}

	ctx := context.Background()

	t.Run("WithHeader and HeaderFromContext", func(t *testing.T) {
		ctxWithHeader := WithHeader(ctx, header)

		retrievedHeader, ok := HeaderFromContext(ctxWithHeader)
		if !ok {
			t.Error("Expected to retrieve header from context")
		}

		if retrievedHeader != header {
			t.Error("Retrieved header does not match original header")
		}
	})

	t.Run("HeaderFromContext with empty context", func(t *testing.T) {
		_, ok := HeaderFromContext(ctx)
		if ok {
			t.Error("Expected no header in empty context")
		}
	})

	t.Run("MustHeaderFromContext success", func(t *testing.T) {
		ctxWithHeader := WithHeader(ctx, header)

		retrievedHeader := MustHeaderFromContext(ctxWithHeader)
		if retrievedHeader != header {
			t.Error("Retrieved header does not match original header")
		}
	})

	t.Run("MustHeaderFromContext panic", func(t *testing.T) {
		defer func() {
			if r := recover(); r == nil {
				t.Error("Expected panic when header not found")
			}
		}()

		MustHeaderFromContext(ctx)
	})
}
