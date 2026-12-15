package groups

import (
	"net/http"
	"strings"

	"github.com/go-chi/render"
	"github.com/jinzhu/gorm"

	"github.com/France-ioi/AlgoreaBackend/v2/app/database"
	"github.com/France-ioi/AlgoreaBackend/v2/app/service"
)

// swagger:model groupTeamProgressResponseTableCell
type groupTeamProgressResponseTableCell struct {
	// The team’s `group_id`
	// required:true
	GroupID int64 `json:"group_id,string"`
	// required:true
	ItemID int64 `json:"item_id,string"`
	// Current score. If there are no results, the score is 0
	// required:true
	Score float32 `json:"score"`
	// Whether the team has the item validated
	// required:true
	Validated bool `json:"validated"`
	// required:true
	LatestActivityAt *database.Time `json:"latest_activity_at"`
	// Number of hints requested for the result with the best score (if multiple, take the first one, chronologically).
	// If there are no results, the number of hints is 0.
	// required:true
	HintsRequested int32 `json:"hints_requested"`
	// Number of submissions for the result with the best score (if multiple, take the first one, chronologically).
	// If there are no results, the number of submissions is 0.
	// required:true
	Submissions int32 `json:"submissions"`
	// Time spent by the team (in seconds):
	//
	//   1) if no results yet: 0
	//
	//   2) if one result validated: min(`validated_at`) - min(`started_at`)
	//     (i.e., time between the first time it started one (any) attempt
	//      and the time he first validated the task)
	//
	//   3) if no results validated: `now` - min(`started_at`)
	// required:true
	TimeSpent int32 `json:"time_spent"`
}

// A cell of `groupTeamProgress` with `attempt_view=first`.
//
// The score, validation, activity, hints, submissions and time spent are those of the team's first-attempt result
// (see `groupUserProgressFirstAttemptResponseTableCell` for the definition of the first attempt).
//
// swagger:model groupTeamProgressFirstAttemptResponseTableCell
type groupTeamProgressFirstAttemptResponseTableCell struct {
	groupTeamProgressResponseTableCell `json:",squash"` //nolint:tagliatelle // embedded; not a JSON object key

	// The attempt of the team's first-attempt result, null if there is no such result
	// required:true
	AttemptID *int64 `json:"attempt_id,string"`
}

