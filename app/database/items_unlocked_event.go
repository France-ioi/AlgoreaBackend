package database

import (
	"context"
	"slices"
	"strconv"

	"github.com/go-chi/chi/middleware"

	"github.com/France-ioi/AlgoreaBackend/v2/app/event"
	"github.com/France-ioi/AlgoreaBackend/v2/app/logging"
)

// pendingPropagatedUnlocks holds unlocks granted in the current transaction so they can be
// dispatched only after that transaction commits. A retry or rollback drops the slice.
type pendingPropagatedUnlocks struct {
	rows []unlockedItemRow
}

func pendingPropagatedUnlocksFromContext(ctx context.Context) *pendingPropagatedUnlocks {
	pending, _ := ctx.Value(pendingPropagatedUnlocksContextKey).(*pendingPropagatedUnlocks)
	return pending
}

func rememberPropagatedUnlocks(store *DataStore, unlocked []unlockedItemRow) {
	if len(unlocked) == 0 {
		return
	}
	// Unlocking always runs inside DataStore.InTransaction, which installs the collector.
	pending := pendingPropagatedUnlocksFromContext(store.ctx())
	pending.rows = append(pending.rows, unlocked...)
}

type unlockedItemRow struct {
	ParticipantID int64
	SourceItemID  int64
	ItemID        int64
	SourceID      *string
	SourceInboxID *int64
}

type unlockEventKey struct {
	participantID int64
	sourceItemID  int64
}

type groupedUnlockEvent struct {
	itemIDs       []int64
	sourceID      string
	sourceInboxID int64
	hasSource     bool
}

func (s *DataStore) dispatchPendingPropagatedUnlocks(pending *pendingPropagatedUnlocks) {
	if len(pending.rows) == 0 {
		return
	}
	dispatchPropagatedItemsUnlocked(s, pending.rows)
}

func dispatchPropagatedItemsUnlocked(store *DataStore, unlocked []unlockedItemRow) {
	grouped := map[unlockEventKey]*groupedUnlockEvent{}
	for _, row := range unlocked {
		key := unlockEventKey{participantID: row.ParticipantID, sourceItemID: row.SourceItemID}
		group := grouped[key]
		if group == nil {
			group = &groupedUnlockEvent{}
			grouped[key] = group
		}
		group.itemIDs = append(group.itemIDs, row.ItemID)
		if row.SourceID != nil && *row.SourceID != "" {
			inboxID := int64(0)
			if row.SourceInboxID != nil {
				inboxID = *row.SourceInboxID
			}
			if !group.hasSource || inboxID > group.sourceInboxID {
				group.sourceID = *row.SourceID
				group.sourceInboxID = inboxID
				group.hasSource = true
			}
		}
	}

	runID := middleware.GetReqID(store.ctx())
	for key, group := range grouped {
		requestID := runID
		if group.hasSource {
			requestID = group.sourceID
		}
		logging.EntryFromContext(store.ctx()).
			WithField("event_request_id", requestID).
			Info("dispatching items_unlocked")
		event.DispatchWithRequestID(store.ctx(), requestID, event.TypeItemsUnlocked, ItemsUnlockedEventPayload(
			store, key.participantID, key.sourceItemID, group.itemIDs, false, nil))
	}
}

// ItemsUnlockedEventPayload builds the shared items_unlocked payload. Direct unlocks pass the
// submitter id; propagated unlocks pass nil. Callers add direct-only fields afterwards.
func ItemsUnlockedEventPayload(
	store *DataStore, participantID, sourceItemID int64, unlockedItemIDs []int64, direct bool, submitterID any,
) map[string]any {
	payload := map[string]any{
		"participant_id":        strconv.FormatInt(participantID, 10),
		"unlock_source_item_id": strconv.FormatInt(sourceItemID, 10),
		"unlocked_item_ids":     Int64IDsAsDecimalStrings(unlockedItemIDs),
		"direct":                direct,
		"submitter_id":          submitterID,
	}
	if memberIDs := TeamMemberIDsForUnlockEvent(store, participantID); memberIDs != nil {
		payload["member_ids"] = memberIDs
	}
	return payload
}

// TeamMemberIDsForUnlockEvent returns current user member ids when participantID is a team.
// A user participant returns nil so the event can omit member_ids.
func TeamMemberIDsForUnlockEvent(store *DataStore, participantID int64) []string {
	isTeam, err := store.Groups().ByID(participantID).Where("type = 'Team'").HasRows()
	mustNotBeError(err)
	if !isTeam {
		return nil
	}

	var memberIDs []int64
	mustNotBeError(store.GroupGroups().
		Where("parent_group_id = ?", participantID).
		Where("child_group_type = 'User'").
		WhereGroupRelationIsActual().
		Order("child_group_id").
		Pluck("child_group_id", &memberIDs).Error())
	return Int64IDsAsDecimalStrings(memberIDs)
}

// Int64IDsAsDecimalStrings formats ids as sorted decimal strings for event payloads.
func Int64IDsAsDecimalStrings(ids []int64) []string {
	sorted := append([]int64(nil), ids...)
	slices.Sort(sorted)
	result := make([]string, len(sorted))
	for i, id := range sorted {
		result[i] = strconv.FormatInt(id, 10)
	}
	return result
}
