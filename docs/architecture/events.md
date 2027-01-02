# Event dispatch

Sends domain events to external systems (e.g. AWS SQS → EventBridge → worker Lambda).

```
Handler → txn commits → Dispatch → Dispatcher (SQS | NoOp) → SQS → EventBridge
                                                              → (propagation_requested) worker
```

## Envelope

```go
type Event struct {
    Version   string                 `json:"version"`
    Type      string                 `json:"type"`
    SourceApp string                 `json:"source_app"` // "algoreabackend"
    Instance  string                 `json:"instance"`
    Time      time.Time              `json:"time"`
    RequestID string                 `json:"request_id"`
    Payload   map[string]interface{} `json:"payload"`
}
```

## Types

| Type | When |
|------|------|
| `submission_created` | Answer submitted |
| `grade_saved` | Grade saved; payload `score_improved` if computed score rose |
| `items_unlocked` | Unlock permissions newly granted. Payload ids are strings: `participant_id`, `unlock_source_item_id`, `unlocked_item_ids`, `direct`. Direct unlocks also carry `submitter_id`, `displays_unlocks`, `answer_id`, `attempt_id`. Propagated unlocks set `direct` false and `submitter_id` null. A team participant includes current `member_ids`; a user participant omits that field. Dispatched from save-grade after commit, from background propagation after each unlock chunk commits, and from request-path propagation after the outer transaction commits. A rolled-back transaction emits nothing. Which processes attach the dispatcher: [cli.md](cli.md) |
| `thread_status_changed` | Help thread status changed |
| `user_authenticated` | Login-module auth (code login) |
| `propagation_requested` | Async perm/results work; payload `types` is observational — worker always runs both |
| `group_results_export_completed` | Async ZIP export finished; payload `export_id`, `status`, `token`, metadata, optional `error` (`too_many_entries`, `token_invalid`, `upload_failed`, `internal` — also for a malformed inbound `group_results_export_requested`, e.g. missing field or `attempt_view` other than `best`/`first`). On success, `filename` is the inbound `filename` when that field is set, otherwise the name built with the ZIP. Worker uses `Application.ContextWithEventDispatcher` |

## Group-results export worker

Inbound `group_results_export_requested` carries `export_id`, `token`, `upload_url`, `upload_expires_at`, optional `attempt_view` (`best` | `first`; absent means best), and `filename`: the ZIP name signed into the presigned PUT. The worker sends `filename` as the PUT `Content-Disposition` and copies it onto the completion event. An event with no `filename` (published before that field) uses the locally built name, which is what those presigns signed.

## Config

```yaml
event:
  dispatcher: "sqs"   # or empty → no-op
  instance: "prod"
  sqs:
    queueURL: "https://sqs.…"
    region: "eu-west-1"
```

## Usage

```go
event.Dispatch(httpRequest.Context(), event.TypeSubmissionCreated, map[string]interface{}{
    "author_id": userID, "participant_id": participantID,
    "item_id": itemID, "attempt_id": attemptID, "answer_id": answerID,
})
```

**Design:** dispatch after commit (Lambda-safe); errors logged, request still succeeds. Every event JSON includes a non-empty `request_id`. HTTP copies chi's request id. `Application.ContextWithEventDispatcher` creates an id when the context has none (CLI and worker runs). If `Dispatch` still finds no id, it creates one and logs an error. Propagated `items_unlocked` events use the queued row's `source_id` when present, otherwise the run id; the run id is logged as `req_id` and the event id as `event_request_id`. `handle-event` adopts the inbound envelope `request_id` for `group_results_export_requested` (fail-fast if missing). For `propagation_requested` it keeps its own run id and logs the inbound id. SQS timeout 1s; BDD injects mock via context. Commands that must emit events outside an HTTP request attach the dispatcher as listed in [cli.md](cli.md).

## Versioning

`EventVersion` in `app/event/event.go`. Semver-like:

- **Minor** (1.0 → 1.1): optional fields, new event types
- **Major** (1.x → 2.0): remove/rename fields or change semantics

## Adding an event

1. Constant in `app/event/types.go`
2. `event.Dispatch()` after the relevant transaction commits
3. BDD asserting payload
4. Update the **Types** table in this file
