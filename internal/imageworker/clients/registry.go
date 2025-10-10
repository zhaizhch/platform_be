// Package clients 提供Harbor及其他模块客户端的接口和实现
package clients

import (
	"context"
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
}

// Registry 容器 Registry 客户端实现
// 封装了与Docker Registry 交互的功能
type Registry struct {
	// internalContext 用于内部 Registry 操作的上下文，包含认证信息
	internalContext *types.SystemContext
	// externalContext 用于外部 Registry 操作的上下文，无需认证
	externalContext *types.SystemContext
}

// NewRegistry 创建新的 Registry 客户端实例
// 从配置文件中读取 Registry 认证信息并初始化系统上下文
// 返回: *Registry实例和可能的错误
// 如果环境变量 FAKE_REGISTRY=true，则返回 FakeRegistry 实现，便于本地 FVT
// 否则返回真实的 Registry 实例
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

// CopyImage 实现镜像复制功能
// 将外部镜像复制到内部 Registry 中
// externalFQIN: 源镜像名称（格式: registry/repository:tag）
// internalFQIN: 目标镜像名称（格式: registry/repository:tag）
// 返回: 复制过程中可能出现的错误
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

// DeleteImage 实现镜像删除功能（待实现）
// internalFQIN: 要删除的镜像的完全限定名称
// 返回: 目前返回未实现错误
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
	req.SetBasicAuth(r.internalContext.DockerAuthConfig.Username, r.internalContext.DockerAuthConfig.Password)
	req.Header.Set("Accept", "application/vnd.docker.distribution.manifest.v2+json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("failed to get manifest: %w", err)
	}
	defer func() {
		if err := resp.Body.Close(); err != nil {
			fmt.Printf("failed to close resp.Body: %v\n", err)
		}
	}()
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
	delReq.SetBasicAuth(r.internalContext.DockerAuthConfig.Username, r.internalContext.DockerAuthConfig.Password)

	delResp, err := http.DefaultClient.Do(delReq)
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

// NewFakeRegistry 返回 FakeRegistry 实例
func NewFakeRegistry() RegistryClient {
	return &FakeRegistry{}
}

// FakeRegistry 是 RegistryClient 的测试替代实现，供本地 FVT 使用
type FakeRegistry struct{}

// CopyImage 在 FakeRegistry 中模拟镜像复制行为，记录日志并返回成功
func (f *FakeRegistry) CopyImage(externalFQIN, internalFQIN string) error {
	zap.S().Infof("[FAKE] CopyImage called: %s -> %s", externalFQIN, internalFQIN)
	return nil
}

// DeleteImage 在 FakeRegistry 中模拟镜像删除行为，记录日志并返回成功
func (f *FakeRegistry) DeleteImage(internalFQIN string) error {
	zap.S().Infof("[FAKE] DeleteImage called: %s", internalFQIN)
	return nil
}
