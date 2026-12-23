package event

// Event type constants.
const (
	// TypeSubmissionCreated is dispatched when a user submits an answer.
	TypeSubmissionCreated = "submission_created"

	// TypeGradeSaved is dispatched when a grade is saved for an answer.
	TypeGradeSaved = "grade_saved"

	// TypeItemUnlocked is the unused singular name kept so existing references still compile.
	TypeItemUnlocked = "item_unlocked"

	// TypeItemsUnlocked is dispatched when unlock permissions are newly granted.
	TypeItemsUnlocked = "items_unlocked"

	// TypeThreadStatusChanged is dispatched when a thread's status changes.
	TypeThreadStatusChanged = "thread_status_changed"

	// TypeUserAuthenticated is dispatched when a user authenticates via the login module.
	TypeUserAuthenticated = "user_authenticated"

	// TypePropagationRequested is dispatched when async permission/results propagation should run.
	TypePropagationRequested = "propagation_requested"

	// TypeGroupResultsExportCompleted is dispatched when an async group-results ZIP export finishes
	// (success or failure).
	TypeGroupResultsExportCompleted = "group_results_export_completed"
)
