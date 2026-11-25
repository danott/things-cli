package things

import "testing"

func TestAppendedNotes(t *testing.T) {
	cases := []struct{ existing, text, notes, appendValue string }{
		{"", "How it went: fine", "How it went: fine", "How it went: fine"},
		{"  \n", "  x \n", "x", "x"},
		{"First", "Second", "First\n\nSecond", "\nSecond"},
		{"A\n- [ ] b", "  note  ", "A\n- [ ] b\n\nnote", "\nnote"},
	}
	for _, c := range cases {
		notes, appendValue := AppendedNotes(c.existing, c.text)
		if notes != c.notes || appendValue != c.appendValue {
			t.Errorf("AppendedNotes(%q, %q) = %q, %q; want %q, %q", c.existing, c.text, notes, appendValue, c.notes, c.appendValue)
		}
	}
}
