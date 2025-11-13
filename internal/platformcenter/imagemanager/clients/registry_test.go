package clients

import (
	"os"
	"testing"

	"gitlab.bjuci.io/platform-be/internal/common/config"

	"github.com/stretchr/testify/require"
)

func TestFakeRegistryOperations(t *testing.T) {
	registry := &FakeRegistry{}

	require.NoError(t, registry.CopyImage("external/repo:tag", "internal/project/image:latest"))

	require.Error(t, registry.DeleteImage("bad-format"))
	require.NoError(t, registry.DeleteImage("registry/project/repo:tag"))

	size, err := registry.GetImageSize("registry/project/repo:tag")
	require.NoError(t, err)
	require.Equal(t, int64(1024), size)
}

func TestNewRegistry_Default(t *testing.T) {
	prev, had := os.LookupEnv("FAKE_REGISTRY")
	if had {
		t.Cleanup(func() { _ = os.Setenv("FAKE_REGISTRY", prev) })
	} else {
		t.Cleanup(func() { os.Unsetenv("FAKE_REGISTRY") })
	}
	os.Unsetenv("FAKE_REGISTRY")

	registry, err := NewRegistry()
	require.NoError(t, err)
	require.IsType(t, &FakeRegistry{}, registry)
}

func TestNewRegistry_EnvForcesFake(t *testing.T) {
	require.NoError(t, os.Setenv("FAKE_REGISTRY", "true"))
	t.Cleanup(func() { os.Unsetenv("FAKE_REGISTRY") })

	registry, err := NewRegistry()
	require.NoError(t, err)
	require.IsType(t, &FakeRegistry{}, registry)
}

func TestNewRegistry_InvalidProxy(t *testing.T) {
	cfg := config.GetConfig()
	originalProxy := cfg.Image.Common.Registry.ProxyURL
	cfg.Image.Common.Registry.ProxyURL = "://invalid"
	t.Cleanup(func() {
		cfg.Image.Common.Registry.ProxyURL = originalProxy
	})

	registry, err := NewRegistry()
	require.Error(t, err)
	require.Nil(t, registry)
}
