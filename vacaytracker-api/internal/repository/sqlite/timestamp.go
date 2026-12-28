package sqlite

import (
	"fmt"
	"time"
)

// timestamp scans a TEXT timestamp column. The database holds two layouts: what SQLite's
// datetime('now') produces (created_at, updated_at) and RFC 3339 written from Go
// (reviewed_at). Both are UTC.
type timestamp struct {
	time.Time
}

// Scan implements sql.Scanner
func (t *timestamp) Scan(src any) error {
	text, ok := src.(string)
	if !ok {
		return fmt.Errorf("unsupported timestamp type %T", src)
	}

	for _, layout := range []string{time.DateTime, time.RFC3339} {
		if parsed, err := time.Parse(layout, text); err == nil {
			t.Time = parsed.UTC()
			return nil
		}
	}
	return fmt.Errorf("unrecognised timestamp %q", text)
}
