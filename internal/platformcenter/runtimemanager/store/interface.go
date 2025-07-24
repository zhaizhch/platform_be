package store

import (
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/runtimemanager/api"
	pb "gitlab.bjuci.io/platform-be/proto/platform/v2/platformcenter/runtimemanager"
)

type RuntimeServiceInterface interface {
	GetRuntimeByName(name string) (*api.RuntimePO, error)
	GetRuntimes(runtimeType string) ([]*api.RuntimePO, error)
	GetRuntimeByID(id types.UUID) (*api.RuntimePO, error)
	DeleteRuntime(id types.UUID) error
	UpdateRuntime(rtdef *pb.RuntimeDefinition) (*api.RuntimePO, error)
	CreateRuntime(def *pb.RuntimeDefinition) (*api.RuntimePO, error)
}
