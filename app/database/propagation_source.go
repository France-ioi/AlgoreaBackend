package database

import (
	"context"
	"unicode/utf8"
)

const (
	propagationSourceIDContextKey = dbContextKey("propagationSourceID")
	maxPropagationSourceIDChars   = 255
)

// ContextWithPropagationSourceID stores the free-form origin of queued propagation work.
// HTTP requests set this to their request_id. Worker runs leave it empty.
func ContextWithPropagationSourceID(ctx context.Context, sourceID string) context.Context {
	if sourceID == "" {
		return ctx
	}
	return context.WithValue(ctx, propagationSourceIDContextKey, truncatePropagationSourceID(sourceID))
}

// PropagationSourceIDFromContext returns the origin stored for queued propagation work, if any.
func PropagationSourceIDFromContext(ctx context.Context) string {
	sourceID, _ := ctx.Value(propagationSourceIDContextKey).(string)
	return sourceID
}

func truncatePropagationSourceID(sourceID string) string {
	if utf8.RuneCountInString(sourceID) <= maxPropagationSourceIDChars {
		return sourceID
	}
	return string([]rune(sourceID)[:maxPropagationSourceIDChars])
}

func (s *DataStore) propagationSourceIDSQLValue() any {
	sourceID := PropagationSourceIDFromContext(s.ctx())
	if sourceID == "" {
		return nil
	}
	return sourceID
}

func sourceColumnSQL(store *DataStore, column string) string {
	if store.arePropagationsSync() {
		return "NULL"
	}
	return column
}

func (s *DataStore) setPropagationSourceIDSessionVar() error {
	sourceID := PropagationSourceIDFromContext(s.ctx())
	if sourceID == "" {
		return nil
	}
	return s.Exec("SET @propagation_source_id = ?", sourceID).Error()
}

// latestKnownSourceUpdateSQL updates source columns on table. Names are qualified because
// INSERT ... SELECT ... ON DUPLICATE KEY UPDATE otherwise sees source_id on both sides.
// MySQL applies assignments left to right, so source_inbox_id is written first: the source_id
// assignment would otherwise make "source_id IS NULL" false before the inbox id is updated.
func latestKnownSourceUpdateSQL(table string) string {
	return table + `.source_inbox_id = IF(
		VALUES(source_id) IS NOT NULL AND (
			` + table + `.source_id IS NULL OR VALUES(source_inbox_id) > IFNULL(` + table + `.source_inbox_id, 0)
		),
		VALUES(source_inbox_id),
		` + table + `.source_inbox_id
	),
	` + table + `.source_id = IF(
		VALUES(source_id) IS NOT NULL AND (
			` + table + `.source_id IS NULL OR ` + table + `.source_inbox_id <=> VALUES(source_inbox_id)
		),
		VALUES(source_id),
		` + table + `.source_id
	)`
}
