package database

import (
	"database/sql"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/France-ioi/AlgoreaBackend/v2/app/logging"
	"github.com/France-ioi/AlgoreaBackend/v2/golang"
)

const (
	resultsPropagationLockName               = "results_propagation"
	resultsPropagationLockWaitTimeout        = 10 * time.Second
	resultsPropagationPropagationChunkSize   = 200
	resultsPropagationRecomputationChunkSize = 1000

	// Bound for post-unlock computeAllAccess after the main soft deadline. Must stay well under
	// cmd's propagationShutdownMargin (90s) so a budgeted run still has headroom for one worst-case
	// results chunk overshoot plus this permissions budget before the Lambda hard timeout.
	// Residual permissions stay queued in permissions_propagate and are resumable.
	postUnlockPermissionsBudget = 30 * time.Second

	// Exactly this many inbox rows per chunk (not an id-span width). Each chunk holds FK shared
	// locks on the referenced results rows until commit (INSERT + DELETE). 20000 stays within
	// MySQL's 65535 prepared-statement parameter cap for the IN (?) lists.
	defaultResultsPropagateDrainChunkSize = 20000
)

// resultsPropagateDrainChunkPhase identifies when the test hook runs inside a chunk transaction.
type resultsPropagateDrainChunkPhase int

const (
	// After INSERT, before DELETE — for late-commit / mid-drain insert tests.
	resultsPropagateDrainChunkAfterInsert resultsPropagateDrainChunkPhase = iota
	// After DELETE — inbox record locks from the DELETE are still held until commit.
	resultsPropagateDrainChunkAfterDelete
	// SELECT returned no rows (including the intentional trailing empty pass).
	resultsPropagateDrainChunkSelectEmpty
)

// results_propagate is an append-only inbox: after 2510272308 it had no indexes at all, and even
// with the AUTO_INCREMENT id PK, API writers and the drain must not contend on whole-table shared
// locks. Under the default REPEATABLE READ, INSERT ... SELECT takes shared next-key locks on every
// source row it reads and collides with concurrent API inserts; under READ COMMITTED InnoDB reads
// the source as a consistent read and takes no locks on it at all. Isolation cannot be changed
// inside an existing transaction.
//
//nolint:gochecknoglobals // isolation options shared by every drain transaction
var resultsPropagateDrainTxOptions = &sql.TxOptions{Isolation: sql.LevelReadCommitted}

//nolint:gochecknoglobals // overridable in tests via export_test.go
var (
	resultsPropagateDrainChunkSizeMu sync.RWMutex
	resultsPropagateDrainChunkSize   int64 = defaultResultsPropagateDrainChunkSize

	resultsPropagateDrainInsideChunkHookMu sync.RWMutex
	resultsPropagateDrainInsideChunkHook   func(store *DataStore, fromID, toID int64, phase resultsPropagateDrainChunkPhase)
)

func getResultsPropagateDrainChunkSize() int64 {
	resultsPropagateDrainChunkSizeMu.RLock()
	defer resultsPropagateDrainChunkSizeMu.RUnlock()
	return resultsPropagateDrainChunkSize
}

func setResultsPropagateDrainChunkSize(size int64) {
	if size < 1 {
		panic("resultsPropagateDrainChunkSize must be >= 1")
	}
	resultsPropagateDrainChunkSizeMu.Lock()
	defer resultsPropagateDrainChunkSizeMu.Unlock()
	resultsPropagateDrainChunkSize = size
}

func getResultsPropagateDrainInsideChunkHook() func(store *DataStore, fromID, toID int64, phase resultsPropagateDrainChunkPhase) {
	resultsPropagateDrainInsideChunkHookMu.RLock()
	defer resultsPropagateDrainInsideChunkHookMu.RUnlock()
	return resultsPropagateDrainInsideChunkHook
}

func setResultsPropagateDrainInsideChunkHook(hook func(store *DataStore, fromID, toID int64, phase resultsPropagateDrainChunkPhase)) {
	resultsPropagateDrainInsideChunkHookMu.Lock()
	defer resultsPropagateDrainInsideChunkHookMu.Unlock()
	resultsPropagateDrainInsideChunkHook = hook
}

// Chunks are expected to take well under a second. Anything above this is abnormal and worth a
// warning, since the per-chunk Debugf below is not emitted at production log level.
// Variable so that tests can lower it.
//
//nolint:gochecknoglobals // overridable in tests via export_test.go
var (
	resultsPropagationSlowChunkThresholdMu sync.RWMutex
	resultsPropagationSlowChunkThreshold   = 5 * time.Second
)

func getResultsPropagationSlowChunkThreshold() time.Duration {
	resultsPropagationSlowChunkThresholdMu.RLock()
	defer resultsPropagationSlowChunkThresholdMu.RUnlock()
	return resultsPropagationSlowChunkThreshold
}

func setResultsPropagationSlowChunkThreshold(d time.Duration) {
	resultsPropagationSlowChunkThresholdMu.Lock()
	defer resultsPropagationSlowChunkThresholdMu.Unlock()
	resultsPropagationSlowChunkThreshold = d
}

