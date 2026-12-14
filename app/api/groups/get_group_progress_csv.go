package groups

import (
	"encoding/csv"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/jinzhu/gorm"

	"github.com/France-ioi/AlgoreaBackend/v2/app/database"
	"github.com/France-ioi/AlgoreaBackend/v2/app/service"
)

const csvExportGroupProgressBatchSize = 20

type idName struct {
	ID   int64
	Name string
}

// swagger:operation GET /groups/{group_id}/group-progress-csv groups groupGroupProgressCSV
//
//	---
//	summary: Get group progress as a CSV file
//	description: >
//						 Returns the current progress of a group on a subset of items.
//
//
//						 For each item from `{parent_item_id}` and its visible children, displays the average result
//						 of each direct child of the given `group_id` whose type is not in (Team, User).
//
//
//						 Restrictions:
//
//						 * The current user should be a manager of the group (or of one of its ancestors)
//						 with `can_watch_members` set to true,
//
//						 * The current user should have `can_watch_members` >= 'result' on each of `{parent_item_ids}` items,
//
//
//						 otherwise the 'forbidden' error is returned.
//	parameters:
//		- name: group_id
//			in: path
//			type: integer
//			format: int64
//			required: true
//		- name: parent_item_ids
//			in: query
//			type: array
//			required: true
//			items:
//				type: integer
//				format: int64
//		- name: attempt_view
//			description: >
//				`best` (default): the result with the best score across all the attempts counts.
//
//				`first`: only the first-attempt result counts (see `groupUserProgressFirstAttemptResponseTableCell`
//				for the definition of the first attempt), and the file name ends with `_first_attempt`.
//			in: query
//			type: string
//			enum: [best, first]
//			default: best
//	responses:
//		"200":
//			description: OK. Success response with users progress on items
//			content:
//				text/csv:
//					schema:
//					type: string
//			examples:
//				text/csv:
//					Group name;Parent item;1. First child item;2. Second child item
//
//					Our group;30;20;10
//		"400":
//			"$ref": "#/responses/badRequestResponse"
//		"401":
//			"$ref": "#/responses/unauthorizedResponse"
//		"403":
//			"$ref": "#/responses/forbiddenResponse"
//		"408":
//			"$ref": "#/responses/requestTimeoutResponse"
//		"500":
//			"$ref": "#/responses/internalErrorResponse"
func (srv *Service) getGroupProgressCSV(responseWriter http.ResponseWriter, httpRequest *http.Request) error {
	user := srv.GetUser(httpRequest)
	store := srv.GetStore(httpRequest)

	groupID, err := service.ResolveURLQueryPathInt64Field(httpRequest, "group_id")
	if err != nil {
		return service.ErrInvalidRequest(err)
	}

	attemptSelection, err := resolveProgressAttemptSelection(httpRequest)
	if err != nil {
		return err
	}

	if !user.CanWatchGroupMembers(store, groupID) {
		return service.ErrAPIInsufficientAccessRights
	}

	itemParentIDs, err := resolveAndCheckParentIDs(store, httpRequest, user, "result")
	service.MustNotBeError(err)

	responseWriter.Header().Set("Content-Type", "text/csv")
	itemParentIDsString := make([]string, len(itemParentIDs))
	for i, id := range itemParentIDs {
		itemParentIDsString[i] = strconv.FormatInt(id, 10)
	}
	responseWriter.Header().Set("Content-Disposition",
		fmt.Sprintf("attachment; filename=groups_progress_for_group_%d_and_child_items_of_%s%s.csv",
			groupID, strings.Join(itemParentIDsString, "_"), progressExportFilenameSuffix(attemptSelection, "_")))
	if len(itemParentIDs) == 0 {
		_, err := responseWriter.Write([]byte("Group name\n"))
		service.MustNotBeError(err)
		return nil
	}

	csvWriter := csv.NewWriter(responseWriter)
	defer csvWriter.Flush()
	csvWriter.Comma = ';'

	writeGroupProgressCSV(csvWriter, store, user, itemParentIDs, groupID, attemptSelection)
	return nil
}

