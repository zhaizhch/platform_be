// Package clients provides interfaces and implementations for interacting with various
// container registry services and managing container images.
package clients

// Registry 定义镜像仓库操作接口
type Registry interface {
	CopyImage(externalFQIN, internalFQIN string) error
	DeleteImage(internalFQIN string) error
	// TODO: 添加其他必要的镜像仓库操作方法
}
