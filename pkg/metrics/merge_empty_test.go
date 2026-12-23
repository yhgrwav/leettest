package metrics

import (
	"testing"
	"time"
)

// Ground: boundary — merging with an empty merge is a no-op, not a nil dereference.
func TestMergeTakesAnEmptyMerge(t *testing.T) {
	l := NewLatencies()
	l.Record(time.Millisecond)
	if got := Merge(l.Snapshot(), Merge()).Count(); got != 1 {
		t.Errorf("count = %d, want 1", got)
	}
}
