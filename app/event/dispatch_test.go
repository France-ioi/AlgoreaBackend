package event

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"testing"

	"github.com/go-chi/chi/middleware"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/France-ioi/AlgoreaBackend/v2/app/logging"
	"github.com/France-ioi/AlgoreaBackend/v2/testhelpers/monkey"
	"github.com/France-ioi/AlgoreaBackend/v2/testhelpers/testoutput"
)

func TestDispatch_NoopWhenNoDispatcher(_ *testing.T) {
	ctx, _, _ := logging.NewContextWithNewMockLogger()
	// Should not panic even without a dispatcher
	Dispatch(ctx, TypeSubmissionCreated, map[string]any{"test": "value"})
}

func TestDispatch_SendsEventToDispatcher(t *testing.T) {
	mockDispatcher := NewMockDispatcher()
	ctx, _, hook := logging.NewContextWithNewMockLogger()
	ctx = ContextWithDispatcher(ctx, mockDispatcher)

	payload := map[string]any{
		"author_id": int64(123),
		"item_id":   int64(456),
	}

	Dispatch(ctx, TypeSubmissionCreated, payload)

	events := mockDispatcher.GetEvents()
	require.Len(t, events, 1)

	event := events[0]
	assert.Equal(t, TypeSubmissionCreated, event.Type)
	assert.Equal(t, SourceApp, event.SourceApp)
	assert.Equal(t, EventVersion, event.Version)
	assert.Equal(t, payload, event.Payload)
	assert.NotZero(t, event.Time)
	assert.NotEmpty(t, event.RequestID)

	foundErrorLog := false
	for _, entry := range hook.AllEntries() {
		if entry.Level.String() == "error" && entry.Message == "missing request_id when dispatching event" {
			foundErrorLog = true
			break
		}
	}
	assert.True(t, foundErrorLog)
}

func TestNewRequestID_PanicsWhenRandReadFails(t *testing.T) {
	testoutput.SuppressIfPasses(t)

	expectedError := errors.New("some error")
	patch := monkey.Patch(rand.Read, func([]byte) (int, error) {
		return 1, expectedError
	})
	defer patch.Unpatch()
	assert.PanicsWithValue(t, "cannot generate request_id: "+expectedError.Error(), func() { NewRequestID() })
}

func TestEvent_JSONAlwaysIncludesRequestID(t *testing.T) {
	raw, err := json.Marshal(&Event{Type: TypeSubmissionCreated, RequestID: "req-1"})
	require.NoError(t, err)
	assert.Contains(t, string(raw), `"request_id":"req-1"`)

	raw, err = json.Marshal(&Event{Type: TypeSubmissionCreated})
	require.NoError(t, err)
	assert.Contains(t, string(raw), `"request_id":""`)
}

func TestDispatch_PreservesExistingRequestID(t *testing.T) {
	mockDispatcher := NewMockDispatcher()
	ctx, _, _ := logging.NewContextWithNewMockLogger()
	ctx = ContextWithDispatcher(ctx, mockDispatcher)
	ctx = context.WithValue(ctx, middleware.RequestIDKey, "http-req-id")

	Dispatch(ctx, TypeSubmissionCreated, map[string]any{})

	events := mockDispatcher.GetEvents()
	require.Len(t, events, 1)
	assert.Equal(t, "http-req-id", events[0].RequestID)
}

func TestDispatch_IncludesInstanceFromConfig(t *testing.T) {
	mockDispatcher := NewMockDispatcher()
	ctx, _, _ := logging.NewContextWithNewMockLogger()
	ctx = ContextWithDispatcher(ctx, mockDispatcher)
	ctx = ContextWithConfig(ctx, "prod")

	Dispatch(ctx, TypeSubmissionCreated, map[string]any{})

	events := mockDispatcher.GetEvents()
	require.Len(t, events, 1)
	assert.Equal(t, "prod", events[0].Instance)
}

func TestDispatch_LogsErrorOnFailure(t *testing.T) {
	ctx, _, hook := logging.NewContextWithNewMockLogger()
	failingDispatcher := &failingDispatcher{}
	ctx = ContextWithDispatcher(ctx, failingDispatcher)

	Dispatch(ctx, TypeSubmissionCreated, map[string]any{})

	// Check that an error was logged
	require.NotNil(t, hook.LastEntry())
	assert.Equal(t, "failed to dispatch event", hook.LastEntry().Message)
}

// failingDispatcher is a test dispatcher that always returns an error.
type failingDispatcher struct{}

func (d *failingDispatcher) Dispatch(_ context.Context, _ *Event) error {
	return assert.AnError
}
