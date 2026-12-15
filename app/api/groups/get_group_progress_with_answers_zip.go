package groups

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"

	"github.com/jinzhu/gorm"

	"github.com/France-ioi/AlgoreaBackend/v2/app/database"
	"github.com/France-ioi/AlgoreaBackend/v2/app/service"
)

const (
	// Chapters are pure containers with no submissions, so they get no submissions/ directory.
	itemTypeChapter = "Chapter"
)

// Overridable for unit tests (limit-check call sites without a full DB).
var (
	//nolint:gochecknoglobals // overridable in tests
	maxProgressZIPEntries int64 = 100000
	//nolint:gochecknoglobals // overridable in tests
	getProgressZIPUsersImpl = getProgressZIPUsers
	//nolint:gochecknoglobals // overridable in tests
	buildProgressZIPVisibleSubtreeImpl = buildProgressZIPVisibleSubtree
	//nolint:gochecknoglobals // overridable in tests
	loadProgressZIPChildrenByParentImpl = loadProgressZIPChildrenByParent
)

// ErrTooManyProgressZIPEntries is returned when users × visible items exceeds maxProgressZIPEntries.
var ErrTooManyProgressZIPEntries = errors.New( //nolint:staticcheck // API-specified message wording
	"The number of user-item entries exceeds the limit (100000)",
)

// GroupProgressZIPItemMeta is display metadata for one parent item included in an export.
type GroupProgressZIPItemMeta struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

// GroupProgressZIPMeta is metadata about a generated progress-with-answers ZIP.
type GroupProgressZIPMeta struct {
	Filename  string
	GroupName string
	Items     []GroupProgressZIPItemMeta
}

type progressZIPSubtreeItem struct {
	ItemID int64
	// 0 for parent items
	ParentItemID int64
	DirPath      string
	IsChapter    bool
}

type progressZIPItemInfo struct {
	Title string
	Type  string
}

type progressZIPUser struct {
	GroupID        int64
	Login          string
	SanitizedLogin string
}

type progressZIPSubmission struct {
	ParticipantID int64
	ItemID        int64
	Number        int
	AttemptID     int64
	Answer        string
	Score         *float32
	AnswerID      int64
}

type progressZIPUserItemData struct {
	HintsRequested   int32          `json:"hints_requested"`
	LatestActivityAt *database.Time `json:"latest_activity_at"`
	Score            float32        `json:"score"`
	Submissions      int32          `json:"submissions"`
	TimeSpent        int32          `json:"time_spent"`
	Validated        bool           `json:"validated"`
}

type progressZIPItemChild struct {
	ChildItemID int64
	ChildOrder  int32
}