func (s *ResultStore) movePropagationMarksThenProcessResultsRecomputeForItemsAndPropagate() (err error) {
	defer recoverPanics(&err)

	CallBeforePropagationStepHook(PropagationStepResultsNamedLockAcquire)

	// Use a lock so that we don't execute the listener multiple times in parallel
	mustNotBeError(s.WithNamedLock(resultsPropagationLockName, resultsPropagationLockWaitTimeout, func(store *DataStore) error {
		CallBeforePropagationStepHook(PropagationStepResultsInsideNamedLockMoveFromResultsPropagateToResultsPropagateInternal)
		moveFromResultsPropagateToResultsPropagateInternal(store)
		CallBeforePropagationStepHook(PropagationStepResultsInsideNamedLockInsertIntoResultsPropagateInternal)
		setResultsPropagationFromTableResultsRecomputeForItems(store)

		_, err = store.Results().propagate(nil)
		return err
	}))

	return nil
}

func logPropagationStoppedEarlyIfNeeded(store *DataStore) {
	if !store.propagationSoftDeadlineExceeded() {
		return
	}

	type queueCount struct {
		name  string
		count int64
		err   error
	}
	queues := []queueCount{
		{name: store.Results().resultsPropagateTableName()},
		{name: "results_recompute_for_items"},
		{name: store.PermissionsGranted().permissionsPropagateTableName()},
	}
	parts := make([]string, 0, len(queues))
	anyRemaining := false
	countFailed := false
	for i := range queues {
		queue := &queues[i]
		queue.err = store.Table(queue.name).Count(&queue.count).Error()
		if queue.err != nil {
			countFailed = true
			parts = append(parts, fmt.Sprintf("%s=unknown (count failed: %v)", queue.name, queue.err))
			continue
		}
		if queue.count > 0 {
			anyRemaining = true
		}
		parts = append(parts, fmt.Sprintf("%s=%d", queue.name, queue.count))
	}
	if !anyRemaining && !countFailed {
		return
	}
	logging.EntryFromContext(store.ctx()).Warnf(
		"propagation stopped early: soft deadline exceeded, queued work still pending (%s)",
		strings.Join(parts, ", "))
}

// PropagateAndCollectUnlockedItemsForParticipant recomputes fields of results and propagates permissions for unlocked items.
// It returns the set of unlocked items for the given participant.
//
// Note: The method propagates results and permissions synchronously. It does not use propagations scheduling.
// Callers probably want to call this method inside a transaction and mark the transaction with DataStore.SetPropagationsModeToSync()
// to ensure it will not process results and permissions that are marked for propagation by other transactions.
//
// Note 2: The method does not process the results_recompute_for_items table.
func (s *ResultStore) PropagateAndCollectUnlockedItemsForParticipant(participantID int64) (
	participantItemsUnlocked *golang.Set[int64], err error,
) {
	return s.Results().propagate(&participantID)
}

// UnlockDirectDependents grants unlocks whose dependency is the given result.
// It does not recompute ancestors or follow unlocks caused by those ancestors.
// Callers must use SetPropagationsModeToSync so unlocks stay on this connection.
func (s *ResultStore) UnlockDirectDependents(participantID, attemptID, itemID int64) (
	unlockedItemIDs *golang.Set[int64], err error,
) {
	defer recoverPanics(&err)
	s.mustBeInTransaction()

	mustNotBeError(s.Exec(`
		INSERT INTO results_propagate_sync_conn
			(connection_id, participant_id, attempt_id, item_id, state)
		VALUES (CONNECTION_ID(), ?, ?, ?, 'propagating')`,
		participantID, attemptID, itemID).Error())

	// save-grade dispatches the direct items_unlocked event after its own commit.
	_, unlockedIDs := unlockDependedItemsForResultsMarkedAsPropagatingAndUnmarkThem(s.DataStore, &participantID, false)
	return golang.NewSet(unlockedIDs...), nil
}

// QueueAsyncResultsPropagation marks the given result on the async inbox and copies leftover
// connection-scoped result marks there, so ancestor recomputation can run after commit.
// Call this while still in sync mode so leftover marks from computeAllAccess are visible.
func (s *ResultStore) QueueAsyncResultsPropagation(participantID, attemptID, itemID int64) (err error) {
	defer recoverPanics(&err)
	s.mustBeInTransaction()

	mustNotBeError(s.Exec(`
		INSERT INTO results_propagate (participant_id, attempt_id, item_id, state, source_id)
		VALUES (?, ?, ?, 'to_be_propagated', ?)`,
		participantID, attemptID, itemID, s.propagationSourceIDSQLValue()).Error())

	mustNotBeError(s.Exec(`
		INSERT INTO results_propagate (participant_id, attempt_id, item_id, state, source_id)
		SELECT participant_id, attempt_id, item_id, state, ?
		FROM results_propagate_sync_conn`, s.propagationSourceIDSQLValue()).Error())
	mustNotBeError(s.Exec("DELETE FROM results_propagate_sync WHERE connection_id = CONNECTION_ID()").Error())
	return nil
}

// Propagate recomputes fields of results and propagates permissions for unlocked items.
//
// Note: The method propagates results and permissions synchronously. It does not use propagations scheduling.
// Callers probably want to call this method inside a transaction and mark the transaction with DataStore.SetPropagationsModeToSync()
// to ensure it will not process results and permissions that are marked for propagation by other transactions.
//
// Note 2: The method does not process the results_recompute_for_items table.
//
// Note 3: The method does not move rows from results_propagate to results_propagate_internal.
func (s *ResultStore) Propagate() error {
	_, err := s.Results().propagate(nil)
	return err
}