func writeGroupProgressCSV(
	csvWriter *csv.Writer, store *database.DataStore, user *database.User, itemParentIDs []int64, groupID int64,
	attemptSelection ProgressAttemptSelection,
) {
	// Preselect item IDs since we need them to build the results table (there shouldn't be many)
	orderedItemIDListWithDuplicates, uniqueItemIDs, itemOrder, itemsSubQuery := preselectIDsOfVisibleItems(store, itemParentIDs, user)

	printTableHeader(store, user, uniqueItemIDs, orderedItemIDListWithDuplicates, itemOrder, csvWriter,
		[]string{"Group name"})

	// Preselect groups for that we will calculate the stats.
	// All the "end members" are descendants of these groups.
	var groups []idName
	service.MustNotBeError(store.ActiveGroupGroups().
		Where("groups_groups_active.parent_group_id = ?", groupID).
		Where("groups_groups_active.child_group_type NOT IN('Team', 'User')").
		Joins("JOIN `groups` AS group_child ON group_child.id = groups_groups_active.child_group_id").
		Order("group_child.name, group_child.id").
		Select("group_child.id, group_child.name").
		Scan(&groups).Error())

	if len(groups) == 0 {
		return
	}

	ancestorGroupIDs := make([]string, len(groups))
	for i := range groups {
		ancestorGroupIDs[i] = strconv.FormatInt(groups[i].ID, 10)
	}

	var firstAttemptTree []firstAttemptItemNode
	if attemptSelection == FirstAttempt {
		firstAttemptTree = progressMatrixFirstAttemptTree(store, itemParentIDs, orderedItemIDListWithDuplicates, itemOrder)
	}

	for startFromGroup := 0; startFromGroup < len(ancestorGroupIDs); startFromGroup += csvExportGroupProgressBatchSize {
		batchBoundary := min(startFromGroup+csvExportGroupProgressBatchSize, len(ancestorGroupIDs))
		ancestorsInBatch := ancestorGroupIDs[startFromGroup:batchBoundary]
		ancestorsInBatchIDsList := strings.Join(ancestorsInBatch, ", ")

		endMembers := store.ActiveGroupAncestors().
			Select("child_group_id AS id").
			Where("ancestor_group_id IN (?)", ancestorsInBatch).
			Where("child_group_type = 'Team' OR child_group_type = 'User'").
			Group("child_group_id")

		var endMembersStats *database.DB
		if attemptSelection == FirstAttempt {
			endMembersStats = joinFirstAttemptResults(
				store.Raw(`
				SELECT
					end_members.id,
					items.id AS item_id,
					first_attempt_result.score_computed AS score
				FROM ? AS end_members`, endMembers.SubQuery()).
					Joins("JOIN ? AS items", itemsSubQuery),
				firstAttemptsSubQuery(store, endMembers.SubQuery(), firstAttemptTree),
				"end_members.id",
			)
		} else {
			endMembersStats = store.Raw(`
			SELECT
				end_members.id,
				items.id AS item_id,
				(
					SELECT score_computed AS score
					FROM results
					WHERE participant_id = end_members.id AND item_id = items.id
					ORDER BY participant_id, item_id, score_computed DESC, score_obtained_at
					LIMIT 1
				) AS score
			FROM ? AS end_members`, endMembers.SubQuery()).
				Joins("JOIN ? AS items", itemsSubQuery)
		}

		groupNumber := startFromGroup
		service.MustNotBeError(store.ActiveGroupAncestors().
			Select(`
				groups_ancestors_active.ancestor_group_id AS group_id,
				member_stats.item_id,
				IF(MAX(member_stats.score IS NOT NULL), AVG(IFNULL(member_stats.score, 0)), '') AS score`).
			Joins("JOIN ? AS member_stats ON member_stats.id = groups_ancestors_active.child_group_id", endMembersStats.SubQuery()).
			Where("groups_ancestors_active.ancestor_group_id IN (?)", ancestorsInBatch).
			Group("groups_ancestors_active.ancestor_group_id, member_stats.item_id").
			Order(gorm.Expr(
				"FIELD(groups_ancestors_active.ancestor_group_id, " + ancestorsInBatchIDsList + ")")).
			ScanAndHandleMaps(processCSVResultRow(orderedItemIDListWithDuplicates, len(uniqueItemIDs), &groupNumber,
				generateGroupNameAndWriteEmptyRowsForSkippedGroups(&groupNumber, groups, len(orderedItemIDListWithDuplicates), csvWriter),
				csvWriter)).Error())
		writeEmptyRowsForSkippedGroupsAtTheEnd(groupNumber, batchBoundary, groups, len(orderedItemIDListWithDuplicates), csvWriter)
	}
}

func generateGroupNameAndWriteEmptyRowsForSkippedGroups(
	groupNumber *int, groups []idName, numberOfItems int, csvWriter *csv.Writer,
) func(groupID int64) []string {
	return func(groupID int64) []string {
		for ; groups[*groupNumber].ID != groupID; *groupNumber++ {
			writeEmptyGroupProgressResultRow(csvWriter, groups[*groupNumber].Name, numberOfItems)
		}
		return []string{groups[*groupNumber].Name}
	}
}

func writeEmptyRowsForSkippedGroupsAtTheEnd(groupNumber, batchBoundary int, groups []idName, numberOfItems int, csvWriter *csv.Writer) {
	for ; groupNumber < batchBoundary; groupNumber++ {
		writeEmptyGroupProgressResultRow(csvWriter, groups[groupNumber].Name, numberOfItems)
	}
}

func writeEmptyGroupProgressResultRow(csvWriter *csv.Writer, groupName string, numberOfItems int) {
	service.MustNotBeError(
		csvWriter.Write(
			append([]string{groupName}, make([]string, numberOfItems)...)))
}
