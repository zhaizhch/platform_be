package api

import (
	"gitlab.bjuci.io/platform-be/internal/common/env"
)

const (
	// RootQueueName volcano root queue
	RootQueueName = "root"
	// PlatformQueueName platform's volcano queue name
	PlatformQueueName = "aipilot-platform"

	// OrganizationName used in the volcano queue's annotation, as the key. Like: "organizationName: test_org"
	OrganizationName = "aipilot/organization-name"
	// ProjectName used in the volcano queue's annotation, as the key
	ProjectName = "aipilot/project-name"
	// QueueName used in the volcano queue's annotation, as the key
	QueueName = "aipilot/queue-name"
)

// GetPlatformQueueName returns the platform queue name
func GetPlatformQueueName() (string, error) {
	id := GetPlatformID()
	return id.String(), nil
}

// GetPlatformQueueAnnotation returns the platform queue annotation
func GetPlatformQueueAnnotation() map[string]string {
	return map[string]string{
		"platform-name": env.GetNamespace() + "/" + PlatformQueueName,
	}
}
