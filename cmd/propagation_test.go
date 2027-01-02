package cmd

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"os"
	"reflect"
	"strings"
	"syscall"
	"testing"
	"time"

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

func TestPropagationLockTimeout(t *testing.T) {
	assert.Equal(t, propagationCommandLockTimeout, propagationLockTimeout(time.Hour))
	assert.Equal(t, 100*time.Millisecond, propagationLockTimeout(100*time.Millisecond))
	assert.Equal(t, time.Duration(0), propagationLockTimeout(-time.Second))
	assert.Equal(t, time.Duration(0), propagationLockTimeout(0))
}

func TestValidatePropagationMaxDuration(t *testing.T) {
	require.NoError(t, validatePropagationMaxDuration(0))
	require.NoError(t, validatePropagationMaxDuration(propagationShutdownMargin+time.Second))
	require.Error(t, validatePropagationMaxDuration(propagationShutdownMargin))
	require.Error(t, validatePropagationMaxDuration(time.Second))
}

func TestEnablePropagationCommandDebugLogging(t *testing.T) {
	logger, logHook := logging.NewMockLogger()
	require.False(t, logger.IsDebugEnabled())
	ctx := logging.ContextWithLogger(context.Background(), logger)

	db, mock := database.NewDBMock(ctx)
	defer func() { _ = db.Close() }()

	enablePropagationCommandDebugLogging(ctx)
	assert.True(t, logger.IsDebugEnabled())
	var logsBuilder strings.Builder
	for _, entry := range logHook.AllEntries() {
		logsBuilder.WriteString(entry.Message)
	}
	assert.Contains(t, logsBuilder.String(), "logging level raised to debug")
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestRunPropagationCommand_AttachesEventDispatcher(t *testing.T) {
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
	monkey.PatchInstanceMethod(reflect.TypeFor[*database.DataStore](), "WithNamedLock",
		func(s *database.DataStore, _ string, _ time.Duration, fn func(*database.DataStore) error) error {
			return fn(s)
		})
	monkey.PatchInstanceMethod(reflect.TypeFor[*database.DataStore](), "InTransaction",
		func(s *database.DataStore, fn func(*database.DataStore) error, _ ...*sql.TxOptions) error {
			return fn(s)
		})
	monkey.PatchInstanceMethod(reflect.TypeFor[*database.DataStore](), "SchedulePermissionsPropagation",
		func(*database.DataStore) {})
	var dispatcherOnStore event.Dispatcher
	var requestIDOnStore string
	monkey.PatchInstanceMethod(reflect.TypeFor[*database.DataStore](), "ScheduleResultsPropagation",
		func(s *database.DataStore) {
			dispatcherOnStore = event.DispatcherFromContext(s.GetContext())
			requestIDOnStore = middleware.GetReqID(s.GetContext())
		})
	defer monkey.UnpatchAll()

	maxDuration := time.Duration(0)
	cmd := &cobra.Command{}
	require.NoError(t, runPropagationCommand(&maxDuration)(cmd, []string{"test"}))
	assert.Equal(t, mockDispatcher, dispatcherOnStore)
	assert.NotEmpty(t, requestIDOnStore)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestRunPropagationCommand_SuccessEnablesDebug(t *testing.T) {
	testoutput.SuppressIfPasses(t)

	logger, _ := logging.NewMockLogger()
	require.False(t, logger.IsDebugEnabled())
	ctx := logging.ContextWithLogger(context.Background(), logger)
	db, mock := database.NewDBMock(ctx)
	defer func() { _ = db.Close() }()

	application := &app.Application{Database: db}
	monkey.Patch(app.New, func(...*logging.Logger) (*app.Application, error) {
		return application, nil
	})
	monkey.PatchInstanceMethod(reflect.TypeFor[*database.DataStore](), "WithNamedLock",
		func(s *database.DataStore, _ string, _ time.Duration, fn func(*database.DataStore) error) error {
			return fn(s)
		})
	monkey.PatchInstanceMethod(reflect.TypeFor[*database.DataStore](), "InTransaction",
		func(s *database.DataStore, fn func(*database.DataStore) error, _ ...*sql.TxOptions) error {
			return fn(s)
		})
	monkey.PatchInstanceMethod(reflect.TypeFor[*database.DataStore](), "SchedulePermissionsPropagation",
		func(*database.DataStore) {})
	monkey.PatchInstanceMethod(reflect.TypeFor[*database.DataStore](), "ScheduleResultsPropagation",
		func(*database.DataStore) {})
	defer monkey.UnpatchAll()

	maxDuration := time.Duration(0)
	cmd := &cobra.Command{}
	var out bytes.Buffer
	cmd.SetOut(&out)

	require.NoError(t, runPropagationCommand(&maxDuration)(cmd, []string{"test"}))
	assert.True(t, logger.IsDebugEnabled())
	assert.Contains(t, out.String(), "Propagation done.")
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestRunPropagationCommand_LogsShareOneRequestID(t *testing.T) {
	testoutput.SuppressIfPasses(t)

	logger, hook := logging.NewMockLogger()
	ctx := logging.ContextWithLogger(context.Background(), logger)
	db, mock := database.NewDBMock(ctx)
	defer func() { _ = db.Close() }()

	application := &app.Application{Database: db, EventDispatcher: event.NewMockDispatcher(), EventInstance: "test"}
	monkey.Patch(app.New, func(...*logging.Logger) (*app.Application, error) {
		return application, nil
	})
	monkey.PatchInstanceMethod(reflect.TypeFor[*database.DataStore](), "WithNamedLock",
		func(s *database.DataStore, _ string, _ time.Duration, fn func(*database.DataStore) error) error {
			return fn(s)
		})
	monkey.PatchInstanceMethod(reflect.TypeFor[*database.DataStore](), "InTransaction",
		func(s *database.DataStore, fn func(*database.DataStore) error, _ ...*sql.TxOptions) error {
			return fn(s)
		})
	monkey.PatchInstanceMethod(reflect.TypeFor[*database.DataStore](), "SchedulePermissionsPropagation",
		func(*database.DataStore) {})
	monkey.PatchInstanceMethod(reflect.TypeFor[*database.DataStore](), "ScheduleResultsPropagation",
		func(*database.DataStore) {})
	defer monkey.UnpatchAll()

	maxDuration := time.Duration(0)
	cmd := &cobra.Command{}
	require.NoError(t, runPropagationCommand(&maxDuration)(cmd, []string{"test"}))

	var runID string
	logged := 0
	for _, entry := range hook.AllEntries() {
		reqID, _ := entry.Data["req_id"].(string)
		require.NotEmpty(t, reqID, "log line %q is missing req_id", entry.Message)
		if runID == "" {
			runID = reqID
		}
		assert.Equal(t, runID, reqID)
		logged++
	}
	assert.Positive(t, logged)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestRunPropagationCommand_WithMaxDuration(t *testing.T) {
	testoutput.SuppressIfPasses(t)

	logger, _ := logging.NewMockLogger()
	ctx := logging.ContextWithLogger(context.Background(), logger)
	db, mock := database.NewDBMock(ctx)
	defer func() { _ = db.Close() }()

	application := &app.Application{Database: db}
	monkey.Patch(app.New, func(...*logging.Logger) (*app.Application, error) {
		return application, nil
	})
	monkey.PatchInstanceMethod(reflect.TypeFor[*database.DataStore](), "WithNamedLock",
		func(s *database.DataStore, _ string, _ time.Duration, fn func(*database.DataStore) error) error {
			return fn(s)
		})
	monkey.PatchInstanceMethod(reflect.TypeFor[*database.DataStore](), "InTransaction",
		func(s *database.DataStore, fn func(*database.DataStore) error, _ ...*sql.TxOptions) error {
			return fn(s)
		})
	monkey.PatchInstanceMethod(reflect.TypeFor[*database.DataStore](), "SchedulePermissionsPropagation",
		func(*database.DataStore) {})
	monkey.PatchInstanceMethod(reflect.TypeFor[*database.DataStore](), "ScheduleResultsPropagation",
		func(*database.DataStore) {})
	defer monkey.UnpatchAll()

	maxDuration := propagationShutdownMargin + time.Minute
	cmd := &cobra.Command{}
	var out bytes.Buffer
	cmd.SetOut(&out)

	require.NoError(t, runPropagationCommand(&maxDuration)(cmd, nil))
	assert.Contains(t, out.String(), "Propagation done.")
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestRunPropagationCommand_ValidationError(t *testing.T) {
	maxDuration := propagationShutdownMargin
	err := runPropagationCommand(&maxDuration)(&cobra.Command{}, nil)
	require.Error(t, err)
}

func TestRunPropagationCommand_AppNewError(t *testing.T) {
	testoutput.SuppressIfPasses(t)

	expected := errors.New("boot failed")
	monkey.Patch(app.New, func(...*logging.Logger) (*app.Application, error) {
		return nil, expected
	})
	defer monkey.UnpatchAll()

	maxDuration := time.Duration(0)
	assert.Equal(t, expected, runPropagationCommand(&maxDuration)(&cobra.Command{}, nil))
}

func TestRunPropagationCommand_NamedLockTimeout(t *testing.T) {
	testoutput.SuppressIfPasses(t)

	logger, _ := logging.NewMockLogger()
	ctx := logging.ContextWithLogger(context.Background(), logger)
	db, mock := database.NewDBMock(ctx)
	defer func() { _ = db.Close() }()

	application := &app.Application{Database: db}
	monkey.Patch(app.New, func(...*logging.Logger) (*app.Application, error) {
		return application, nil
	})
	monkey.PatchInstanceMethod(reflect.TypeFor[*database.DataStore](), "WithNamedLock",
		func(_ *database.DataStore, _ string, _ time.Duration, _ func(*database.DataStore) error) error {
			return database.ErrNamedLockWaitTimeoutExceeded
		})
	defer monkey.UnpatchAll()

	// Overlap without --max-duration must exit 0 (EventBridge-driven concurrent invocations).
	maxDuration := time.Duration(0)
	cmd := &cobra.Command{}
	var out bytes.Buffer
	cmd.SetOut(&out)

	require.NoError(t, runPropagationCommand(&maxDuration)(cmd, nil))
	assert.Contains(t, out.String(), "Propagation skipped")
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestRunPropagationCommand_OtherLockError(t *testing.T) {
	testoutput.SuppressIfPasses(t)

	logger, _ := logging.NewMockLogger()
	ctx := logging.ContextWithLogger(context.Background(), logger)
	db, mock := database.NewDBMock(ctx)
	defer func() { _ = db.Close() }()

	application := &app.Application{Database: db}
	monkey.Patch(app.New, func(...*logging.Logger) (*app.Application, error) {
		return application, nil
	})
	monkey.PatchInstanceMethod(reflect.TypeFor[*database.DataStore](), "WithNamedLock",
		func(_ *database.DataStore, _ string, _ time.Duration, _ func(*database.DataStore) error) error {
			return errors.New("lock exploded")
		})
	defer monkey.UnpatchAll()

	maxDuration := time.Duration(0)
	err := runPropagationCommand(&maxDuration)(&cobra.Command{}, nil)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "lock exploded")
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestConfigurePropagationSoftDeadline(t *testing.T) {
	testoutput.SuppressIfPasses(t)

	logger, logHook := logging.NewMockLogger()
	ctx := logging.ContextWithLogger(context.Background(), logger)
	db, mock := database.NewDBMock(ctx)
	defer func() { _ = db.Close() }()

	application := &app.Application{Database: db}
	lockTimeout := configurePropagationSoftDeadline(ctx, application, time.Now(), propagationShutdownMargin+time.Minute)
	assert.Positive(t, lockTimeout)

	_ = configurePropagationSoftDeadline(ctx, application, time.Now().Add(-time.Hour), propagationShutdownMargin+time.Second)
	var logsBuilder strings.Builder
	for _, e := range logHook.AllEntries() {
		logsBuilder.WriteString(e.Message)
	}
	assert.Contains(t, logsBuilder.String(), "soft deadline")
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestConfigurePropagationSoftDeadline_NoLimit(t *testing.T) {
	application := &app.Application{}
	assert.Equal(t, propagationCommandLockTimeout,
		configurePropagationSoftDeadline(context.Background(), application, time.Now(), 0))
}

func TestHandlePropagationLockError(t *testing.T) {
	testoutput.SuppressIfPasses(t)

	logger, _ := logging.NewMockLogger()
	ctx := logging.ContextWithLogger(context.Background(), logger)
	cmd := &cobra.Command{}
	var out bytes.Buffer
	cmd.SetOut(&out)

	require.NoError(t, handlePropagationLockError(ctx, cmd, database.ErrNamedLockWaitTimeoutExceeded))
	assert.Contains(t, out.String(), "Propagation skipped")

	err := handlePropagationLockError(ctx, cmd, errors.New("other"))
	require.Error(t, err)
}

func TestPrintPropagationCompletion(t *testing.T) {
	logger, _ := logging.NewMockLogger()
	ctx := logging.ContextWithLogger(context.Background(), logger)
	db, mock := database.NewDBMock(ctx)
	defer func() { _ = db.Close() }()

	cmd := &cobra.Command{}
	var out bytes.Buffer
	cmd.SetOut(&out)
	printPropagationCompletion(cmd, db)
	assert.Contains(t, out.String(), "Propagation done.")

	database.SetPropagationSoftDeadline(db, time.Now().Add(-time.Second))
	out.Reset()
	printPropagationCompletion(cmd, db)
	assert.Contains(t, out.String(), "stopped early")
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestStartPropagationSIGTERMHandler(t *testing.T) {
	logger, logHook := logging.NewMockLogger()
	ctx := logging.ContextWithLogger(context.Background(), logger)
	db, mock := database.NewDBMock(ctx)
	defer func() { _ = db.Close() }()

	application := &app.Application{Database: db}
	database.SetPropagationSoftDeadline(db, time.Now().Add(time.Hour))
	stop := startPropagationSIGTERMHandler(ctx, application)
	defer stop()

	// Ordering is load-bearing: Notify must run before Kill. signal.Notify redirects SIGTERM to
	// our channel (does not terminate the process); if Kill raced ahead of Notify, the default
	// disposition would kill the test binary.
	require.NoError(t, syscall.Kill(os.Getpid(), syscall.SIGTERM))
	require.Eventually(t, func() bool {
		return database.SoftDeadlineExceeded(db)
	}, time.Second, 10*time.Millisecond)

	var logsBuilder strings.Builder
	for _, entry := range logHook.AllEntries() {
		logsBuilder.WriteString(entry.Message)
	}
	assert.Contains(t, logsBuilder.String(), "Got SIGTERM")
	require.NoError(t, mock.ExpectationsWereMet())
}
