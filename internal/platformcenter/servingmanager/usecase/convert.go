package usecase

import (
	"gitlab.bjuci.io/platform-be/internal/platformcenter/servingmanager/api"
)

// ServingTaskToSchema convert domain object from DB to schema object
func servingTaskInfoToSchema(s *api.ServingTaskInfo) (*ServingTaskListItem, error) {
	if s == nil || s.ID.IsEmpty() {
		return nil, api.ErrInvalidData
	}
	item := &ServingTaskListItem{
		ServingTaskInfo: *s, // 直接浅拷贝内嵌部分
	}
	return item, nil
}

// ServingTaskToSchema convert domain object from DB to schema object
func servingTaskToSchema(s *api.ServingTaskPO) (*ServingTask, error) {
	if s == nil || s.ID.IsEmpty() {
		return nil, api.ErrInvalidData
	}
	task := &ServingTask{
		ServingTaskPO: *s, // 直接浅拷贝内嵌部分
	}
	return task, nil
}
