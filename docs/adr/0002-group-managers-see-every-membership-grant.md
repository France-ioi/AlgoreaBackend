# Group managers see every membership grant, including on items they cannot view

The source-group set below is superseded by [ADR 0003](0003-ancestor-source-groups-without-grant-group-access.md). Item visibility and the refusal of a can-edit flag still stand.

`GET /groups/{group_id}/granted_permissions` used to drop any item the manager could not grant on (`can_grant_view` at least `enter`, or `can_watch = answer_with_grant`, or `can_edit = all_with_grant`). The list then could not show what the group had been given. It now returns every non-empty `group_membership` grant for the same source and target groups as before. Permission values, item id, and item type are always present. Title, language tag, and `requires_explicit_entry` are present only when the manager's aggregated `can_view_generated` on the item is at least `info`, the same rule as item children. Rows stay ordered by the real title so paging has one order.

A manager of the source group can always lower a grant, with no grant right on the item. A flag for "can update this row" was rejected because it would not separate rows they can change from rows they cannot.

## Consequences

The manager learns the item id, the type, and the exact grant on items they cannot open. Sort order still follows titles that are absent from the response. Other permission views are unchanged: reading one grant's values still requires the right to view the generated permissions for that group and item.
