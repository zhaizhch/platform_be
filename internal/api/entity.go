package api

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
type EntityType string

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

const (
	PlatformEntityID = "00000000-0000-0000-0000-000000000001"
)
