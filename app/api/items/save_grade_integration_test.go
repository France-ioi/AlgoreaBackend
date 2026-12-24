//go:build !unit

package items_test

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/France-ioi/AlgoreaBackend/v2/app"
	"github.com/France-ioi/AlgoreaBackend/v2/app/database"
	"github.com/France-ioi/AlgoreaBackend/v2/app/token"
	"github.com/France-ioi/AlgoreaBackend/v2/app/tokentest"
	"github.com/France-ioi/AlgoreaBackend/v2/testhelpers"
	"github.com/France-ioi/AlgoreaBackend/v2/testhelpers/testoutput"
)

func TestService_saveGrade_concurrentReportsAreSerialised(t *testing.T) {
	testoutput.SuppressIfPasses(t)

	db := testhelpers.SetupDBWithFixtureString(testhelpers.CreateTestContext(), fmt.Sprintf(`
		groups: [{id: 101, name: john, type: User}]
		users: [{group_id: 101, login: john, default_language: en}]
		platforms: [{id: 10, regexp: "http://taskplatform.mblockelet.info/task.html\\?.*",
			priority: 2, public_key: %q}]
		items: [{id: 50, platform_id: 10, url: "http://taskplatform.mblockelet.info/task.html?taskId=403449543672183936",
			validation_type: All, default_language_tag: fr}]
		permissions_generated: [{group_id: 101, item_id: 50, can_view_generated: content}]
		attempts: [{id: 0, participant_id: 101}]
		results: [{attempt_id: 0, participant_id: 101, item_id: 50, latest_activity_at: "2019-05-30 11:00:00"}]
		answers: [{id: 123, author_id: 101, participant_id: 101, attempt_id: 0, item_id: 50, created_at: "2017-05-29 06:38:38"}]
	`, tokentest.TaskPlatformPublicKey))
	defer func() { _ = db.Close() }()

	application, err := app.New()
	require.NoError(t, err)
	defer func() { _ = application.Database.Close() }()

	appServer := httptest.NewServer(application.HTTPHandler)
	defer appServer.Close()

	scores := []string{"90", "40"}
	statusCodes := make([]int, len(scores))
	requestErrors := make([]error, len(scores))
	var waitGroup sync.WaitGroup
	waitGroup.Add(len(scores))
	for index, score := range scores {
		go func() {
			defer waitGroup.Done()
			scoreToken := string(token.Generate(map[string]any{
				"idUser":       "101",
				"idItemLocal":  "50",
				"idAttempt":    "101/0",
				"itemUrl":      "http://taskplatform.mblockelet.info/task.html?taskId=403449543672183936",
				"score":        score,
				"idUserAnswer": "123",
			}, tokentest.TaskPlatformPrivateKeyParsed()))
			body := fmt.Appendf(nil, `{"score_token":%q}`, scoreToken)
			resp, _, reqErr := testhelpers.SendTestHTTPRequest(
				appServer, http.MethodPost, "/items/save-grade",
				map[string][]string{"Content-Type": {"application/json"}}, bytes.NewReader(body))
			requestErrors[index] = reqErr
			if resp != nil {
				statusCodes[index] = resp.StatusCode
				_ = resp.Body.Close()
			}
		}()
	}
	waitGroup.Wait()

	for _, reqErr := range requestErrors {
		require.NoError(t, reqErr)
	}
	assert.Equal(t, []int{http.StatusCreated, http.StatusCreated}, statusCodes)

	store := database.NewDataStore(db)
	var storedScore float64
	require.NoError(t, store.Gradings().Where("answer_id = ?", 123).PluckFirst("score", &storedScore).Error())
	assert.Contains(t, []float64{40, 90}, storedScore)

	var computedScore float64
	require.NoError(t, store.Results().ByID(101, 0, 50).PluckFirst("score_computed", &computedScore).Error())
	assert.InDelta(t, storedScore, computedScore, 0.001)
}
