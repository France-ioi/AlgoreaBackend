package cmd

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"reflect"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/go-chi/chi/middleware"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/France-ioi/AlgoreaBackend/v2/app"
	"github.com/France-ioi/AlgoreaBackend/v2/app/database"
	"github.com/France-ioi/AlgoreaBackend/v2/app/event"
	"github.com/France-ioi/AlgoreaBackend/v2/app/logging"
	"github.com/France-ioi/AlgoreaBackend/v2/testhelpers/monkey"
	"github.com/France-ioi/AlgoreaBackend/v2/testhelpers/testoutput"
)

func TestRunRecomputeResultsCommand_AttachesEventDispatcher(t *testing.T) {
	testoutput.SuppressIfPasses(t)

	logger, _ := logging.NewMockLogger()
	ctx := logging.ContextWithLogger(context.Background(), logger)
	db, mock := database.NewDBMock(ctx)
	defer func() { _ = db.Close() }()

	mockDispatcher := event.NewMockDispatcher()
	application := &app.Application{Database: db, EventDispatcher: mockDispatcher, EventInstance: "test"}
	monkey.Patch(app.New, func(...*logging.Logger) (*app.Application, error) {
		return application, nil
	})
	mock.ExpectQuery("^SELECT id FROM `items` WHERE \\(type = 'Chapter' OR type = 'Skill'\\)$").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(int64(11)).AddRow(int64(12)))
	monkey.PatchInstanceMethod(reflect.TypeFor[*database.DataStore](), "InTransaction",
		func(s *database.DataStore, fn func(*database.DataStore) error, _ ...*sql.TxOptions) error {
			return fn(s)
		})
	var dispatcherOnStore event.Dispatcher
	var requestIDs []string
	monkey.PatchInstanceMethod(reflect.TypeFor[*database.DataStore](), "ScheduleResultsPropagation",
		func(s *database.DataStore) {
			dispatcherOnStore = event.DispatcherFromContext(s.GetContext())
			requestIDs = append(requestIDs, middleware.GetReqID(s.GetContext()))
		})
	mock.ExpectExec("^INSERT INTO results_recompute_for_items").
		WithArgs(int64(11)).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec("^INSERT INTO results_recompute_for_items").
		WithArgs(int64(12)).
		WillReturnResult(sqlmock.NewResult(1, 1))
	defer monkey.UnpatchAll()

	cmd := &cobra.Command{}
	var out bytes.Buffer
	cmd.SetOut(&out)
	require.NoError(t, runRecomputeResultsCommand(cmd, nil))
	assert.Equal(t, mockDispatcher, dispatcherOnStore)
	require.Len(t, requestIDs, 2)
	assert.NotEmpty(t, requestIDs[0])
	assert.Equal(t, requestIDs[0], requestIDs[1])
	assert.Contains(t, out.String(), "Done.")
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestRunRecomputeResultsCommand_AppNewError(t *testing.T) {
	expected := errors.New("boot failed")
	monkey.Patch(app.New, func(...*logging.Logger) (*app.Application, error) {
		return nil, expected
	})
	defer monkey.UnpatchAll()

	assert.Equal(t, expected, runRecomputeResultsCommand(&cobra.Command{}, []string{"test"}))
}

func TestRunRecomputeResultsCommand_RecomputeError(t *testing.T) {
	testoutput.SuppressIfPasses(t)

	logger, _ := logging.NewMockLogger()
	ctx := logging.ContextWithLogger(context.Background(), logger)
	db, mock := database.NewDBMock(ctx)
	defer func() { _ = db.Close() }()

	application := &app.Application{Database: db}
	monkey.Patch(app.New, func(...*logging.Logger) (*app.Application, error) {
		return application, nil
	})
	monkey.Patch(recomputeResultsForChaptersAndSkills, func(*database.DataStore) error {
		return errors.New("recompute failed")
	})
	defer monkey.UnpatchAll()

	err := runRecomputeResultsCommand(&cobra.Command{}, []string{"test"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "error while recomputing results")
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestRecomputeResultsForChaptersAndSkills_Success(t *testing.T) {
	testoutput.SuppressIfPasses(t)

	logger, _ := logging.NewMockLogger()
	ctx := logging.ContextWithLogger(context.Background(), logger)
	db, mock := database.NewDBMock(ctx)
	defer func() { _ = db.Close() }()

	mock.ExpectQuery("^SELECT id FROM `items` WHERE \\(type = 'Chapter' OR type = 'Skill'\\)$").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(int64(11)))
	monkey.PatchInstanceMethod(reflect.TypeFor[*database.DataStore](), "InTransaction",
		func(s *database.DataStore, fn func(*database.DataStore) error, _ ...*sql.TxOptions) error {
			return fn(s)
		})
	monkey.PatchInstanceMethod(reflect.TypeFor[*database.DataStore](), "ScheduleResultsPropagation",
		func(*database.DataStore) {})
	mock.ExpectExec("^INSERT INTO results_recompute_for_items").
		WithArgs(int64(11)).
		WillReturnResult(sqlmock.NewResult(1, 1))
	defer monkey.UnpatchAll()

	require.NoError(t, recomputeResultsForChaptersAndSkills(database.NewDataStore(db)))
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestRecomputeResultsForChaptersAndSkills_InsertError(t *testing.T) {
	testoutput.SuppressIfPasses(t)

	logger, _ := logging.NewMockLogger()
	ctx := logging.ContextWithLogger(context.Background(), logger)
	db, mock := database.NewDBMock(ctx)
	defer func() { _ = db.Close() }()

	mock.ExpectQuery("^SELECT id FROM `items` WHERE \\(type = 'Chapter' OR type = 'Skill'\\)$").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(int64(11)))
	monkey.PatchInstanceMethod(reflect.TypeFor[*database.DataStore](), "InTransaction",
		func(s *database.DataStore, fn func(*database.DataStore) error, _ ...*sql.TxOptions) error {
			return fn(s)
		})
	mock.ExpectExec("^INSERT INTO results_recompute_for_items").
		WithArgs(int64(11)).
		WillReturnError(errors.New("insert failed"))
	defer monkey.UnpatchAll()

	err := recomputeResultsForChaptersAndSkills(database.NewDataStore(db))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "insert failed")
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestRecomputeResultsForChaptersAndSkills_ScanError(t *testing.T) {
	testoutput.SuppressIfPasses(t)

	logger, _ := logging.NewMockLogger()
	ctx := logging.ContextWithLogger(context.Background(), logger)
	db, mock := database.NewDBMock(ctx)
	defer func() { _ = db.Close() }()

	mock.ExpectQuery("^SELECT id FROM `items` WHERE \\(type = 'Chapter' OR type = 'Skill'\\)$").
		WillReturnError(errors.New("scan failed"))

	err := recomputeResultsForChaptersAndSkills(database.NewDataStore(db))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "scan failed")
	require.NoError(t, mock.ExpectationsWereMet())
}