// swagger:operation GET /groups/{group_id}/group-progress-with-answers-zip groups groupGroupProgressWithAnswersZIP
//
//	---
//	summary: Get group progress with answers as a ZIP file
//	description: >
//		Returns the current progress of users on a subset of items with their submission answers.
//
//		Content of the ZIP file:
//
//		* `group_progress.csv` at the root, with the same content as `groupGroupProgressCSV`
//
//		* directories reflecting the visible items subtree, with directory names in the format
//		  `{child_order}-{title}-{id}/` where `title` is sanitized and root parent items use `child_order` 0.
//		  Descendants are nested at arbitrary depth under their parent directory.
//
//		* each non-chapter item directory contains a `submissions/` subdirectory with one directory per user login.
//		  Chapters are containers without submissions, so they have no `submissions/` subdirectory
//		  (they only appear as directories nesting their descendants).
//		  Each user directory contains:
//
//		  - `data.json` with `hints_requested`, `latest_activity_at`, `score`, `submissions`, `time_spent`, `validated`
//
//		  - for each Submission answer of the user on the item, a file named
//		    `{number}-{attempt_id}-{score}-{answers.id}.txt` where `number` is the 0-based order by `created_at`
//		    and the file content is the `answer` field
//
//		Restrictions:
//
//		* The current user should be a manager of the group (or of one of its ancestors)
//		  with `can_watch_members` set to true,
//
//		* The current user should have `can_watch` >= 'answer' on each of `{parent_item_ids}` items,
//
//		* The export is limited to 100000 user-item entries
//		  (`number of users × number of items` in the visible descendant subtree).
//		  If the limit is exceeded, a 400 error is returned.
//
//		Otherwise the 'forbidden' error is returned.
//	parameters:
//		- name: group_id
//			in: path
//			type: integer
//			format: int64
//			required: true
//		- name: parent_item_ids
//			in: query
//			type: array
//			required: true
//			items:
//				type: integer
//				format: int64
//		- name: attempt_view
//			description: >
//				`best` (default): the data and `group_progress.csv` use the best result across all the attempts,
//				and all the submissions are exported.
//
//				`first`: only the first-attempt results (see `groupUserProgressFirstAttemptResponseTableCell`)
//				and their submissions are exported (an item below the parent items gets its first attempt under the one
//				of the item it is exported under), and the file name ends with `-first_attempt`.
//			in: query
//			type: string
//			enum: [best, first]
//			default: best
//	responses:
//		"200":
//			description: OK. Success response with users progress and answers on items
//			content:
//				application/zip:
//					schema:
//						type: string
//						format: binary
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
func (srv *Service) getGroupProgressWithAnswersZIP(responseWriter http.ResponseWriter, httpRequest *http.Request) error {
	user := srv.GetUser(httpRequest)
	store := srv.GetStore(httpRequest)

	groupID, err := service.ResolveURLQueryPathInt64Field(httpRequest, "group_id")
	if err != nil {
		return service.ErrInvalidRequest(err)
	}

	attemptSelection, err := resolveProgressAttemptSelection(httpRequest)
	if err != nil {
		return err
	}

	if !user.CanWatchGroupMembers(store, groupID) {
		return service.ErrAPIInsufficientAccessRights
	}

	itemParentIDs, err := resolveAndCheckParentIDs(store, httpRequest, user, "answer")
	service.MustNotBeError(err)

	// Buffer the ZIP in memory so a mid-generation failure (raised as a panic via
	// service.MustNotBeError and recovered by AppHandler) yields a clean error response
	// instead of a 200 with a truncated archive.
	zipBuffer := &bytes.Buffer{}
	meta, err := GenerateGroupProgressWithAnswersZIP(zipBuffer, store, user, groupID, itemParentIDs, attemptSelection)
	if errors.Is(err, ErrTooManyProgressZIPEntries) {
		return service.ErrInvalidRequest(err)
	}
	service.MustNotBeError(err)

	responseWriter.Header().Set("Content-Type", "application/zip")
	responseWriter.Header().Set("Content-Disposition", "attachment; filename="+meta.Filename)

	_, err = io.Copy(responseWriter, zipBuffer)
	service.MustNotBeError(err)
	return nil
}

