//go:build !unit

package cmd

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/go-chi/chi/middleware"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/France-ioi/AlgoreaBackend/v2/app"
	"github.com/France-ioi/AlgoreaBackend/v2/app/database"
	"github.com/France-ioi/AlgoreaBackend/v2/app/event"
	"github.com/France-ioi/AlgoreaBackend/v2/app/logging"
	"github.com/France-ioi/AlgoreaBackend/v2/testhelpers"
	"github.com/France-ioi/AlgoreaBackend/v2/testhelpers/testoutput"
)

func TestHandleEventJSON_PropagationRequested_TwoParticipantsKeepTheirOwnRequestIDs(t *testing.T) {
	testoutput.SuppressIfPasses(t)

	env := setupUnlockPropagationFixture(t)
	defer env.close()

	require.NoError(t, env.db.Exec(`
		UPDATE results_propagate SET source_id = 'req-a' WHERE participant_id = 101`).Error())
	require.NoError(t, env.db.Exec(`
		INSERT INTO results (participant_id, attempt_id, item_id, latest_activity_at, score_computed)
		SELECT 102, attempt_id, item_id, latest_activity_at, score_computed FROM results AS source
		WHERE participant_id = 101 AND NOT EXISTS (
			SELECT 1 FROM results AS existing
			WHERE existing.participant_id = 102 AND existing.attempt_id = source.attempt_id AND existing.item_id = source.item_id
		)`).Error())
	require.NoError(t, env.db.Exec(`
		UPDATE results SET score_computed = 100 WHERE participant_id = 102 AND item_id IN (1, 3, 4)`).Error())
	require.NoError(t, env.db.Exec(`
		INSERT INTO results_propagate (participant_id, attempt_id, item_id, state, source_id)
		SELECT 102, attempt_id, item_id, state, 'req-b' FROM results_propagate WHERE participant_id = 101`).Error())
	require.NoError(t, env.db.Exec(`
		UPDATE results_propagate SET source_id = 'req-b' WHERE participant_id = 102`).Error())

	env.handlePropagationRequested(t)

	events := env.mock.GetEvents()
	assert.Equal(t, "req-a", unlockedRequestID(events, "101"))
	assert.Equal(t, "req-b", unlockedRequestID(events, "102"))
	assert.NotEqual(t, env.runID, unlockedRequestID(events, "101"))
	assert.True(t, env.loggedEventRequestID("req-a"))
	assert.True(t, env.loggedEventRequestID("req-b"))
}

func TestHandleEventJSON_PropagationRequested_ParentUnlockKeepsChildRequestID(t *testing.T) {
	testoutput.SuppressIfPasses(t)

	env := setupUnlockPropagationFixture(t)
	defer env.close()

	require.NoError(t, env.db.Exec(`
		INSERT INTO item_dependencies (item_id, dependent_item_id, score, grant_content_view)
		VALUES (2, 4003, 1, 1)`).Error())
	require.NoError(t, env.db.Exec(`
		UPDATE results_propagate SET source_id = 'child-req' WHERE participant_id = 101`).Error())

	env.handlePropagationRequested(t)

	var parentUnlock *event.Event
	events := env.mock.GetEvents()
	for i := range events {
		if events[i].Type == event.TypeItemsUnlocked && events[i].Payload["unlock_source_item_id"] == "2" {
			parentUnlock = &events[i]
			break
		}
	}
	require.NotNil(t, parentUnlock)
	assert.Equal(t, "child-req", parentUnlock.RequestID)
}

func TestHandleEventJSON_PropagationRequested_LatestKnownSourceWins(t *testing.T) {
	testoutput.SuppressIfPasses(t)

	env := setupUnlockPropagationFixture(t)
	defer env.close()

	require.NoError(t, env.db.Exec(`DELETE FROM results_propagate`).Error())
	require.NoError(t, env.db.Exec(`
		INSERT INTO results_propagate (id, participant_id, attempt_id, item_id, state, source_id) VALUES
			(10, 101, 1, 3, 'to_be_propagated', 'zzz-later-alphabetically'),
			(20, 101, 1, 3, 'to_be_propagated', 'aaa-earlier-alphabetically')`).Error())

	env.handlePropagationRequested(t)

	assert.Equal(t, "aaa-earlier-alphabetically", unlockedRequestID(env.mock.GetEvents(), "101"))
}

func TestHandleEventJSON_PropagationRequested_NullSourceDoesNotEraseKnown(t *testing.T) {
	testoutput.SuppressIfPasses(t)

	env := setupUnlockPropagationFixture(t)
	defer env.close()

	require.NoError(t, env.db.Exec(`DELETE FROM results_propagate`).Error())
	require.NoError(t, env.db.Exec(`
		INSERT INTO results_propagate (id, participant_id, attempt_id, item_id, state, source_id) VALUES
			(10, 101, 1, 3, 'to_be_propagated', 'known-req'),
			(20, 101, 1, 3, 'to_be_propagated', NULL)`).Error())

	env.handlePropagationRequested(t)

	assert.Equal(t, "known-req", unlockedRequestID(env.mock.GetEvents(), "101"))
}

