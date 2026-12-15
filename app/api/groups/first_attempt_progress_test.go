package groups

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/France-ioi/AlgoreaBackend/v2/app/database"
)

func TestParseAttemptView(t *testing.T) {
	for _, test := range []struct {
		value   string
		want    ProgressAttemptSelection
		wantErr bool
	}{
		{value: "", want: BestAttempts},
		{value: AttemptViewBest, want: BestAttempts},
		{value: AttemptViewFirst, want: FirstAttempt},
		{value: "other", wantErr: true},
	} {
		got, err := ParseAttemptView(test.value)
		if test.wantErr {
			require.ErrorIs(t, err, errInvalidAttemptView)
			continue
		}
		require.NoError(t, err)
		assert.Equal(t, test.want, got)
	}
}

func TestResolveProgressAttemptSelection(t *testing.T) {
	for _, test := range []struct {
		name     string
		rawQuery string
		want     ProgressAttemptSelection
		wantErr  bool
	}{
		{name: "missing", rawQuery: "", want: BestAttempts},
		{name: "best", rawQuery: "attempt_view=best", want: BestAttempts},
		{name: "first", rawQuery: "attempt_view=first", want: FirstAttempt},
		{name: "empty value", rawQuery: "attempt_view=", wantErr: true},
		{name: "invalid", rawQuery: "attempt_view=other", wantErr: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			request := &http.Request{URL: &url.URL{RawQuery: test.rawQuery}}
			got, err := resolveProgressAttemptSelection(request)
			if test.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, test.want, got)
		})
	}
}

func TestProgressExportFilenameSuffix(t *testing.T) {
	assert.Empty(t, progressExportFilenameSuffix(BestAttempts, "_"))
	assert.Equal(t, "_first_attempt", progressExportFilenameSuffix(FirstAttempt, "_"))
	assert.Equal(t, "-first_attempt", progressExportFilenameSuffix(FirstAttempt, "-"))
}

func TestProgressMatrixFirstAttemptTree_SkipsDuplicateChildren(t *testing.T) {
	db, mock := database.NewDBMock()
	defer func() { _ = db.Close() }()
	store := database.NewDataStore(db)

	// Parent 10 allows multiple attempts; no ancestors needed beyond that query.
	mock.ExpectQuery("^SELECT id FROM `items`").
		WithArgs(10, 20).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(10))
	mock.ExpectQuery("^SELECT .+ FROM `items_ancestors`").
		WithArgs(10, 20).
		WillReturnRows(sqlmock.NewRows([]string{"child_item_id", "ancestor_item_id", "depth"}))

	// ordered list: parent 10, child 11, parent 20, child 11 again (duplicate under another parent).
	nodes := progressMatrixFirstAttemptTree(store, []int64{10, 20}, []int64{10, 11, 20, 11}, []int{0, 1, 0, 1})
	require.NoError(t, mock.ExpectationsWereMet())

	require.Len(t, nodes, 3)
	assert.Equal(t, int64(10), nodes[0].ID)
	assert.Equal(t, int64(10), nodes[0].AnchorID)
	assert.Equal(t, int64(20), nodes[1].ID)
	assert.Equal(t, int64(20), nodes[1].AnchorID) // self-anchor: does not allow multiple attempts
	assert.Equal(t, int64(11), nodes[2].ID)
	require.NotNil(t, nodes[2].ParentID)
	assert.Equal(t, int64(10), *nodes[2].ParentID) // first parent wins; second listing skipped
}

func TestFirstAttemptAnchors(t *testing.T) {
	t.Run("empty roots", func(t *testing.T) {
		db, mock := database.NewDBMock()
		defer func() { _ = db.Close() }()
		store := database.NewDataStore(db)

		anchors := firstAttemptAnchors(store, nil)
		assert.Empty(t, anchors)
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("skips ancestors when root already allows multiple attempts", func(t *testing.T) {
		db, mock := database.NewDBMock()
		defer func() { _ = db.Close() }()
		store := database.NewDataStore(db)

		mock.ExpectQuery("^SELECT id FROM `items`").
			WithArgs(100).
			WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(100))
		// An ancestor is still returned by the query; the loop must skip it for already-anchored roots.
		mock.ExpectQuery("^SELECT .+ FROM `items_ancestors`").
			WithArgs(100).
			WillReturnRows(sqlmock.NewRows([]string{"child_item_id", "ancestor_item_id", "depth"}).
				AddRow(100, 1, 0))

		anchors := firstAttemptAnchors(store, []int64{100})
		require.NoError(t, mock.ExpectationsWereMet())
		assert.Equal(t, map[int64]int64{100: 100}, anchors)
	})
}

func TestUsersAndTheirTeamsSubQuery(t *testing.T) {
	assert.NotNil(t, usersAndTheirTeamsSubQuery("1,2"))
}

func TestFirstAttemptOfItemUnderAttemptSQL(t *testing.T) {
	sql := firstAttemptOfItemUnderAttemptSQL("p.id", "i.id", "parent.attempt_id")
	assert.Contains(t, sql, "p.id")
	assert.Contains(t, sql, "i.id")
	assert.Contains(t, sql, "parent.attempt_id")
}
