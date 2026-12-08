package groups

import (
	"net/http"

	"github.com/go-chi/render"

	"github.com/France-ioi/AlgoreaBackend/v2/app/database"
	"github.com/France-ioi/AlgoreaBackend/v2/app/service"
	"github.com/France-ioi/AlgoreaBackend/v2/app/structures"
)

type grantedPermissionsViewResultRowGroup struct {
	// required: true
	ID int64 `json:"id,string"`
	// required: true
	Name string `json:"name"`
}

type grantedPermissionsViewResultSourceGroup struct {
	// required: true
	ID int64 `json:"id,string"`
	// required: true
	Name string `json:"name"`
	// True when the current user holds `can_grant_group_access` on the source group (directly or through an ancestor of it)
	// required: true
	CurrentUserCanGrantGroupAccess bool `json:"current_user_can_grant_group_access"`
}

type grantedPermissionsViewResultPermissions struct {
	structures.ItemPermissions

	// required: true
	CanMakeSessionOfficial bool `json:"can_make_session_official"`
	// required: true
	CanEnterFrom database.Time `json:"can_enter_from"`
	// required: true
	CanEnterUntil database.Time `json:"can_enter_until"`
	// required: true
	CanRequestHelpTo *int64 `json:"can_request_help_to,string"`
}

type grantedPermissionsViewResultItemString struct {
	// required: true
	Title *string `json:"title"`
	// required: true
	LanguageTag *string `json:"language_tag"`
}

type grantedPermissionsViewResultItem struct {
	// required: true
	ID int64 `json:"id,string"`
	// required: true
	// enum: Chapter,Task,Skill
	Type string `json:"type"`
	// Only present when the current user can view the item (`can_view_generated` >= 'info')
	RequiresExplicitEntry *bool `json:"requires_explicit_entry,omitempty"`
	// Only present when the current user can view the item (`can_view_generated` >= 'info')
	String *grantedPermissionsViewResultItemString `json:"string,omitempty"`
}

// swagger:model grantedPermissionsViewResultRow
type grantedPermissionsViewResultRow struct {
	// required: true
	SourceGroup grantedPermissionsViewResultSourceGroup `json:"source_group"`
	// required: true
	Group grantedPermissionsViewResultRowGroup `json:"group"`
	// required: true
	Item grantedPermissionsViewResultItem `json:"item"`
	// required: true
	Permissions grantedPermissionsViewResultPermissions `json:"permissions"`
}

type grantedPermissionsViewScannedRow struct {
	SourceGroup grantedPermissionsViewResultSourceGroup `gorm:"embedded;embedded_prefix:source_group__"`
	Group       grantedPermissionsViewResultRowGroup    `gorm:"embedded;embedded_prefix:group__"`
	Item        struct {
		ID                    int64
		Title                 *string
		Type                  string
		LanguageTag           *string
		RequiresExplicitEntry bool
		Visible               bool
	} `gorm:"embedded;embedded_prefix:item__"`
	Permissions grantedPermissionsViewResultPermissions `gorm:"embedded;embedded_prefix:permissions__"`
}

