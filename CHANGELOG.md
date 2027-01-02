# Changelog
All notable changes to this project will be documented in this file.

## [v2.75.0](https://github.com/France-ioi/AlgoreaBackend/compare/v2.74.0...v2.75.0) - 2027-01-02

- every event carries a non-empty `request_id`; a missing id is created and logged
- `handle-event` accepts `propagation_requested`, runs under its own id, and logs the inbound id
- queued result-propagation rows record the originating request in invisible `source_id`; propagated `items_unlocked` events reuse that id when known
- `propagation.maxDuration` (default `900s`) is the `handle-event` time budget; the CLI `--max-duration` flag is unchanged


## [v2.74.0](https://github.com/France-ioi/AlgoreaBackend/compare/v2.73.0...v2.74.0) - 2026-12-24

- remove `GET /items/{item_id}/answers`
- `POST /items/save-grade` accepts a later grading report for the same answer; the last report sets the score, and a lower score recomputes the item result without revoking already granted unlocks
- `POST /items/save-grade` grants and returns only items unlocked directly by the graded task; ancestor results and the unlocks they cause are computed asynchronously
- add optional `displays_unlocks` on `POST /items/save-grade` (false if omitted)
- new event dispatched: `items_unlocked`, when unlock permissions are newly granted
- event schema version 1.6 adds `items_unlocked`

## [v2.73.0](https://github.com/France-ioi/AlgoreaBackend/compare/v2.72.0...v2.73.0) - 2026-12-17

- the async group results export uses an optional `filename` from `group_results_export_requested` as the ZIP name

## [v2.72.0](https://github.com/France-ioi/AlgoreaBackend/compare/v2.71.0...v2.72.0) - 2026-12-17

- add optional `attempt_id` query parameter on `GET /items/{item_id}/best-answer`, to return the best graded submission of that attempt instead of the best across all attempts

## [v2.71.0](https://github.com/France-ioi/AlgoreaBackend/compare/v2.70.2...v2.71.0) - 2026-12-15

- add optional `attempt_view=first|best` query parameter (default `best`) on `GET /groups/{group_id}/user-progress`, `GET /groups/{group_id}/team-progress` and `GET /groups/{group_id}/group-progress`, to return results of the first attempt (lowest attempt id on the nearest multi-attempt ancestor) instead of the best result across attempts; with `attempt_view=first`, user-progress and team-progress cells also include `attempt_id`, and user-progress cells include `participant_id` (the user or the team whose result was selected)
- add the same `attempt_view` parameter on `GET /groups/{group_id}/user-progress-csv`, `/team-progress-csv`, `/group-progress-csv` and `/group-progress-with-answers-zip`
- the async group results export reads an optional `attempt_view` (`best`|`first`) from the `group_results_export_requested` event payload
- build with Go 1.26.12 and `golang.org/x/net` v0.64.0 (security fixes)

## [v2.70.2](https://github.com/France-ioi/AlgoreaBackend/compare/v2.70.1...v2.70.2) - 2026-12-08

- delete empty `group_membership` grants on `PUT /groups/{source_group_id}/permissions/{group_id}/{item_id}` instead of keeping them, and remove existing empty grants

## [v2.70.1](https://github.com/France-ioi/AlgoreaBackend/compare/v2.70.0...v2.70.1) - 2026-12-08

- return `permissions.can_request_help_to` as a JSON string (nullable int64) on `GET /groups/{group_id}/granted_permissions`, instead of a JSON number

## [v2.70.0](https://github.com/France-ioi/AlgoreaBackend/compare/v2.69.0...v2.70.0) - 2026-12-07

- `GET /groups/{group_id}/granted_permissions` returns every non-empty `group_membership` grant for the view's source and target groups, including items the caller cannot grant on
- item shape on that view: `id` and `type` always present; `requires_explicit_entry` and `string` (`title`, `language_tag`) only when the caller's aggregated `can_view_generated` is at least `info` (title and language_tag moved under `string`)
- include ancestor source groups the caller cannot grant as, with required `source_group.current_user_can_grant_group_access`
- fix `GET /groups/{group_id}/granted_permissions` 500 when the caller can grant on more than 65535 groups

## [v2.69.0](https://github.com/France-ioi/AlgoreaBackend/compare/v2.68.2...v2.69.0) - 2026-12-03

- allow `can_watch` `result` on `PUT /groups/{source_group_id}/permissions/{group_id}/{item_id}` when the same grant's `can_view` is at least `info` (`answer` and `answer_with_grant` still require `content`)
- when `can_view` is lowered, clamp `can_watch` to the highest level the new `can_view` allows (`result` for `info`, `none` for `none`) instead of always clearing it

## [v2.68.2](https://github.com/France-ioi/AlgoreaBackend/compare/v2.68.1...v2.68.2) - 2026-12-01

- fix `POST /auth/token` so a login-module `invalid_grant` returns 404 and deletes the session, instead of 500

## [v2.68.1](https://github.com/France-ioi/AlgoreaBackend/compare/v2.68.0...v2.68.1) - 2026-11-23

- `POST /auth/user` accepts an optional `default_language` parameter, used as the language of a newly created user when the login module returns none (existing users are never updated)

## [v2.68.0](https://github.com/France-ioi/AlgoreaBackend/compare/v2.67.0...v2.68.0) - 2026-11-21

- new service: `PUT /current-user/profile` lets a signed-in user update their own profile through the login module (disabled by default, enabled with `auth.profileUpdateEnabled`)

## [v2.67.0](https://github.com/France-ioi/AlgoreaBackend/compare/v2.66.0...v2.67.0) - 2026-11-17

- extend `GET /groups/is-code-valid` so a valid code (including `already_member`) returns `group` with `id`, `root_activity_id`, and `root_skill_id`; `already_member` is now `valid: true` with `reason: already_member`
- add `POST /auth/user` to create a temporary user via the login façade and start a session (`login`, `expires_in`, optional session cookie)

## [v2.66.0](https://github.com/France-ioi/AlgoreaBackend/compare/v2.65.0...v2.66.0) - 2026-11-16

- allow observers who may watch a user's answers to get a read-only task token for that user's started attempt via `POST /items/{item_id}/participant/{participant_id}/attempts/{attempt_id}/generate-task-token`

## [v2.65.0](https://github.com/France-ioi/AlgoreaBackend/compare/v2.64.0...v2.65.0) - 2026-11-13

- drop unused `users` columns; `GET /current-user/dump` and `GET /current-user/full-dump` no longer emit those keys

## [v2.64.0](https://github.com/France-ioi/AlgoreaBackend/compare/v2.63.1...v2.64.0) - 2026-11-12

- add optional `attempt_id` filter on `GET /items/{item_id}/log` (tasks only; rejected for chapters/skills)

## [v2.63.1](https://github.com/France-ioi/AlgoreaBackend/compare/v2.63.0...v2.63.1) - 2026-11-12

- bump Go toolchain to 1.26.11 to address GO-2026-6859

## [v2.63.0](https://github.com/France-ioi/AlgoreaBackend/compare/v2.62.0...v2.63.0) - 2026-11-11

- extend `GET /current-user/managed-groups` with `root_activity_id`, `expected_start`, `organizer`, `code`, and `code_expires_at` on each row, plus optional `type` and `root_activity_id_among` filters

