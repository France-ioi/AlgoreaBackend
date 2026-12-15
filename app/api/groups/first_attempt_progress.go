package groups

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/jinzhu/gorm"

	"github.com/France-ioi/AlgoreaBackend/v2/app/database"
	"github.com/France-ioi/AlgoreaBackend/v2/app/service"
)

// ProgressAttemptSelection tells which results of a participant are reported by the progress endpoints.
type ProgressAttemptSelection int

const (
	// BestAttempts reports, for each participant and item, the result with the best score across all the attempts.
	BestAttempts ProgressAttemptSelection = iota
	// FirstAttempt reports, for each participant and item, only the result of the participant's first attempt:
	// the lowest attempt id on the nearest ancestor-or-self of the item allowing multiple attempts,
	// with descendant results taken under that parent attempt (never falling back to a later attempt).
	FirstAttempt
)

// Values of the `attempt_view` query parameter (and of the group results token's `attempt_view`).
const (
	AttemptViewBest  = "best"
	AttemptViewFirst = "first"
)

const attemptViewParameter = "attempt_view"

var errInvalidAttemptView = errors.New("wrong value for attempt_view (should be one of: best, first)")

// ParseAttemptView converts an `attempt_view` value into an attempt selection ("" means `best`).
func ParseAttemptView(attemptView string) (ProgressAttemptSelection, error) {
	switch attemptView {
	case "", AttemptViewBest:
		return BestAttempts, nil
	case AttemptViewFirst:
		return FirstAttempt, nil
	default:
		return BestAttempts, errInvalidAttemptView
	}
}

// resolveProgressAttemptSelection reads the optional `attempt_view` query parameter (`best` by default, or `first`).
func resolveProgressAttemptSelection(httpRequest *http.Request) (ProgressAttemptSelection, error) {
	if !service.URLQueryPathHasField(httpRequest, attemptViewParameter) {
		return BestAttempts, nil
	}
	// The parameter is present (possibly as an empty value: `?attempt_view`).
	attemptView := httpRequest.URL.Query().Get(attemptViewParameter)
	if attemptView == "" {
		return BestAttempts, service.ErrInvalidRequest(errInvalidAttemptView)
	}
	attemptSelection, err := ParseAttemptView(attemptView)
	if err != nil {
		return BestAttempts, service.ErrInvalidRequest(err)
	}
	return attemptSelection, nil
}

// firstAttemptItemNode is an item of the tree along which first attempts are selected.
// Roots have an anchor (their nearest ancestor-or-self allowing multiple attempts, or themselves),
// other items have the parent under which their attempt is selected.
type firstAttemptItemNode struct {
	ID       int64  `json:"id"`
	ParentID *int64 `json:"parent_id,omitempty"`
	AnchorID int64  `json:"anchor_id,omitempty"`
}

// progressExportFilenameSuffix marks the names of exported files with the attempt selection
// (nothing for the default best-across-attempts selection).
func progressExportFilenameSuffix(attemptSelection ProgressAttemptSelection, separator string) string {
	if attemptSelection == FirstAttempt {
		return separator + "first_attempt"
	}
	return ""
}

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

// progressMatrixFirstAttemptTree builds the first-attempt item tree of a progress matrix:
// the parent items are roots, and each child item is attached to the first parent it is listed under.
func progressMatrixFirstAttemptTree(
	store *database.DataStore, itemParentIDs, orderedItemIDListWithDuplicates []int64, itemOrder []int,
) []firstAttemptItemNode {
	anchors := firstAttemptAnchors(store, itemParentIDs)
	nodes := make([]firstAttemptItemNode, 0, len(orderedItemIDListWithDuplicates))
	addedItems := make(map[int64]bool, len(orderedItemIDListWithDuplicates))
	for _, parentID := range itemParentIDs {
		nodes = append(nodes, firstAttemptItemNode{ID: parentID, AnchorID: anchors[parentID]})
		addedItems[parentID] = true
	}

	var currentParentID int64
	for index, itemID := range orderedItemIDListWithDuplicates {
		if itemOrder[index] == 0 {
			currentParentID = itemID
			continue
		}
		if addedItems[itemID] {
			continue
		}
		addedItems[itemID] = true
		parentID := currentParentID
		nodes = append(nodes, firstAttemptItemNode{ID: itemID, ParentID: &parentID})
	}
	return nodes
}