// swagger:operation GET /groups/{group_id}/team-progress groups groupTeamProgress
//
//	---
//	summary: Get group progress for teams
//	description: >
//						 Returns the current progress of teams on a subset of items.
//
//
//						 For each item from `{parent_item_id}` and its visible children,
//						 displays the result of each team among the descendants of the group.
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
//			required: true
//			type: array
//			items:
//				type: integer
//				format: int64
//		- name: from.id
//			description: Start the page from the team next to the team with `id`=`{from.id}`
//			in: query
//			type: integer
//			format: int64
//		- name: limit
//			description: Display results for the first N teams (sorted by `name`)
//			in: query
//			type: integer
//			maximum: 1000
//			default: 500
//		- name: attempt_view
//			description: >
//				`best` (default): the result with the best score across all the attempts counts.
//
//				`first`: only the first attempt of each team counts (see `groupTeamProgressFirstAttemptResponseTableCell`),
//				and the response cells get an `attempt_id`.
//			in: query
//			type: string
//			enum: [best, first]
//			default: best
//	responses:
//		"200":
//			description: >
//				OK. Success response with teams progress on items
//				(cells are `groupTeamProgressFirstAttemptResponseTableCell` when `attempt_view=first`)
//			schema:
//				type: array
//				items:
//					"$ref": "#/definitions/groupTeamProgressResponseTableCell"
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
func (srv *Service) getTeamProgress(responseWriter http.ResponseWriter, httpRequest *http.Request) error {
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

	// Preselect item IDs since we need them to build the results table (there shouldn't be many)
	orderedItemIDListWithDuplicates, uniqueItemIDs, itemOrder, itemsSubQuery := preselectIDsOfVisibleItems(store, itemParentIDs, user)

	// Preselect IDs of end member for that we will calculate the stats.
	// There should not be too many of end members on one page.
	var teamIDs []any
	teamIDQuery := store.ActiveGroupAncestors().
		Joins("JOIN `groups` ON groups.id = groups_ancestors_active.child_group_id").
		Where("groups_ancestors_active.ancestor_group_id = ?", groupID).
		Where("groups_ancestors_active.child_group_type = 'Team'").
		Where("groups_ancestors_active.child_group_id != groups_ancestors_active.ancestor_group_id")
	teamIDQuery, err = service.ApplySortingAndPaging(
		httpRequest, teamIDQuery,
		&service.SortingAndPagingParameters{
			Fields: service.SortingAndPagingFields{
				"name": {ColumnName: "groups.name"},
				"id":   {ColumnName: "groups.id"},
			},
			DefaultRules: "name,id",
			TieBreakers:  service.SortingAndPagingTieBreakers{"id": service.FieldTypeInt64},
		})
	service.MustNotBeError(err)

	teamIDQuery = service.NewQueryLimiter().Apply(httpRequest, teamIDQuery)
	service.MustNotBeError(teamIDQuery.
		Pluck("groups.id", &teamIDs).Error())

	if len(teamIDs) == 0 {
		render.Respond(responseWriter, httpRequest, []map[string]any{})
		return nil
	}

	if attemptSelection == FirstAttempt {
		var result []*groupTeamProgressFirstAttemptResponseTableCell
		scanAndBuildProgressResults(
			joinFirstAttemptResults(
				store.Groups().
					Select(`
						items.id AS item_id,
						groups.id AS group_id, `+firstAttemptResultFields+`,
						first_attempt_result.attempt_id AS attempt_id`).
					Joins(`JOIN items ON items.id IN (SELECT id FROM ? AS item_ids)`, itemsSubQuery),
				firstAttemptsSubQuery(
					store, store.Groups().Select("id").Where("id IN (?)", teamIDs).SubQuery(),
					progressMatrixFirstAttemptTree(store, itemParentIDs, orderedItemIDListWithDuplicates, itemOrder)),
				"groups.id",
			).
				Where("groups.id IN (?)", teamIDs).
				Order(gorm.Expr(
					"FIELD(groups.id"+strings.Repeat(", ?", len(teamIDs))+")",
					teamIDs...)),
			orderedItemIDListWithDuplicates, len(uniqueItemIDs), &result,
		)
		render.Respond(responseWriter, httpRequest, result)
		return nil
	}

	var result []*groupTeamProgressResponseTableCell
	scanAndBuildProgressResults(store.Groups().
		Select(`
			items.id AS item_id,
			groups.id AS group_id,
			IFNULL(result_with_best_score.score_computed, 0) AS score,
			IFNULL(result_with_best_score.validated, 0) AS validated,
			(SELECT MAX(latest_activity_at) FROM results WHERE participant_id = groups.id AND item_id = items.id) AS latest_activity_at,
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
					WHERE participant_id = groups.id AND item_id = items.id
				)
			) AS time_spent`).
		Joins(`JOIN items ON items.id IN (SELECT id FROM ? AS item_ids)`, itemsSubQuery).
		Joins(`
			LEFT JOIN LATERAL (
				SELECT score_computed, validated, hints_cached, submissions, participant_id
				FROM results
				WHERE participant_id = groups.id AND item_id = items.id
				ORDER BY participant_id, item_id, score_computed DESC, score_obtained_at
				LIMIT 1
			) AS result_with_best_score ON 1`).
		Where("groups.id IN (?)", teamIDs).
		Order(gorm.Expr(
			"FIELD(groups.id"+strings.Repeat(", ?", len(teamIDs))+")",
			teamIDs...)),
		orderedItemIDListWithDuplicates, len(uniqueItemIDs), &result,
	)

	render.Respond(responseWriter, httpRequest, result)
	return nil
}