// GenerateGroupProgressWithAnswersZIP writes a progress-with-answers ZIP for the given group and parent items.
// It enforces the users×items entry limit. Callers must already have checked authorization.
// Internal DB failures are raised via service.MustNotBeError (panic); wrap with recover when needed.
func GenerateGroupProgressWithAnswersZIP(
	writer io.Writer, store *database.DataStore, user *database.User, groupID int64, itemParentIDs []int64,
	attemptSelection ProgressAttemptSelection,
) (GroupProgressZIPMeta, error) {
	itemParentIDsString := make([]string, len(itemParentIDs))
	for i, id := range itemParentIDs {
		itemParentIDsString[i] = strconv.FormatInt(id, 10)
	}
	filename := fmt.Sprintf(
		"groups_progress_with_answers_for_group-%d-and_child_items_of-%s%s.zip",
		groupID, strings.Join(itemParentIDsString, "-"), progressExportFilenameSuffix(attemptSelection, "-"),
	)

	var groupName string
	service.MustNotBeError(store.Groups().ByID(groupID).PluckFirst("name", &groupName).Error())

	itemsMeta := make([]GroupProgressZIPItemMeta, 0, len(itemParentIDs))
	var subtreeItems []progressZIPSubtreeItem
	var zipUsers []progressZIPUser
	if len(itemParentIDs) > 0 {
		zipUsers = getProgressZIPUsersImpl(store, groupID)
		maxItems := maxVisibleItemsForProgressZIP(len(zipUsers))
		var itemCount int
		subtreeItems, itemCount = buildProgressZIPVisibleSubtreeImpl(store, user, itemParentIDs, maxItems)
		if err := progressZIPLimitError(len(zipUsers), itemCount); err != nil {
			return GroupProgressZIPMeta{Filename: filename, GroupName: groupName}, err
		}

		parentTitles := getProgressZIPParentItemTitles(store, user, itemParentIDs)
		for _, id := range itemParentIDs {
			itemsMeta = append(itemsMeta, GroupProgressZIPItemMeta{
				ID:    strconv.FormatInt(id, 10),
				Title: parentTitles[id],
			})
		}
	}

	zipWriter := zip.NewWriter(writer)
	writeProgressZIPArchive(zipWriter, store, user, itemParentIDs, groupID, subtreeItems, zipUsers, attemptSelection)
	service.MustNotBeError(zipWriter.Close())

	return GroupProgressZIPMeta{
		Filename:  filename,
		GroupName: groupName,
		Items:     itemsMeta,
	}, nil
}

// checkGroupProgressZIPLimits runs the users×items pre-check without generating a ZIP.
func checkGroupProgressZIPLimits(
	store *database.DataStore, user *database.User, groupID int64, itemParentIDs []int64,
) error {
	if len(itemParentIDs) == 0 {
		return nil
	}
	userCount := len(getProgressZIPUsersImpl(store, groupID))
	maxItems := maxVisibleItemsForProgressZIP(userCount)
	_, itemCount := buildProgressZIPVisibleSubtreeImpl(store, user, itemParentIDs, maxItems)
	return progressZIPLimitError(userCount, itemCount)
}

// maxVisibleItemsForProgressZIP is the BFS early-stop for the visible subtree under the
// users×items entry limit. With zero users the product is always 0, so there is no limit-based stop.
func maxVisibleItemsForProgressZIP(userCount int) int64 {
	if userCount <= 0 {
		return math.MaxInt64
	}
	return maxProgressZIPEntries / int64(userCount)
}

func progressZIPLimitError(userCount, itemCount int) error {
	return errIfProgressZIPEntriesExceedLimit(userCount, itemCount)
}

func errIfProgressZIPEntriesExceedLimit(userCount, itemCount int) error {
	if int64(userCount)*int64(itemCount) > maxProgressZIPEntries {
		return ErrTooManyProgressZIPEntries
	}
	return nil
}

func getProgressZIPParentItemTitles(
	store *database.DataStore, user *database.User, itemParentIDs []int64,
) map[int64]string {
	itemInfoByID := getProgressZIPItemInfo(store, user, itemParentIDs, nil)
	titles := make(map[int64]string, len(itemParentIDs))
	for _, id := range itemParentIDs {
		titles[id] = itemInfoByID[id].Title
	}
	return titles
}

func writeProgressZIPArchive(
	zipWriter *zip.Writer, store *database.DataStore, user *database.User,
	itemParentIDs []int64, groupID int64, subtreeItems []progressZIPSubtreeItem, zipUsers []progressZIPUser,
	attemptSelection ProgressAttemptSelection,
) {
	csvBuffer := &bytes.Buffer{}
	csvWriter := csv.NewWriter(csvBuffer)
	csvWriter.Comma = ';'
	if len(itemParentIDs) == 0 {
		// No error check needed: WriteString on a bytes.Buffer never fails.
		_, _ = csvBuffer.WriteString("Group name\n")
	} else {
		writeGroupProgressCSV(csvWriter, store, user, itemParentIDs, groupID, attemptSelection)
		csvWriter.Flush()
	}

	// Unexpected Create/Copy failures (e.g. disk full when writing to a file) are turned into
	// panics via MustNotBeError and recovered by the HTTP handler or async export worker.
	groupProgressFile, err := zipWriter.Create("group_progress.csv")
	service.MustNotBeError(err)
	_, err = io.Copy(groupProgressFile, csvBuffer)
	service.MustNotBeError(err)

	if len(itemParentIDs) == 0 {
		return
	}

	writeProgressZIPContent(zipWriter, store, itemParentIDs, subtreeItems, zipUsers, attemptSelection)
}

