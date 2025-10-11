package clients

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"

	"go.uber.org/zap"
)

// workerClient model repo worker服务客户端实现
type workerClient struct {
	// TODO: 添加gRPC连接配置
	// conn *grpc.ClientConn
}

// NewWorkerClient 创建worker客户端实例
func NewWorkerClient() WorkerClient {
	return &workerClient{}
}

// DownloadModel 下载模型
// 调用worker服务下载指定模型版本
func (c *workerClient) DownloadModel(
	ctx context.Context,
	header *common.Header,
	modelID, revisionID *types.UUID,
	importMethod string,
	sourceInfo map[string]interface{},
) error {
	_ = ctx
	_ = header
	_ = sourceInfo
	zap.S().
		Infof("Calling worker service to download model: modelID=%s, revisionID=%s, importMethod=%s",
			modelID.String(), revisionID.String(), importMethod)

	// TODO: 实现实际的gRPC调用
	// 这里应该调用worker服务的DownloadModel接口
	// 目前先记录日志，等待worker服务的具体实现

	// TODO: 调用实际的worker服务
	// client := pb.NewModelServiceClient(c.conn)
	// req := &pb.DownloadModelRequest{
	//     Header:        header,
	//     ModelId:       modelID.String(),
	//     RevisionId:    revisionID.String(),
	//     ImportMethod:  importMethod,
	//     SourceInfo:    sourceInfo,
	// }
	// _, err := client.DownloadModel(ctx, req)
	// if err != nil {
	//     return fmt.Errorf("failed to call worker service DownloadModel: %w", err)
	// }

	// 临时实现：只记录日志
	zap.S().
		Infof("Worker service download call completed (mock): modelID=%s, revisionID=%s, importMethod=%s",
			modelID.String(), revisionID.String(), importMethod)

	return nil
}

// UnmountModel 卸载模型挂载路径
// 调用worker服务卸载指定版本的挂载路径
func (c *workerClient) UnmountModel(
	ctx context.Context,
	header *common.Header,
	revisionID *types.UUID,
	mountPath string,
) error {
	_ = ctx
	_ = header
	zap.S().
		Infof("Calling worker service to unmount model: revisionID=%s, mountPath=%s", revisionID.String(), mountPath)

	// TODO: 实现实际的gRPC调用
	// 这里应该调用worker服务的UnmountModel接口
	// 目前先记录日志，等待worker服务的具体实现

	// TODO: 调用实际的worker服务
	// client := pb.NewModelServiceClient(c.conn)
	// req := &pb.UnmountModelRequest{
	//     Header:      header,
	//     RevisionId:  revisionID.String(),
	//     MountPath:   mountPath,
	// }
	// _, err := client.UnmountModel(ctx, req)
	// if err != nil {
	//     return fmt.Errorf("failed to call worker service UnmountModel: %w", err)
	// }

	// 临时实现：只记录日志
	zap.S().
		Infof("Worker service unmount call completed (mock): revisionID=%s, mountPath=%s", revisionID.String(), mountPath)

	return nil
}

// DeleteSourceFiles 删除源文件存储路径
// 调用worker服务删除指定源的文件存储路径
func (c *workerClient) DeleteSourceFiles(
	ctx context.Context,
	header *common.Header,
	sourceID *types.UUID,
	storagePath string,
) error {
	_ = ctx
	_ = header
	zap.S().
		Infof("Calling worker service to delete source files: sourceID=%s, storagePath=%s", sourceID.String(), storagePath)

	// TODO: 实现实际的gRPC调用
	// 这里应该调用worker服务的DeleteSourceFiles接口
	// 目前先记录日志，等待worker服务的具体实现

	// TODO: 调用实际的worker服务
	// client := pb.NewModelServiceClient(c.conn)
	// req := &pb.DeleteSourceFilesRequest{
	//     Header:      header,
	//     SourceId:    sourceID.String(),
	//     StoragePath: storagePath,
	// }
	// _, err := client.DeleteSourceFiles(ctx, req)
	// if err != nil {
	//     return fmt.Errorf("failed to call worker service DeleteSourceFiles: %w", err)
	// }

	// 临时实现：只记录日志
	zap.S().
		Infof("Worker service delete source files call completed (mock): sourceID=%s, storagePath=%s", sourceID.String(), storagePath)

	return nil
}
