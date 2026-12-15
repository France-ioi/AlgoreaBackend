package groups

import (
	"net/http"

	"github.com/France-ioi/AlgoreaBackend/v2/app/database"
	"github.com/France-ioi/AlgoreaBackend/v2/app/service"
)

// watchedProgressParents is the shared auth + parent-item context of the progress CSV handlers.
type watchedProgressParents struct {
	User             *database.User
	Store            *database.DataStore
	GroupID          int64
	AttemptSelection ProgressAttemptSelection
	ItemParentIDs    []int64
}

// resolveWatchedProgressParents loads the common progress-export request context:
// the caller must be allowed to watch the group's members, and `{parent_item_ids}` must be watchable for results.
func (srv *Service) resolveWatchedProgressParents(httpRequest *http.Request) (*watchedProgressParents, error) {
	user := srv.GetUser(httpRequest)
	store := srv.GetStore(httpRequest)

	groupID, err := service.ResolveURLQueryPathInt64Field(httpRequest, "group_id")
	if err != nil {
		return nil, service.ErrInvalidRequest(err)
	}

	attemptSelection, err := resolveProgressAttemptSelection(httpRequest)
	if err != nil {
		return nil, err
	}

	if !user.CanWatchGroupMembers(store, groupID) {
		return nil, service.ErrAPIInsufficientAccessRights
	}

	itemParentIDs, err := resolveAndCheckParentIDs(store, httpRequest, user, "result")
	service.MustNotBeError(err)
	return &watchedProgressParents{
		User:             user,
		Store:            store,
		GroupID:          groupID,
		AttemptSelection: attemptSelection,
		ItemParentIDs:    itemParentIDs,
	}, nil
}
