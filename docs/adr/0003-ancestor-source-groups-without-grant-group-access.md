# Ancestor source groups are listed without grant group access

`GET /groups/{group_id}/granted_permissions` listed a membership grant only when its source group was `{group_id}` or an ancestor the caller holds grant group access on. A manager then could not see a grant an ancestor source group had given, including one that applies to the group they manage. The view now also returns those ancestor source groups, for both values of `descendants`. Each row's `source_group` includes `current_user_can_grant_group_access`, always, true when the caller holds grant group access on that source group directly or through an ancestor of it.

That boolean is a fact about the source group. It stays true when the caller can only lower the grant. A flag for whether the row can be edited stays rejected (ADR 0002).

## Considered options

- Keep the old source-group set. The manager still cannot see the ancestor grant.
- List the extra rows with no flag. The list no longer shows which source groups the caller can grant as.
- Add a can-edit or can-raise flag. Rejected: grant group access does not mean the caller can raise the grant.

## Consequences

This replaces ADR 0002's frozen source-group set only. The caller must still hold grant group access on `{group_id}`. `User`-type source groups stay excluded. Empty grants stay excluded. Only `group_membership` grants are listed. Item visibility, sort order, and paging are unchanged. The group access tab is unchanged.
