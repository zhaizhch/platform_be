//go:build !test

// Package clients 提供Harbor及其他模块客户端的接口和实现
package clients

import (
	"context"
	"crypto/tls"
	"fmt"
	"net/http"
	"net/url"
	"os"

	"gitlab.bjuci.io/platform-be/internal/common/config"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/imagemanager/utils"

	"github.com/containers/image/v5/copy"
	"github.com/containers/image/v5/signature"
	"github.com/containers/image/v5/transports/alltransports"
	"github.com/containers/image/v5/types"
	"go.uber.org/zap"
)

// RegistryClient 定义容器 Registry 客户端接口
// 提供镜像复制和删除等基本操作
type RegistryClient interface {
	// CopyImage 将外部镜像复制到内部 Registry
	// externalFQIN: 外部镜像的完全限定镜像名称
	// internalFQIN: 内部镜像的完全限定镜像名称
	CopyImage(externalFQIN, internalFQIN string) error

	// DeleteImage 从 Registry 中删除指定的镜像
	// internalFQIN: 要删除的内部镜像的完全限定镜像名称
	DeleteImage(internalFQIN string) error

	// GetImageSize 返回镜像的大小（字节）
	GetImageSize(internalFQIN string) (int64, error)
}

// Registry 容器 Registry 客户端实现
// 封装了与Docker Registry 交互的功能
type Registry struct {
	// internalContext 用于内部 Registry 操作的上下文，包含认证信息
	internalContext *types.SystemContext
	// externalContext 用于外部 Registry 操作的上下文，无需认证
	externalContext *types.SystemContext
}

// NewRegistry 构建容器 Registry 客户端
// 支持基于环境变量切换 Fake 实现
//
// 参数:
// - 无
//
// 返回值:
// - RegistryClient: 实际或模拟的 Registry 客户端
// - error: 初始化过程中出现的错误，成功时返回 nil
//
// 处理流程:
// 1. 检查 FAKE_REGISTRY 环境变量决定返回 FakeRegistry 或真实客户端
// 2. 读取全局配置准备认证与代理信息
// 3. 构建内部、外部的 SystemContext 并返回 Registry 实例
func NewRegistry() (RegistryClient, error) {
	// 如果开启 Fake 模式，返回 FakeRegistry
	if os.Getenv("FAKE_REGISTRY") == "true" {
		zap.S().Info("Using FakeRegistry because FAKE_REGISTRY=true")
		return NewFakeRegistry(), nil
	}

	// 从全局配置获取 Registry 认证信息
	cfg := config.GetConfig()
	// 只有在 ProxyURL 不为空时才解析和设置Proxy
	var proxyURL *url.URL
	var err error

	if cfg.Image.Common.Registry.ProxyURL != "" {
		proxyURL, err = url.Parse(cfg.Image.Common.Registry.ProxyURL)
		if err != nil {
			return nil, fmt.Errorf("failed to parse proxy url: %w", err)
		}
		zap.S().Infof("proxyURL: %s", proxyURL.String())
	} else {
		zap.S().Info("ProxyURL is empty, skipping proxy configuration")
	}

	// 创建 externalContext，只有当 proxyURL 不为 nil 时才设置 DockerProxyURL
	externalContext := &types.SystemContext{
		DockerDaemonInsecureSkipTLSVerify: true,
		DockerInsecureSkipTLSVerify:       types.NewOptionalBool(true),
	}

	// 只有当 proxyURL 不为 nil 时才设置 DockerProxyURL
	if proxyURL != nil {
		externalContext.DockerProxyURL = proxyURL
	}

	return &Registry{
		// internalContext: 用于内部 Registry 操作，包含完整的认证信息
		internalContext: &types.SystemContext{
			// Docker认证配置：用户名和密码
			DockerAuthConfig: &types.DockerAuthConfig{
				Username: cfg.Image.Common.Registry.Username,
				Password: cfg.Image.Common.Registry.Password,
			},
			DockerDaemonInsecureSkipTLSVerify: true,
			DockerInsecureSkipTLSVerify:       types.NewOptionalBool(true),
		},
		// externalContext: 用于外部 Registry 操作，无需认证信息
		externalContext: externalContext,
	}, nil
}