// propagate recomputes fields of results
// For results marked as 'to_be_propagated':
//  1. We take the first chunk of them and mark them as 'propagating'.
//  2. We mark all parents of 'propagating' results as 'to_be_recomputed'
//     (we consider a row in results as a parent if
//     a) it has the same value in group_id
//     b) its item_id is a parent of the original row's item_id
//     c) its attempt_id is equal to the original row's attempt_id for original rows with root_item_id != item_id or
//     its attempt_id is equal to the original row's parent_attempt_id for original rows with root_item_id = item_id).
//  4. If the results_propagate table is empty, we exit the loop.
//  3. For results marked as 'propagating', we insert new permissions_granted for each unlocked item
//     according to corresponding item_dependencies.
//  4. We unmark all results marked as 'propagating'.
//  5. We atomically process results marked as 'to_be_recomputed' by chunks.
//     a) We mark as 'recomputing' a chunk of results that are marked as 'to_be_recomputed' and
//     that have no children marked as 'to_be_recomputed'.
//     b) For each object marked as 'recomputing', we update
//     latest_activity_at, tasks_tried, tasks_with_help, validated_at, score_computed.
//     c) We mark all modified results marked as 'recomputing' as 'to_be_propagated' and
//     unmark all unchanged results marked as 'to_be_recomputed'.
//     We repeat this step until there are no more results marked as 'to_be_recomputed'.
//  6. We repeat from step 1.
//
// The `results_propagation` rows are marked in code as well as in the following SQL Triggers:
// - after_insert_groups_groups/items_items
// - after_insert_permissions_generated
// - after_update_groups_groups/items_items
// - after_update_permissions_generated
// - before_delete_items_items.
//
//	Not: The function may loop endlessly if items_items is a cyclic graph.
func (s *ResultStore) propagate(collectUnlockedItemsForParticipant *int64) (
	participantItemsUnlocked *golang.Set[int64], err error,
) {
	defer recoverPanics(&err)

	var itemsUnlockedCount int64
	participantItemsUnlocked = golang.NewSet[int64]()

	// Initially there can be results of any kind
	for !s.propagationSoftDeadlineExceeded() {
		// First we take a chunk of results marked as 'to_be_propagated' and mark them as 'propagating'.
		// Then we create missing results for their parents and mark those parent results as 'to_be_recomputed'.
		CallBeforePropagationStepHook(PropagationStepResultsInsideNamedLockMarkAndInsertResults)
		markAsPropagatingSomeResultsMarkedAsToBePropagatedAndMarkTheirParentsAsToBeRecomputed(s.DataStore, resultsPropagationPropagationChunkSize)

		// Now we unlock dependent items for results marked as 'propagating' and unmark them.
		CallBeforePropagationStepHook(PropagationStepResultsInsideNamedLockItemUnlocking)

		itemsUnlockedCountAtStep, participantItemsUnlockedAtStep := unlockDependedItemsForResultsMarkedAsPropagatingAndUnmarkThem(
			s.DataStore, collectUnlockedItemsForParticipant, true)
		itemsUnlockedCount += itemsUnlockedCountAtStep
		participantItemsUnlocked.Add(participantItemsUnlockedAtStep...)

		resultsPropagateTableIsNotEmpty, err := s.Table(s.Results().resultsPropagateTableName()).HasRows()
		mustNotBeError(err)
		if !resultsPropagateTableIsNotEmpty {
			break
		}

		// Now there are no 'propagating' results left, so we can recompute results marked as 'to_be_recomputed'
		// and mark them as 'to_be_propagated'.
		recomputeResultsMarkedAsToBeRecomputedAndMarkThemAsToBePropagated(s.DataStore, resultsPropagationRecomputationChunkSize)

		// From here, there can be only results marked as 'to_be_propagated'.
	}

	// If items have been unlocked, need to recompute access
	if itemsUnlockedCount > 0 {
		CallBeforePropagationStepHook(PropagationStepResultsPropagationScheduling)

		accessStore := s.DataStore
		if _, ok := s.ctx().Value(propagationSoftDeadlineContextKey).(*propagationSoftDeadline); ok {
			// Budgeted run: allow a bounded extension for unlocked-item permissions. Residual work
			// stays in permissions_propagate. The main soft deadline is unchanged so recursion below
			// still stops when the overall budget is exhausted.
			accessStore = s.withPropagationSoftDeadline(time.Now().Add(postUnlockPermissionsBudget))
		}
		accessStore.PermissionsGranted().computeAllAccess()
		// we should compute results again as new permissions were set and
		// triggers on permissions_generated likely marked some results as 'to_be_propagated'
		if s.arePropagationsSync() || moveFromResultsPropagateToResultsPropagateInternal(s.DataStore) {
			if s.propagationSoftDeadlineExceeded() {
				return participantItemsUnlocked, nil
			}
			participantItemsUnlocked2, err := s.Results().propagate(collectUnlockedItemsForParticipant)
			mustNotBeError(err)
			participantItemsUnlocked.Add(participantItemsUnlocked2.Values()...)
		}
	}

	return participantItemsUnlocked, nil
}