## [v2.62.0](https://github.com/France-ioi/AlgoreaBackend/compare/v2.61.0...v2.62.0) - 2026-11-05

- send `Cache-Control: no-store` on every API response (handlers may override)

## [v2.61.0](https://github.com/France-ioi/AlgoreaBackend/compare/v2.60.0...v2.61.0) - 2026-11-05

- add optional `attempt_order` on activity log rows (item, all-items, and thread) when the item allows multiple attempts; same ranking as breadcrumbs

## [v2.60.0](https://github.com/France-ioi/AlgoreaBackend/compare/v2.59.3...v2.60.0) - 2026-11-04

- slim `GET /current-user` to `group_id`, `login`, `profile`, `default_language`, and `temp_user` (flat personal/preference fields removed; use `profile`)
- drop retired flat `users` columns; login-module sync persists `profile`, `login`, `login_id`, `default_language`, and `badges` only
- keep `grade`, `free_text`, and `web_site` as always-null on user view / members / requests / descendants responses for older clients (`groups.grade` unchanged)

## [v2.59.3](https://github.com/France-ioi/AlgoreaBackend/compare/v2.59.2...v2.59.3) - 2026-11-03

- speed up participant-only `GET /items/{ids}/log` by ignoring the answers `created_at` index when the matching set is not large; the watched-group path is unchanged

## [v2.59.2](https://github.com/France-ioi/AlgoreaBackend/compare/v2.59.1...v2.59.2) - 2026-11-03

- speed up participant-only `GET /items/{ids}/log` by filtering on participant and item equalities (or a join) instead of CTE `IN` scans; the watched-group path is unchanged

## [v2.59.1](https://github.com/France-ioi/AlgoreaBackend/compare/v2.59.0...v2.59.1) - 2026-11-03

- security: bump indirect modules `golang.org/x/net` (v0.62.0), `golang.org/x/sys` (v0.49.0), `golang.org/x/text` (v0.43.0); building now requires Go 1.26; chi v3→v5 still deferred (GO-2026-4316)

## [v2.59.0](https://github.com/France-ioi/AlgoreaBackend/compare/v2.58.4...v2.59.0) - 2026-10-08

- allow longer item descriptions (`items_strings.description` → MEDIUMTEXT) and cap them at 100000 characters on `POST /items` and `PUT /items/{item_id}/strings/{language_tag}`
- enforce max lengths on `POST /items` string fields: title/subtitle 200, `image_url` 2048 (aligned with string update)
- fix swagger doc of `POST /items/{ids}/start-result-path`: success status is 200, not 201

## [v2.58.4](https://github.com/France-ioi/AlgoreaBackend/compare/v2.58.3...v2.58.4) - 2026-10-01

- fix `requires_explicit_entry` in `GET /items/{ids}/children`, `GET /items/{ids}/parents`, and prerequisites/dependencies list responses: the field was always `false` because the column was never selected

## [v2.58.3](https://github.com/France-ioi/AlgoreaBackend/compare/v2.58.2...v2.58.3) - 2026-09-28

- fix `POST /items/{ids}/attempts`: on items requiring explicit entry, creating an attempt now requires 'content' access that does not come only from the item's participants group (access granted by `/items/{ids}/enter` is no longer enough), so extra attempts can no longer skip entry time limits

## [v2.58.2](https://github.com/France-ioi/AlgoreaBackend/compare/v2.58.1...v2.58.2) - 2026-09-24

- raise group progress-with-answers ZIP / group-results-token limits: replace the 100-users and 100-items caps with a single `users × items ≤ 100000` entry limit (async worker error code `too_many_entries`)

## [v2.58.1](https://github.com/France-ioi/AlgoreaBackend/compare/v2.58.0...v2.58.1) - 2026-09-22

- fix `handle-event`: read `request_id` from the event envelope and require it for `group_results_export_requested` so export workers keep the originating request id

## [v2.58.0](https://github.com/France-ioi/AlgoreaBackend/compare/v2.57.0...v2.58.0) - 2026-09-22

- new endpoint: `POST /groups/{group_id}/group-results-token` issues a 1-hour JWS group-results token (same auth/limits as the sync ZIP export) for the async export flow
- event schema version 1.5 adds `group_results_export_completed` (success or failure of an async group-results ZIP export)
- new CLI `handle-event`: read an EventBridge event from stdin and run the matching worker (`group_results_export_requested` builds the ZIP, uploads it, and emits the completion event)

## [v2.57.0](https://github.com/France-ioi/AlgoreaBackend/compare/v2.56.0...v2.57.0) - 2026-09-18

- change the default of `items.entry_min_admitted_members_ratio` from `None` to `All` for new items (API + column default); migration `2609171630` also sets every existing item to `All`
- security: bump indirect modules `golang.org/x/net` (v0.58.0), `golang.org/x/text` (v0.41.0), `golang.org/x/sys` (v0.47.0), `filippo.io/edwards25519` (v1.1.1); chi v3→v5 deferred (GO-2026-4316 / `RedirectSlashes` unused)

## [v2.56.0](https://github.com/France-ioi/AlgoreaBackend/compare/v2.55.1...v2.56.0) - 2026-09-17
- **breaking / action required**: `propagation.endpoint` / `ALGOREA_PROPAGATION__ENDPOINT` removed, replaced by `propagation.async` / `ALGOREA_PROPAGATION__ASYNC`. Leftover `endpoint` keys are ignored (no fail-closed), so deployments that relied on async HTTP scheduling MUST set `async: true` and `event.dispatcher: sqs` or propagation becomes synchronous inside API requests
- event schema version 1.4 adds `propagation_requested` (payload `{"types": [...]}`) for async propagation via the existing SQS → EventBridge path
- reduce the `propagation` CLI `propagation_command` lock wait from 600s to 0.5s; overlapping invocations that fail to acquire the lock exit 0 (benign skip). A later event re-triggers drain work; a residual lost-wakeup window remains if a writer commits after the holder’s last drain pass — run a periodic `propagation` safety net when using `async: true`

## [v2.55.1](https://github.com/France-ioi/AlgoreaBackend/compare/v2.55.0...v2.55.1) - 2026-09-14

- fix `attempt_order` in `GET /items/{ids}/breadcrumbs`: include the default/parent-attempt result when ranking among created attempts for the same item (was `1,1,2` instead of `1,2,3`); rank only started results, with `attempt_id` as a tie-breaker

## [v2.55.0](https://github.com/France-ioi/AlgoreaBackend/compare/v2.54.0...v2.55.0) - 2026-09-04

- add `attempt_id` to the success response of `POST /items/{ids}/enter` (stringified id of the attempt created for the participant)

## [v2.54.0](https://github.com/France-ioi/AlgoreaBackend/compare/v2.53.0...v2.54.0) - 2026-09-03

- add `server.maxSelectExecutionTime` (default off): cap wall-clock runtime of read-only SELECTs on API requests via MySQL `MAX_EXECUTION_TIME`; exceeded reads return HTTP 408; writes, transactions, and CLI commands remain uncapped
- drain `results_propagate` → `results_propagate_internal` under `READ COMMITTED` in id-bounded chunks (migration `2609021703` adds an `AUTO_INCREMENT` `id` PK; run only when `results_propagate` is empty — the `ALTER` blocks DML while rebuilding the table)
- fix OpenAPI spec for `GET /items/{item_id}/breadcrumbs`: rename `attempt_number` to `attempt_order` and correct its type to integer (matches actual response)

