package helper

import (
	"context"
	"errors"

	"gitlab.bjuci.io/platform-be/internal/platformcenter/runtimemanager/api"
	pb "gitlab.bjuci.io/platform-be/proto/platform/v2/platformcenter/runtimemanager"

	"gorm.io/gorm"
)

// GetRuntimeByName 根据Name直接从数据库获取运行时
func GetRuntimeByName(ctx context.Context, db *gorm.DB, name string) (*pb.RuntimeDefinition, error) {
	if name == "" {
		return nil, errors.New("name is required")
	}
	runtime := &api.RuntimePO{}
	if err := db.WithContext(ctx).First(runtime, "name = ?", name).Error; err != nil {
		return nil, err
	}
	return RuntimePOToSchema(runtime)
}