func markAsPropagatingSomeResultsMarkedAsToBePropagatedAndMarkTheirParentsAsToBeRecomputed(store *DataStore, chunkSize int) {
	mustNotBeError(store.EnsureTransaction(func(store *DataStore) error {
		initTransactionTime := time.Now()
		before := beginPropagationChunkCounters(store)

		mustNotBeError(store.Exec("DROP TEMPORARY TABLE IF EXISTS results_to_mark").Error())
		mustNotBeError(store.Exec(`
			CREATE TEMPORARY TABLE results_to_mark (
				participant_id BIGINT(20) NOT NULL,
				attempt_id BIGINT(20) NOT NULL,
				item_id BIGINT(20) NOT NULL,
				result_exists TINYINT(1) NOT NULL,
				source_id VARCHAR(255) NULL,
				source_inbox_id BIGINT NULL,
				KEY result_exists (result_exists)
			)`).Error())
		defer func() {
			// As we start from dropping the temporary table, it's optional to delete it here.
			// This means we can use a potentially canceled context and ignore the error.
			store.Exec("DROP TEMPORARY TABLE results_to_mark")
		}()

		resultsPropagateTableName := store.Results().resultsPropagateTableName()

		// We mark as 'to_be_recomputed' results of all parents of a chunk of results marked as 'to_be_propagated'.
		// Also, we insert missing results for chapters having children with results marked as 'to_be_propagated'.
		// We only create results for chapters which are (or have ancestors which are) visible to the group that attempted
		// to solve the child items. Chapters requiring explicit entry or placed outside the scope
		// of the attempts' root item are skipped).
		mustNotBeError(store.Exec(
			"UPDATE "+resultsPropagateTableName+" SET state = 'propagating' WHERE state = 'to_be_propagated' LIMIT ?", chunkSize).Error())
		result := store.db.Exec(`
			INSERT INTO results_to_mark (participant_id, attempt_id, item_id, result_exists, source_id, source_inbox_id)
			WITH results_to_insert (participant_id, attempt_id, item_id, result_exists, source_id, source_inbox_id) AS (
					SELECT results.participant_id,
								 IF(attempts.root_item_id = results.item_id, attempts.parent_attempt_id, results.attempt_id) AS attempt_id,
								 items_items.parent_item_id AS item_id,
								 existing.participant_id IS NOT NULL AS result_exists,
								 ` + sourceColumnSQL(store, "results_propagate.source_id") + ` AS source_id,
								 ` + sourceColumnSQL(store, "results_propagate.source_inbox_id") + ` AS source_inbox_id
					FROM results
					JOIN ` + resultsPropagateTableName + ` AS results_propagate USING(participant_id, attempt_id, item_id)
					JOIN attempts ON attempts.participant_id = results.participant_id AND attempts.id = results.attempt_id
					JOIN items_items ON items_items.child_item_id = results.item_id
					JOIN items ON items.id = items_items.parent_item_id
					LEFT JOIN results AS existing
						ON existing.participant_id = results.participant_id AND
							 existing.attempt_id = IF(attempts.root_item_id = results.item_id, attempts.parent_attempt_id, results.attempt_id) AND
							 existing.item_id = items_items.parent_item_id
					LEFT JOIN ` + resultsPropagateTableName + ` AS existing_propagate
						ON existing_propagate.participant_id = existing.participant_id AND existing_propagate.attempt_id = existing.attempt_id AND
               existing_propagate.item_id = existing.item_id
					WHERE
						results_propagate.state = 'propagating' AND
						NOT (items.requires_explicit_entry AND existing.participant_id IS NULL) AND
						(existing.participant_id IS NULL OR existing_propagate.state IS NULL OR existing_propagate.state != 'to_be_recomputed')
			)
			SELECT
				results_to_insert.participant_id, results_to_insert.attempt_id, results_to_insert.item_id, results_to_insert.result_exists,
				results_to_insert.source_id, results_to_insert.source_inbox_id
			FROM results_to_insert
			JOIN attempts ON attempts.participant_id = results_to_insert.participant_id AND attempts.id = results_to_insert.attempt_id
			LEFT JOIN items_ancestors AS root_item_descendant
				ON root_item_descendant.ancestor_item_id = attempts.root_item_id AND root_item_descendant.child_item_id = results_to_insert.item_id
			WHERE result_exists OR ((
				EXISTS(
					SELECT 1
					FROM permissions_generated
					JOIN groups_ancestors_active
						ON groups_ancestors_active.ancestor_group_id = permissions_generated.group_id
					WHERE
						permissions_generated.item_id = results_to_insert.item_id AND
						permissions_generated.can_view_generated != 'none' AND
						groups_ancestors_active.child_group_id = results_to_insert.participant_id
				) OR EXISTS(
					SELECT 1
					FROM permissions_generated
					JOIN groups_ancestors_active
						ON groups_ancestors_active.ancestor_group_id = permissions_generated.group_id
					WHERE
						permissions_generated.item_id IN (
							SELECT grand_ancestors.ancestor_item_id
							FROM items_ancestors AS grand_ancestors
							WHERE grand_ancestors.child_item_id = results_to_insert.item_id
						) AND permissions_generated.can_view_generated != 'none' AND
						groups_ancestors_active.child_group_id = results_to_insert.participant_id
			)) AND (
				attempts.root_item_id IS NULL OR attempts.root_item_id = results_to_insert.item_id OR
				root_item_descendant.ancestor_item_id IS NOT NULL))`)
		mustNotBeError(result.Error)

		if result.RowsAffected > 0 {
			mustNotBeError(store.Exec(`
				INSERT INTO results (participant_id, attempt_id, item_id, latest_activity_at)
				SELECT
					results_to_mark.participant_id, results_to_mark.attempt_id, results_to_mark.item_id, '1000-01-01 00:00:00'
				FROM results_to_mark
				WHERE NOT result_exists
				ON DUPLICATE KEY UPDATE participant_id = results.participant_id`).Error())

			if store.arePropagationsSync() {
				mustNotBeError(store.Exec(`
					INSERT INTO ` + resultsPropagateTableName +
					` (connection_id, participant_id, attempt_id, item_id, state)
					SELECT
						CONNECTION_ID(),
						results_to_mark.participant_id, results_to_mark.attempt_id, results_to_mark.item_id, 'to_be_recomputed'
					FROM results_to_mark
					ON DUPLICATE KEY UPDATE state = 'to_be_recomputed'`).Error())
			} else {
				mustNotBeError(store.Exec(`
					INSERT INTO ` + resultsPropagateTableName +
					` (participant_id, attempt_id, item_id, state, source_id, source_inbox_id)
					SELECT
						results_to_mark.participant_id, results_to_mark.attempt_id, results_to_mark.item_id, 'to_be_recomputed',
						results_to_mark.source_id, results_to_mark.source_inbox_id
					FROM results_to_mark
					ON DUPLICATE KEY UPDATE
						` + latestKnownSourceUpdateSQL(resultsPropagateTableName) + `,
						state = 'to_be_recomputed'`).Error())
			}
		}

		duration := time.Since(initTransactionTime)
		logPropagationStepDurationf(store, duration, before,
			"Duration of step of results propagation: %d rows affected",
			result.RowsAffected)

		return nil
	}))
}