func writeProgressZIPContent(
	zipWriter *zip.Writer, store *database.DataStore, itemParentIDs []int64,
	subtreeItems []progressZIPSubtreeItem, zipUsers []progressZIPUser, attemptSelection ProgressAttemptSelection,
) {
	if len(zipUsers) == 0 {
		return
	}

	subtreeItemIDs := make([]int64, len(subtreeItems))
	for itemIndex := range subtreeItems {
		subtreeItemIDs[itemIndex] = subtreeItems[itemIndex].ItemID
	}

	var firstAttempts any
	if attemptSelection == FirstAttempt {
		userIDs := make([]string, len(zipUsers))
		for i := range zipUsers {
			userIDs[i] = strconv.FormatInt(zipUsers[i].GroupID, 10)
		}
		firstAttempts = firstAttemptsSubQuery(store,
			gorm.Expr(`(SELECT id FROM JSON_TABLE('[`+strings.Join(userIDs, ", ")+`]', "$[*]" COLUMNS(id BIGINT PATH "$")) AS users)`),
			progressZIPFirstAttemptTree(store, itemParentIDs, subtreeItems))
	}

	userProgressByGroupAndItem := getProgressZIPUserItemData(store, zipUsers, subtreeItemIDs, firstAttempts)
	submissionsByParticipantAndItem := getProgressZIPSubmissions(store, zipUsers, subtreeItemIDs, firstAttempts)

	for _, subtreeItem := range subtreeItems {
		// Chapters are containers without submissions: they only exist as directories,
		// created implicitly by their descendants' file paths.
		if subtreeItem.IsChapter {
			continue
		}
		for _, zipUser := range zipUsers {
			writeProgressZIPUserItemFiles(
				zipWriter, subtreeItem, zipUser, userProgressByGroupAndItem, submissionsByParticipantAndItem,
			)
		}
	}
}

func writeProgressZIPUserItemFiles(
	zipWriter *zip.Writer, subtreeItem progressZIPSubtreeItem, zipUser progressZIPUser,
	userProgressByGroupAndItem map[int64]map[int64]progressZIPUserItemData,
	submissionsByParticipantAndItem map[int64]map[int64][]progressZIPSubmission,
) {
	// Unexpected Create/Write/Marshal failures are turned into panics via MustNotBeError
	// and recovered by the HTTP handler or async export worker.
	dataPath := subtreeItem.DirPath + "submissions/" + zipUser.SanitizedLogin + "/data.json"
	dataFile, err := zipWriter.Create(dataPath)
	service.MustNotBeError(err)

	progressData := userProgressByGroupAndItem[zipUser.GroupID][subtreeItem.ItemID]
	encodedData, err := json.Marshal(progressData)
	service.MustNotBeError(err)
	_, err = dataFile.Write(encodedData)
	service.MustNotBeError(err)

	for _, submission := range submissionsByParticipantAndItem[zipUser.GroupID][subtreeItem.ItemID] {
		scoreString := ""
		if submission.Score != nil {
			scoreString = fmt.Sprintf("%v", *submission.Score)
		}
		filePath := fmt.Sprintf("%ssubmissions/%s/%d-%d-%s-%d.txt",
			subtreeItem.DirPath, zipUser.SanitizedLogin,
			submission.Number, submission.AttemptID, scoreString, submission.AnswerID)
		answerFile, err := zipWriter.Create(filePath)
		service.MustNotBeError(err)
		_, err = answerFile.Write([]byte(submission.Answer))
		service.MustNotBeError(err)
	}
}

