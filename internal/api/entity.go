package api

import "gitlab.bjuci.io/platform-be/internal/common/types"

// EntityIntType define the integer type for entity types.
type EntityIntType = int

// EntityIntType defines the integer values for different entity types.
const (
	EntityIntPlatform = iota + 1
	EntityIntOrganization
	EntityIntProject
	EntityIntQueue
	EntityIntUser
)

// EntityType defines the string type for entity types.
type EntityType = string

// EntityType defines the string values for different entity types.
const (
	Platform     EntityType = "platform"
	Organization EntityType = "organization"
	Project      EntityType = "project"
	Queue        EntityType = "queue"
	User         EntityType = "user"
)

// EntityIntToStringMap  the map that maps integer entity types to string entity types.
var EntityIntToStringMap = map[EntityIntType]EntityType{
	EntityIntPlatform:     Platform,
	EntityIntOrganization: Organization,
	EntityIntProject:      Project,
	EntityIntQueue:        Queue,
	EntityIntUser:         User,
}

// EntityStringToIntMap  the map that maps string entity types to integer entity types.
var EntityStringToIntMap = map[EntityType]EntityIntType{
	Platform:     EntityIntPlatform,
	Organization: EntityIntOrganization,
	Project:      EntityIntProject,
	Queue:        EntityIntQueue,
	User:         EntityIntUser,
}

// EntityNameMap 实体名称映射，使用二级map避免UUID冲突
type EntityNameMap map[EntityIntType]map[types.UUID]string

// GetEntityName 从实体名称映射中获取指定类型的实体名称
func (entityNames EntityNameMap) GetEntityName(entityType EntityIntType, id types.UUID) (string, bool) {
	if names, exists := entityNames[entityType]; exists {
		if name, found := names[id]; found {
			return name, true
		}
	}
	return "", false
}

const (
	// PlatformEntityID 平台实体ID
	PlatformEntityID = "00000000-0000-0000-0000-000000000001"
)