## [v2.53.0](https://github.com/France-ioi/AlgoreaBackend/compare/v2.52.1...v2.53.0) - 2026-09-02

- **breaking / action required**: `server.propagation_endpoint` and `server.disableResultsPropagation` moved to `propagation.endpoint` and `propagation.disableForResults`. There is no fallback: deployments setting `ALGOREA_SERVER__PROPAGATION_ENDPOINT` / `ALGOREA_SERVER__DISABLERESULTSPROPAGATION` MUST rename them to `ALGOREA_PROPAGATION__ENDPOINT` / `ALGOREA_PROPAGATION__DISABLEFORRESULTS` before upgrading, or commands that load the full app (`serve`, `propagation`, …) refuse to start; `db-migrate` / `db-restore` still run. Leaving the old env vars without this rename would otherwise make propagation silently become synchronous inside API requests
- add `--max-duration` to the `propagation` CLI: soft time budget so runs stop between committed chunks instead of being killed mid-transaction; leftover work stays queued for the next trigger
- add `propagation.logChunkCounters` (default true): attach `performance_schema` counter deltas to per-chunk propagation logs and dump `INNODB_TRX` on slow chunks (degrades quietly when unavailable)
- raise the `propagation` CLI logger to Debug so per-chunk duration/counter lines are visible (API server logging level unchanged)
- bound deadlock/lock-wait retries to a 30s wall-clock budget starting at the first retryable failure
- pin `innodb_lock_wait_timeout` via `database.sessionParams` re-applied after every connection reset
- discard pooled connections when session params cannot be re-applied after reset
- log lock-wait retries at warning level

## [v2.52.1](https://github.com/France-ioi/AlgoreaBackend/compare/v2.52.0...v2.52.1) - 2026-08-31

