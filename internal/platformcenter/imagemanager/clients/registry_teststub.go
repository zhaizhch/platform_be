//go:build test

// Package clients 提供Harbor及其他模块客户端的接口和实现
package clients

import (
	"fmt"
	"net/url"
	"os"

	"gitlab.bjuci.io/platform-be/internal/common/config"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/imagemanager/utils"

	"go.uber.org/zap"
)

// RegistryClient 定义容器 Registry 客户端接口
// 提供镜像复制和删除等基本操作
type RegistryClient interface {
	CopyImage(externalFQIN, internalFQIN string) error
	DeleteImage(internalFQIN string) error
	GetImageSize(internalFQIN string) (int64, error)
}

// FakeRegistry 是 RegistryClient 的测试替代实现，供测试使用
// 与生产实现不同，它不会连接真实的容器仓库
type FakeRegistry struct{}

// CopyImage 在测试环境中模拟镜像复制
func (f *FakeRegistry) CopyImage(externalFQIN, internalFQIN string) error {
	zap.S().Infof("[TEST FAKE] CopyImage called: %s -> %s", externalFQIN, internalFQIN)
	return nil
}

// DeleteImage 在测试环境中模拟镜像删除
func (f *FakeRegistry) DeleteImage(internalFQIN string) error {
	if _, _, _, err := utils.ParseFQIN(internalFQIN); err != nil {
		return err
	}
	zap.S().Infof("[TEST FAKE] DeleteImage called: %s", internalFQIN)
	return nil
}

// GetImageSize 在测试环境中返回固定大小，便于测试
func (f *FakeRegistry) GetImageSize(internalFQIN string) (int64, error) {
	zap.S().Infof("[TEST FAKE] GetImageSize called: %s", internalFQIN)
	return 1024, nil
}

// NewRegistry 构建容器 Registry 客户端
// 在单元测试场景下始终返回 FakeRegistry，避免依赖外部系统和本地动态库
func NewRegistry() (RegistryClient, error) {
	if os.Getenv("FAKE_REGISTRY") == "true" {
		zap.S().Info("Using FakeRegistry in test build (forced by env)")
		return &FakeRegistry{}, nil
	}

	cfg := config.GetConfig()
	if cfg != nil {
		proxy := cfg.Image.Common.Registry.ProxyURL
		if proxy != "" {
			if _, err := url.Parse(proxy); err != nil {
				return nil, fmt.Errorf("failed to parse proxy url: %w", err)
			}
		}
	}

	zap.S().Info("Using FakeRegistry in test build")
	return &FakeRegistry{}, nil
}
