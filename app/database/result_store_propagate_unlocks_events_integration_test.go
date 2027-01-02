//go:build !unit

package database_test

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/France-ioi/AlgoreaBackend/v2/app/database"
	"github.com/France-ioi/AlgoreaBackend/v2/app/event"
	"github.com/France-ioi/AlgoreaBackend/v2/testhelpers"
	"github.com/France-ioi/AlgoreaBackend/v2/testhelpers/testoutput"
)

func TestResultStore_Propagate_Unlocks_DispatchesItemsUnlockedAfterCommit(t *testing.T) {
	testoutput.SuppressIfPasses(t)

	db := testhelpers.SetupDBWithFixture(testhelpers.CreateTestContext(), "results_propagation/_common", "results_propagation/unlocks")
	defer func() { _ = db.Close() }()

	prepareDependencies(t, db)

	mockDispatcher := event.NewMockDispatcher()
	ctx := event.ContextWithDispatcher(db.GetContext(), mockDispatcher)
	dataStore := database.NewDataStoreWithContext(ctx, db)

	moveFromResultsPropagateToResultsPropagateInternal(dataStore)
	require.NoError(t, dataStore.Results().Propagate())

	var grantedCount int64
	require.NoError(t, dataStore.PermissionsGranted().Where("origin = 'item_unlocking'").Count(&grantedCount).Error())
	assert.Equal(t, int64(6), grantedCount)

	events := itemsUnlockedEvents(mockDispatcher)
	require.NotEmpty(t, events)

	got := map[string][]string{}
	for _, payload := range events {
		assert.Equal(t, false, payload["direct"])
		assert.Equal(t, "101", payload["participant_id"])
		assert.Nil(t, payload["submitter_id"])
		source, ok := payload["unlock_source_item_id"].(string)
		require.True(t, ok)
		ids, ok := payload["unlocked_item_ids"].([]string)
		require.True(t, ok)
		got[source] = ids
		_, hasMemberIDs := payload["member_ids"]
		assert.False(t, hasMemberIDs)
	}
	assert.Equal(t, map[string][]string{
		"1": {"1001", "1002"},
		"3": {"2001", "2002"},
		"4": {"4001", "4002"},
	}, got)
}

func TestResultStore_Propagate_Unlocks_TeamParticipantIncludesMemberIDs(t *testing.T) {
	testoutput.SuppressIfPasses(t)

	db := testhelpers.SetupDBWithFixture(testhelpers.CreateTestContext(), "results_propagation/_common", "results_propagation/unlocks")
	defer func() { _ = db.Close() }()

	prepareDependencies(t, db)
	require.NoError(t, db.Exec("INSERT INTO `groups` (id, name, type) VALUES (201, 'team', 'Team')").Error())
	require.NoError(t, db.Exec(`
		INSERT INTO groups_groups (parent_group_id, child_group_id, child_group_type)
		VALUES (201, 101, 'User')`).Error())
	require.NoError(t, db.Exec(`
		INSERT INTO attempts (id, participant_id, created_at)
		SELECT id, 201, created_at FROM attempts WHERE participant_id = 101`).Error())
	require.NoError(t, db.Exec("UPDATE results SET participant_id = 201 WHERE participant_id = 101").Error())
	require.NoError(t, db.Exec("UPDATE results_propagate SET participant_id = 201 WHERE participant_id = 101").Error())

	mockDispatcher := event.NewMockDispatcher()
	ctx := event.ContextWithDispatcher(db.GetContext(), mockDispatcher)
	dataStore := database.NewDataStoreWithContext(ctx, db)

	moveFromResultsPropagateToResultsPropagateInternal(dataStore)
	require.NoError(t, dataStore.Results().Propagate())

	events := itemsUnlockedEvents(mockDispatcher)
	require.NotEmpty(t, events)
	for _, payload := range events {
		assert.Equal(t, "201", payload["participant_id"])
		assert.Equal(t, []string{"101"}, payload["member_ids"])
		assert.Equal(t, false, payload["direct"])
	}
}

func TestResultStore_Propagate_Unlocks_DispatchesItemsUnlockedAfterOuterTransactionCommits(t *testing.T) {
	testoutput.SuppressIfPasses(t)

	db := testhelpers.SetupDBWithFixture(testhelpers.CreateTestContext(), "results_propagation/_common", "results_propagation/unlocks")
	defer func() { _ = db.Close() }()

	prepareDependencies(t, db)

	mockDispatcher := event.NewMockDispatcher()
	ctx := event.ContextWithDispatcher(db.GetContext(), mockDispatcher)
	dataStore := database.NewDataStoreWithContext(ctx, db)

	moveFromResultsPropagateToResultsPropagateInternal(dataStore)

	var eventsDuringTxn []map[string]any
	err := dataStore.InTransaction(func(s *database.DataStore) error {
		require.NoError(t, s.Results().Propagate())
		eventsDuringTxn = itemsUnlockedEvents(mockDispatcher)
		return nil
	})
	require.NoError(t, err)
	assert.Empty(t, eventsDuringTxn, "unlock events must wait until the outer transaction commits")

	var grantedCount int64
	require.NoError(t, dataStore.PermissionsGranted().Where("origin = 'item_unlocking'").Count(&grantedCount).Error())
	assert.Equal(t, int64(6), grantedCount)

	events := itemsUnlockedEvents(mockDispatcher)
	require.NotEmpty(t, events)

	got := map[string][]string{}
	for _, payload := range events {
		assert.Equal(t, false, payload["direct"])
		assert.Equal(t, "101", payload["participant_id"])
		assert.Nil(t, payload["submitter_id"])
		source, ok := payload["unlock_source_item_id"].(string)
		require.True(t, ok)
		ids, ok := payload["unlocked_item_ids"].([]string)
		require.True(t, ok)
		got[source] = ids
	}
	assert.Equal(t, map[string][]string{
		"1": {"1001", "1002"},
		"3": {"2001", "2002"},
		"4": {"4001", "4002"},
	}, got)
}

