# Empty grants are deleted

`PUT /groups/{source_group_id}/permissions/{group_id}/{item_id}` always upserted the `group_membership` row, so a manager lowering everything to the minimum left an empty grant behind. A manager had no way to remove a grant. After saving, the service now deletes the row when it is an empty grant, even when the request changed nothing. A migration deletes the existing empty `group_membership` grants; its rollback is a no-op.

An empty grant has every level at `none`, `is_owner` and `can_make_session_official` false, `can_request_help_to` NULL, and `can_enter_from > '9999-01-01'`. That last condition means the group can never enter, so `can_enter_until` is ignored. The cutoff sits far below the `9999-12-31 23:59:59` default so time-zone shifts cannot cross it. The condition is defined once on the permissions-granted store and shared by the service and `GET /groups/{group_id}/granted_permissions`. The migration repeats it in SQL.

## Considered options

- Keep empty rows and hide them in reads. Rejected: every reader must remember the filter, and the listing's filter had already drifted (it ignored `can_request_help_to`).
- Add a `DELETE` endpoint. Rejected: an empty grant already means "no grant", so the update endpoint can remove it without a new contract.
- Require every column to equal its default. Rejected: `can_enter_until` can only be lowered, so a never-enterable grant could stay non-empty forever.

## Consequences

Only `group_membership` grants written by this service are affected. Rows from `item_unlocking`, `self`, and `other` are unchanged. The response stays `200 "updated"`. The row's `latest_update_at` is lost on deletion; nothing reads it for these rows. The delete trigger queues permission propagation; results propagation is not needed, since removing a grant never makes an item visible. The granted-permissions listing now shows grants whose only content is `can_request_help_to`, and hides grants whose only content is `can_enter_until`.