func buildProgressZIPVisibleSubtree(
	store *database.DataStore, user *database.User, itemParentIDs []int64, maxItems int64,
) (subtreeItems []progressZIPSubtreeItem, itemCount int) {
	permissionsSubQuery := store.Permissions().MatchingUserAncestors(user).
		Select("item_id").
		WherePermissionIsAtLeast("view", "info").SubQuery()

	var childrenByParent map[int64][]progressZIPItemChild
	childrenByParent, itemCount = loadProgressZIPChildrenByParentImpl(
		store, itemParentIDs, permissionsSubQuery, maxItems,
	)
	if int64(itemCount) > maxItems {
		return nil, itemCount
	}

	itemInfoByID := getProgressZIPItemInfo(store, user, itemParentIDs, childrenByParent)

	visited := make(map[int64]bool)
	subtreeItems = make([]progressZIPSubtreeItem, 0, itemCount)
	for _, parentItemID := range itemParentIDs {
		appendProgressZIPSubtreeItem(
			parentItemID, 0, 0, "", itemInfoByID, childrenByParent, visited, &subtreeItems,
		)
	}

	return subtreeItems, itemCount
}

func loadProgressZIPChildrenByParent(
	store *database.DataStore, itemParentIDs []int64, permissionsSubQuery any, maxItems int64,
) (childrenByParent map[int64][]progressZIPItemChild, itemCount int) {
	childrenByParent = make(map[int64][]progressZIPItemChild)
	parentFrontier := append([]int64(nil), itemParentIDs...)
	knownParents := make(map[int64]bool, len(itemParentIDs))
	for _, parentID := range itemParentIDs {
		knownParents[parentID] = true
	}

	for len(parentFrontier) > 0 {
		var childRelations []struct {
			ParentItemID int64
			ChildItemID  int64
			ChildOrder   int32
		}
		service.MustNotBeError(store.ItemItems().
			Select("items_items.parent_item_id, items_items.child_item_id, items_items.child_order").
			Where("items_items.parent_item_id IN (?)", parentFrontier).
			Joins("JOIN ? AS permissions ON permissions.item_id = items_items.child_item_id", permissionsSubQuery).
			Order("items_items.parent_item_id, items_items.child_order, items_items.child_item_id").
			Scan(&childRelations).Error())

		nextFrontier := make([]int64, 0, len(childRelations))
		for i := range childRelations {
			parentID := childRelations[i].ParentItemID
			childID := childRelations[i].ChildItemID
			childrenByParent[parentID] = append(childrenByParent[parentID], progressZIPItemChild{
				ChildItemID: childID,
				ChildOrder:  childRelations[i].ChildOrder,
			})
			if !knownParents[childID] {
				knownParents[childID] = true
				itemCount = len(knownParents)
				if int64(itemCount) > maxItems {
					return childrenByParent, itemCount
				}
				nextFrontier = append(nextFrontier, childID)
			}
		}
		parentFrontier = nextFrontier
	}

	return childrenByParent, len(knownParents)
}

func getProgressZIPItemInfo(
	store *database.DataStore, user *database.User, itemParentIDs []int64, childrenByParent map[int64][]progressZIPItemChild,
) map[int64]progressZIPItemInfo {
	itemIDSet := make(map[int64]bool, len(itemParentIDs))
	for _, parentItemID := range itemParentIDs {
		itemIDSet[parentItemID] = true
	}
	for parentID := range childrenByParent {
		for _, child := range childrenByParent[parentID] {
			itemIDSet[child.ChildItemID] = true
		}
	}

	itemIDs := make([]int64, 0, len(itemIDSet))
	for itemID := range itemIDSet {
		itemIDs = append(itemIDs, itemID)
	}

	var items []struct {
		ID    int64
		Title string
		Type  string
	}
	service.MustNotBeError(store.Items().
		JoinsUserAndDefaultItemStrings(user).
		Where("items.id IN (?)", itemIDs).
		Select("items.id, items.type, COALESCE(user_strings.title, default_strings.title) AS title").
		Scan(&items).Error())

	itemInfoByID := make(map[int64]progressZIPItemInfo, len(items))
	for i := range items {
		itemInfoByID[items[i].ID] = progressZIPItemInfo{Title: items[i].Title, Type: items[i].Type}
	}
	return itemInfoByID
}

