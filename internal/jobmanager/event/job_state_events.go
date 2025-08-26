package event

// import (
// 	"gitlab.bjuci.io/platform-be/internal/common/statemachine"
// 	"gitlab.bjuci.io/platform-be/internal/platformcenter/jobmanager/domain"
// )
// type DeleteJobEvent struct {
// 	eventType domain.JobStateEventType
// 	subject     *domain.Job
// }

// var _ statemachine.Event[domain.JobStateEventType, domain.JobState] = new(DeleteJobEvent)

// func (event *DeleteJobEvent) GetEventType() domain.JobStateEventType {
// 	return event.eventType
// }

// func (event *DeleteJobEvent) Execute() (domain.JobState, error) {
// 	return event.subject.ExitState, nil
// }

// func (event *DeleteJobEvent) Post() error {
// 	// TODO: update DB
// 	return nil
// }