func TestHandleEventJSON_PropagationRequested_UnknownSourceUsesRunID(t *testing.T) {
	testoutput.SuppressIfPasses(t)

	env := setupUnlockPropagationFixture(t)
	defer env.close()

	env.handlePropagationRequested(t)

	requestID := unlockedRequestID(env.mock.GetEvents(), "101")
	assert.Equal(t, env.runID, requestID)
	assert.True(t, env.loggedEventRequestID(env.runID))
}

func TestHandleEventJSON_PropagationRequested_MissingIDStillRuns(t *testing.T) {
	testoutput.SuppressIfPasses(t)

	env := setupUnlockPropagationFixture(t)
	defer env.close()

	ctx := logging.ContextWithLogger(env.db.GetContext(), env.logger)
	ctx = context.WithValue(ctx, middleware.RequestIDKey, env.runID)
	ctx = env.app.ContextWithEventDispatcher(ctx)
	raw := []byte(`{"detail-type":"propagation_requested","detail":{` +
		`"type":"propagation_requested","payload":{}}}`)
	require.NoError(t, handleEventJSON(ctx, env.app, raw))

	assert.Equal(t, env.runID, unlockedRequestID(env.mock.GetEvents(), "101"))
	assert.True(t, env.loggedMissingIDWarning())
}

func TestHandleEventJSON_PropagationRequested_HonorsConfiguredTimeBudget(t *testing.T) {
	testoutput.SuppressIfPasses(t)

	env := setupUnlockPropagationFixture(t)
	defer env.close()

	require.NoError(t, env.db.Exec(`
		UPDATE results_propagate SET source_id = 'req-a' WHERE participant_id = 101`).Error())
	env.app.Config.Set("propagation.maxDuration", "91s")

	ctx := logging.ContextWithLogger(env.db.GetContext(), env.logger)
	ctx = context.WithValue(ctx, middleware.RequestIDKey, env.runID)
	ctx = env.app.ContextWithEventDispatcher(ctx)
	raw := []byte(`{"detail-type":"propagation_requested","detail":{` +
		`"type":"propagation_requested","request_id":"inbound-wakeup","payload":{}}}`)
	require.NoError(t, handleEventJSONFrom(ctx, env.app, raw, time.Now().Add(-time.Hour)))

	var remaining int64
	require.NoError(t, env.db.Table("results_propagate_internal").Count(&remaining).Error())
	assert.Positive(t, remaining)
	assert.Empty(t, unlockedRequestID(env.mock.GetEvents(), "101"))
}

func TestRunPropagation_StopsWhenSoftDeadlineAlreadyPassed(t *testing.T) {
	testoutput.SuppressIfPasses(t)

	env := setupUnlockPropagationFixture(t)
	defer env.close()

	require.NoError(t, env.db.Exec(`
		UPDATE results_propagate SET source_id = 'req-a' WHERE participant_id = 101`).Error())

	ctx := logging.ContextWithLogger(context.Background(), env.logger)
	ctx = context.WithValue(ctx, middleware.RequestIDKey, env.runID)
	ctx = env.app.ContextWithEventDispatcher(ctx)

	cmd := &cobra.Command{}
	var out bytes.Buffer
	cmd.SetOut(&out)
	require.NoError(t, runPropagation(
		ctx, cmd, env.app, time.Now().Add(-time.Hour), propagationShutdownMargin+time.Second))

	assert.Contains(t, out.String(), "stopped early")
	// Drain still moves inbox rows into results_propagate_internal; the deadline stops the
	// processing loop before unlocks.
	var remaining int64
	require.NoError(t, env.db.Table("results_propagate_internal").Count(&remaining).Error())
	assert.Positive(t, remaining)
	assert.Empty(t, unlockedRequestID(env.mock.GetEvents(), "101"))
}

func TestHandleEventJSON_PropagationRequested_HonorsDisableForResults(t *testing.T) {
	testoutput.SuppressIfPasses(t)

	env := setupUnlockPropagationFixture(t)
	defer env.close()

	database.ProhibitResultsPropagation(env.db)
	// Production handle-event builds its context from the logger, not from the DB connection.
	ctx := logging.ContextWithLogger(context.Background(), env.logger)
	ctx = context.WithValue(ctx, middleware.RequestIDKey, env.runID)
	ctx = env.app.ContextWithEventDispatcher(ctx)
	raw := []byte(`{"detail-type":"propagation_requested","detail":{` +
		`"type":"propagation_requested","request_id":"inbound-wakeup","payload":{}}}`)
	require.NoError(t, handleEventJSON(ctx, env.app, raw))

	var remaining int64
	require.NoError(t, env.db.Table("results_propagate").Count(&remaining).Error())
	assert.Positive(t, remaining)
	assert.Empty(t, unlockedRequestID(env.mock.GetEvents(), "101"))
}