// CopyImage 执行镜像复制操作
// 支持从外部 Registry 同步到内部仓库
//
// 参数:
// - externalFQIN: 源镜像 FQIN，格式 registry/repository:tag
// - internalFQIN: 目标镜像 FQIN
//
// 返回值:
// - error: 复制过程中出现的错误，成功时返回 nil
//
// 处理流程:
// 1. 构造源/目标镜像引用并解析为 docker 传输格式
// 2. 创建允许所有签名的策略上下文
// 3. 调用 containers/image 的 copy.Image 完成镜像复制
func (r *Registry) CopyImage(externalFQIN, internalFQIN string) error {
	ctx := context.Background()

	// 解析源镜像引用，转换为docker传输格式
	srcRef, err := alltransports.ParseImageName(fmt.Sprintf("docker://%s", externalFQIN))
	if err != nil {
		return fmt.Errorf("failed to parse source image ref: %w", err)
	}

	// 解析目标镜像引用，转换为docker传输格式
	destRef, err := alltransports.ParseImageName(fmt.Sprintf("docker://%s", internalFQIN))
	if err != nil {
		return fmt.Errorf("failed to parse dest image ref: %w", err)
	}

	// 创建签名策略上下文，允许所有镜像签名
	policy := &signature.Policy{
		Default: []signature.PolicyRequirement{
			signature.NewPRInsecureAcceptAnything(),
		},
	}
	policyContext, err := signature.NewPolicyContext(policy)
	if err != nil {
		return fmt.Errorf("failed to create policy context: %w", err)
	}
	// 确保策略上下文被正确清理
	defer policyContext.Destroy() //nolint:errcheck // 忽略清理错误

	// 执行实际的镜像复制操作
	// 使用externalContext作为源上下文（无需认证），internalContext作为目标上下文（需要认证）
	_, err = copy.Image(ctx, policyContext, destRef, srcRef, &copy.Options{
		SourceCtx:      r.externalContext, // 源 Registry 上下文（外部，无需认证）
		DestinationCtx: r.internalContext, // 目标 Registry 上下文（内部，需要认证）
		ReportWriter:   nil,               // 预留字段，用于进度报告
	})

	return err
}

// DeleteImage 删除内部 Registry 中的镜像
// 通过先获取 manifest 摘要再执行删除操作
//
// 参数:
// - internalFQIN: 目标镜像 FQIN
//
// 返回值:
// - error: 删除失败时返回错误，成功时为 nil
//
// 处理流程:
// 1. 解析 FQIN 获取 registry、repository 与 tag
// 2. 使用认证上下文获取 manifest 摘要
// 3. 基于摘要发送 DELETE 请求删除镜像
func (r *Registry) DeleteImage(internalFQIN string) error {
	// internalFQIN 格式: registry/project/repository:tag
	ctx := context.Background()

	registry, repository, tag, err := utils.ParseFQIN(internalFQIN)
	if err != nil {
		return err
	}

	manifestURL := fmt.Sprintf("https://%s/v2/%s/manifests/%s", registry, repository, tag)
	req, err := http.NewRequestWithContext(ctx, "GET", manifestURL, http.NoBody)
	if err != nil {
		return fmt.Errorf("failed to create manifest GET request: %w", err)
	}
	req.SetBasicAuth(
		r.internalContext.DockerAuthConfig.Username,
		r.internalContext.DockerAuthConfig.Password,
	)

	// 支持 Docker 和 OCI 两种 manifest 格式
	req.Header.Set("Accept", "application/vnd.docker.distribution.manifest.v2+json")
	req.Header.Set("Accept", "application/vnd.oci.image.manifest.v1+json")

	// 删除时Worker只与内部 Registry 通信，使用跳过 TLS 验证避免自签名证书的验证问题
	insecureClient := &http.Client{
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, //nolint:gosec // 跳过 TLS 验证以适配自签名证书
		},
	}

	resp, err := insecureClient.Do(req)
	if err != nil {
		return fmt.Errorf("failed to get manifest: %w", err)
	}
	defer func() {
		if err := resp.Body.Close(); err != nil {
			fmt.Printf("failed to close resp.Body: %v\n", err)
		}
	}()
	if resp.StatusCode == 404 {
		// 镜像不存在，视为删除成功
		return nil
	}
	if resp.StatusCode != 200 {
		return fmt.Errorf("failed to get manifest, status: %s", resp.Status)
	}
	digest := resp.Header.Get("Docker-Content-Digest")
	if digest == "" {
		return fmt.Errorf("manifest digest not found in response")
	}

	deleteURL := fmt.Sprintf("https://%s/v2/%s/manifests/%s", registry, repository, digest)
	delReq, err := http.NewRequestWithContext(ctx, "DELETE", deleteURL, http.NoBody)
	if err != nil {
		return fmt.Errorf("failed to create manifest DELETE request: %w", err)
	}
	delReq.SetBasicAuth(
		r.internalContext.DockerAuthConfig.Username,
		r.internalContext.DockerAuthConfig.Password,
	)

	delResp, err := insecureClient.Do(delReq)
	if err != nil {
		return fmt.Errorf("failed to delete manifest: %w", err)
	}
	defer func() {
		if err := delResp.Body.Close(); err != nil {
			fmt.Printf("failed to close delResp.Body: %v\n", err)
		}
	}()
	if delResp.StatusCode != 202 {
		return fmt.Errorf("failed to delete manifest, status: %s", delResp.Status)
	}
	return nil
}