- add `include_description` to `GET /items/{item_id}/children` (presence-only): when set, each direct child visible at `content` level also returns `string.description` (user language preferred, else the item's default; JSON `null` when NULL); nested `children` from `show_level2_children` never include it

## [v2.52.0](https://github.com/France-ioi/AlgoreaBackend/compare/v2.51.2...v2.52.0) - 2026-08-31

- add `show_level2_children` to `GET /items/{item_id}/children` (presence-only): when set, each direct child with at least `content` view and a started result may include a nested `children` array of grandchildren (one level only; omitted when nesting does not apply)

## [v2.51.2](https://github.com/France-ioi/AlgoreaBackend/compare/v2.51.1...v2.51.2) - 2026-07-23

- fix slow response on `GET /groups/{group_id}/requests`: replace the correlated `MAX(at)` subquery with a group-scoped pre-aggregated join, and add index `group_id_member_id_action_at` on `group_membership_changes`

## [v2.51.1](https://github.com/France-ioi/AlgoreaBackend/compare/v2.51.0...v2.51.1) - 2026-07-16

- fix MySQL named locks colliding across schemas on the same server: lock names used by `WithNamedLock` are now namespaced by the connected schema (during a rolling deploy, old and new instances briefly use different lock names and will not mutually exclude; concurrent propagation in that window is considered tolerable)

## [v2.51.0](https://github.com/France-ioi/AlgoreaBackend/compare/v2.50.2...v2.51.0) - 2026-07-13

- new endpoint: `GET /items/{item_id}/owners` lists groups with `is_owner_generated` on the item; requires `can_edit` = 'all' on the item

## [v2.50.2](https://github.com/France-ioi/AlgoreaBackend/compare/v2.50.1...v2.50.2) - 2026-07-09

- fix `GET /groups/{group_id}/group-progress-with-answers-zip`: chapter items no longer include an empty `submissions/` directory in the exported ZIP (chapters are containers without submissions)

## [v2.50.1](https://github.com/France-ioi/AlgoreaBackend/compare/v2.50.0...v2.50.1) - 2026-07-09

- fix binary ZIP download for `GET /groups/{group_id}/group-progress-with-answers-zip` when the API runs behind AWS Lambda/ALB

## [v2.50.0](https://github.com/France-ioi/AlgoreaBackend/compare/v2.49.0...v2.50.0) - 2026-07-09

- new endpoint: `GET /groups/{group_id}/group-progress-with-answers-zip` exports group progress with submission answers as a ZIP file (`group_progress.csv` at the root, plus per-item directories with `data.json` and answer files); requires `parent_item_ids`, is limited to 100 users and 100 items in the visible subtree
- fix swagger docs for `GET /groups/{group_id}/requests`: correct query parameter name to `rejections_within_weeks` (was documented as `old_rejections_weeks`; the live parameter was already `rejections_within_weeks`)

## [v2.49.0](https://github.com/France-ioi/AlgoreaBackend/compare/v2.48.1...v2.49.0) - 2026-07-07

- allow `updatePermissions` (`PUT /groups/{source_group_id}/permissions/{group_id}/{item_id}`) to grant permissions on an item even when the target group has no content path to that item (previously rejected)
- new endpoint: `GET /groups/{group_id}/permissions/{item_id}/has-path` returns `{ "has_path": true/false }` indicating whether the group can reach the item from its content tree (visible parent, visible item, or root activity/skill of an ancestor)

## [v2.48.1](https://github.com/France-ioi/AlgoreaBackend/compare/v2.48.0...v2.48.1) - 2026-06-09

- fix slow response on `GET /groups/roots` introduced in v2.48.0 when computing `has_visible_children`: reuse the existing visibility query instead of running it twice

## [v2.48.0](https://github.com/France-ioi/AlgoreaBackend/compare/v2.47.0...v2.48.0) - 2026-06-08

- add `has_visible_children` to `groupRootsView` (`GET /groups/roots`): each root group now indicates whether it has at least one direct non-user child group visible to the current user
- add `has_visible_children` to `groupNavigationView` (`GET /groups/{group_id}/navigation`): each child group now includes the same boolean

## [v2.47.0](https://github.com/France-ioi/AlgoreaBackend/compare/v2.46.0...v2.47.0) - 2026-06-01

- add `display_settings` to `itemNavigationView` (`GET /items/{item_id}/navigation`): the root item and each visible child now include the same opaque JSON object as `itemView`
- add `display_settings` to `activitiesView` and `skillsView` (`GET /current-user/group-memberships/activities` and `/skills`): each root activity or skill now includes the same opaque JSON object as `itemView`

## [v2.46.0](https://github.com/France-ioi/AlgoreaBackend/compare/v2.45.0...v2.46.0) - 2026-05-27

- add `display_settings` to `itemChildrenView` (`GET /items/{item_id}/children`): each visible child now includes the same opaque JSON object as `itemView`; `itemParentsView`, `itemPrerequisitesView`, and `itemDependenciesView` still omit the field — re-fetch via `itemView` when needed
- docs: correct v2.44.0 CHANGELOG below — as shipped, `display_settings` was only on `itemView`, `itemCreate`, and `itemUpdate`; this release adds it to `itemChildrenView`

## [v2.45.0](https://github.com/France-ioi/AlgoreaBackend/compare/v2.44.0...v2.45.0) - 2026-05-25

- **breaking**: drop the seven legacy frontend-only fields from the items REST API. The fields `title_bar_visible`, `display_details_in_parent`, `full_screen`, `fixed_ranks`, `show_user_infos`, `children_layout`, and `prompt_to_join_group_by_code` are no longer returned by GET endpoints (`itemView`, `itemChildrenView`, `itemParentsView`, `itemPrerequisitesView`, `itemDependenciesView`) and no longer accepted on POST `/items` / PUT `/items/{item_id}`. Clients still sending them at top level now receive an HTTP 400 "unexpected field" error — frontends must use `display_settings` for `children_layout` and `prompt_to_join_group_by_code` and drop the others entirely. No DB migration; this completes phase 2 of the `display_settings` rollout (phase 1 was v2.44.0)

## [v2.44.0](https://github.com/France-ioi/AlgoreaBackend/compare/v2.43.0...v2.44.0) - 2026-05-23

- new `display_settings` JSON field on items GET/POST/PUT (`itemView`, `itemChildrenView`, `itemParentsView`, `itemPrerequisitesView`, `itemDependenciesView`, `itemCreate`, `itemUpdate`): opaque object for frontend UI settings (e.g. `children_layout`, `prompt_to_join_group_by_code`); always an object in responses, never `null`, defaults to `{}`
- items GET responses still expose the legacy display fields for wire compatibility during phase 1: `children_layout` and `prompt_to_join_group_by_code` are derived from `display_settings` (default `"List"` and `false` when absent); `title_bar_visible`, `display_details_in_parent`, `full_screen`, `show_user_infos`, and `fixed_ranks` always return their former defaults (`true`, `false`, `"default"`, `false`, `false`)
- items POST/PUT still accept the legacy display fields in the request body but silently ignore them on write — frontends must send `display_settings` to change UI settings
- **operator action (DB migration)**: adds `items.display_settings` and drops `repository_path`, `title_bar_visible`, `display_details_in_parent`, `full_screen`, `fixed_ranks`, `show_user_infos`, `children_layout`, and `prompt_to_join_group_by_code`; existing `children_layout` / `prompt_to_join_group_by_code` values are migrated into JSON

## [v2.43.0](https://github.com/France-ioi/AlgoreaBackend/compare/v2.42.0...v2.43.0) - 2026-05-07
- **breaking**: the `cookie_same_site` parameter of `auth/createAccessToken` and `auth/createTempUser` has been removed (it is now silently ignored). Newly issued session cookies are always set with `SameSite=Strict`; callers that relied on `SameSite=None` cookies must switch to same-site requests
- **breaking**: the default of the `cookie_secure` parameter of `auth/createAccessToken` and `auth/createTempUser` is now `1` (was `0`). Pass `cookie_secure=0` only for non-TLS local development (e.g. `http://localhost`)
- retry on `session_id` collision when creating a session in `auth/createAccessToken`, to avoid sporadic 500s on the rare random ID clash
- **operator action**: upgrade Go toolchain to 1.25 (was 1.21); the Docker base image is now `golang:1.25.9` and `go.mod` pins `toolchain go1.25.9`
- security: update `golang.org/x/oauth2` to `v0.36.0` (addresses CVE-2025-22868)

## [v2.42.0](https://github.com/France-ioi/AlgoreaBackend/compare/v2.41.1...v2.42.0) - 2026-04-30
- new `cors` config block with `allowedOrigins` and `allowCredentials` to control the CORS allow-list applied to every API response
- **breaking / action required**: previous releases hardcoded `AllowedOrigins: ["*"]` with `AllowCredentials: true`. The new default is fail-closed: every cross-origin request is denied until trusted origins are listed explicitly. Deployments MUST add a `cors` block to their config (see `conf/config.sample.yaml`) before upgrading or browser-based clients will stop working in production
- the application now refuses to start when `allowCredentials: true` is combined with an unset/empty `allowedOrigins` or with a list containing the bare `"*"` (canonical CSRF-via-CORS misconfiguration)

## [v2.41.1](https://github.com/France-ioi/AlgoreaBackend/compare/v2.41.0...v2.41.1) - 2026-04-30
- fix `start-result-path` to allow explicit-entry items when the resolved attempt already has a started result (prefer non-default attempt when breaking ties)

## [v2.41.0](https://github.com/France-ioi/AlgoreaBackend/compare/v2.40.0...v2.41.0) - 2026-04-28
- allow up to 15 item IDs (instead of 10) in item path parameters of `itemBreadcrumbs`, `start-result`, `start-result-path`, `enter`, and `create-attempt`
- fix `path-from-root` to accept explicit-entry items matched on a non-rooted attempt with a started result
- speed up `itemBreadcrumbs` queries on long item paths

## [v2.40.0](https://github.com/France-ioi/AlgoreaBackend/compare/v2.39.0...v2.40.0) - 2026-04-10
- new service: `generatePermissionsToken` to get a signed token with the user's permissions on an item

## [v2.39.0](https://github.com/France-ioi/AlgoreaBackend/compare/v2.38.0...v2.39.0) - 2026-03-06
- add `score_improved` field to the `grade_saved` event payload

## [v2.38.0](https://github.com/France-ioi/AlgoreaBackend/compare/v2.37.0...v2.38.0) - 2026-03-03
- allow `Base` group to be given as input to `path-from-root`

## [v2.37.0](https://github.com/France-ioi/AlgoreaBackend/compare/v2.36.3...v2.37.0) - 2026-02-27
- add "Hide" option for `children_layout` item property

## [v2.36.3](https://github.com/France-ioi/AlgoreaBackend/compare/v2.36.2...v2.36.3) - 2026-02-06
- new event dispatched: user_authenticated

## [v2.36.2](https://github.com/France-ioi/AlgoreaBackend/compare/v2.36.1...v2.36.2) - 2026-01-27
- add who has updated the thread in the thread-update bus event

## [v2.36.1](https://github.com/France-ioi/AlgoreaBackend/compare/v2.36.0...v2.36.1) - 2026-01-23
- fix: level-2 configurations were not parsed correctly from environment variables

## [v2.36.0](https://github.com/France-ioi/AlgoreaBackend/compare/v2.35.0...v2.36.0) - 2026-01-22
- new `event` package to dispatch event to external services
- support for "submission_created", "grade_saved", and "thread_status_changed" events

## [v2.35.0](https://github.com/France-ioi/AlgoreaBackend/compare/v2.34.0...v2.35.0) - 2026-01-19
- new service `generateIdentityToken` to get an identity token

## [v2.34.0](https://github.com/France-ioi/AlgoreaBackend/compare/v2.33.0...v2.34.0) - 2026-01-06
- new service: `permissionExplanationView`
- speed up permission propagation
- retry DB queries on lock wait timeout & deadlock errors outside transactions
- allow access to `itemActivityLogForThread` when `participant_id` is the user (or their team) or the user can watch answers on the item, even when there is no thread linked to the given `item_id`-`participant_id` pair
- fix SQL query analyzing issues
- introduce fixed DB connection methods

## [v2.33.0](https://github.com/France-ioi/AlgoreaBackend/compare/v2.32.2...v2.33.0) - 2025-11-24
- allow using `attemptsList` with `can_view=info` on the item

## [v2.32.2](https://github.com/France-ioi/AlgoreaBackend/compare/v2.32.1...v2.32.2) - 2025-11-17
- filter child attempts by `root_item_id` in `attemptsList`
- correct results linking in `itemChildrenView` & `itemNavigationView`

## [v2.32.1](https://github.com/France-ioi/AlgoreaBackend/compare/v2.32.0...v2.32.1) - 2025-11-13
- render `first_name` & `last_name` from `users.profile` as `null` (not "null") when they are nulls
- make `ThreadToken.Exp` numeric
- revert migration hacks

## [v2.32.0](https://github.com/France-ioi/AlgoreaBackend/compare/v2.31.0...v2.32.0) - 2025-11-12
- new service: item activity log for threads
- fix performance issues of `itemActivityLogForAllItems`

## [v2.31.0](https://github.com/France-ioi/AlgoreaBackend/compare/v2.30.9...v2.31.0) - 2025-10-30
- use names from `users.profile` everywhere + return profile in `userData`, `userViewByID`, and `userViewByLogin`
- use internal table `results_propagate_internal` instead of `results_propagate` in async results propagation
- remove `INSERT IGNORE` statements from the code
- fix the DB migration 2510231857

## [v2.30.9](https://github.com/France-ioi/AlgoreaBackend/compare/v2.30.8...v2.30.9) - 2025-10-29
- create a new db column `users.profile` and update it everywhere we get user profiles from the login module
- set `users.profile` of non-temp users by chunks
- do not propagate unmodified results in `saveGrade`

## [v2.30.8](https://github.com/France-ioi/AlgoreaBackend/compare/v2.30.7...v2.30.8) - 2025-10-24
- do not acquire exclusive lock for attempts in itemTaskTokenGenerate
- restore old behaviour of app actions logging in Cucumber tests
- enable more checks of the gocritic linter
- upgrade golangci-lint to v2.5.0

## [v2.30.7](https://github.com/France-ioi/AlgoreaBackend/compare/v2.30.6...v2.30.7) - 2025-09-19
- handle foreign key constraint failures even if the current DB user doesn't have table-level privileges for parent tables
- enable the `forcetypeassert` linter, fix/comment issues it found

## [v2.30.6](https://github.com/France-ioi/AlgoreaBackend/compare/v2.30.5...v2.30.6) - 2025-09-15
- make `*.child_group_type` NOT NULL, remove unnecessary JOINs of groups, ignore expired participants in `groupUpdate`

## [v2.30.5](https://github.com/France-ioi/AlgoreaBackend/compare/v2.30.4...v2.30.5) - 2025-09-12
- set groups `ancestors.child_group_type`

## [v2.30.4](https://github.com/France-ioi/AlgoreaBackend/compare/v2.30.3...v2.30.4) - 2025-09-12
- set `groups_ancestors.child_group_type` for new `groups_ancestors` rows

## [v2.30.3](https://github.com/France-ioi/AlgoreaBackend/compare/v2.30.2...v2.30.3) - 2025-09-11
- set groups_groups.child_group_type

## [v2.30.2](https://github.com/France-ioi/AlgoreaBackend/compare/v2.30.1...v2.30.2) - 2025-09-11
- introduce `groups_groups.child_group_type` & `groups_ancestors.child_group_type`
- do not wipe out the list of applied migrations during test runs

## [v2.30.1](https://github.com/France-ioi/AlgoreaBackend/compare/v2.30.0...v2.30.1) - 2025-09-10
- `refreshToken`: put the lock before the most recent token is retrieved
- migrate the db migration system to `Goose`

## [v2.30.0](https://github.com/France-ioi/AlgoreaBackend/compare/v2.29.1...v2.30.0) - 2025-09-03
- add flags related to pending requests/invitations of the current user in `groupGet`
- rework locking in `refreshAccessToken`
- remove IGNORE flag from INSERTs inside DB triggers
- `membershipsView`: show required approvals and allow filtering out memberships not requiring access to personal info + fix sorting

## [v2.29.1](https://github.com/France-ioi/AlgoreaBackend/compare/v2.29.0...v2.29.1) - 2025-08-27
- partially synchronous propagation in `itemCreate`
- pass context when calling db methods in `testhelpers.InsertBatch()` and `testhelpers.emptyDB()`
- remove the hack disabling `after_insert_groups_groups` trigger when `parent_group_id=4`
- add support for `results_propagate.state="propagating"` in triggers and code

## [v2.29.0](https://github.com/France-ioi/AlgoreaBackend/compare/v2.28.3...v2.29.0) - 2025-08-20
- new service: `itemStringDelete`
- suppress output in tests of `./app/`, mock the DB in unit-tests of `./app/`, skip integration tests and testhelpers on building `prod/unit`, fix `TestLoadConfig_Concurrent`
- print related app logs of failed cucumber tests
- move initialization of the global random number generator with random bytes from `app.New()` into `init()` function of `app/rand` package
- (re)enable more linters

## [v2.28.3](https://github.com/France-ioi/AlgoreaBackend/compare/v2.28.2...v2.28.3) - 2025-07-08
- fix and rework marking permissions for recomputing in triggers of `items_items`
- optimize permissions marking in `after_update_items_items` even more
- validate tokens returned by the login module
- enable more linters
- upgrade `golangci-lint` to v1.64.7
- optimize permissions marking in `before_delete_items_items` even more

## [v2.28.2](https://github.com/France-ioi/AlgoreaBackend/compare/v2.28.1...v2.28.2) - 2025-06-27
- speed up `groupRootsView` even more
- make the `resultStart` service less locking
- return 404 and delete the session in `refreshAccessToken` when the login module does not recognize the refresh token
- never fall back to sync propagations
- do not call the propagation endpoint inside transactions
- restore more linters
- remove outdated commands
- refactor internals

## [v2.28.1](https://github.com/France-ioi/AlgoreaBackend/compare/v2.28.0...2.28.1) - 2025-06-12
- temporarily disable after_insert_groups_groups trigger when parent_group_id=4 (non-temp user group) in order to speed up the migration on large db (prod)

## [v2.28.0](https://github.com/France-ioi/AlgoreaBackend/compare/v2.27.2...2.28.0) - 2025-06-06
- add support for the NonTempUsers group in the code, add the nonTempUsers group config parameters, move non-temporary users into this group from AllUsers

## [v2.27.2](https://github.com/France-ioi/AlgoreaBackend/compare/v2.27.1...2.27.2) - 2025-06-06
- create non-temp user group in preparation for the next version

## [v2.27.1](https://github.com/France-ioi/AlgoreaBackend/compare/v2.27.0...2.27.1) - 2025-06-04
- lock the `groups_groups` row `FOR UPDATE` when checking if a user is already a member of a badge group in GroupStore.storeBadge
- rework `itemPathFromRootFind` & `itemBreadcrumbsFromRootsGet`: prefer paths having attempts for final items + require items visibility correctly
- try to speed up the main SQL query of groupsRootView
- restore 'prealloc' linter, partially restore disabled linters + do not expose unexpected errors to end-clients

## [v2.27.0](https://github.com/France-ioi/AlgoreaBackend/compare/v2.26.4...v2.27.0) - 2025-05-15
- add (`can_enter_from`, `can_enter_until`) intervals in `itemView`, fix calculation of `can_request_help` for teams there
- `saveGrade`: handle the situation when `idItemLocal` of `score_token` is not given or is not a numeric string
- rework row locking in `groupManagerDelete`
- make the `can_manage` field in the output of `groupManagersView` null when a manager is not direct manager of the group
- fix the message about propagation in `db-recompute` command
- optimize the SQL query generated by `ItemStore.GetAncestorsRequestHelpPropagatedQuery()`
- get rid of the `N+1` selects problem in `permissionsView`
- `saveGrade`: fix the error message when `score_token` is given for a platform not having a public key + improve input checks

## [v2.26.4](https://github.com/France-ioi/AlgoreaBackend/compare/v2.26.3...v2.26.4) - 2025-04-30
- make `resultStartPath` and `itemCreate` less locking
- fix the result type of itemGetAdditionalTime in swagger docs
- fix dbdoc-gen on CircleCI

## [v2.26.3](https://github.com/France-ioi/AlgoreaBackend/compare/v2.26.2...v2.26.3) - 2025-03-27
- try closing the DB connection after AWS Lambda gets SIGTERM

## [v2.26.2](https://github.com/France-ioi/AlgoreaBackend/compare/v2.26.1...v2.26.2) - 2025-03-25
- use innodb_ft_user_stopword_table instead of innodb_ft_server_stopword_table for fulltext migration

## [v2.26.1](https://github.com/France-ioi/AlgoreaBackend/compare/v2.26.0...v2.26.1) - 2025-03-24
- fix fulltext search

## [v2.26.0](https://github.com/France-ioi/AlgoreaBackend/compare/v2.25.1...v2.26.0) - 2025-03-19
- upgrade MySQL to 8.0.34
- get rid of the term "contest" except for the mentioning of "contest participants groups"
- upgrade akrylysov/algnhsa to v1.1.0

## [v2.25.1](https://github.com/France-ioi/AlgoreaBackend/compare/v2.25.0...v2.25.1) - 2025-03-13
- convert all the db tables into the utf8mb4 charset and use it for MySQL connections
- set deleteWithTrapsBatchSize to 30 instead of 1000 (should decrease locking time during temp user deletion)
- ensure transactions in auth.CreateNewTempSession() and auth.RefreshTempUserSession()

## [v2.25.0](https://github.com/France-ioi/AlgoreaBackend/compare/v2.24.8...v2.25.0) - 2025-03-11
- implement a service for getting additional time of a group on a contest
- remove special characters from search strings in database.DB.WhereSearchStringMatches()
- docker improvements
- do not analyze tables or recompute db caches in db-migrate command + always close the DB connection in commands
- add a test checking that connection resetting restores the default value of FOREIGN_KEY_CHECKS setting
- rework app.Server.Start() to return errors instead of exiting the app + change the server's port in tests

## [v2.24.8](https://github.com/France-ioi/AlgoreaBackend/compare/v2.24.7...v2.24.8) - 2025-02-10
- acquire shared row locks instead of exclusive row locks in DB queries causing request timeouts in production
- add a comment for logRawSQLQueries in config sample files

## [v2.24.7](https://github.com/France-ioi/AlgoreaBackend/compare/v2.24.6...v2.24.7) - 2025-01-29
- fix MySQL triggers related to sync propagations

## [v2.24.6](https://github.com/France-ioi/AlgoreaBackend/compare/v2.24.5...v2.24.6) - 2025-01-24
- prevent mutual blocking of concurrent sync propagations

## [v2.24.5](https://github.com/France-ioi/AlgoreaBackend/compare/v2.24.4...v2.24.5) - 2025-01-23
- fix retrying on duplicate key errors, log such errors using INFO log level

## [v2.24.4](https://github.com/France-ioi/AlgoreaBackend/compare/v2.24.3...v2.24.4) - 2025-01-17
- bugfix: select the newly created/updated result FOR UPDATE in resultStart
- require the current user be able to view content of the item in order to modify threads in threadUpdate

## [v2.24.3](https://github.com/France-ioi/AlgoreaBackend/compare/v2.24.2...v2.24.3) - 2025-01-09
- adapt threads-related services to the recent forum permission rules change + fix some bugs related to permissions checking there
- handle DB errors during token unmarshalling correctly in `itemGetHintToken` & `saveGrade`
- print readable values of expected JSON rows in TheResponseAtShouldBe() when lengths do not match
- fix a mistake in a cucumber step name

## [v2.24.2](https://github.com/France-ioi/AlgoreaBackend/compare/v2.24.1...v2.24.2) - 2024-12-17
- add `user_id` into "request complete" logs

## [v2.24.1](https://github.com/France-ioi/AlgoreaBackend/compare/v2.24.0...v2.24.1) - 2024-12-13
- fix: render `item_id` of `unlocked_items` in `saveGrade` as string

## [v2.24.0](https://github.com/France-ioi/AlgoreaBackend/compare/v2.23.7...v2.24.0) - 2024-12-13
- return unlocked items in `saveGrade` + other fixes (major change to the propagation process)
- mark the title as nullable in swagger docs of `itemBreadcrumbsGet`
- eliminate data races when reading/setting hooks related to forceful retrying of transactions (used only in tests)
- make `Test_Deadline` stable

## [v2.23.7](https://github.com/France-ioi/AlgoreaBackend/compare/v2.23.6...v2.23.7) - 2024-11-27
- log retryable DB errors (deadlocks and lock wait timeouts) as INFO, rework logging, introduce console log formatter, add req_id into every log entry implicitly

## [v2.23.6](https://github.com/France-ioi/AlgoreaBackend/compare/v2.23.5...v2.23.6) - 2024-11-20
- make tests of app/logging cacheable
- use the latest version of Gorm from jinzhu/gorm instead of a patched version from France-ioi/gorm
- add even more output suppressing in tests
- bug fix: mark results of a parent item as 'to_be_recomputed' on items_items insertion
- fix itemAnswerGetResponse used by swagger docs of currentAnswerGet, answerGet, bestAnswerGet
- bug fix: use different named locks for the propagation command and for the results propagation

## [v2.23.5](https://github.com/France-ioi/AlgoreaBackend/compare/v2.23.4...v2.23.5) - 2024-11-18
- db wrappers: handle DB request timeouts
- log SQL queries everywhere
- analyze SQL statement
- rework named locking
- add 408 status code
- test-system improvements
- do not run groups ancestors propagation in currentUserDeletion & userBatchRemove services and delete-temp-users command
- schedule permissions propagations when needed in currentUserDeletion & userBatchRemove
- groupRemoveChild & groupDelete: mark permissions for propagation properly, run only needed propagations

## [v2.23.4](https://github.com/France-ioi/AlgoreaBackend/compare/v2.23.3...v2.23.4) - 2024-11-12
- make groups and items propagations faster
- fix/improve testing

## [v2.23.3](https://github.com/France-ioi/AlgoreaBackend/compare/v2.23.2...v2.23.3) - 2024-10-28
- make all the services compatible with transactions retrying
- optimize the groupChildrenView service
- fix/improve testing

## [v2.23.2](https://github.com/France-ioi/AlgoreaBackend/compare/v2.23.1...v2.23.2) - 2024-10-21
- rework groups propagation: get rid of the named lock, use more granular locking, speed up the propagation a bit

## [v2.23.1](https://github.com/France-ioi/AlgoreaBackend/compare/v2.23.0...v2.23.1) - 2024-10-17
- increase the timeout on item/group ancestor recomputation to prevent error 500 on the authentication service

## [v2.23.0](https://github.com/France-ioi/AlgoreaBackend/compare/v2.22.8...v2.23.0) - 2024-10-16
- speed up groupRootsView
- move ancestors recalculation back into initiating transactions + more granular locking during ancestors recalculation
- retry DB transactions on lock wait timeout errors (similarly to retrying on deadlocks)
- store the DB time instead of the server time in threads.latest_update_at and compare its value with the DB time instead of the server time as well
- do not close the response body in iSendrequestGeneric() as it is closed inside SendTestHTTPRequest()
- allow passing DB transaction options + pass the context for transactions #1186
- internal: introduce a new method database.DB.With(), rework database.DB.Union() & database.DB.UnionAll()
- internal: add missing call to testhelpers.SuppressOutputIfPasses() in integration tests
- rework time mocking in testhelpers

## [v2.22.8](https://github.com/France-ioi/AlgoreaBackend/compare/v2.22.7...v2.22.8) - 2024-10-01
- speed up the results propagation and make it less locking
- introduce a command recomputing all the results of chapters/skills

## [v2.22.7](https://github.com/France-ioi/AlgoreaBackend/compare/v2.22.6...v2.22.7) - 2024-09-25
- use even smaller iterations (200) for result propagation

## [v2.22.6](https://github.com/France-ioi/AlgoreaBackend/compare/v2.22.5...v2.22.6) - 2024-09-24
- use smaller iterations (1000) for result propagation
- rework processing of results_propagate_items table
- do not close the db connection explicitly in the propagation command

## [v2.22.5](https://github.com/France-ioi/AlgoreaBackend/compare/v2.22.4...v2.22.5) - 2024-09-19
- split the results propagation process into small atomic chunks

## [v2.22.4](https://github.com/France-ioi/AlgoreaBackend/compare/v2.22.3...v2.22.4) - 2024-09-16
- add a config to disable result propagation completely
- remove parameter to the propagation command to disable result propagation

## [v2.22.3](https://github.com/France-ioi/AlgoreaBackend/compare/v2.22.2...v2.22.3) - 2024-09-13
- add parameter to the propagation command to disable result propagation

## [v2.22.2](https://github.com/France-ioi/AlgoreaBackend/compare/v2.22.1...v2.22.2) - 2024-09-02
- add a delay parameter to delete-temp-users command

## [v2.22.1](https://github.com/France-ioi/AlgoreaBackend/compare/v2.22.0...v2.22.1) - 2024-08-26
- fix a bug: translation may be registered several times in a transaction, causing a crash

## [v2.22.0](https://github.com/France-ioi/AlgoreaBackend/compare/v2.21.4...v2.22.0) - 2024-08-21
- fix documentation generation, and the doc of several services:
  1. In responses of `invitationsView`, `inviting_user.first_name` & `inviting_user.last_name` become nullable (they should be as corresponding columns are nullable in the DB).
  2. In responses of `listThreads`, `participant.first_name` & `participant.last_name` are only shown if the current user has rights to view them (similarly to other services).
- change CORS to expose `Backend-Version` and `Date`, and hide `Link` headers
- return the modified result data (together with the linked attempt data) in the format of `attemptsList` response row on success in `resultStart`

## [v2.21.4](https://github.com/France-ioi/AlgoreaBackend/compare/v2.21.3...v2.21.4) - 2024-08-08
- speed up the `itemActivityLogForItem` service
- `itemActivityLogForItem`: fix `can_watch_answer` and how `can_watch_answer` is handled
- fix `generateProfileEditToken`, use loginIDs instead of group ids
- refactoring and internal improvements

## [v2.21.3](https://github.com/France-ioi/AlgoreaBackend/compare/v2.21.2...v2.21.3) - 2024-08-06
- fixing doc of `invitationsView` (after change from previous version)
- refactoring and internal improvements

## [v2.21.2](https://github.com/France-ioi/AlgoreaBackend/compare/v2.21.1...v2.21.2) - 2024-07-25
- update invitationsView doc as the invitation initiator may be null
- many refactoring and internal improvements

## [v2.21.1](https://github.com/France-ioi/AlgoreaBackend/compare/v2.21.0...v2.21.1) - 2024-07-23
- speed up the `invitationsView` service
- many refactoring and internal improvements

## [v2.21.0](https://github.com/France-ioi/AlgoreaBackend/compare/v2.20.1...v2.21.0) - 2024-07-09
- change of the `invitationsView` service API

## [v2.20.1](https://github.com/France-ioi/AlgoreaBackend/compare/v2.20.0...v2.20.1) - 2024-07-03
- use full-text indexes for item/group searches
- fix 'reinvite' after changing group approval

## [v2.20.0](https://github.com/France-ioi/AlgoreaBackend/compare/v2.19.0...v2.20.0) - 2024-06-14
- Service for getting a token for editing another user's profile
- userViewById: add whether we can view/edit his personnal info
- createAccessTokenToken: Limit number of session at 10 / users to avoid session spamming
- Delete expired token on session refresh
- Refactor existing and temp user session processes
- Internal: Add a stack trace in the logs when the binary crashes.
- Internal: Make sure the tests cannot be run on live database as it empties the database

## [v2.19.0](https://github.com/France-ioi/AlgoreaBackend/compare/v2.18.8...v2.19.0) - 2024-06-05
- allow not providing the access token when the task token is provided
- save grade service: use score/answer token as auth

## [v2.18.8](https://github.com/France-ioi/AlgoreaBackend/compare/v2.18.7...v2.18.8) - 2024-05-15
- make `startResultPath` and `startResult` use the async propagation
- bug fix: possible deadlock in propagation

## [v2.18.7](https://github.com/France-ioi/AlgoreaBackend/compare/v2.18.6...v2.18.7) - 2024-05-14
- speed up the "get-result-path" service

## [v2.18.6](https://github.com/France-ioi/AlgoreaBackend/compare/v2.18.5...v2.18.6) - 2024-05-13
- speed up the "list root activities" service

## [v2.18.5](https://github.com/France-ioi/AlgoreaBackend/compare/v2.18.4...v2.18.5) - 2024-05-09
- speed up item children edition

## [v2.18.4](https://github.com/France-ioi/AlgoreaBackend/compare/v2.18.3...v2.18.4) - 2024-05-08
- speed up permission propagation
- step-by-step propagation for propagations related to item ancestors and group ancestors

## [v2.18.3](https://github.com/France-ioi/AlgoreaBackend/compare/v2.18.2...v2.18.3) - 2024-04-26
- improve performance for auth
- add more logs to track db timings

## [v2.18.2](https://github.com/France-ioi/AlgoreaBackend/compare/v2.18.1...v2.18.2) - 2024-04-23
- improve performance for the start-result-path service

## [v2.18.1](https://github.com/France-ioi/AlgoreaBackend/compare/v2.18.0...v2.18.1) - 2024-04-22
- improve performance of the update item children service

## [v2.18.0](https://github.com/France-ioi/AlgoreaBackend/compare/v2.17.0...v2.18.0) - 2024-04-21
- fix nil pointer dereference when the schedule propagation endpoint call returns an error
- permission propagation is now split into smaller pieces to avoid timeouting
- all propagations are now scheduled so that they are run after the current transaction

## [v2.17.0](https://github.com/France-ioi/AlgoreaBackend/compare/v2.16.0...v2.17.0) - 2024-04-04
- update group service: handle change in approval policies

## [v2.16.0](https://github.com/France-ioi/AlgoreaBackend/compare/v2.15.0...v2.16.0) - 2024-03-14
- authMiddleware: explicitely disallow access if the token > max token size
- Get group service: add required approval info

## [v2.15.0](https://github.com/France-ioi/AlgoreaBackend/compare/v2.14.2...v2.15.0) - 2024-03-12
- itemActivityLogForItem & itemActivityLogForAllItems: add can_watch_item_answer in response: whether the current user can watch the answer
- add "isEmpty" info to group member services
- update sessions database schema & parallel session logout (internal changes, no change to API yet)
- internal improvements

## [v2.14.2](https://github.com/France-ioi/AlgoreaBackend/compare/v2.14.1...v2.14.2) - 2023-12-18
- make the request returning progresses of a group or user faster

## [v2.14.1](https://github.com/France-ioi/AlgoreaBackend/compare/v2.14.0...v2.14.1) - 2023-10-18
- fix a bug in the item children service related with skills

## [v2.14.0](https://github.com/France-ioi/AlgoreaBackend/compare/v1.13.2...v2.14.0) - 2023-10-04
- jump from v1.x.y to v2.x.y to match how we usually name this backend
- allow asynchronous permisssion and result propagation by calling an external endpoint
- fix: `getItem` service should return `can_request_help = true` in its permissions when the user is an owner

## [v1.13.2](https://github.com/France-ioi/AlgoreaBackend/compare/v1.13.1...v1.13.2) - 2023-09-25
- allow item owners to request help to any visible group
- rename attribute name related with the request help permission in the `getItem` service

## [v1.13.1](https://github.com/France-ioi/AlgoreaBackend/compare/v1.13.0...v1.13.1) - 2023-09-19
- small fixes, mainly to the doc, related with the thread services

## [v1.13.0](https://github.com/France-ioi/AlgoreaBackend/compare/v1.12.0...v1.13.0) - 2023-09-18
- add `can_request_help` information into the `getItem` service

## [v1.12.0](https://github.com/France-ioi/AlgoreaBackend/compare/v1.11.0...v1.12.0) - 2023-09-14
- fix services where ids were returned as numbers (instead of string)
- fix duplication in the thread listing service
- viewGrantedPermission: improve can_request_help_to support
- updatePermissions: allow non-visible can_request_help_to value if unchanged
- fix doc in general and for a few services

## [v1.11.0](https://github.com/France-ioi/AlgoreaBackend/compare/v1.10.0...v1.11.0) - 2023-09-07
- implement request-help permission propagation
- improve / fix the services to look for the path to some content, add info whether the path has been already been visited
- fix doc

## [v1.10.0](https://github.com/France-ioi/AlgoreaBackend/compare/v1.9.3...v1.10.0) - 2023-07-17
- get permission service: add `can_request_help_to` in granted permissions
- updatePermissions: allow updating `can_request_help_to`
- improve doc

## [v1.9.3](https://github.com/France-ioi/AlgoreaBackend/compare/v1.9.2...v1.9.3) - 2023-07-13
- add parameter to the token refresh service to allow to create or not a temp user on refresh failure

## [v1.9.2](https://github.com/France-ioi/AlgoreaBackend/compare/v1.9.1...v1.9.2) - 2023-07-12
- disable dynamic linking librairies in order to fix a deployment issue

## [v1.9.1](https://github.com/France-ioi/AlgoreaBackend/compare/v1.9.0...v1.9.1) - 2023-07-12
- minor fixes

## [v1.9.0](https://github.com/France-ioi/AlgoreaBackend/compare/v1.8.1...v1.9.0) - 2023-07-07

- forum: new thread listing service
- get-item service returns `description` for users with `can_view=info` perm level
- get best answer: distinguish "no answer" error from the access right errors
- get participant progress: do not return children if parents do not have results
- fix bug (crash) when setting a `root_skill_id` to `null` for a group
- add token to the get thread service
- hint request service: do not allow unsigned requests
- item navigation service: only return skills as children of skills
- inject backend version in responses
- get participant progress: add a `started_at` attribute
- access token create: create a temp user when no code provided and user is not authenticated (prevent 401 and so warning in browsers)
- path from root item: fix some bugs
- get best answer: return a success response when there is no answer (to prevent warning in browsers)
- get granted permissions: add `can_request_help_to` permission
- many code and test improvements
- upgrade to Go 1.20

## [v1.8.1](https://github.com/France-ioi/AlgoreaBackend/compare/v1.8.0...v1.8.1) - 2023-03-23

- fix swagger doc
- fix migrations

## [v1.8.0](https://github.com/France-ioi/AlgoreaBackend/compare/v1.7.0...v1.8.0) - 2023-03-23

- new service: all item breadcrumbs from a `text_id`
- forum: get thread service
- forum: update thread service
- adapt SQL for MySQL 8.0.26 support
- many internal improvements

## [v1.7.0](https://github.com/France-ioi/AlgoreaBackend/compare/v1.6.0...v1.7.0) - 2023-02-22

- new service: get a task token for observation
- make `items.text_id` unique
- new permission "can_request_help_to" (for forum)

## [v1.6.0](https://github.com/France-ioi/AlgoreaBackend/compare/v1.5.0...v1.6.0) - 2023-02-01

- new service: get best answer

## [v1.5.0](https://github.com/France-ioi/AlgoreaBackend/compare/v1.4.0...v1.5.0) - 2023-01-19

- provide 'login' in task token
- add item type in granted permissions view
- add item type in itemBreadcrumbsFromRootsGet
- fix root group service that returned users
- limit item image url to 2048 char
- add type of invisible items in itemChildrenView
- merge item type 'Course' into 'Task'

## [v1.4.0](https://github.com/France-ioi/AlgoreaBackend/compare/v1.3.0...v1.4.0) - 2022-12-09

- fix spec of updatePermissions
- add image_url to get-children service (and other services using the same signature)
- new attribute 'children_layout' for items, update get-item-by-id, create-item and update-item services

## [v1.3.0](https://github.com/France-ioi/AlgoreaBackend/compare/v1.2.0...v1.3.0) - 2022-09-14

- new service: groupParentsView
- implement 'badges' parsing in the user profile
- fix: allow giving permissions to a root activity/skill

## [v1.2.0](https://github.com/France-ioi/AlgoreaBackend/compare/v1.1.0...v1.2.0) - 2022-04-26

- list root content of managed groups in root content services

## [v1.1.0](https://github.com/France-ioi/AlgoreaBackend/compare/v1.0.0...v1.1.0) - 2022-03-29

- fix how bValidated is "computed" in task tokens

## v1.0.0 - 2022-02-15

- initial release, all previous changes can be retrieved through Git history
