package groups

import (
	"errors"
	"net/http"

	"github.com/France-ioi/AlgoreaBackend/v2/app/service"
)

// ProgressAttemptSelection tells which results of a participant are reported by the progress endpoints.
type ProgressAttemptSelection int

const (
	// BestAttempts reports, for each participant and item, the result with the best score across all the attempts.
	BestAttempts ProgressAttemptSelection = iota
	// FirstAttempt reports, for each participant and item, only the result of the participant's first attempt:
	// the lowest attempt id on the nearest ancestor-or-self of the item allowing multiple attempts,
	// with descendant results taken under that parent attempt (never falling back to a later attempt).
	FirstAttempt
)

// Values of the `attempt_view` query parameter (and of the async export request's `attempt_view`).
const (
	AttemptViewBest  = "best"
	AttemptViewFirst = "first"
)

const attemptViewParameter = "attempt_view"

var errInvalidAttemptView = errors.New("wrong value for attempt_view (should be one of: best, first)")

// ParseAttemptView converts an `attempt_view` value into an attempt selection ("" means `best`).
func ParseAttemptView(attemptView string) (ProgressAttemptSelection, error) {
	switch attemptView {
	case "", AttemptViewBest:
		return BestAttempts, nil
	case AttemptViewFirst:
		return FirstAttempt, nil
	default:
		return BestAttempts, errInvalidAttemptView
	}
}

// resolveProgressAttemptSelection reads the optional `attempt_view` query parameter (`best` by default, or `first`).
func resolveProgressAttemptSelection(httpRequest *http.Request) (ProgressAttemptSelection, error) {
	if !service.URLQueryPathHasField(httpRequest, attemptViewParameter) {
		return BestAttempts, nil
	}
	// The parameter is present (possibly as an empty value: `?attempt_view`).
	attemptView := httpRequest.URL.Query().Get(attemptViewParameter)
	if attemptView == "" {
		return BestAttempts, service.ErrInvalidRequest(errInvalidAttemptView)
	}
	attemptSelection, err := ParseAttemptView(attemptView)
	if err != nil {
		return BestAttempts, service.ErrInvalidRequest(err)
	}
	return attemptSelection, nil
}

// progressExportFilenameSuffix marks the names of exported files with the attempt selection
// (nothing for the default best-across-attempts selection).
func progressExportFilenameSuffix(attemptSelection ProgressAttemptSelection, separator string) string {
	if attemptSelection == FirstAttempt {
		return separator + "first_attempt"
	}
	return ""
}