func recomputeResultsMarkedAsToBeRecomputedAndMarkThemAsToBePropagated(store *DataStore, chunkSize int) {
	hasChanges := true

	for hasChanges {
		if store.propagationSoftDeadlineExceeded() {
			return
		}

		CallBeforePropagationStepHook(PropagationStepResultsInsideNamedLockMain)

		mustNotBeError(store.EnsureTransaction(func(store *DataStore) error {
			initTransactionTime := time.Now()
			before := beginPropagationChunkCounters(store)

			// We process only those objects that were marked as 'to_be_recomputed' and
			// that have no children (within the attempt or child attempts) marked as 'to_be_recomputed'.
			// This way we prevent undefined behavior of calculating the result and its children in the same operation.
			// We prevent infinite looping by disallowing to create cycles in the items graph, so an item can never be an ancestor of itself.
			//
			// For every object, we compute all the characteristics based on the children:
			//  - latest_activity_at as the max of children's
			//  - tasks_with_help, tasks_tried as the sum of children's per-item maximums
			//  - children_validated as the number of children items with validated == 1
			//  - validated, depending on the items_items.category and items.validation_type
			//    (an item should have at least one validated child to become validated itself by the propagation)

			resultsPropagateTableName := store.Results().resultsPropagateTableName()

			// Process only those results marked as 'to_be_recomputed' that do not have child results marked as 'to_be_recomputed'.
			// Start from marking them as 'recomputing'. It's important that the 'recomputing' state never leaks outside the transaction.
			// Instead of marking all the suitable results as 'recomputing' at once, we do it in chunks to avoid locking the table for too long.
			result := store.Exec(`
				WITH
					marked_to_be_recomputed AS (
						SELECT participant_id, attempt_id, item_id FROM `+resultsPropagateTableName+` WHERE state='to_be_recomputed'
					)
				UPDATE `+resultsPropagateTableName+` AS target_results_propagate
				SET state = 'recomputing'
				WHERE
					state = 'to_be_recomputed' AND
					NOT EXISTS (
						SELECT 1
						FROM items_items
						JOIN marked_to_be_recomputed AS children
							ON children.participant_id = target_results_propagate.participant_id AND
							   children.attempt_id = target_results_propagate.attempt_id AND
							   children.item_id = items_items.child_item_id
						WHERE items_items.parent_item_id = target_results_propagate.item_id
					) AND NOT EXISTS (
						SELECT 1
						FROM items_items
						JOIN attempts
							ON attempts.participant_id = target_results_propagate.participant_id AND
							   attempts.parent_attempt_id = target_results_propagate.attempt_id AND
							   attempts.root_item_id = items_items.child_item_id
						JOIN marked_to_be_recomputed AS children
							ON children.participant_id = target_results_propagate.participant_id AND
							   children.attempt_id = attempts.id AND
							   children.item_id = items_items.child_item_id
						WHERE items_items.parent_item_id = target_results_propagate.item_id
					)
				LIMIT ?`, chunkSize)
			mustNotBeError(result.Error())
			rowsAffected := result.RowsAffected()

			if rowsAffected == 0 {
				hasChanges = false
				return nil
			}

			updateQuery := `
					UPDATE results AS target_results
					JOIN ` + resultsPropagateTableName + ` AS results_propagate USING (participant_id, attempt_id, item_id)
					JOIN items
						ON items.id = target_results.item_id
					LEFT JOIN LATERAL (
						SELECT
							target_results.participant_id,
							MAX(aggregated_children_results.latest_activity_at) AS latest_activity_at,
							SUM(aggregated_children_results.tasks_tried) AS tasks_tried,
							SUM(aggregated_children_results.tasks_with_help) AS tasks_with_help,
							SUM(aggregated_children_results.validated) AS children_validated,
							SUM(IFNULL(NOT aggregated_children_results.validated, 1)) AS children_non_validated,
							SUM(items_items.category = 'Validation' AND IFNULL(NOT aggregated_children_results.validated, 1))
								AS children_non_validated_categories,
							MAX(aggregated_children_results.validated_at) AS max_validated_at,
							MAX(IF(items_items.category = 'Validation', aggregated_children_results.validated_at, NULL))
								AS max_validated_at_categories,
							SUM(IFNULL(aggregated_children_results.score_computed, 0) * items_items.score_weight) /
								COALESCE(NULLIF(SUM(items_items.score_weight), 0), 1) AS average_score
						FROM items_items ` +
				// We use LEFT JOIN LATERAL to aggregate results grouped by target_results.participant_id & items_items.child_item_id.
				// The usual LEFT JOIN conditions in the ON clause would group results before joining which would produce
				// wrong results.
				`	LEFT JOIN LATERAL (
							SELECT
								MAX(validated) AS validated,
								MIN(validated_at) AS validated_at,
								MAX(latest_activity_at) AS latest_activity_at,
								MAX(tasks_tried) AS tasks_tried,
								MAX(tasks_with_help) AS tasks_with_help,
								MAX(score_computed) AS score_computed
							FROM results AS children_results
							JOIN attempts
								ON attempts.participant_id = children_results.participant_id AND
								   attempts.id = children_results.attempt_id
							WHERE children_results.participant_id = target_results.participant_id AND
								children_results.item_id = items_items.child_item_id AND
								(children_results.attempt_id = target_results.attempt_id OR
									(attempts.root_item_id = items_items.child_item_id AND
									 attempts.parent_attempt_id = target_results.attempt_id))
							GROUP BY children_results.participant_id, children_results.item_id
						) AS aggregated_children_results ON 1
						JOIN items ON(
							items.id = items_items.child_item_id
						)
						WHERE items_items.parent_item_id = target_results.item_id AND NOT items.no_score
						GROUP BY items_items.parent_item_id
					) AS children_stats ON 1
					SET
						target_results.latest_activity_at = GREATEST(
							IFNULL(children_stats.latest_activity_at, '1000-01-01 00:00:00'),
							target_results.latest_activity_at
						),
						target_results.tasks_tried = IFNULL(children_stats.tasks_tried, 0),
						target_results.tasks_with_help = IFNULL(children_stats.tasks_with_help, 0),
						target_results.validated_at = CASE
							WHEN children_stats.participant_id IS NULL THEN NULL
							WHEN items.validation_type = 'Categories' AND children_stats.children_non_validated_categories = 0
								THEN children_stats.max_validated_at_categories
							WHEN items.validation_type = 'All' AND children_stats.children_non_validated = 0
								THEN children_stats.max_validated_at
							WHEN items.validation_type = 'AllButOne' AND children_stats.children_non_validated < 2
								THEN children_stats.max_validated_at
							WHEN items.validation_type = 'One' AND children_stats.children_validated > 0
								THEN children_stats.max_validated_at
							ELSE NULL
						END,
						target_results.score_computed = IFNULL(IF(items.no_score OR children_stats.average_score IS NULL,
							0,
							LEAST(GREATEST(CASE target_results.score_edit_rule
								WHEN 'set' THEN target_results.score_edit_value
								WHEN 'diff' THEN children_stats.average_score + target_results.score_edit_value
								ELSE children_stats.average_score
							END, 0), 100)), 0),` +
				// We set the 'recomputing_state' to 'recomputing' asking the before_update_results trigger to check if the result has changed.
				// The trigger will set it to 'modified' if the result has changed and to 'unchanged' otherwise.
				// Results with latest_activity_at = '1000-01-01 00:00:00' are always considered modified in order
				// to propagate the newly created results.
				`
						target_results.recomputing_state = 'recomputing'
					WHERE results_propagate.state = 'recomputing'`

			mustNotBeError(store.Exec(updateQuery).Error())

			// We mark all modified results marked as 'recomputing' as 'to_be_propagated'.
			result = store.Exec(`
				UPDATE ` + resultsPropagateTableName + ` AS results_propagate
				JOIN results USING(participant_id, attempt_id, item_id)
				SET results_propagate.state = 'to_be_propagated'
				WHERE results_propagate.state = 'recomputing' AND results.recomputing_state = 'modified'`)
			mustNotBeError(result.Error())
			rowsModified := result.RowsAffected()

			// Finally we unmark all unchanged results marked as 'recomputing'.
			mustNotBeError(store.Exec(`DELETE FROM ` + resultsPropagateTableName + ` WHERE state = 'recomputing'`).Error())

			duration := time.Since(initTransactionTime)
			logPropagationStepDurationf(store, duration, before,
				"Duration of step of results propagation: %d rows affected, %d rows modified",
				rowsAffected, rowsModified)

			return nil
		}))
	}
}

