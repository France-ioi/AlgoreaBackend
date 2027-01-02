package database

import (
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/France-ioi/AlgoreaBackend/v2/testhelpers/testoutput"
)

func TestResultStore_ByID(t *testing.T) {
	testoutput.SuppressIfPasses(t)

	db, mock := NewDBMock()
	defer func() { _ = db.Close() }()

	mock.ExpectQuery(
		"^"+regexp.QuoteMeta(
			"SELECT * FROM `results` WHERE (results.participant_id = ? AND results.attempt_id = ? AND results.item_id = ?)")+
			"$").
		WithArgs(int64(1), int64(2), int64(3)).
		WillReturnRows(mock.NewRows([]string{"id"}).AddRow(123))

	var result []map[string]any
	err := NewDataStore(db).Results().ByID(1, 2, 3).ScanIntoSliceOfMaps(&result).Error()
	require.NoError(t, err)
	assert.Equal(t, []map[string]any{{"id": int64(123)}}, result)
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestResultStore_MarkAsToBePropagated_SyncMode(t *testing.T) {
	testoutput.SuppressIfPasses(t)

	db, mock := NewDBMock()
	defer func() { _ = db.Close() }()

	mock.ExpectBegin()
	mock.ExpectExec("^" + regexp.QuoteMeta("SET @synchronous_propagations_connection_id = CONNECTION_ID()") + "$").
		WillReturnResult(sqlmock.NewResult(-1, 0))
	mock.ExpectExec("INSERT INTO results_propagate_sync_conn").
		WithArgs(int64(1), int64(2), int64(3)).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()

	require.NoError(t, NewDataStore(db).InTransaction(func(store *DataStore) error {
		require.NoError(t, store.SetPropagationsModeToSync())
		return store.Results().MarkAsToBePropagated(1, 2, 3, false)
	}))
	assert.NoError(t, mock.ExpectationsWereMet())
}