// firstAttemptAnchors returns, for each root item, its nearest ancestor-or-self allowing multiple attempts.
// As items form a DAG, the deepest such ancestor (the one having the most ancestors) is chosen.
// Items without such an ancestor are their own anchors.
func firstAttemptAnchors(store *database.DataStore, rootIDs []int64) map[int64]int64 {
	anchors := make(map[int64]int64, len(rootIDs))
	for _, rootID := range rootIDs {
		anchors[rootID] = rootID
	}
	if len(rootIDs) == 0 {
		return anchors
	}

	var rootsAllowingMultipleAttempts []int64
	service.MustNotBeError(store.Items().
		Where("id IN (?) AND allows_multiple_attempts", rootIDs).
		Pluck("id", &rootsAllowingMultipleAttempts).Error())
	anchoredRoots := make(map[int64]bool, len(rootIDs))
	for _, rootID := range rootsAllowingMultipleAttempts {
		anchoredRoots[rootID] = true
	}

	var ancestors []struct {
		ChildItemID    int64
		AncestorItemID int64
	}
	service.MustNotBeError(store.ItemAncestors().
		Joins("JOIN items ON items.id = items_ancestors.ancestor_item_id AND items.allows_multiple_attempts").
		Where("items_ancestors.child_item_id IN (?)", rootIDs).
		Select(`
			items_ancestors.child_item_id, items_ancestors.ancestor_item_id,
			(SELECT COUNT(*) FROM items_ancestors AS ancestors_of_ancestor
			 WHERE ancestors_of_ancestor.child_item_id = items_ancestors.ancestor_item_id) AS depth`).
		Order("items_ancestors.child_item_id, depth DESC, items_ancestors.ancestor_item_id").
		Scan(&ancestors).Error())
	for index := range ancestors {
		rootID := ancestors[index].ChildItemID
		if anchoredRoots[rootID] {
			continue
		}
		anchors[rootID] = ancestors[index].AncestorItemID
		anchoredRoots[rootID] = true
	}
	return anchors
}

// firstAttemptsCTE returns a recursive CTE named `first_attempts` (participant_id, item_id, attempt_id)
// giving the selected first attempt of each participant on each item of the tree.
// The participants are given by a subquery having an `id` column, bound to the only `?` placeholder of the CTE.
// Rows having a NULL attempt_id mean that the participant has no first-attempt result.
func firstAttemptsCTE(nodes []firstAttemptItemNode) string {
	// firstAttemptItemNode only holds ints / *int64; Marshal cannot fail on it.
	encodedNodes, _ := json.Marshal(nodes)
	itemTree := `JSON_TABLE('` + string(encodedNodes) + `', "$[*]" COLUMNS(
		id BIGINT PATH "$.id", parent_id BIGINT PATH "$.parent_id", anchor_id BIGINT PATH "$.anchor_id"))`

	return `
		first_attempts (participant_id, item_id, attempt_id) AS (
			SELECT participants.id, item_tree.id, (` +
		firstAttemptOfItemUnderAttemptSQL("participants.id", "item_tree.id", "first_attempt_on_anchor.attempt_id") + `)
			FROM ? AS participants
			JOIN ` + itemTree + ` AS item_tree ON item_tree.parent_id IS NULL
			JOIN LATERAL (
				SELECT MIN(attempt_id) AS attempt_id FROM results
				WHERE participant_id = participants.id AND item_id = item_tree.anchor_id
			) AS first_attempt_on_anchor ON 1
			UNION ALL
			SELECT first_attempts.participant_id, item_tree.id, (` +
		firstAttemptOfItemUnderAttemptSQL("first_attempts.participant_id", "item_tree.id", "first_attempts.attempt_id") + `)
			FROM first_attempts
			JOIN ` + itemTree + ` AS item_tree ON item_tree.parent_id = first_attempts.item_id
			WHERE first_attempts.attempt_id IS NOT NULL
		)`
}

// firstAttemptOfItemUnderAttemptSQL selects the lowest attempt of the participant having a result on the item
// within the given parent attempt: either the parent attempt itself or an attempt created on the item from it.
func firstAttemptOfItemUnderAttemptSQL(participantColumn, itemColumn, parentAttemptColumn string) string {
	return `
		SELECT MIN(results.attempt_id)
		FROM results
		JOIN attempts ON attempts.participant_id = results.participant_id AND attempts.id = results.attempt_id
		WHERE results.participant_id = ` + participantColumn + ` AND results.item_id = ` + itemColumn + ` AND (
			results.attempt_id = ` + parentAttemptColumn + ` OR
			(attempts.root_item_id = ` + itemColumn + ` AND attempts.parent_attempt_id = ` + parentAttemptColumn + `)
		)`
}

