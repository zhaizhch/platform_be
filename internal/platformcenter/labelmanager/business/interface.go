// Package business defines the read-side business logic interface for the label manager APIServer.
package business

import (
	"context"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/labelmanager/api"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/labelmanager"
)

// LabelTaskBusiness defines the read-side business logic for label tasks.
// All methods in this interface only perform query operations; write operations are
// forwarded to the Controller via the LMCServiceClient in the service layer.
type LabelTaskBusiness interface {
	// GetLabelTask returns the detail of a single label task.
	GetLabelTask(ctx context.Context, id types.UUID) (*pb.GetLabelTaskDetailResponse, error)

	// ListLabelTasks returns a paginated list of label tasks matching the given filters.
	ListLabelTasks(ctx context.Context, params *api.LabelTaskQueryParams) (*pb.ListLabelTasksResponse, error)

	// AuthLabelStudio generates a session cookie and redirect URL for accessing LabelStudio.
	AuthLabelStudio(ctx context.Context, id types.UUID) (*pb.AuthLabelStudioResponse, error)
}