func unlockDependedItemsForResultsMarkedAsPropagatingAndUnmarkThem(
	store *DataStore, collectUnlockedItemsForParticipant *int64, recordPropagatedUnlockEvents bool,
) (
	unlockedItemsCount int64, participantItemsUnlocked []int64,
) {
	var newlyUnlocked []unlockedItemRow
	mustNotBeError(store.EnsureTransaction(func(store *DataStore) error {
		initTransactionTime := time.Now()
		before := beginPropagationChunkCounters(store)

		participantItemsUnlocked = nil
		newlyUnlocked = nil
		resultsPropagateTableName := store.Results().resultsPropagateTableName()

		mustNotBeError(store.db.Exec(`
			CREATE TEMPORARY TABLE items_to_unlock (
				participant_id BIGINT(20) NOT NULL,
				source_item_id BIGINT(20) NOT NULL,
				item_id BIGINT(20) NOT NULL,
				can_view ENUM('none', 'content') NOT NULL,
				can_enter_from DATETIME NOT NULL,
				latest_update_at DATETIME NOT NULL,
				source_id VARCHAR(255) NULL,
				source_inbox_id BIGINT NULL
			)`).Error)

		defer store.db.Exec("DROP TEMPORARY TABLE items_to_unlock")

		canViewContentIndex := store.PermissionsGranted().ViewIndexByName("content")
		result := store.db.Exec(`
				INSERT INTO items_to_unlock
				SELECT results.participant_id, results.item_id AS source_item_id, items.id AS item_id,
					IF(items.requires_explicit_entry, 'none', 'content') AS can_view,
					IF(items.requires_explicit_entry, NOW(), '9999-12-31 23:59:59') AS can_enter_from,
					NOW() AS latest_update_at,
					`+sourceColumnSQL(store, resultsPropagateTableName+".source_id")+`,
					`+sourceColumnSQL(store, resultsPropagateTableName+".source_inbox_id")+`
				FROM `+resultsPropagateTableName+`
				JOIN results USING(participant_id, attempt_id, item_id)
				JOIN item_dependencies ON item_dependencies.item_id = results.item_id AND
					item_dependencies.score <= results.score_computed AND item_dependencies.grant_content_view
				JOIN items ON items.id = item_dependencies.dependent_item_id
				LEFT JOIN permissions_granted AS existing_permissions
					ON existing_permissions.group_id = results.participant_id AND
					   existing_permissions.item_id = item_dependencies.dependent_item_id AND
					   existing_permissions.source_group_id = results.participant_id AND
					   existing_permissions.origin = 'item_unlocking' AND
					   NOT ((NOT items.requires_explicit_entry) AND existing_permissions.can_view_value < ? OR
						  items.requires_explicit_entry AND existing_permissions.can_enter_from > NOW() OR
						  items.requires_explicit_entry AND existing_permissions.can_enter_until <> '9999-12-31 23:59:59')
				WHERE `+resultsPropagateTableName+`.state = 'propagating' AND
				      existing_permissions.group_id IS NULL
				FOR SHARE OF items, item_dependencies, results
				FOR UPDATE OF existing_permissions`,
			canViewContentIndex)
		mustNotBeError(result.Error)

		if result.RowsAffected > 0 {
			mustNotBeError(store.Table("items_to_unlock").
				Select("participant_id, source_item_id, item_id, source_id, source_inbox_id").
				Order("participant_id, source_item_id, item_id").
				Scan(&newlyUnlocked).Error())
			if collectUnlockedItemsForParticipant != nil {
				mustNotBeError(store.Table("items_to_unlock").
					Select("DISTINCT item_id").
					Where("participant_id = ?", *collectUnlockedItemsForParticipant).
					Order("item_id").Pluck("DISTINCT item_id", &participantItemsUnlocked).Error())
			}

			result = store.db.Exec(`
				INSERT INTO permissions_granted
					(group_id, item_id, source_group_id, origin, can_view, can_enter_from, latest_update_at)
					SELECT
						participant_id, item_id, participant_id, 'item_unlocking', can_view, can_enter_from, latest_update_at
					FROM items_to_unlock
				ON DUPLICATE KEY UPDATE
					permissions_granted.latest_update_at = VALUES(latest_update_at),
					permissions_granted.can_view = IF(
						VALUES(can_view) = 'content' AND permissions_granted.can_view_value < ?,
						'content', permissions_granted.can_view),
					permissions_granted.can_enter_from = IF(
						VALUES(can_enter_from) <> '9999-12-31 23:59:59' AND permissions_granted.can_enter_from > VALUES(can_enter_from),
						VALUES(can_enter_from), permissions_granted.can_enter_from),
					permissions_granted.can_enter_until = IF(
						VALUES(can_enter_from) <> '9999-12-31 23:59:59',
						'9999-12-31 23:59:59', permissions_granted.can_enter_until)`,
				canViewContentIndex)

			mustNotBeError(result.Error)
			unlockedItemsCount = result.RowsAffected
		}

		mustNotBeError(store.Exec("DELETE FROM " + resultsPropagateTableName + " WHERE state = 'propagating'").Error())

		duration := time.Since(initTransactionTime)
		logPropagationStepDurationf(store, duration, before,
			"Duration of final step of results propagation: %d rows affected",
			result.RowsAffected)

		if recordPropagatedUnlockEvents {
			rememberPropagatedUnlocks(store, newlyUnlocked)
		}

		return nil
	}))

	return unlockedItemsCount, participantItemsUnlocked
}

