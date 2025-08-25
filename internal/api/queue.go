package api

import "gitlab.bjuci.io/platform-be/internal/common/types"

const (
	ROOT_QUEUE_NAME     = "root"
	PLATFORM_QUEUE_NAME = "aipilot-platform"

	//following are used in the volcano queue's annotation, as the key. Like: "organizationName: test_org"
	ORGANIZATION_NAME = "aipilot/organization-name"
	PROJECT_NAME      = "aipilot/project-name"
	QUEUE_NAME        = "aipilot/queue-name"
)

func GetPlatformQueueName() (string, error) {
	id, err := GetPlatformID()
	if err != nil {
		//todo - return error after we had the env
		id = types.NewUUID()
		//return "", err
	}
	return id.String(), nil
}

func GetPlatformQueueAnnotation() map[string]string {
	return map[string]string{
		"platform-name": types.Namespace + "/" + PLATFORM_QUEUE_NAME,
	}
}
