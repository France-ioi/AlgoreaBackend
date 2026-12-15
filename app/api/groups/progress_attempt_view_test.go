package groups

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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
