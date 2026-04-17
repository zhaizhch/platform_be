package dataplane

import (
	"testing"

	"gitlab.bjuci.io/platform-be/internal/common/types"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHostnameFromEndpoint(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "dev.bjuci.com", HostnameFromEndpoint("https://dev.bjuci.com"))
	assert.Equal(t, "gw.platform.example", HostnameFromEndpoint("https://gw.platform.example/path"))
	assert.Equal(t, "localhost", HostnameFromEndpoint("http://localhost:8080"))
}

func TestAppSubdomainLabelFromTaskID(t *testing.T) {
	t.Parallel()
	id := types.MustParseUUID("a690fa3a-907f-33fd-1111-222222222222")
	assert.Equal(t, "app-a690fa3a-907f33fd", AppSubdomainLabelFromTaskID(id))
	assert.Equal(t, "", AppSubdomainLabelFromTaskID(types.UUID{}))
}

func TestAppDedicatedHostnameFQDN(t *testing.T) {
	t.Parallel()
	id := types.MustParseUUID("a690fa3a-907f-33fd-1111-222222222222")
	got := AppDedicatedHostnameFQDN(id, "https://dev.bjuci.com")
	require.Equal(t, "app-a690fa3a-907f33fd.dev.bjuci.com", got)
	assert.Equal(t, "", AppDedicatedHostnameFQDN(id, ""))
}
