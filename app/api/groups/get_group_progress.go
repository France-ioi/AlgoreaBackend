package groups

import (
	"net/http"
	"reflect"
	"strconv"
	"strings"

	"github.com/France-ioi/mapstructure"
	"github.com/go-chi/render"
	"github.com/jinzhu/gorm"

	"github.com/France-ioi/AlgoreaBackend/v2/app/database"
	"github.com/France-ioi/AlgoreaBackend/v2/app/service"
)

const (
	defaultGroupProgressLimit    = 10
	maxAllowedGroupProgressLimit = 20
)

// swagger:model groupGroupProgressResponseTableCell
type groupGroupProgressResponseTableCell struct {
	// The child’s `group_id`
	// required:true
	GroupID int64 `json:"group_id,string"`
	// required:true
	ItemID int64 `json:"item_id,string"`
	// Average score of all "end-members".
	// The score of an "end-member" is the max of his `results.score` or 0 if no results.
	// required:true
	AverageScore float32 `json:"average_score"`
	// % (float [0,1]) of "end-members" who have validated the task.
	// An "end-member" has validated a task if one of his results has `results.validated` = 1.
	// No results for an "end-member" is considered as not validated.
	// required:true
	ValidationRate float32 `json:"validation_rate"`
	// Average number of hints requested by each "end-member".
	// The number of hints requested of an "end-member" is the `results.hints_cached`
	// of the result with the best score
	// (if several with the same score, we use the first result chronologically on `score_obtained_at`).
	// required:true
	AvgHintsRequested float32 `json:"avg_hints_requested"`
	// Average number of submissions made by each "end-member".
	// The number of submissions made by an "end-member" is the `results.submissions`.
	// of the result with the best score
	// (if several with the same score, we use the first result chronologically on `score_obtained_at`).
	// required:true
	AvgSubmissions float32 `json:"avg_submissions"`
	// Average time spent among all the "end-members" (in seconds). The time spent by an "end-member" is computed as:
	//
	//   1) if no results yet: 0
	//
	//   2) if one result validated: min(`validated_at`) - min(`started_at`)
	//     (i.e., time between the first time it started one (any) result
	//      and the time he first validated the task)
	//
	//   3) if no results validated: `now` - min(`started_at`)
	// required:true
	AvgTimeSpent float32 `json:"avg_time_spent"`
}

