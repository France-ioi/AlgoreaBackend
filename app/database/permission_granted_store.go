package database

import (
	"github.com/jinzhu/gorm"

	"github.com/France-ioi/AlgoreaBackend/v2/golang"
)

// PermissionGrantedStore implements database operations on `permissions_granted`.
type PermissionGrantedStore struct {
	*DataStore
}

// GroupMembershipGrantIsEmptySQL matches a group_membership grant that gives nothing.
// can_enter_until is ignored: can_enter_from after 9999-01-01 means the group can never enter,
// and that cutoff sits far below the column default (9999-12-31 23:59:59) so a time-zone shift cannot cross it.
// db/migrations/2612081700_delete_empty_group_membership_grants.sql repeats this condition.
const GroupMembershipGrantIsEmptySQL = `origin = 'group_membership' AND can_view = 'none' AND can_grant_view = 'none' AND ` +
	`can_watch = 'none' AND can_edit = 'none' AND is_owner = 0 AND can_make_session_official = 0 AND ` +
	`can_request_help_to IS NULL AND can_enter_from > '9999-01-01'`

// DeleteEmptyGroupMembershipGrant deletes the group_membership grant for the given key when it gives nothing.
// Returns whether a row was deleted. The delete trigger queues permission propagation for the group/item pair.
func (s *PermissionGrantedStore) DeleteEmptyGroupMembershipGrant(groupID, itemID, sourceGroupID int64) bool {
	result := s.Where("group_id = ?", groupID).
		Where("item_id = ?", itemID).
		Where("source_group_id = ?", sourceGroupID).
		Where(GroupMembershipGrantIsEmptySQL).
		Delete()
	mustNotBeError(result.Error())
	return result.RowsAffected() > 0
}

// PermissionIndexByKindAndName returns the index of the given permission in the enum.
func (s *PermissionGrantedStore) PermissionIndexByKindAndName(kind, name string) int {
	getterFunc := func() int { return requireDBEnumIndexByName("permissions_granted.can_"+kind, name) }
	return getFromEnumUnderLock(s.DB, getterFunc)
}

// PermissionIsAtLeastSQLExpr returns a gorm.SqlExpr for filtering by `can_*_generated_value` >= indexOf(`permissionName`)
// depending on the given permission kind.
func (s *PermissionGrantedStore) PermissionIsAtLeastSQLExpr(permissionKind, permissionName string) *gorm.SqlExpr {
	return gorm.Expr("IFNULL("+permissionColumnByKind(permissionKind)+", 1) >= ?",
		s.PermissionIndexByKindAndName(permissionKind, permissionName))
}

// ViewIndexByName returns the index of the given view kind in the 'can_view' enum.
func (s *PermissionGrantedStore) ViewIndexByName(name string) int {
	return s.PermissionIndexByKindAndName("view", name)
}

// PermissionNameByKindAndIndex returns the permission name of the given kind with the given index from the enum.
func (s *PermissionGrantedStore) PermissionNameByKindAndIndex(kind string, index int) string {
	getterFunc := func() string { return requireDBEnumNameByIndex("permissions_granted.can_"+kind, index) }
	return getFromEnumUnderLock(s.DB, getterFunc)
}

// ViewNameByIndex returns the view permission name with the given index from the 'can_view' enum.
func (s *PermissionGrantedStore) ViewNameByIndex(index int) string {
	return s.PermissionNameByKindAndIndex("view", index)
}

// GrantViewIndexByName returns the index of the given "grant view" permission name in the 'can_grant_view' enum.
func (s *PermissionGrantedStore) GrantViewIndexByName(name string) int {
	return s.PermissionIndexByKindAndName("grant_view", name)
}

// GrantViewNameByIndex returns the 'grant view' permission name with the given index from 'can_grant_view' enum.
func (s *PermissionGrantedStore) GrantViewNameByIndex(index int) string {
	return s.PermissionNameByKindAndIndex("grant_view", index)
}

// WatchIndexByName returns the index of the given "watch" permission name in the 'can_watch' enum.
func (s *PermissionGrantedStore) WatchIndexByName(name string) int {
	return s.PermissionIndexByKindAndName("watch", name)
}

// WatchNameByIndex returns the 'watch' permission name with the given index from 'can_watch' enum.
func (s *PermissionGrantedStore) WatchNameByIndex(index int) string {
	return s.PermissionNameByKindAndIndex("watch", index)
}

// EditIndexByName returns the index of the given "edit" permission name in the 'can_edit' enum.
func (s *PermissionGrantedStore) EditIndexByName(name string) int {
	return s.PermissionIndexByKindAndName("edit", name)
}

// EditNameByIndex returns the 'edit' permission name with the given index from 'can_edit' enum.
func (s *PermissionGrantedStore) EditNameByIndex(index int) string {
	return s.PermissionNameByKindAndIndex("edit", index)
}

func (s *PermissionGrantedStore) permissionsPropagateTableName() string {
	return golang.IfElse(s.arePropagationsSync(), "permissions_propagate_sync_conn", "permissions_propagate")
}