func appendProgressZIPSubtreeItem(
	itemID, parentItemID int64, childOrder int32, parentPath string, itemInfoByID map[int64]progressZIPItemInfo,
	childrenByParent map[int64][]progressZIPItemChild, visited map[int64]bool, subtreeItems *[]progressZIPSubtreeItem,
) {
	if visited[itemID] {
		return
	}
	visited[itemID] = true

	info := itemInfoByID[itemID]
	dirPath := parentPath + fmt.Sprintf("%d-%s-%d/", childOrder, sanitizeZIPPathSegment(info.Title, "untitled"), itemID)
	*subtreeItems = append(*subtreeItems, progressZIPSubtreeItem{
		ItemID:       itemID,
		ParentItemID: parentItemID,
		DirPath:      dirPath,
		IsChapter:    info.Type == itemTypeChapter,
	})

	for _, child := range childrenByParent[itemID] {
		appendProgressZIPSubtreeItem(
			child.ChildItemID, itemID, child.ChildOrder, dirPath, itemInfoByID, childrenByParent, visited, subtreeItems,
		)
	}
}

// progressZIPFirstAttemptTree builds the first-attempt item tree of the exported subtree:
// the parent items are roots, and each other item is attached to the parent it is exported under.
func progressZIPFirstAttemptTree(
	store *database.DataStore, itemParentIDs []int64, subtreeItems []progressZIPSubtreeItem,
) []firstAttemptItemNode {
	anchors := firstAttemptAnchors(store, itemParentIDs)
	nodes := make([]firstAttemptItemNode, 0, len(subtreeItems))
	for index := range subtreeItems {
		node := firstAttemptItemNode{ID: subtreeItems[index].ItemID}
		if subtreeItems[index].ParentItemID == 0 {
			node.AnchorID = anchors[node.ID]
		} else {
			parentItemID := subtreeItems[index].ParentItemID
			node.ParentID = &parentItemID
		}
		nodes = append(nodes, node)
	}
	return nodes
}

func sanitizeZIPPathSegment(segment, emptyFallback string) string {
	segment = strings.ReplaceAll(segment, "/", "-")
	segment = strings.ReplaceAll(segment, "\\", "-")
	for strings.Contains(segment, "..") {
		segment = strings.ReplaceAll(segment, "..", "-")
	}
	segment = strings.Trim(segment, ". ")
	if segment == "" {
		return emptyFallback
	}
	return segment
}

func getProgressZIPUsers(store *database.DataStore, groupID int64) []progressZIPUser {
	var users []progressZIPUser
	service.MustNotBeError(store.Groups().
		Select("groups.id AS group_id, users.login").
		Joins("JOIN groups_groups_active ON groups_groups_active.child_group_id = groups.id").
		Joins(`
			JOIN groups_ancestors_active ON groups_ancestors_active.child_group_id = groups_groups_active.parent_group_id AND
				groups_ancestors_active.ancestor_group_id = ?`, groupID).
		Joins("JOIN users ON users.group_id = groups.id").
		Where("groups.type = 'User'").
		Group("groups.id").
		Order("groups.name, groups.id").
		Scan(&users).Error())
	for i := range users {
		users[i].SanitizedLogin = sanitizeZIPPathSegment(users[i].Login, "user")
	}
	return users
}

