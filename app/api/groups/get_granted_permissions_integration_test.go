//go:build !unit

package groups_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/France-ioi/AlgoreaBackend/v2/app"
	"github.com/France-ioi/AlgoreaBackend/v2/app/database"
	"github.com/France-ioi/AlgoreaBackend/v2/app/service"
	"github.com/France-ioi/AlgoreaBackend/v2/testhelpers"
	"github.com/France-ioi/AlgoreaBackend/v2/testhelpers/testoutput"
)

// MySQL rejects a prepared statement with more than 65535 placeholders (Error 1390),
// so the caller's grantable groups must not be bound one placeholder each.
func Test_getGrantedPermissions_CallerCanGrantOnMoreGroupsThanThePlaceholderCap(t *testing.T) {
	testoutput.SuppressIfPasses(t)

	db := testhelpers.SetupDBWithFixtureString(testhelpers.CreateTestContext(), `
		groups:
			- {id: 1, type: Class, name: Root}
			- {id: 2, type: Class, name: Target}
			- {id: 3, type: Class, name: Child}
			- {id: 11, type: User}
		users: [{group_id: 11, login: jdoe}]
		groups_ancestors:
			- {ancestor_group_id: 1, child_group_id: 2}
			- {ancestor_group_id: 1, child_group_id: 3}
			- {ancestor_group_id: 2, child_group_id: 3}
		group_managers: [{group_id: 1, manager_id: 11, can_grant_group_access: 1}]
		items: [{id: 100, type: Task, default_language_tag: en}]
		permissions_granted:
			- {group_id: 2, item_id: 100, source_group_id: 1, origin: group_membership, can_view: info}
			- {group_id: 3, item_id: 100, source_group_id: 1, origin: group_membership, can_view: info}
			- {group_id: 3, item_id: 100, source_group_id: 3, origin: group_membership, can_view: info}
		sessions: [{session_id: 1, user_id: 11}]
		access_tokens: [{token: tok, session_id: 1, expires_at: "9999-12-31 23:59:59"}]
	`)
	defer func() { _ = db.Close() }()

	// 256 * 256 = 65536 grantable descendants, one past the placeholder cap.
	// A cross join is used because a recursive CTE stops at cte_max_recursion_depth (1000 by default).
	// Only groups_ancestors rows are inserted (foreign keys off): 65536 `groups` rows with their full-text index
	// overflow the 300MB tmpfs of the test database.
	require.NoError(t, database.NewDataStore(db).InTransaction(func(store *database.DataStore) error {
		service.MustNotBeError(store.Exec("SET FOREIGN_KEY_CHECKS=0").Error())
		service.MustNotBeError(store.Exec(`
			INSERT INTO groups_ancestors (ancestor_group_id, child_group_id)
			WITH RECURSIVE seq (n) AS (SELECT 0 UNION ALL SELECT n + 1 FROM seq WHERE n < 255)
			SELECT 1, 1000000 + high.n * 256 + low.n FROM seq AS high CROSS JOIN seq AS low`).Error())
		return store.Exec("SET FOREIGN_KEY_CHECKS=1").Error()
	}))

	application, err := app.New()
	require.NoError(t, err)
	defer func() { _ = application.Database.Close() }()
	appServer := httptest.NewServer(application.HTTPHandler)
	defer appServer.Close()

	headers := map[string][]string{"Authorization": {"Bearer tok"}}
	for descendants, expectedSourceGroupsCanGrant := range map[string]map[string]bool{
		"0": {"1": true},
		"1": {"1": true, "3": true},
	} {
		t.Run("descendants="+descendants, func(t *testing.T) {
			response, body, err := testhelpers.SendTestHTTPRequest(
				appServer, "GET", "/groups/2/granted_permissions?limit=500&descendants="+descendants, headers, nil)
			require.NoError(t, err)
			_ = response.Body.Close()
			require.Equal(t, http.StatusOK, response.StatusCode, body)

			var rows []struct {
				SourceGroup struct {
					ID                             string `json:"id"`
					CurrentUserCanGrantGroupAccess bool   `json:"current_user_can_grant_group_access"`
				} `json:"source_group"`
			}
			require.NoError(t, json.Unmarshal([]byte(body), &rows))
			sourceGroupsCanGrant := make(map[string]bool, len(rows))
			for _, row := range rows {
				sourceGroupsCanGrant[row.SourceGroup.ID] = row.SourceGroup.CurrentUserCanGrantGroupAccess
			}
			assert.Equal(t, expectedSourceGroupsCanGrant, sourceGroupsCanGrant)
		})
	}
}
