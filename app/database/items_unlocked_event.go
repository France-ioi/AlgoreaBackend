package database

import (
	"slices"
	"strconv"

	"github.com/France-ioi/AlgoreaBackend/v2/app/event"
)

type unlockedItemRow struct {
	ParticipantID int64
	SourceItemID  int64
	ItemID        int64
}

type unlockEventKey struct {
	participantID int64
	sourceItemID  int64
}

func dispatchPropagatedItemsUnlocked(store *DataStore, unlocked []unlockedItemRow) {
	grouped := map[unlockEventKey][]int64{}
	for _, row := range unlocked {
		key := unlockEventKey{participantID: row.ParticipantID, sourceItemID: row.SourceItemID}
		grouped[key] = append(grouped[key], row.ItemID)
	}

	for key, itemIDs := range grouped {
		payload := map[string]any{
			"participant_id":        strconv.FormatInt(key.participantID, 10),
			"unlock_source_item_id": strconv.FormatInt(key.sourceItemID, 10),
			"unlocked_item_ids":     Int64IDsAsDecimalStrings(itemIDs),
			"direct":                false,
			"submitter_id":          nil,
		}
		if memberIDs := TeamMemberIDsForUnlockEvent(store, key.participantID); memberIDs != nil {
			payload["member_ids"] = memberIDs
		}
		event.Dispatch(store.ctx(), event.TypeItemsUnlocked, payload)
	}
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