func TestResultStore_Propagate_Unlocks_DoesNotDispatchItemsUnlockedWhenOuterTransactionRollsBack(t *testing.T) {
	testoutput.SuppressIfPasses(t)

	db := testhelpers.SetupDBWithFixture(testhelpers.CreateTestContext(), "results_propagation/_common", "results_propagation/unlocks")
	defer func() { _ = db.Close() }()

	prepareDependencies(t, db)

	mockDispatcher := event.NewMockDispatcher()
	ctx := event.ContextWithDispatcher(db.GetContext(), mockDispatcher)
	dataStore := database.NewDataStoreWithContext(ctx, db)

	moveFromResultsPropagateToResultsPropagateInternal(dataStore)
	err := dataStore.InTransaction(func(s *database.DataStore) error {
		require.NoError(t, s.Results().Propagate())
		return errors.New("forced outer transaction rollback")
	})
	require.Error(t, err)

	var grantedCount int64
	require.NoError(t, dataStore.PermissionsGranted().Where("origin = 'item_unlocking'").Count(&grantedCount).Error())
	assert.Zero(t, grantedCount)
	assert.Empty(t, itemsUnlockedEvents(mockDispatcher))
}

func TestResultStore_Propagate_Unlocks_KnownSourceReplacesNullWithHigherInboxID(t *testing.T) {
	testoutput.SuppressIfPasses(t)

	db := testhelpers.SetupDBWithFixture(testhelpers.CreateTestContext(), "results_propagation/_common", "results_propagation/unlocks")
	defer func() { _ = db.Close() }()

	prepareDependencies(t, db)
	restoreChunk := database.SetResultsPropagateDrainChunkSizeForTests(1)
	defer restoreChunk()

	require.NoError(t, db.Exec(`DELETE FROM results_propagate`).Error())
	require.NoError(t, db.Exec(`
		INSERT INTO results_propagate_internal (participant_id, attempt_id, item_id, state, source_id, source_inbox_id)
		VALUES (101, 1, 3, 'to_be_propagated', NULL, 20)`).Error())
	require.NoError(t, db.Exec(`
		INSERT INTO results_propagate (id, participant_id, attempt_id, item_id, state, source_id) VALUES
			(10, 101, 1, 3, 'to_be_propagated', 'early-known'),
			(15, 101, 1, 3, 'to_be_propagated', 'later-known')`).Error())

	mockDispatcher := event.NewMockDispatcher()
	ctx := event.ContextWithDispatcher(db.GetContext(), mockDispatcher)
	dataStore := database.NewDataStoreWithContext(ctx, db)

	moveFromResultsPropagateToResultsPropagateInternal(dataStore)
	require.NoError(t, dataStore.Results().Propagate())

	var requestID string
	for _, dispatched := range mockDispatcher.GetEvents() {
		if dispatched.Type == event.TypeItemsUnlocked && dispatched.Payload["unlock_source_item_id"] == "3" {
			requestID = dispatched.RequestID
			break
		}
	}
	assert.Equal(t, "later-known", requestID)
}

func TestResultStore_Propagate_Unlocks_DoesNotDispatchItemsUnlockedWhenChunkRollsBack(t *testing.T) {
	testoutput.SuppressIfPasses(t)

	db := testhelpers.SetupDBWithFixture(testhelpers.CreateTestContext(), "results_propagation/_common", "results_propagation/unlocks")
	defer func() { _ = db.Close() }()

	prepareDependencies(t, db)

	require.NoError(t, db.Exec(`
		CREATE TRIGGER fail_unlock_chunk_for_event_test
		AFTER INSERT ON permissions_granted
		FOR EACH ROW
		SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'forced unlock chunk rollback'`).Error())
	defer func() {
		_ = db.Exec("DROP TRIGGER IF EXISTS fail_unlock_chunk_for_event_test").Error()
	}()

	mockDispatcher := event.NewMockDispatcher()
	ctx := event.ContextWithDispatcher(db.GetContext(), mockDispatcher)
	dataStore := database.NewDataStoreWithContext(ctx, db)

	moveFromResultsPropagateToResultsPropagateInternal(dataStore)
	err := dataStore.Results().Propagate()
	require.Error(t, err)

	var grantedCount int64
	require.NoError(t, dataStore.PermissionsGranted().Where("origin = 'item_unlocking'").Count(&grantedCount).Error())
	assert.Zero(t, grantedCount)
	assert.Empty(t, itemsUnlockedEvents(mockDispatcher))
}

func itemsUnlockedEvents(mockDispatcher *event.MockDispatcher) []map[string]any {
	var payloads []map[string]any
	for _, dispatched := range mockDispatcher.GetEvents() {
		if dispatched.Type == event.TypeItemsUnlocked {
			payloads = append(payloads, dispatched.Payload)
		}
	}
	return payloads
}