// swagger:operation GET /groups/{group_id}/group-progress groups groupGroupProgress
//
//	---
//	summary: Get group progress
//	description: >
//						 Returns the current progress of a group on a subset of items.
//
//
//						 For each item from `{parent_item_id}` and its visible children, displays the result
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
//		- name: from.id
//			description: Start the page from the group next to the group with `id`=`{from.id}`
//			in: query
//			type: integer
//			format: int64
//		- name: limit
//			description: Display results for the first N groups (sorted by `name`)
//			in: query
//			type: integer
//			maximum: 20
//			default: 10
//		- name: attempt_view
//			description: >
//				`best` (default): for each "end-member", the result with the best score across all the attempts counts.
//
//				`first`: for each "end-member", only the first-attempt result counts
//				(see `groupUserProgressFirstAttemptResponseTableCell` for the definition of the first attempt);
//				the time spent of an "end-member" is then the time of the first-attempt result
//				(from its `started_at` to its `validated_at` or now).
//			in: query
//			type: string
//			enum: [best, first]
//			default: best
//	responses:
//		"200":
//			description: >
//				OK. Success response with groups progress on items
//				For each item from `{parent_item_id}` and its visible children, displays the result for each direct child
//				of the given group_id whose type is not in (Team, User). Values are averages of all the group's
//				"end-members" where “end-member” defined as descendants of the group which are either
//				1) teams or
//				2) users who descend from the input group not only through teams (one or more).
//			schema:
//				type: array
//				items:
//					"$ref": "#/definitions/groupGroupProgressResponseTableCell"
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
func (srv *Service) getGroupProgress(responseWriter http.ResponseWriter, httpRequest *http.Request) error {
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

	if len(itemParentIDs) == 0 {
		render.Respond(responseWriter, httpRequest, []map[string]any{})
		return nil
	}

	// Preselect item IDs since we want to use them twice (for end members stats and for final stats)
	// There should not be many of them
	orderedItemIDListWithDuplicates, uniqueItemIDs, itemOrder, itemsSubQuery := preselectIDsOfVisibleItems(store, itemParentIDs, user)

	// Preselect IDs of groups for that we will calculate the final stats.
	// All the "end members" are descendants of these groups.
	// There should not be too many of groups because we paginate on them.
	var ancestorGroupIDs []any
	ancestorGroupIDQuery := store.ActiveGroupGroups().
		Where("groups_groups_active.parent_group_id = ?", groupID).
		Where("groups_groups_active.child_group_type NOT IN('Team', 'User')").
		Joins("JOIN `groups` AS group_child ON group_child.id = groups_groups_active.child_group_id")
	ancestorGroupIDQuery, err = service.ApplySortingAndPaging(
		httpRequest, ancestorGroupIDQuery,
		&service.SortingAndPagingParameters{
			Fields: service.SortingAndPagingFields{
				"name": {ColumnName: "group_child.name"},
				"id":   {ColumnName: "group_child.id"},
			},
			DefaultRules: "name,id",
			TieBreakers:  service.SortingAndPagingTieBreakers{"id": service.FieldTypeInt64},
		})
	service.MustNotBeError(err)

	ancestorGroupIDQuery = service.NewQueryLimiter().
		SetDefaultLimit(defaultGroupProgressLimit).SetMaxAllowedLimit(maxAllowedGroupProgressLimit).
		Apply(httpRequest, ancestorGroupIDQuery)
	service.MustNotBeError(ancestorGroupIDQuery.
		Pluck("group_child.id", &ancestorGroupIDs).Error())
	if len(ancestorGroupIDs) == 0 {
		render.Respond(responseWriter, httpRequest, []map[string]any{})
		return nil
	}

	endMembers := store.ActiveGroupAncestors().
		Select("child_group_id AS id").
		Where("ancestor_group_id IN(?)", ancestorGroupIDs).
		Where("child_group_type = 'Team' OR child_group_type = 'User'").
		Group("child_group_id")

	var endMembersStats *database.DB
	if attemptSelection == FirstAttempt {
		endMembersStats = joinFirstAttemptResults(
			store.Raw(`
				SELECT
					end_members.id,
					items.id AS item_id, `+firstAttemptResultFields+`
				FROM ? AS end_members`, endMembers.SubQuery()).
				Joins("JOIN ? AS items", itemsSubQuery),
			firstAttemptsSubQuery(
				store, endMembers.SubQuery(),
				progressMatrixFirstAttemptTree(store, itemParentIDs, orderedItemIDListWithDuplicates, itemOrder)),
			"end_members.id",
		)
	} else {
		endMembersStats = bestEndMembersStats(store, endMembers, itemsSubQuery)
	}

	var result []*groupGroupProgressResponseTableCell
	// It still takes more than 2 minutes to complete on large data sets
	scanAndBuildProgressResults(
		store.ActiveGroupAncestors().
			Select(`
				groups_ancestors_active.ancestor_group_id AS group_id,
				member_stats.item_id,
				AVG(member_stats.score) AS average_score,
				AVG(member_stats.validated) AS validation_rate,
				AVG(member_stats.hints_requested) AS avg_hints_requested,
				AVG(member_stats.submissions) AS avg_submissions,
				AVG(member_stats.time_spent) AS avg_time_spent`).
			Joins("JOIN ? AS member_stats ON member_stats.id = groups_ancestors_active.child_group_id", endMembersStats.SubQuery()).
			Where("groups_ancestors_active.ancestor_group_id IN (?)", ancestorGroupIDs).
			Group("groups_ancestors_active.ancestor_group_id, member_stats.item_id").
			Order(gorm.Expr(
				"FIELD(groups_ancestors_active.ancestor_group_id"+strings.Repeat(", ?", len(ancestorGroupIDs))+")",
				ancestorGroupIDs...)),
		orderedItemIDListWithDuplicates, len(uniqueItemIDs), &result,
	)

	render.Respond(responseWriter, httpRequest, result)
	return nil
}

func bestEndMembersStats(store *database.DataStore, endMembers *database.DB, itemsSubQuery any) *database.DB {
	return store.Raw(`
		SELECT
			end_members.id,
			items.id AS item_id,
			IFNULL(result_with_best_score.score, 0) AS score,
			IFNULL(result_with_best_score.validated, 0) AS validated,
			IFNULL(result_with_best_score.hints_cached, 0) AS hints_requested,
			IFNULL(result_with_best_score.submissions, 0) AS submissions,
			IF(result_with_best_score.participant_id IS NULL,
				0,
				(
					SELECT GREATEST(IF(result_with_best_score.validated,
						TIMESTAMPDIFF(SECOND, MIN(started_at), MIN(validated_at)),
						TIMESTAMPDIFF(SECOND, MIN(started_at), NOW())
					), 0)
					FROM results
					WHERE participant_id = end_members.id AND item_id = items.id
				)
			) AS time_spent
		FROM ? AS end_members`, endMembers.SubQuery()).
		Joins("JOIN ? AS items", itemsSubQuery).
		Joins(`
			LEFT JOIN LATERAL (
				SELECT score_computed AS score, validated, hints_cached, submissions, participant_id
				FROM results
				WHERE participant_id = end_members.id AND item_id = items.id
				ORDER BY participant_id, item_id, score_computed DESC, score_obtained_at
				LIMIT 1
			) AS result_with_best_score ON 1`)
}