// setResultsPropagationFromTableResultsRecomputeForItems inserts results_propagate_internal rows from results_recompute_for_items.
func setResultsPropagationFromTableResultsRecomputeForItems(store *DataStore) {
	const chunkSize = 20000

	// Mark all rows from results_recompute_for_items as processing. Intentional before the soft-deadline
	// gate: a later run re-marks the same rows and continues; stopping mid-drain is resumable.
	mustNotBeError(store.Exec("UPDATE results_recompute_for_items SET is_being_processed = 1").Error())

	for {
		if store.propagationSoftDeadlineExceeded() {
			return
		}
		CallBeforePropagationStepHook(PropagationStepResultsInsideNamedLockInsertIntoResultsPropagateInternal)

		var rowsAffected int64
		// Timing starts outside so the logged duration still covers BEGIN/COMMIT; snapshots stay
		// inside the transaction so session-scoped Handler_read_key before/after share one session.
		initTransactionTime := time.Now()
		mustNotBeError(store.InTransaction(func(store *DataStore) error {
			before := beginPropagationChunkCounters(store)
			// Insert a chunk of results for items marked as processing in results_recompute_for_items into results_propagate.
			result := store.Exec(`
				INSERT INTO results_propagate_internal (participant_id, attempt_id, item_id, state)
					SELECT results.participant_id, results.attempt_id, results.item_id, 'to_be_recomputed' AS state
					FROM results
					LEFT JOIN results_propagate_internal
						ON results_propagate_internal.participant_id = results.participant_id AND
							results_propagate_internal.attempt_id = results.attempt_id AND
							results_propagate_internal.item_id = results.item_id AND
							results_propagate_internal.state = 'to_be_recomputed'
					WHERE
						results.item_id IN (
							SELECT item_id FROM results_recompute_for_items WHERE is_being_processed
						) AND
						results_propagate_internal.participant_id IS NULL
					LIMIT ?
				ON DUPLICATE KEY UPDATE state = 'to_be_recomputed'
			`, chunkSize)
			mustNotBeError(result.Error())
			rowsAffected = result.RowsAffected()
			if rowsAffected == 0 {
				mustNotBeError(store.Exec("DELETE FROM results_recompute_for_items WHERE is_being_processed").Error())
			}

			logPropagationStepDurationf(store, time.Since(initTransactionTime), before,
				"Duration of step of results propagation insertion from results_recompute_for_items: %d rows affected",
				rowsAffected)
			return nil
		}))
		if rowsAffected == 0 {
			break
		}
	}
}

