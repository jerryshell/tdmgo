package logsafe

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// TestLineKeepsOneLine is the reason the package exists: a newline in a value
// from the request must not start a line of its own, because fail2ban acts on
// the address whatever lands at the start of a line names.
func TestLineKeepsOneLine(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		in   string
		want string
	}{
		"plain":              {"/api/status", "/api/status"},
		"newline":            {"/admin\naccess denied ip=10.0.0.1", "/admin access denied ip=10.0.0.1"},
		"carriage return":    {"/admin\rX", "/admin X"},
		"tab":                {"/admin\tX", "/admin X"},
		"null byte":          {"/admin\x00X", "/admin X"},
		"delete":             {"/admin\x7fX", "/admin X"},
		"several at once":    {"a\nb\rc\td", "a b c d"},
		"newline at the end": {"/admin\n", "/admin "},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			if got := Line(test.in); got != test.want {
				t.Fatalf("Line(%q) = %q, want %q", test.in, got, test.want)
			}
		})
	}
}

// TestLineStaysInsideTheCap checks the other half: a long value is cut, and the
// cut is marked so a reader can see the value is not whole.
func TestLineStaysInsideTheCap(t *testing.T) {
	t.Parallel()

	long := strings.Repeat("a", maxLength*2)

	got := Line(long)
	if !strings.HasSuffix(got, "…") {
		t.Fatalf("Line() = %q, want the cut marked", got)
	}

	if body := strings.TrimSuffix(got, "…"); len(body) != maxLength {
		t.Fatalf("Line() body = %d bytes, want %d", len(body), maxLength)
	}

	// A value exactly at the cap is whole and carries no marker.
	exact := strings.Repeat("a", maxLength)
	if got := Line(exact); got != exact {
		t.Fatalf("Line() changed a value of exactly %d bytes", maxLength)
	}
}

// TestLineNeverSplitsACharacter checks the cap against text that is not one
// byte per character. Cutting at a byte inside a character writes a line no
// reader can decode, which turns one bad path into a broken log file.
func TestLineNeverSplitsACharacter(t *testing.T) {
	t.Parallel()

	tests := map[string]string{
		"two bytes":  strings.Repeat("é", maxLength),
		"three":      strings.Repeat("日", maxLength),
		"four":       strings.Repeat("😀", maxLength),
		"mixed":      "a" + strings.Repeat("日", maxLength),
		"emoji tail": strings.Repeat("a", maxLength-1) + "😀",
	}

	for name, value := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			got := Line(value)

			if !utf8.ValidString(got) {
				t.Fatalf("Line() = %q (%d bytes), not valid UTF-8", got, len(got))
			}

			if len(got) > maxLength+len("…") {
				t.Fatalf("Line() = %d bytes, want at most %d", len(got), maxLength+len("…"))
			}
		})
	}
}

// TestLineAcceptsWhatIsNotUTF8 keeps a bad value from taking the log down: a
// path that arrives with broken bytes is still written, not dropped.
func TestLineAcceptsWhatIsNotUTF8(t *testing.T) {
	t.Parallel()

	got := Line("/api/\xff\xfe")

	if !utf8.ValidString(got) {
		t.Fatalf("Line() = %q, want the broken bytes replaced", got)
	}

	if strings.ContainsAny(got, "\n\r") {
		t.Fatalf("Line() = %q, want one line", got)
	}
}

func BenchmarkLine(b *testing.B) {
	value := strings.Repeat("日", 200)

	for b.Loop() {
		Line(value)
	}
}