// getProgressZIPUserItemData returns the progress of users on items,
// only from the first-attempt results when firstAttempts (a `first_attempts` subquery) is not nil.
func getProgressZIPUserItemData(
	store *database.DataStore, zipUsers []progressZIPUser, subtreeItemIDs []int64, firstAttempts any,
) map[int64]map[int64]progressZIPUserItemData {
	defaultData := progressZIPUserItemData{
		HintsRequested: 0,
		Score:          0,
		Submissions:    0,
		TimeSpent:      0,
		Validated:      false,
	}

	result := make(map[int64]map[int64]progressZIPUserItemData, len(zipUsers))
	for _, zipUser := range zipUsers {
		result[zipUser.GroupID] = make(map[int64]progressZIPUserItemData, len(subtreeItemIDs))
		for _, itemID := range subtreeItemIDs {
			result[zipUser.GroupID][itemID] = defaultData
		}
	}

	userIDs := make([]string, len(zipUsers))
	for i := range zipUsers {
		userIDs[i] = strconv.FormatInt(zipUsers[i].GroupID, 10)
	}
	itemIDs := make([]string, len(subtreeItemIDs))
	for i, itemID := range subtreeItemIDs {
		itemIDs[i] = strconv.FormatInt(itemID, 10)
	}
	userIDsList := strings.Join(userIDs, ", ")
	itemsSubQuery := gorm.Expr(`JSON_TABLE('[` + strings.Join(itemIDs, ", ") + `]', "$[*]" COLUMNS(id BIGINT PATH "$"))`)

	var progressRows []struct {
		GroupID          int64
		ItemID           int64
		Score            float32
		Validated        bool
		LatestActivityAt *database.Time
		HintsRequested   int32
		Submissions      int32
		TimeSpent        int32
	}
	var query *database.DB
	if firstAttempts != nil {
		query = joinFirstAttemptResults(
			store.Raw(`
				SELECT
					items.id AS item_id,
					users.group_id AS group_id, `+firstAttemptResultFields+`
				FROM JSON_TABLE('[`+userIDsList+`]', "$[*]" COLUMNS(group_id BIGINT PATH "$")) AS users`).
				Joins("JOIN ? AS items", itemsSubQuery),
			firstAttempts,
			"users.group_id",
		)
	} else {
		query = joinUserOnlyProgressResults(
			store.Raw(`
				SELECT STRAIGHT_JOIN
					items.id AS item_id,
					users.group_id AS group_id, `+userProgressFields+`
				FROM JSON_TABLE('[`+userIDsList+`]', "$[*]" COLUMNS(group_id BIGINT PATH "$")) AS users`).
				Joins("JOIN ? AS items", itemsSubQuery),
			gorm.Expr("users.group_id"),
		).
			Group("users.group_id, items.id")
	}
	service.MustNotBeError(query.Scan(&progressRows).Error())

	for rowIndex := range progressRows {
		result[progressRows[rowIndex].GroupID][progressRows[rowIndex].ItemID] = progressZIPUserItemData{
			HintsRequested:   progressRows[rowIndex].HintsRequested,
			LatestActivityAt: progressRows[rowIndex].LatestActivityAt,
			Score:            progressRows[rowIndex].Score,
			Submissions:      progressRows[rowIndex].Submissions,
			TimeSpent:        progressRows[rowIndex].TimeSpent,
			Validated:        progressRows[rowIndex].Validated,
		}
	}

	return result
}