func preselectIDsOfVisibleItems(store *database.DataStore, itemParentIDs []int64, user *database.User) (
	orderedItemIDListWithDuplicates []int64, uniqueItemIDs []string, itemOrder []int, itemsSubQuery any,
) {
	itemParentIDsAsIntSlice := make([]any, len(itemParentIDs))
	for i, parentID := range itemParentIDs {
		itemParentIDsAsIntSlice[i] = parentID
	}

	var parentChildPairs []struct {
		ParentItemID int64
		ChildItemID  int64
	}

	service.MustNotBeError(store.ItemItems().
		Select("items_items.child_item_id AS id").
		Where("parent_item_id IN (?)", itemParentIDs).
		Joins("JOIN ? AS permissions ON permissions.item_id = items_items.child_item_id",
			store.Permissions().MatchingUserAncestors(user).
				Select("item_id").
				WherePermissionIsAtLeast("view", "info").SubQuery()).
		Order(gorm.Expr(
			"FIELD(items_items.parent_item_id"+strings.Repeat(", ?", len(itemParentIDs))+"), items_items.child_order",
			itemParentIDsAsIntSlice...)).
		Group("items_items.parent_item_id, items_items.child_item_id").
		Select("items_items.parent_item_id, items_items.child_item_id").
		Scan(&parentChildPairs).Error())

	// parent1_id, child1_1_id, ..., parent2_id, child2_1_id, ...
	orderedItemIDListWithDuplicates = make([]int64, 0, len(itemParentIDs)+len(parentChildPairs))
	itemOrder = make([]int, 0, len(itemParentIDs)+len(parentChildPairs))
	currentParentIDIndex := 0

	// child_id -> true, will be used to construct a list of unique item ids
	childItemIDMap := make(map[int64]bool, len(parentChildPairs))

	orderedItemIDListWithDuplicates = append(orderedItemIDListWithDuplicates, itemParentIDs[0])
	itemOrder = append(itemOrder, 0)
	currentChildNumber := 0
	for parentChildPairIndex := range parentChildPairs {
		for itemParentIDs[currentParentIDIndex] != parentChildPairs[parentChildPairIndex].ParentItemID {
			currentParentIDIndex++
			currentChildNumber = 0
			orderedItemIDListWithDuplicates = append(orderedItemIDListWithDuplicates, itemParentIDs[currentParentIDIndex])
			itemOrder = append(itemOrder, 0)
		}
		orderedItemIDListWithDuplicates = append(orderedItemIDListWithDuplicates, parentChildPairs[parentChildPairIndex].ChildItemID)
		childItemIDMap[parentChildPairs[parentChildPairIndex].ChildItemID] = true
		currentChildNumber++
		itemOrder = append(itemOrder, currentChildNumber)
	}

	// Create an unordered list of all the unique item ids (parents and children).
	//	Note: itemParentIDs slice doesn't contain duplicates because resolveAndCheckParentIDs() guarantees that.
	itemIDs := make([]string, len(itemParentIDs), len(childItemIDMap)+len(itemParentIDs))
	for i, parentID := range itemParentIDs {
		itemIDs[i] = strconv.FormatInt(parentID, 10)
	}
	for itemID := range childItemIDMap {
		itemIDs = append(itemIDs, strconv.FormatInt(itemID, 10))
	}

	itemsSubQuery = gorm.Expr(`JSON_TABLE('[` + strings.Join(itemIDs, ", ") + `]', "$[*]" COLUMNS(id BIGINT PATH "$"))`)
	return orderedItemIDListWithDuplicates, itemIDs, itemOrder, itemsSubQuery
}

func appendTableRowToResult(orderedItemIDListWithDuplicates []int64, reflResultRowMap reflect.Value, resultPtr any) {
	// resultPtr is *[]*tableCellType
	reflTableCellType := reflect.TypeOf(resultPtr).Elem().Elem().Elem()
	// []*tableCellType
	reflTableRow := reflect.MakeSlice(
		reflect.SliceOf(reflect.PointerTo(reflTableCellType)), len(orderedItemIDListWithDuplicates), len(orderedItemIDListWithDuplicates))

	// Here we fill the table row with cells. As an item can be a child of multiple parents, the row may contain duplicates.
	for index, itemID := range orderedItemIDListWithDuplicates {
		reflTableRow.Index(index).Set(reflResultRowMap.MapIndex(reflect.ValueOf(itemID)))
	}
	reflResultPtr := reflect.ValueOf(resultPtr)
	// this means: *resultPtr = append(*resultPtr, tableRow)
	reflResultPtr.Elem().Set(reflect.AppendSlice(reflResultPtr.Elem(), reflTableRow))
}

