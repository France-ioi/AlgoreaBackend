# CLI commands

Implemented under `cmd/` with cobra. No args → AWS Lambda handler.

| Command | Role |
|---------|------|
| `serve [env]` | HTTP server (`--skip-checks` skips integrity check) |
| `db-migrate` / `db-migrate-undo` | Apply / rollback goose migrations |
| `db-restore` | Load `db/schema/schema.sql` |
| `install` | Required seed data |
| `db-recompute` | Recompute cached data; attaches `Application.ContextWithEventDispatcher` so `items_unlocked` can leave the process ([events.md](events.md)) |
| `propagation` | Drain permission/results queues; logger → Debug; `--max-duration` soft budget (0 = no limit); attaches `Application.ContextWithEventDispatcher` so `items_unlocked` can leave the process ([events.md](events.md)). One run id on every log line |
| `handle-event` | EventBridge event from stdin (worker). Handles `group_results_export_requested` (adopts inbound `request_id`; fails if missing) and `propagation_requested` (own run id, logs inbound id, same lock and `propagation.maxDuration` budget as the command). Unknown type fails. Uses `Application.ContextWithEventDispatcher` |
| `delete-temp-users` | Expired temp users |
| `recompute-results-for-chapters-and-skills` | Targeted result recompute; attaches `Application.ContextWithEventDispatcher` so `items_unlocked` can leave the process ([events.md](events.md)) |

```bash
./bin/AlgoreaBackend serve dev
./bin/AlgoreaBackend propagation --max-duration=50s
```
