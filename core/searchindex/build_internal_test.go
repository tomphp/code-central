package searchindex

import "testing"

func TestPluralGroupsThousands(t *testing.T) {
	for n, want := range map[int]string{0: "0 records", 1: "1 record", 999: "999 records", 4812: "4,812 records", 1234567: "1,234,567 records"} {
		if got := plural(n, "record"); got != want {
			t.Errorf("plural(%d) = %q, want %q", n, got, want)
		}
	}
}
