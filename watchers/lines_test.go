package watchers_test

import (
	"io"
	"slices"
	"testing"

	"github.com/tomoram/code-central/watchers"
)

// Lines gives each line as it completes, however the writes split it,
// and the unfinished last one on Flush.
func TestLinesGivesEachLineAsItCompletes(t *testing.T) {
	var got []string
	l := &watchers.Lines{Line: func(line string) { got = append(got, line) }}
	io.WriteString(l, "one\ntw")
	io.WriteString(l, "o\r\n\nthree")
	if want := []string{"one", "two", ""}; !slices.Equal(got, want) {
		t.Fatalf("lines %q, want %q", got, want)
	}
	l.Flush()
	if want := []string{"one", "two", "", "three"}; !slices.Equal(got, want) {
		t.Fatalf("after Flush, lines %q, want %q", got, want)
	}
}
