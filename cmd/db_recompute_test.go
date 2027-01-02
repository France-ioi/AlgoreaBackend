package cmd

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"reflect"
	"testing"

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

func TestRunDBRecomputeCommand_AttachesEventDispatcher(t *testing.T) {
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
	monkey.PatchInstanceMethod(reflect.TypeFor[*database.DataStore](), "InTransaction",
		func(s *database.DataStore, fn func(*database.DataStore) error, _ ...*sql.TxOptions) error {
			return fn(s)
		})
	monkey.PatchInstanceMethod(reflect.TypeFor[*database.GroupGroupStore](), "CreateNewAncestors",
		func(*database.GroupGroupStore) error { return nil })
	monkey.PatchInstanceMethod(reflect.TypeFor[*database.ItemItemStore](), "CreateNewAncestors",
		func(*database.ItemItemStore) error { return nil })
	var requestIDOnPermissions string
	monkey.PatchInstanceMethod(reflect.TypeFor[*database.DataStore](), "SchedulePermissionsPropagation",
		func(s *database.DataStore) {
			requestIDOnPermissions = middleware.GetReqID(s.GetContext())
		})
	var dispatcherOnStore event.Dispatcher
	var requestIDOnStore string
	monkey.PatchInstanceMethod(reflect.TypeFor[*database.DataStore](), "ScheduleResultsPropagation",
		func(s *database.DataStore) {
			dispatcherOnStore = event.DispatcherFromContext(s.GetContext())
			requestIDOnStore = middleware.GetReqID(s.GetContext())
		})
	defer monkey.UnpatchAll()

	cmd := &cobra.Command{}
	var out bytes.Buffer
	cmd.SetOut(&out)
	require.NoError(t, runDBRecomputeCommand(cmd, nil))
	assert.Equal(t, mockDispatcher, dispatcherOnStore)
	assert.NotEmpty(t, requestIDOnStore)
	assert.Equal(t, requestIDOnPermissions, requestIDOnStore)
	assert.Contains(t, out.String(), "DONE")
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestRunDBRecomputeCommand_AppNewError(t *testing.T) {
	expected := errors.New("boot failed")
	monkey.Patch(app.New, func(...*logging.Logger) (*app.Application, error) {
		return nil, expected
	})
	defer monkey.UnpatchAll()

	assert.Equal(t, expected, runDBRecomputeCommand(&cobra.Command{}, []string{"test"}))
}

func TestRunDBRecomputeCommand_RecomputeError(t *testing.T) {
	testoutput.SuppressIfPasses(t)

	logger, _ := logging.NewMockLogger()
	ctx := logging.ContextWithLogger(context.Background(), logger)
	db, mock := database.NewDBMock(ctx)
	defer func() { _ = db.Close() }()

	application := &app.Application{Database: db}
	monkey.Patch(app.New, func(...*logging.Logger) (*app.Application, error) {
		return application, nil
	})
	monkey.Patch(recomputeDBCaches, func(*cobra.Command, *app.Application) error {
		return errors.New("recompute failed")
	})
	defer monkey.UnpatchAll()

	err := runDBRecomputeCommand(&cobra.Command{}, []string{"test"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "cannot recompute db caches")
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestRecomputeDBCaches_GroupAncestorsError(t *testing.T) {
	testoutput.SuppressIfPasses(t)

	logger, _ := logging.NewMockLogger()
	ctx := logging.ContextWithLogger(context.Background(), logger)
	db, mock := database.NewDBMock(ctx)
	defer func() { _ = db.Close() }()

	monkey.PatchInstanceMethod(reflect.TypeFor[*database.DataStore](), "InTransaction",
		func(s *database.DataStore, fn func(*database.DataStore) error, _ ...*sql.TxOptions) error {
			return fn(s)
		})
	monkey.PatchInstanceMethod(reflect.TypeFor[*database.GroupGroupStore](), "CreateNewAncestors",
		func(*database.GroupGroupStore) error { return errors.New("groups failed") })
	defer monkey.UnpatchAll()

	err := recomputeDBCaches(&cobra.Command{}, &app.Application{Database: db})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "cannot compute groups ancestors")
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestRecomputeDBCaches_ItemAncestorsError(t *testing.T) {
	testoutput.SuppressIfPasses(t)

	logger, _ := logging.NewMockLogger()
	ctx := logging.ContextWithLogger(context.Background(), logger)
	db, mock := database.NewDBMock(ctx)
	defer func() { _ = db.Close() }()

	monkey.PatchInstanceMethod(reflect.TypeFor[*database.DataStore](), "InTransaction",
		func(s *database.DataStore, fn func(*database.DataStore) error, _ ...*sql.TxOptions) error {
			return fn(s)
		})
	monkey.PatchInstanceMethod(reflect.TypeFor[*database.GroupGroupStore](), "CreateNewAncestors",
		func(*database.GroupGroupStore) error { return nil })
	monkey.PatchInstanceMethod(reflect.TypeFor[*database.ItemItemStore](), "CreateNewAncestors",
		func(*database.ItemItemStore) error { return errors.New("items failed") })
	defer monkey.UnpatchAll()

	err := recomputeDBCaches(&cobra.Command{}, &app.Application{Database: db})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "cannot compute items ancestors")
	require.NoError(t, mock.ExpectationsWereMet())
}