// resultPtr should be a pointer to a slice of pointers to table cells.
func scanAndBuildProgressResults(
	query *database.DB, orderedItemIDListWithDuplicates []int64, uniqueItemsCount int, resultPtr any,
) {
	// resultPtr is *[]*tableCellType
	reflTableCellType := reflect.TypeOf(resultPtr).Elem().Elem().Elem()
	reflDecodedTableCell := reflect.New(reflTableCellType).Elem()
	decoder, err := mapstructure.NewDecoder(&mapstructure.DecoderConfig{
		// will convert strings with time in DB format to database.Time
		DecodeHook: mapstructure.ComposeDecodeHookFunc(
			func(f reflect.Type, t reflect.Type, data any) (any, error) {
				if f.Kind() != reflect.String {
					return data, nil
				}
				if t != reflect.TypeFor[database.Time]() {
					return data, nil
				}

				// Convert it by parsing
				result := &database.Time{}
				err := result.ScanString(data.(string)) //nolint:forcetypeassert // we've verified that f.Kind() == reflect.String
				service.MustNotBeError(err)
				return *result, nil
			},
		),
		Result:           reflDecodedTableCell.Addr().Interface(),
		TagName:          "json",
		ZeroFields:       true, // this marks keys with null values as used
		WeaklyTypedInput: true,
	})
	service.MustNotBeError(err)

	// here we will store results for each item: map[int64]*tableCellType
	reflResultRowMap := reflect.MakeMapWithSize(
		reflect.MapOf(reflect.TypeFor[int64](), reflect.PointerTo(reflTableCellType)), uniqueItemsCount)
	previousGroupID := int64(-1)
	service.MustNotBeError(query.ScanAndHandleMaps(func(cell map[string]any) error {
		// convert map[string]interface{} into tableCellType and store the result in reflDecodedTableCell
		service.MustNotBeError(decoder.Decode(cell))

		//nolint:forcetypeassert // we know that GroupID is int64
		groupID := reflDecodedTableCell.FieldByName("GroupID").Interface().(int64)
		if groupID != previousGroupID {
			if previousGroupID != -1 {
				// Moving to a next row of the results table, so we should insert cells from the map into the results slice
				appendTableRowToResult(orderedItemIDListWithDuplicates, reflResultRowMap, resultPtr)
				// and initialize a new map for cells
				reflResultRowMap = reflect.MakeMapWithSize(
					reflect.MapOf(reflect.TypeFor[int64](), reflect.PointerTo(reflTableCellType)), uniqueItemsCount)
			}
			previousGroupID = groupID
		}

		// as reflDecodedTableCell will be reused on the next step of the loop, we should create a copy
		reflDecodedRowCopy := reflect.New(reflTableCellType).Elem()
		reflDecodedRowCopy.Set(reflDecodedTableCell)
		reflResultRowMap.SetMapIndex(reflDecodedTableCell.FieldByName("ItemID"), reflDecodedRowCopy.Addr())
		return nil
	}).Error())

	// If no end members, return an empty result
	if previousGroupID == -1 {
		reflResultPtr := reflect.ValueOf(resultPtr)
		reflResultPtr.Elem().Set(reflect.MakeSlice(reflect.SliceOf(reflResultPtr.Elem().Type().Elem()), 0, 0))
		return
	}

	// store the last row of the table
	appendTableRowToResult(orderedItemIDListWithDuplicates, reflResultRowMap, resultPtr)
}

func resolveAndCheckParentIDs(
	store *database.DataStore, r *http.Request, user *database.User, canWatchPermission string,
) ([]int64, error) {
	itemParentIDs, err := service.ResolveURLQueryGetInt64SliceField(r, "parent_item_ids")
	if err != nil {
		return nil, service.ErrInvalidRequest(err)
	}
	itemParentIDs = uniqueIDs(itemParentIDs)
	if len(itemParentIDs) > 0 {
		var cnt int
		service.MustNotBeError(store.Permissions().MatchingUserAncestors(user).
			WherePermissionIsAtLeast("watch", canWatchPermission).Where("item_id IN(?)", itemParentIDs).
			PluckFirst("COUNT(DISTINCT item_id)", &cnt).Error())
		if cnt != len(itemParentIDs) {
			return nil, service.ErrAPIInsufficientAccessRights
		}
	}
	return itemParentIDs, nil
}

func uniqueIDs(ids []int64) []int64 {
	idsMap := make(map[int64]bool, len(ids))
	result := make([]int64, 0, len(ids))
	for _, id := range ids {
		if !idsMap[id] {
			result = append(result, id)
			idsMap[id] = true
		}
	}
	return result
}
