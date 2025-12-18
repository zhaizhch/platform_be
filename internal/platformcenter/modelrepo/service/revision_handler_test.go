package service

import (
	"context"
	"errors"
	"testing"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	pkgerrors "gitlab.bjuci.io/platform-be/internal/common/errors"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestModelRepoService_checkCompleteUploadPermissions 测试 checkCompleteUploadPermissions 函数
func TestModelRepoService_checkCompleteUploadPermissions(t *testing.T) {
	ctx := context.Background()

	tests := []struct {
		name               string
		userID             int64
		inManagementMode   bool
		isPlatformAdmin    bool
		isPlatformAdminErr error
		expectedError      codes.ErrorCode
		expectedMsg        string
		shouldSucceed      bool
	}{
		{
			name:             "成功：平台管理员在管理模式下可以完成上传",
			userID:           100,
			inManagementMode: true,
			isPlatformAdmin:  true,
			shouldSucceed:    true,
		},
		{
			name:             "失败：userID为空",
			userID:           0,
			inManagementMode: true,
			isPlatformAdmin:  true,
			expectedError:    codes.InvalidArguments,
			expectedMsg:      "userID cannot be empty",
			shouldSucceed:    false,
		},
		{
			name:             "失败：userID为负数",
			userID:           -1,
			inManagementMode: true,
			isPlatformAdmin:  true,
			expectedError:    codes.InvalidArguments,
			expectedMsg:      "userID cannot be empty",
			shouldSucceed:    false,
		},
		{
			name:             "失败：非管理模式下",
			userID:           100,
			inManagementMode: false,
			isPlatformAdmin:  true,
			expectedError:    codes.PermissionDenied,
			expectedMsg:      "complete upload can only be triggered in management mode",
			shouldSucceed:    false,
		},
		{
			name:             "失败：非平台管理员",
			userID:           100,
			inManagementMode: true,
			isPlatformAdmin:  false,
			expectedError:    codes.PermissionDenied,
			expectedMsg:      "only platform administrators can trigger complete upload",
			shouldSucceed:    false,
		},
		{
			name:               "失败：IsPlatformAdmin返回错误",
			userID:             100,
			inManagementMode:   true,
			isPlatformAdmin:    false,
			isPlatformAdminErr: assert.AnError,
			expectedError:      codes.UnknownInternalError,
			expectedMsg:        "failed to check admin permission for complete upload",
			shouldSucceed:      false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// 复用 model_handler_test.go 中的 mockAuthClient
			mockAuth := &mockAuthClient{
				isPlatformAdminResult: tt.isPlatformAdmin,
				isPlatformAdminError:  tt.isPlatformAdminErr,
			}

			service := &ModelRepoService{
				authClient: mockAuth,
			}

			err := service.checkCompleteUploadPermissions(ctx, tt.userID, tt.inManagementMode)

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