func moveFromResultsPropagateToResultsPropagateInternal(store *DataStore) bool {
	// Isolation cannot be changed inside an existing transaction. Production async call sites
	// (named-lock drain, and the post-unlock re-entry when !arePropagationsSync()) are outside
	// one and take READ COMMITTED via EnsureTransaction below. Sync-mode callers never reach here;
	// tests that call Propagate() inside a transaction fall through without changing isolation.
	//
	// High-water mark taken once. Rows the API appends while we drain get an id above it, so we
	// never scan, lock or delete them; they wait for a later propagation run (often the next
	// scheduled Lambda/cron pass if this run still holds the named lock). Same for rows that
	// commit below the cursor mid-drain.
	var maxIDRow struct {
		MaxID int64
	}
	mustNotBeError(store.Raw("SELECT IFNULL(MAX(id), 0) AS max_id FROM results_propagate").Scan(&maxIDRow).Error())
	maxID := maxIDRow.MaxID
	if maxID == 0 {
		return false
	}

	// Read once so the IN (?) placeholder bound stays stable for the whole run (test hooks that
	// change chunkSize mid-drain have no effect).
	chunkSize := getResultsPropagateDrainChunkSize()
	movedRows := false
	for fromID := int64(0); ; {
		var chunkLastID int64
		var chunkHadRows bool
		// EnsureTransaction ignores tx options when already in a transaction (in-tx test path).
		// The chunk body must not schedule propagations: InTransaction would re-enter the drain.
		mustNotBeError(store.EnsureTransaction(func(store *DataStore) error {
			// One non-locking read defines the chunk. Both INSERT and DELETE use this same id
			// list so, under READ COMMITTED's per-statement snapshots, we never delete a row the
			// INSERT did not consider (a late-committed row simply stays for the next run).
			var idRows []struct {
				ID int64
			}
			mustNotBeError(store.Raw(`
				SELECT id FROM results_propagate
				WHERE id > ? AND id <= ?
				ORDER BY id
				LIMIT ?`, fromID, maxID, chunkSize).Scan(&idRows).Error())
			if len(idRows) == 0 {
				// Trailing empty pass (and any interior miss): can still pick up a row that
				// committed into (fromID, maxID] since the previous chunk. Do not "optimize"
				// away by stopping when a prior chunk returned fewer than chunkSize rows.
				if hook := getResultsPropagateDrainInsideChunkHook(); hook != nil {
					hook(store, fromID, maxID, resultsPropagateDrainChunkSelectEmpty)
				}
				return nil
			}
			chunkHadRows = true
			ids := make([]int64, len(idRows))
			for i := range idRows {
				ids[i] = idRows[i].ID
			}
			chunkLastID = ids[len(ids)-1]

			insertResult := store.Exec(`
				INSERT INTO results_propagate_internal (participant_id, attempt_id, item_id, state, source_id, source_inbox_id)
				SELECT results_propagate.participant_id, results_propagate.attempt_id, results_propagate.item_id,
					results_propagate.state, results_propagate.source_id,
					IF(results_propagate.source_id IS NULL, NULL, results_propagate.id)
				FROM results_propagate
				JOIN results USING(participant_id, attempt_id, item_id)
				WHERE results_propagate.id IN (?)
				ON DUPLICATE KEY UPDATE
					`+latestKnownSourceUpdateSQL("results_propagate_internal")+`,
					state = IF(
					VALUES(state)='to_be_recomputed',
					'to_be_recomputed',
					IF(results_propagate_internal.state='propagating', 'to_be_propagated', results_propagate_internal.state)
				)`, ids)
			mustNotBeError(insertResult.Error())
			movedRows = movedRows || insertResult.RowsAffected() > 0

			if hook := getResultsPropagateDrainInsideChunkHook(); hook != nil {
				hook(store, fromID, chunkLastID, resultsPropagateDrainChunkAfterInsert)
			}

			// Same ids the INSERT considered: joined rows were merged; orphans (no results row)
			// were skipped by the JOIN and are removed here.
			mustNotBeError(store.Exec(`DELETE FROM results_propagate WHERE id IN (?)`, ids).Error())

			if hook := getResultsPropagateDrainInsideChunkHook(); hook != nil {
				hook(store, fromID, chunkLastID, resultsPropagateDrainChunkAfterDelete)
			}
			return nil
		}, resultsPropagateDrainTxOptions))

		if !chunkHadRows {
			break
		}
		fromID = chunkLastID
	}

	return movedRows
}
