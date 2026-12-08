package support

import (
	"context"

	"github.com/danielgtaylor/huma/v2"
)

type QueuePath struct {
	QueueID string `path:"queue" maxLength:"36"`
}

func registerQueues(api huma.API, s *Service) {
	secured(api, "GET", "/v1/queues", "listQueues", func(ctx context.Context, a actor, in *struct {
		After string `query:"after" maxLength:"36"`
	}) ([]Queue, error) {
		return s.queues(ctx, a, in.After)
	})
	secured(api, "POST", "/v1/queues", "createQueue", func(ctx context.Context, a actor, in *struct {
		Body struct {
			Name string `json:"name" maxLength:"100"`
		}
	}) (Queue, error) {
		return s.createQueue(ctx, a, in.Body.Name)
	})
	secured(api, "GET", "/v1/queues/{queue}/members", "listQueueMembers", func(ctx context.Context, a actor, in *struct {
		QueuePath
		After string `query:"after" maxLength:"64"`
	}) ([]TransferTarget, error) {
		return s.queueMembers(ctx, a, in.QueueID, in.After)
	})
	secured(api, "PUT", "/v1/queues/{queue}/members/{agent}", "setQueueMember", func(ctx context.Context, a actor, in *struct {
		QueuePath
		Agent string `path:"agent" maxLength:"36"`
		Body  struct {
			Member bool `json:"member"`
		}
	}) (completedAction, error) {
		actorID, err := s.resolveActorID(ctx, a.tenantID, in.Agent)
		if err != nil {
			return completedAction{}, err
		}
		err = s.setQueueMember(ctx, a, in.QueueID, actorID, in.Body.Member)
		return completedAction{Completed: err == nil}, err
	})
}