// swagger:operation GET /groups/{group_id}/granted_permissions groups grantedPermissionsView
//
//	---
//	summary: View granted permissions
//	description:
//		List all permissions granted to a group and its ancestors or to its descendants
//		(only `group_membership` grants that give something).
//		A grant gives something when a level is not `none`, the group is owner, it can make sessions official,
//		it has a help group, or it may enter (`can_enter_from` at or before `9999-01-01`).
//		A grant whose only content is a help group is listed. A grant whose only content is `can_enter_until` is not.
//		Permissions are listed whatever the current user's rights on the items are.
//
//
//		The item `id` and `type` are always returned. `requires_explicit_entry` and `string` (`title` and `language_tag`)
//		are returned only when the current user (aggregated over their ancestor groups) has `can_view_generated` >= 'info'
//		on the item. Otherwise they are omitted. `string.title` is null when the title of the item's string is null in the database
//		(the string is taken in the user's default language when it exists, otherwise in the item's default language),
//		`string.language_tag` is null when the item has no string at all.
//
//
//		`item.title` and `item.language_tag` have moved into `item.string`.
//
//
//		When `{descendants}` is 0, source groups of permissions are the ancestors of the `group_id` group (including the group itself),
//		whether or not the current user holds `can_grant_group_access` on them.
//
//		When `{descendants}` is 1, source groups of permissions are the ancestors of the `group_id` group (including the group itself),
//		whether or not the current user holds `can_grant_group_access` on them, or the descendants of the `group_id` group.
//
//
//		Each `source_group.current_user_can_grant_group_access` is true when the current user holds `can_grant_group_access`
//		on the source group, directly or through an ancestor of it. Clients must not assume that every returned source group
//		is one the current user can grant as.
//
//		* The current user must be a manager (with `can_grant_group_access` permission) of `{group_id}`.
//	parameters:
//		- name: group_id
//			in: path
//			required: true
//			type: integer
//			format: int64
//		- name: descendants
//			description: If equal to 1, the results are permissions granted to the group's descendants (not including the group itself),
//							 otherwise the results are permissions granted to the group's ancestors (including the group itself).
//			in: query
//			type: integer
//			enum: [0,1]
//			default: 0
//		- name: sort
//			in: query
//			default: [item.title,source_group.name,group.name]
//			type: array
//			items:
//				type: string
//				enum: [source_group.name,-source_group.name,group.name,-group.name,
//					 item.title,-item.title,source_group.id,-source_group.id,group.id,-group.id,item.id,-item.id]
//		- name: from.source_group.id
//			description: Start the page from permissions next to the permissions with `source_group_id`=`{from.source_group.id}`
//							 (`{from.item.id}` and `{from.group.id}` should be given too when `{from.source_group.id}` is given)
//			in: query
//			type: integer
//			format: int64
//		- name: from.group.id
//			description: Start the page from permissions next to the permissions with `group_id`=`{from.group.id}`
//							 (`{from.item.id}` and `{from.source_group.id}` should be given too when `{from.group.id}` is given)
//			in: query
//			type: integer
//			format: int64
//		- name: from.item.id
//			description: Start the page from permissions next to the permissions with `item_id`=`{from.item.id}`
//							 (`{from.group.id}` and `{from.source_group.id}` should be given too when `{from.item.id}` is given)
//			in: query
//			type: integer
//			format: int64
//		- name: limit
//			description: Display the first N permissions
//			in: query
//			type: integer
//			maximum: 1000
//			default: 500
//	responses:
//		"200":
//			description: OK. Granted permissions
//			schema:
//				type: array
//				items:
//					"$ref": "#/definitions/grantedPermissionsViewResultRow"
//		"400":
//			"$ref": "#/responses/badRequestResponse"
//		"401":
//			"$ref": "#/responses/unauthorizedResponse"
//		"403":
//			"$ref": "#/responses/forbiddenResponse"
//		"408":
//			"$ref": "#/responses/requestTimeoutResponse"
//		"500":
//			"$ref": "#/responses/internalErrorResponse"
func (srv *Service) getGrantedPermissions(responseWriter http.ResponseWriter, httpRequest *http.Request) error {
	groupID, err := service.ResolveURLQueryPathInt64Field(httpRequest, "group_id")
	if err != nil {
		return service.ErrInvalidRequest(err)
	}

	var forDescendants bool
	if len(httpRequest.URL.Query()["descendants"]) > 0 {
		forDescendants, err = service.ResolveURLQueryGetBoolField(httpRequest, "descendants")
		if err != nil {
			return service.ErrInvalidRequest(err)
		}
	}

	user := srv.GetUser(httpRequest)
	store := srv.GetStore(httpRequest)

	found, err := store.ActiveGroupAncestors().ManagedByUser(user).
		Where("groups_ancestors_active.child_group_id = ?", groupID).
		Where("groups_ancestors_active.child_group_type != 'User'").
		Where("can_grant_group_access").HasRows()
	service.MustNotBeError(err)
	if !found {
		return service.ErrAPIInsufficientAccessRights
	}

	// Used to be a subquery, but it failed with MySQL-8.0.26 due to obscure bugs introduced in this version.
	// It works when doing the query first and using the result in the second query.
	// See commit 5a25fbded8134c93c72dc853f72071943a1bd24c
	// Only ancestors of {group_id} are loaded: binding every group the user can grant on
	// exceeds MySQL's limit of 65535 placeholders per statement (Error 1390) for managers of large groups.
	var grantableAncestorIDs []int64
	service.MustNotBeError(store.ActiveGroupAncestors().ManagedByUser(user).
		Joins(`
			JOIN groups_ancestors_active AS target_group_ancestors
				ON target_group_ancestors.ancestor_group_id = groups_ancestors_active.child_group_id AND
					target_group_ancestors.child_group_id = ?`, groupID).
		Where("group_managers.can_grant_group_access").
		Pluck("DISTINCT groups_ancestors_active.child_group_id", &grantableAncestorIDs).Error())

	var sourceGroupsQuery, groupsQuery *database.DB
	if forDescendants {
		ancestorsAndDescendantsQuery := store.ActiveGroupAncestors().
			Select("ancestor_group_id AS id").
			Where("child_group_id = ?", groupID).
			Union(
				store.ActiveGroupAncestors().
					Select("child_group_id AS id").
					Where("ancestor_group_id = ?", groupID))

		// The caller holds grant group access on {group_id}, hence on all its descendants,
		// so descendant source groups need no extra filtering.
		sourceGroupsQuery = store.Groups().
			Joins(`
				LEFT JOIN groups_ancestors_active AS strict_descendancy
					ON strict_descendancy.ancestor_group_id = ? AND
						strict_descendancy.child_group_id = groups.id AND NOT strict_descendancy.is_self`, groupID).
			Where("groups.type != 'User'").
			Where("id IN ?", ancestorsAndDescendantsQuery.SubQuery()).
			Select(`
				groups.id, groups.name,
				groups.id IN (?) OR strict_descendancy.child_group_id IS NOT NULL AS current_user_can_grant_group_access`,
				grantableAncestorIDs)

		groupsQuery = store.Groups().
			Joins("JOIN groups_ancestors_active ON groups_ancestors_active.child_group_id = groups.id").
			Where("ancestor_group_id = ?", groupID).
			Where("NOT is_self").
			Select("groups.id, groups.name")
	} else {
		sourceGroupsQuery = store.ActiveGroupAncestors().
			Where("child_group_id = ?", groupID).
			Joins("JOIN `groups` ON groups.id = ancestor_group_id").
			Where("groups.type != 'User'").
			Select("groups.id, groups.name, groups.id IN (?) AS current_user_can_grant_group_access",
				grantableAncestorIDs)

		groupsQuery = store.Groups().
			Joins("JOIN groups_ancestors_active ON groups_ancestors_active.ancestor_group_id = groups.id").
			Where("child_group_id = ?", groupID).
			Select("groups.id, groups.name")
	}

	var scannedRows []grantedPermissionsViewScannedRow
	query := store.PermissionsGranted().
		Joins("JOIN ? AS source_group ON source_group.id = source_group_id", sourceGroupsQuery.SubQuery()).
		Joins("JOIN ? AS target_group ON target_group.id = group_id", groupsQuery.SubQuery()).
		Joins("JOIN items ON items.id = permissions_granted.item_id").
		JoinsPermissionsForGroupToItems(user.GroupID).
		Where("origin = 'group_membership'").
		JoinsUserAndDefaultItemStrings(user).
		Where("NOT ("+database.GroupMembershipGrantIsEmptySQL+")").
		Select(`
			target_group.id AS group__id, target_group.name AS group__name,
			source_group.id AS source_group__id, source_group.name AS source_group__name,
			source_group.current_user_can_grant_group_access AS source_group__current_user_can_grant_group_access,
			items.id AS item__id,
			IF(user_strings.language_tag IS NULL, default_strings.title, user_strings.title) AS item__title,
			COALESCE(user_strings.language_tag, default_strings.language_tag) AS item__language_tag,
			items.requires_explicit_entry AS item__requires_explicit_entry,
			items.type AS item__type,
			permissions.can_view_generated_value >= ? AS item__visible,
			can_view AS permissions__can_view, can_grant_view AS permissions__can_grant_view,
			can_watch AS permissions__can_watch, can_edit AS permissions__can_edit,
			can_make_session_official AS permissions__can_make_session_official,
			is_owner AS permissions__is_owner, can_enter_from AS permissions__can_enter_from,
			can_request_help_to AS permissions__can_request_help_to,
			can_enter_until AS permissions__can_enter_until`,
			store.PermissionsGranted().PermissionIndexByKindAndName("view", "info"))

	query = service.NewQueryLimiter().Apply(httpRequest, query)
	query, err = service.ApplySortingAndPaging(
		httpRequest, query,
		&service.SortingAndPagingParameters{
			Fields: service.SortingAndPagingFields{
				"source_group.name": {ColumnName: "source_group.name"},
				"group.name":        {ColumnName: "target_group.name"},
				"item.title": {
					ColumnName: "IF(user_strings.language_tag IS NULL, default_strings.title, user_strings.title)",
					Nullable:   true,
				},
				"source_group.id": {ColumnName: "permissions_granted.source_group_id"},
				"group.id":        {ColumnName: "permissions_granted.group_id"},
				"item.id":         {ColumnName: "permissions_granted.item_id"},
			},
			DefaultRules: "item.title,source_group.name,group.name",
			TieBreakers: service.SortingAndPagingTieBreakers{
				"source_group.id": service.FieldTypeInt64,
				"group.id":        service.FieldTypeInt64,
				"item.id":         service.FieldTypeInt64,
			},
		})
	service.MustNotBeError(err)

	service.MustNotBeError(query.Scan(&scannedRows).Error())

	permissions := make([]grantedPermissionsViewResultRow, 0, len(scannedRows))
	for index := range scannedRows {
		row := &scannedRows[index]
		result := grantedPermissionsViewResultRow{
			SourceGroup: row.SourceGroup,
			Group:       row.Group,
			Item:        grantedPermissionsViewResultItem{ID: row.Item.ID, Type: row.Item.Type},
			Permissions: row.Permissions,
		}
		if row.Item.Visible {
			result.Item.RequiresExplicitEntry = &row.Item.RequiresExplicitEntry
			result.Item.String = &grantedPermissionsViewResultItemString{
				Title: row.Item.Title, LanguageTag: row.Item.LanguageTag,
			}
		}
		permissions = append(permissions, result)
	}
	render.Respond(responseWriter, httpRequest, permissions)
	return nil
}