func TestHandleEventJSON_PropagationRequested_SkipsWhenLockHeld(t *testing.T) {
	testoutput.SuppressIfPasses(t)

	env := setupUnlockPropagationFixture(t)
	defer env.close()

	lockCtx := env.db.GetContext()
	conn, err := env.db.GetSQLDB().Conn(lockCtx)
	require.NoError(t, err)
	defer func() { _ = conn.Close() }()

	var locked int
	require.NoError(t, conn.QueryRowContext(
		lockCtx,
		"SELECT GET_LOCK('propagation_command', 10)",
	).Scan(&locked))
	require.Equal(t, 1, locked)
	defer func() {
		_, _ = conn.ExecContext(lockCtx, "SELECT RELEASE_LOCK('propagation_command')")
	}()

	env.handlePropagationRequested(t)

	var remaining int64
	require.NoError(t, env.db.Table("results_propagate").Count(&remaining).Error())
	assert.Positive(t, remaining)
	assert.Empty(t, unlockedRequestID(env.mock.GetEvents(), "101"))

	assert.True(t, env.loggedInbound("inbound-wakeup"))
}

type propagationHandleEnv struct {
	db                     *database.DB
	app                    *app.Application
	mock                   *event.MockDispatcher
	runID                  string
	logger                 *logging.Logger
	loggedInbound          func(string) bool
	loggedEventRequestID   func(string) bool
	loggedMissingIDWarning func() bool
}

func setupUnlockPropagationFixture(t *testing.T) *propagationHandleEnv {
	t.Helper()
	// go test ./cmd sets cwd to cmd/: config lives at the repo root, fixtures under app/database/testdata.
	workingDir, err := os.Getwd()
	require.NoError(t, err)
	root := workingDir
	if filepath.Base(workingDir) == "cmd" {
		root = filepath.Dir(workingDir)
	}
	t.Chdir(root)
	ctx := testhelpers.CreateTestContext()
	t.Chdir(filepath.Join(root, "app", "database"))
	db := testhelpers.SetupDBWithFixture(ctx, "results_propagation/_common", "results_propagation/unlocks")
	t.Chdir(root)
	prepareUnlockDependencies(t, db)

	mockDispatcher := event.NewMockDispatcher()
	logger, logHook := logging.NewMockLogger()
	ctx = logging.ContextWithLogger(db.GetContext(), logger)
	application := &app.Application{
		Database:        db,
		EventDispatcher: mockDispatcher,
		EventInstance:   "test",
		Config:          viper.New(),
	}
	ctx = application.ContextWithEventDispatcher(ctx)
	return &propagationHandleEnv{
		db: db, app: application, mock: mockDispatcher,
		runID: middleware.GetReqID(ctx), logger: logger,
		loggedInbound: func(id string) bool {
			for _, entry := range logHook.AllEntries() {
				if entry.Data["inbound_request_id"] == id {
					return true
				}
			}
			return false
		},
		loggedEventRequestID: func(id string) bool {
			for _, entry := range logHook.AllEntries() {
				if entry.Data["event_request_id"] == id {
					return true
				}
			}
			return false
		},
		loggedMissingIDWarning: func() bool {
			for _, entry := range logHook.AllEntries() {
				if entry.Message == "propagation_requested event has no request_id" {
					return true
				}
			}
			return false
		},
	}
}

func (env *propagationHandleEnv) handlePropagationRequested(t *testing.T) {
	t.Helper()
	ctx := logging.ContextWithLogger(env.db.GetContext(), env.logger)
	ctx = context.WithValue(ctx, middleware.RequestIDKey, env.runID)
	ctx = env.app.ContextWithEventDispatcher(ctx)
	raw := []byte(`{"detail-type":"propagation_requested","detail":{` +
		`"type":"propagation_requested","request_id":"inbound-wakeup","payload":{}}}`)
	require.NoError(t, handleEventJSON(ctx, env.app, raw))
}

func (env *propagationHandleEnv) close() {
	_ = env.db.Close()
}

func prepareUnlockDependencies(t *testing.T, db *database.DB) {
	t.Helper()
	resultStore := database.NewDataStore(db).Results()
	for _, ids := range []struct{ participantID, attemptID, itemID int64 }{
		{101, 1, 1}, {101, 1, 3}, {101, 1, 4},
	} {
		require.NoError(t, resultStore.Where("participant_id = ? AND attempt_id = ? AND item_id = ?",
			ids.participantID, ids.attemptID, ids.itemID).UpdateColumn("score_computed", 100).Error())
	}
	itemDependencyStore := database.NewDataStore(db).ItemDependencies()
	for itemID, dependentItemIDs := range map[int64][]int64{1: {1001, 1002}, 3: {2001, 2002}, 4: {4001, 4002}} {
		for _, dependentItemID := range dependentItemIDs {
			require.NoError(t, itemDependencyStore.InsertMap(map[string]any{
				"item_id": itemID, "dependent_item_id": dependentItemID, "score": 100,
			}))
		}
	}
}

func unlockedRequestID(events []event.Event, participantID string) string {
	for _, dispatched := range events {
		if dispatched.Type != event.TypeItemsUnlocked {
			continue
		}
		if dispatched.Payload["participant_id"] == participantID && dispatched.Payload["unlock_source_item_id"] == "3" {
			return dispatched.RequestID
		}
	}
	return ""
}