// GetImageSize 获取镜像大小（字节）
// 优先读取 manifest 中的总体大小，必要时回退到层信息累加
//
// 参数:
// - internalFQIN: 目标镜像 FQIN
//
// 返回值:
// - int64: 镜像大小（字节）
// - error: 获取失败返回错误，成功返回 nil
//
// 处理流程:
// 1. 解析 FQIN 构建 docker 传输引用
// 2. 使用内部认证上下文打开镜像并尝试直接获取大小
// 3. 若直接获取失败或返回未知大小，尝试遍历层信息累加
// 4. 仍无法确定时返回缺少层大小信息的错误
func (r *Registry) GetImageSize(internalFQIN string) (int64, error) {
	ctx := context.Background()

	ref, err := alltransports.ParseImageName(fmt.Sprintf("docker://%s", internalFQIN))
	if err != nil {
		return 0, fmt.Errorf("failed to parse image ref: %w", err)
	}

	img, err := ref.NewImage(ctx, r.internalContext)
	if err != nil {
		return 0, fmt.Errorf("failed to init image: %w", err)
	}
	defer func() {
		if cerr := img.Close(); cerr != nil {
			zap.S().Warnf("failed to close image: %v", cerr)
		}
	}()

	size, err := img.Size()
	if err != nil {
		return 0, fmt.Errorf("failed to get image size: %w", err)
	}
	if size >= 0 {
		return size, nil
	}

	// Fall back to summing known blob sizes when the backend can't report a total.
	var total int64
	allKnown := true
	for _, layer := range img.LayerInfos() {
		if layer.Size < 0 {
			allKnown = false
			break
		}
		total += layer.Size
	}
	if allKnown {
		if cfg := img.ConfigInfo(); cfg.Size >= 0 {
			total += cfg.Size
		}
		return total, nil
	}

	inspect, err := img.Inspect(ctx)
	if err != nil {
		return 0, fmt.Errorf("image size unavailable: %w", err)
	}
	total = 0
	allKnown = true
	for _, layer := range inspect.LayersData {
		if layer.Size < 0 {
			allKnown = false
			break
		}
		total += layer.Size
	}
	if allKnown {
		return total, nil
	}

	return 0, fmt.Errorf("image size unavailable: missing layer size information")
}

// NewFakeRegistry 创建 FakeRegistry
// 在本地 FVT 或测试场景使用
//
// 参数:
// - 无
//
// 返回值:
// - RegistryClient: 假实现的 Registry 客户端
//
// 处理流程:
// 1. 返回嵌入日志输出的 FakeRegistry 结构体
func NewFakeRegistry() RegistryClient {
	return &FakeRegistry{}
}

// FakeRegistry 是 RegistryClient 的测试替代实现，供本地 FVT 使用
type FakeRegistry struct{}

// CopyImage 在 FakeRegistry 中模拟镜像复制
//
// 参数:
// - externalFQIN: 源镜像 FQIN
// - internalFQIN: 目标镜像 FQIN
//
// 返回值:
// - error: 始终返回 nil
//
// 处理流程:
// 1. 记录模拟操作日志
// 2. 返回成功
func (f *FakeRegistry) CopyImage(externalFQIN, internalFQIN string) error {
	zap.S().Infof("[FAKE] CopyImage called: %s -> %s", externalFQIN, internalFQIN)
	return nil
}

// DeleteImage 在 FakeRegistry 中模拟镜像删除
//
// 参数:
// - internalFQIN: 目标镜像 FQIN
//
// 返回值:
// - error: 始终返回 nil
//
// 处理流程:
// 1. 记录模拟删除日志
// 2. 返回成功
func (f *FakeRegistry) DeleteImage(internalFQIN string) error {
	zap.S().Infof("[FAKE] DeleteImage called: %s", internalFQIN)
	return nil
}

// GetImageSize 在 FakeRegistry 中返回固定大小，便于测试
func (f *FakeRegistry) GetImageSize(internalFQIN string) (int64, error) {
	zap.S().Infof("[FAKE] GetImageSize called: %s", internalFQIN)
	return 1024, nil
}
