package event

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"time"

	"github.com/go-chi/chi/middleware"

	"github.com/France-ioi/AlgoreaBackend/v2/app/logging"
)

// NewRequestID returns a non-empty correlation id for a command, worker run, or safety-net dispatch.
func NewRequestID() string {
	var bytes [16]byte
	if _, err := rand.Read(bytes[:]); err != nil {
		// crypto/rand.Read fails only if the OS CSPRNG is unavailable.
		panic("cannot generate request_id: " + err.Error())
	}
	return hex.EncodeToString(bytes[:])
}

// dispatcherConfig holds configuration passed to the Dispatch function.
type dispatcherConfig struct {
	instance string
}

type configContextKeyType int

const configContextKey configContextKeyType = iota

// ContextWithConfig returns a context with the dispatcher configuration.
func ContextWithConfig(ctx context.Context, instance string) context.Context {
	return context.WithValue(ctx, configContextKey, &dispatcherConfig{instance: instance})
}

func configFromContext(ctx context.Context) *dispatcherConfig {
	cfg, _ := ctx.Value(configContextKey).(*dispatcherConfig)
	return cfg
}

// Dispatch sends an event using the dispatcher from context.
// If no dispatcher is configured, this is a silent no-op.
// Errors are logged but not returned (best-effort dispatch).
func Dispatch(ctx context.Context, eventType string, payload map[string]any) {
	DispatchWithRequestID(ctx, middleware.GetReqID(ctx), eventType, payload)
}

// DispatchWithRequestID sends an event with an explicit request_id.
// An empty requestID falls back to the context, then to a generated id.
func DispatchWithRequestID(ctx context.Context, requestID, eventType string, payload map[string]any) {
	dispatcher := DispatcherFromContext(ctx)
	if dispatcher == nil {
		return // silent no-op when no dispatcher configured
	}

	var instance string
	if cfg := configFromContext(ctx); cfg != nil {
		instance = cfg.instance
	}

	if requestID == "" {
		requestID = middleware.GetReqID(ctx)
	}
	if requestID == "" {
		requestID = NewRequestID()
		logging.EntryFromContext(ctx).
			WithField("event_type", eventType).
			Error("missing request_id when dispatching event")
	}

	evt := &Event{
		Version:   EventVersion,
		Type:      eventType,
		SourceApp: SourceApp,
		Instance:  instance,
		Time:      time.Now(),
		RequestID: requestID,
		Payload:   payload,
	}

	if err := dispatcher.Dispatch(ctx, evt); err != nil {
		logging.EntryFromContext(ctx).
			WithError(err).
			WithField("event_type", eventType).
			Error("failed to dispatch event")
	}
}
