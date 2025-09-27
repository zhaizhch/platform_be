// Package clients 定义worker服务客户端接口
package clients

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
)

// WorkerClient 定义worker服务客户端接口
type WorkerClient interface {
	// UnmountModel 调用worker服务卸载模型挂载路径
	// 参数:
	//   - ctx: 上下文
	//   - header: 请求头信息
	//   - revisionID: 版本ID
	//   - mountPath: 挂载路径
	// 返回:
	//   - error: 错误信息，如果成功则为nil
	UnmountModel(ctx context.Context, header *common.Header, revisionID *types.UUID, mountPath string) error

	// DeleteSourceFiles 调用worker服务删除源文件存储路径
	// 参数:
	//   - ctx: 上下文
	//   - header: 请求头信息
	//   - sourceID: 源ID
	//   - storagePath: 存储路径
	// 返回:
	//   - error: 错误信息，如果成功则为nil
	DeleteSourceFiles(ctx context.Context, header *common.Header, sourceID *types.UUID, storagePath string) error
}
