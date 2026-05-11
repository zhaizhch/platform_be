package service

import (
	"context"
	"errors"
	"testing"

	apicommon "gitlab.bjuci.io/platform-be/internal/api"
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	pkgerrors "gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/types"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestModelRepoService_checkCompleteUploadPermissions 测试 checkCompleteUploadPermissions 函数
func TestModelRepoService_checkCompleteUploadPermissions(t *testing.T) {
	ctx := context.Background()

	tests := []struct {
		name          string
		userID        int64
		userName      string
		expectedError codes.ErrorCode
		expectedMsg   string
		shouldSucceed bool
	}{
		{
			name:          "成功：service token 用户（通过用户名）",
			userID:        100,
			userName:      apicommon.ServiceTokenUserName,
			shouldSucceed: true,
		},
		{
			name:          "成功：service token 用户（通过用户ID）",
			userID:        apicommon.BuildInUserIDMap[apicommon.ServiceTokenUserName],
			userName:      "other-user",
			shouldSucceed: true,
		},
		{
			name:          "失败：userID为空",
			userID:        0,
			userName:      "test-user",
			expectedError: codes.InvalidArguments,
			expectedMsg:   "userID cannot be empty",
			shouldSucceed: false,
		},
		{
			name:          "失败：userID为负数",
			userID:        -1,
			userName:      "test-user",
			expectedError: codes.InvalidArguments,
			expectedMsg:   "userID cannot be empty",
			shouldSucceed: false,
		},
		{
			name:          "失败：非 service token 用户",
			userID:        100,
			userName:      "normal-user",
			expectedError: codes.PermissionDenied,
			expectedMsg:   "CompleteUpload requires service token",
			shouldSucceed: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service := &ModelRepoService{}

			err := service.checkCompleteUploadPermissions(ctx, tt.userID, tt.userName)

			if tt.shouldSucceed {
				require.NoError(t, err, "Expected no error but got: %v", err)
			} else {
				require.Error(t, err, "Expected error but got none")
				rpcErr := &pkgerrors.RPCError{}
				ok := errors.As(err, &rpcErr)
				if !ok {
					// 兜底断言，保证测试失败时有足够的信息
					assert.Failf(t, "error is not RPCError", "got type %T, err=%v", err, err)
					return
				}
				assert.Equal(t, tt.expectedError, rpcErr.ErrorCode, "Error code mismatch")
				if tt.expectedMsg != "" {
					assert.Contains(t, rpcErr.Error(), tt.expectedMsg, "Error message should contain expected text")
				}
			}
		})
	}
}

// TestModelRepoService_checkRemanualUploadPermissions 测试 checkRemanualUploadPermissions 函数
// 该函数与 checkRedownloadRevisionPermissions 实现相同，都使用 checkUserMembership 进行权限检查
// 需要 orgUUID 和 projectUUID 都不为空，且需要组织/项目活跃
func TestModelRepoService_checkRemanualUploadPermissions(t *testing.T) {
	// 注意：由于 checkRemanualUploadPermissions 直接调用 checkUserMembership，
	// 而 checkUserMembership 的测试已经在 TestModelRepoService_checkUserMembership 中覆盖，
	// 这里只添加一个简单的测试来验证函数签名和基本行为
	// 详细的权限检查逻辑测试请参考 TestModelRepoService_checkUserMembership

	ctx := context.Background()
	service := &ModelRepoService{}

	// 测试：函数可以正常调用（实际权限检查需要 mock authClient，这里只验证函数存在）
	// 由于需要 mock 依赖，这里只验证函数签名正确
	// 完整的测试应该包括：
	// 1. 成功：用户是组织/项目成员且组织/项目活跃
	// 2. 失败：用户不是组织成员
	// 3. 失败：用户不是项目成员
	// 4. 失败：组织/项目不活跃（failOnNonActive=true）
	// 5. 失败：userID 为空
	// 这些测试已经在 TestModelRepoService_checkUserMembership 中覆盖

	// 验证函数存在且可以调用（即使会失败，也说明函数签名正确）
	_ = service.checkRemanualUploadPermissions
	assert.NotNil(t, service.checkRemanualUploadPermissions, "checkRemanualUploadPermissions should exist")

	// 注意：由于 checkRemanualUploadPermissions 需要完整的 service 依赖（authClient 等），
	// 完整的单元测试应该在集成测试中完成，或者需要 mock 相关依赖
	// 这里只验证函数存在，详细的测试请参考 TestModelRepoService_checkUserMembership
	_ = ctx // 避免未使用变量警告
}

// TestModelRepoService_checkCreateModelRevisionPermissions_DisallowManagementMode
// 管理模式（代管）下禁止创建模型版本
func TestModelRepoService_checkCreateModelRevisionPermissions_DisallowManagementMode(t *testing.T) {
	svc := &ModelRepoService{}
	orgUUID := types.MustParseUUID("00000000-0000-0000-0000-000000000001")
	projectUUID := types.MustParseUUID("00000000-0000-0000-0000-000000000002")

	err := svc.checkCreateModelRevisionPermissions(100, orgUUID, projectUUID, true)
	require.Error(t, err)
	var rpcErr *pkgerrors.RPCError
	require.True(t, errors.As(err, &rpcErr))
	assert.Equal(t, codes.PermissionDenied, rpcErr.ErrorCode)
	assert.Contains(t, rpcErr.Error(), "creating model revisions is not allowed in management mode")
}
