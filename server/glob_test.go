package server

import "testing"

func TestGlobMatch(t *testing.T) {
	cases := []struct {
		pattern string
		s       string
		want    bool
	}{
		{"*", "", true},
		{"*", "anything", true},
		{"user:*", "user:1", true},
		{"user:*", "session:1", false},
		{"h?llo", "hello", true},
		{"h?llo", "heello", false},
		{"h[ae]llo", "hallo", true},
		{"h[ae]llo", "hillo", false},
		{"h[^ae]llo", "hillo", true},
		{"h[^ae]llo", "hallo", false},
		{"key[0-9]", "key5", true},
		{"key[0-9]", "keyx", false},
		{"a*c", "abbbc", true},
		{"a*c", "abbb", false},
		{"**", "xy", true},
		{`\*`, "*", true},
		{`\*`, "x", false},
		// An unterminated class is treated as a literal '['.
		{"[abc", "[abc", true},
		{"[abc", "a", false},
		{"", "", true},
		{"", "x", false},
	}
	for _, c := range cases {
		if got := globMatch(c.pattern, c.s); got != c.want {
			t.Errorf("globMatch(%q, %q) = %v, want %v", c.pattern, c.s, got, c.want)
		}
	}
}