// firstAttemptsSubQuery returns the content of the `first_attempts` CTE as a subquery.
func firstAttemptsSubQuery(store *database.DataStore, participants any, nodes []firstAttemptItemNode) any {
	return store.Raw(
		"WITH RECURSIVE "+firstAttemptsCTE(nodes)+" SELECT participant_id, item_id, attempt_id FROM first_attempts",
		participants).SubQuery()
}

// joinFirstAttemptResults joins the first-attempt result (as `first_attempt_result`)
// of the participant given by participantColumn on `items`.
func joinFirstAttemptResults(db *database.DB, firstAttempts any, participantColumn string) *database.DB {
	return db.
		Joins(`
			LEFT JOIN ? AS first_attempts
			ON first_attempts.participant_id = `+participantColumn+` AND first_attempts.item_id = items.id`, firstAttempts).
		Joins(`
			LEFT JOIN results AS first_attempt_result
			ON first_attempt_result.participant_id = first_attempts.participant_id AND
				first_attempt_result.attempt_id = first_attempts.attempt_id AND
				first_attempt_result.item_id = items.id`)
}

// joinUserFirstAttemptResults joins the first-attempt result (as `first_attempt_result`) of the user
// given by userIDColumn or of one of his teams on `items`, requiring the `first_attempts` CTE
// to be computed for the user and his teams.
// When both the user and his teams have a first-attempt result, the one started first wins (the user wins ties).
func joinUserFirstAttemptResults(db *database.DB, userIDColumn string) *database.DB {
	return db.
		Joins(`
			LEFT JOIN LATERAL (
				SELECT first_attempts.participant_id, first_attempts.attempt_id
				FROM first_attempts
				JOIN results
					ON results.participant_id = first_attempts.participant_id AND
						 results.attempt_id = first_attempts.attempt_id AND
						 results.item_id = first_attempts.item_id
				WHERE first_attempts.item_id = items.id AND (
					first_attempts.participant_id = ` + userIDColumn + ` OR
					first_attempts.participant_id IN (
						SELECT groups_groups_active.parent_group_id
						FROM groups_groups_active
						WHERE groups_groups_active.is_team_membership = 1 AND
							groups_groups_active.child_group_id = ` + userIDColumn + `
					)
				)
				ORDER BY results.started_at IS NULL, results.started_at,
					first_attempts.participant_id <> ` + userIDColumn + `, first_attempts.participant_id
				LIMIT 1
			) AS chosen_first_attempt ON 1`).
		Joins(`
			LEFT JOIN results AS first_attempt_result
			ON first_attempt_result.participant_id = chosen_first_attempt.participant_id AND
				first_attempt_result.attempt_id = chosen_first_attempt.attempt_id AND
				first_attempt_result.item_id = items.id`)
}

// usersAndTheirTeamsSubQuery returns a subquery listing the given users and the teams they are members of.
func usersAndTheirTeamsSubQuery(userIDsList string) any {
	return gorm.Expr(`(
		SELECT group_id AS id FROM JSON_TABLE('[` + userIDsList + `]', "$[*]" COLUMNS(group_id BIGINT PATH "$")) AS users
		UNION
		SELECT parent_group_id FROM groups_groups_active
		WHERE is_team_membership = 1 AND child_group_id IN (` + userIDsList + `))`)
}

// firstAttemptResultFields are the progress fields computed from `first_attempt_result`.
const firstAttemptResultFields = `
	IFNULL(first_attempt_result.score_computed, 0) AS score,
	IFNULL(first_attempt_result.validated, 0) AS validated,
	first_attempt_result.latest_activity_at AS latest_activity_at,
	IFNULL(first_attempt_result.hints_cached, 0) AS hints_requested,
	IFNULL(first_attempt_result.submissions, 0) AS submissions,
	IFNULL(GREATEST(TIMESTAMPDIFF(SECOND, first_attempt_result.started_at,
		IF(first_attempt_result.validated, first_attempt_result.validated_at, NOW())), 0), 0) AS time_spent`
