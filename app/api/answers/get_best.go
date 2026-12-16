package answers

import (
	"errors"
	"net/http"

	"github.com/go-chi/render"

	"github.com/France-ioi/AlgoreaBackend/v2/app/service"
)

// swagger:operation GET /items/{item_id}/best-answer answers bestAnswerGet
//
//	---
//	summary: Get the best answer
//	description: >
//		Returns the best answer of the selected participant on the given `item_id`.
//		The participant is `watched_group_id` when given, otherwise the current user.
//		The best answer is the graded submission with the highest score.
//		If there are several, it is the most recent one by `created_at`.
//		By default the choice is made among all attempts.
//		If `attempt_id` is given, the choice is limited to that attempt of that participant.
//		An attempt is identified by the pair (participant, attempt id); an attempt id alone is only unique per participant.
//
//		* if `watched_group_id` is given, the current user must be allowed to watch "answer" of the item identified by `item_id`
//		* if `watched_group_id` is given, it must be a participant (= team or user)
//		* if `watched_group_id` is given, the current user must be allowed to watch the participant
//
//		If any of the preconditions fails, the 'forbidden' error is returned.
//
//		If the preconditions pass but there is no graded submission for the participant
//		on the given `item_id` (within `attempt_id`, when given), returns a `404`.
//	parameters:
//		- name: item_id
//			in: path
//			type: integer
//			format: int64
//			required: true
//		- name: watched_group_id
//			in: query
//			type: integer
//			format: int64
//			description: >
//				A participant (`team_id` or user).
//				If given, get the best answer of the participant instead of the one of the user.
//		- name: attempt_id
//			in: query
//			type: integer
//			format: int64
//			description: >
//				If given, choose the best answer only among the answers of this attempt
//				of the selected participant, instead of among all of their attempts.
//	responses:
//		"200":
//			"$ref": "#/responses/itemAnswerGetResponse"
//		"400":
//			"$ref": "#/responses/badRequestResponse"
//		"401":
//			"$ref": "#/responses/unauthorizedResponse"
//		"403":
//			"$ref": "#/responses/forbiddenResponse"
//		"404":
//			"$ref": "#/responses/notFoundResponse"
//		"408":
//			"$ref": "#/responses/requestTimeoutResponse"
//		"500":
//			"$ref": "#/responses/internalErrorResponse"
func (srv *Service) getBestAnswer(responseWriter http.ResponseWriter, httpRequest *http.Request) error {
	itemID, err := service.ResolveURLQueryPathInt64Field(httpRequest, "item_id")
	if err != nil {
		return service.ErrInvalidRequest(err)
	}

	watchedGroupID, watchedGroupIDIsSet, err := srv.ResolveWatchedGroupID(httpRequest)
	service.MustNotBeError(err)

	attemptID, attemptIDIsSet, err := optionalAttemptID(httpRequest)
	if err != nil {
		return err
	}

	user := srv.GetUser(httpRequest)
	store := srv.GetStore(httpRequest)
	var result []map[string]any

	bestAnswerQuery := store.Answers().
		WithGradings().
		DB

	if watchedGroupIDIsSet {
		// the following checks were made by ResolveWatchedGroupID:
		// - watched_group_id must be a participant
		// - the current user is able to watch the participant

		// check 'can_watch'>='answer' permission on the answers.item_id
		if !user.CanWatchItemAnswer(store, itemID) {
			return service.ErrAPIInsufficientAccessRights
		}

		bestAnswerQuery = bestAnswerQuery.
			Where("participant_id = ?", watchedGroupID)
	} else {
		// check 'can_view'>='content' permission on the answers.item_id
		if !user.CanViewItemContent(store, itemID) {
			return service.ErrAPIInsufficientAccessRights
		}

		bestAnswerQuery = bestAnswerQuery.
			Where("participant_id = ?", user.GroupID)
	}

	if attemptIDIsSet {
		bestAnswerQuery = bestAnswerQuery.Where("answers.attempt_id = ?", attemptID)
	}

	err = bestAnswerQuery.
		Where("item_id = ?", itemID).
		Where("`type` = 'Submission'").
		Where("graded_at IS NOT NULL").
		Order("gradings.score DESC").
		Order("answers.created_at DESC").
		Limit(1).
		ScanIntoSliceOfMaps(&result).Error()
	service.MustNotBeError(err)
	if len(result) == 0 {
		return service.ErrNotFound(errors.New("no answer found"))
	}
	convertedResult := service.ConvertSliceOfMapsFromDBToJSON(result)[0]

	render.Respond(responseWriter, httpRequest, convertedResult)
	return nil
}

// optionalAttemptID reads attempt_id when the query contains it.
// A missing parameter leaves the best answer chosen among all attempts.
func optionalAttemptID(httpRequest *http.Request) (attemptID int64, isSet bool, err error) {
	if len(httpRequest.URL.Query()["attempt_id"]) == 0 {
		return 0, false, nil
	}

	attemptID, err = service.ResolveURLQueryGetInt64Field(httpRequest, "attempt_id")
	if err != nil {
		return 0, false, service.ErrInvalidRequest(err)
	}

	return attemptID, true, nil
}
