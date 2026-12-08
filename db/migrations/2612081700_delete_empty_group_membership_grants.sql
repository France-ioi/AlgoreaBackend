-- +goose Up
-- Same condition as database.GroupMembershipGrantIsEmptySQL.
-- can_enter_until is ignored: a never-enterable grant gives nothing, and can_enter_until can only be lowered.
DELETE FROM `permissions_granted`
WHERE `origin` = 'group_membership'
  AND `can_view` = 'none'
  AND `can_grant_view` = 'none'
  AND `can_watch` = 'none'
  AND `can_edit` = 'none'
  AND `is_owner` = 0
  AND `can_make_session_official` = 0
  AND `can_request_help_to` IS NULL
  AND `can_enter_from` > '9999-01-01';

-- +goose Down
-- Deleted empty grants carry no information worth restoring.
SELECT 1;