func joinUserOnlyProgressResults(db *database.DB, userID any) *database.DB {
	// Deliberately omits team-result merging from joinUserProgressResults: this export
	// scopes participants to user self-groups only (no teams), per product decision.
	return db.
		Joins(`
			LEFT JOIN LATERAL (
				SELECT participant_id, attempt_id, score_computed, score_obtained_at
				FROM results AS result_with_best_score_for_user
				WHERE participant_id = ? AND item_id = items.id
				ORDER BY participant_id, item_id, score_computed DESC, score_obtained_at
				LIMIT 1
			) AS result_with_best_score_for_user ON 1`, userID).
		Joins(`
			LEFT JOIN LATERAL (
				SELECT participant_id, attempt_id, latest_activity_at
				FROM results AS last_result_of_user USE INDEX (participant_id_item_id_latest_activity_at_desc)
				WHERE participant_id = ? AND item_id = items.id AND latest_activity_at IS NOT NULL
				ORDER BY participant_id, item_id, latest_activity_at DESC LIMIT 1
			) AS last_result_of_user ON 1`, userID).
		Joins(`
			LEFT JOIN LATERAL (
				SELECT last_result_of_user.latest_activity_at AS latest_activity_at
			) AS last_result ON 1`).
		Joins(`
			LEFT JOIN LATERAL (
				SELECT participant_id, attempt_id, started_at
				FROM results AS first_result_of_user USE INDEX (participant_id_item_id_started_started_at)
				WHERE participant_id = ? AND item_id = items.id AND started = 1
				ORDER BY participant_id, item_id, started, started_at LIMIT 1
			) AS first_result_of_user ON 1`, userID).
		Joins(`
			LEFT JOIN LATERAL (
				SELECT first_result_of_user.started_at AS started_at
			) AS first_result ON 1`).
		Joins(`
			LEFT JOIN LATERAL (
				SELECT participant_id, attempt_id, validated_at
				FROM results AS first_validated_result_of_user USE INDEX (participant_id_item_id_validated_validated_at)
				WHERE participant_id = ? AND item_id = items.id AND validated = 1
				ORDER BY participant_id, item_id, validated, validated_at LIMIT 1
			) AS first_validated_result_of_user ON 1`, userID).
		Joins(`
			LEFT JOIN LATERAL (
				SELECT first_validated_result_of_user.validated_at AS validated_at
			) AS first_validated_result ON 1`).
		Joins(`
			LEFT JOIN results AS result_with_best_score
			ON result_with_best_score.participant_id = result_with_best_score_for_user.participant_id
			AND result_with_best_score.attempt_id = result_with_best_score_for_user.attempt_id
			AND result_with_best_score.item_id = items.id`)
}

// getProgressZIPSubmissions returns the submissions of users on items,
// only those of the first attempts when firstAttempts (a `first_attempts` subquery) is not nil.
func getProgressZIPSubmissions(
	store *database.DataStore, zipUsers []progressZIPUser, subtreeItemIDs []int64, firstAttempts any,
) map[int64]map[int64][]progressZIPSubmission {
	result := make(map[int64]map[int64][]progressZIPSubmission, len(zipUsers))
	participantIDs := make([]int64, len(zipUsers))
	for i := range zipUsers {
		participantIDs[i] = zipUsers[i].GroupID
		result[zipUsers[i].GroupID] = make(map[int64][]progressZIPSubmission, len(subtreeItemIDs))
	}

	var answers []struct {
		ParticipantID int64
		ItemID        int64
		ID            int64
		AttemptID     int64
		Answer        string
		Score         *float32
	}
	answersQuery := store.Answers().
		WithGradings().
		Where("answers.type = 'Submission'").
		Where("answers.participant_id IN (?)", participantIDs).
		Where("answers.item_id IN (?)", subtreeItemIDs)
	if firstAttempts != nil {
		answersQuery = answersQuery.Joins(`
			JOIN ? AS first_attempts
			ON first_attempts.participant_id = answers.participant_id AND
				first_attempts.item_id = answers.item_id AND
				first_attempts.attempt_id = answers.attempt_id`, firstAttempts)
	}
	service.MustNotBeError(answersQuery.
		Order("answers.participant_id, answers.item_id, answers.created_at").
		Select("answers.participant_id, answers.item_id, answers.id, answers.attempt_id, answers.answer, gradings.score").
		Scan(&answers).Error())

	answerNumbers := make(map[int64]map[int64]int, len(zipUsers))
	for answerIndex := range answers {
		participantID := answers[answerIndex].ParticipantID
		itemID := answers[answerIndex].ItemID
		if answerNumbers[participantID] == nil {
			answerNumbers[participantID] = make(map[int64]int)
		}
		submissionNumber := answerNumbers[participantID][itemID]
		answerNumbers[participantID][itemID]++

		result[participantID][itemID] = append(result[participantID][itemID], progressZIPSubmission{
			ParticipantID: participantID,
			ItemID:        itemID,
			Number:        submissionNumber,
			AttemptID:     answers[answerIndex].AttemptID,
			Answer:        answers[answerIndex].Answer,
			Score:         answers[answerIndex].Score,
			AnswerID:      answers[answerIndex].ID,
		})
	}

	return result
}
