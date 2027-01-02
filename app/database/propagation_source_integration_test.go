//go:build !unit

package database_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/France-ioi/AlgoreaBackend/v2/app/database"
	"github.com/France-ioi/AlgoreaBackend/v2/testhelpers"
	"github.com/France-ioi/AlgoreaBackend/v2/testhelpers/testoutput"
)

func TestInTransaction_TriggerRecordsSourceIDAfterRetry(t *testing.T) {
	testoutput.SuppressIfPasses(t)

	db := testhelpers.SetupDBWithFixture(testhelpers.CreateTestContext(), "results_propagation/_common", "results_propagation/unlocks")
	defer func() { _ = db.Close() }()

	require.NoError(t, db.Exec(`
		INSERT INTO results (participant_id, attempt_id, item_id, latest_activity_at)
		VALUES (101, 1, 1001, NOW())`).Error())

	ctx := database.ContextWithPropagationSourceID(db.GetContext(), "retry-req")
	ctx = database.ContextWithTransactionRetrying(ctx)
	store := database.NewDataStoreWithContext(ctx, db)
	require.NoError(t, store.InTransaction(func(s *database.DataStore) error {
		return s.Exec(`
			INSERT INTO items_items (parent_item_id, child_item_id, child_order)
			VALUES (2, 1001, 3)`).Error()
	}))

	var sources []string
	require.NoError(t, db.Raw(`
		SELECT DISTINCT source_id FROM results_propagate
		WHERE participant_id = 101 AND item_id = 1001 AND source_id IS NOT NULL`).
		Pluck("source_id", &sources).Error())
	assert.Equal(t, []string{"retry-req"}, sources)
}
