package server

// globMatch reports whether s matches the Redis-style glob pattern. The
// supported metacharacters mirror Redis' own KEYS matching:
//
//   - '*'      matches any sequence of bytes, including none
//   - '?'      matches any single byte
//   - '[...]'  matches one byte from the set; a leading '^' negates it and
//     'a-z' denotes an inclusive range
//   - '\x'     matches the literal byte x, escaping any metacharacter
//
// Matching is performed byte-wise, which keeps it binary-safe and identical to
// how Redis treats keys.
func globMatch(pattern, s string) bool {
	for len(pattern) > 0 {
		switch pattern[0] {
		case '*':
			// Collapse runs of '*' and match the shortest remainder that
			// lets the rest of the pattern match.
			for len(pattern) > 1 && pattern[1] == '*' {
				pattern = pattern[1:]
			}
			if len(pattern) == 1 {
				return true
			}
			for i := 0; i <= len(s); i++ {
				if globMatch(pattern[1:], s[i:]) {
					return true
				}
			}
			return false

		case '?':
			if len(s) == 0 {
				return false
			}
			s = s[1:]
			pattern = pattern[1:]

		case '[':
			if len(s) == 0 {
				return false
			}
			ok, rest := matchClass(pattern, s[0])
			if !ok {
				return false
			}
			s = s[1:]
			pattern = rest

		case '\\':
			if len(pattern) >= 2 {
				pattern = pattern[1:]
			}
			if len(s) == 0 || s[0] != pattern[0] {
				return false
			}
			s = s[1:]
			pattern = pattern[1:]

		default:
			if len(s) == 0 || s[0] != pattern[0] {
				return false
			}
			s = s[1:]
			pattern = pattern[1:]
		}
	}
	return len(s) == 0
}

// matchClass evaluates a '[...]' character class at the head of pattern against
// c. It returns whether c is in the class and the pattern remaining after the
// closing ']'. An unterminated class is treated as a literal '['.
func matchClass(pattern string, c byte) (bool, string) {
	i := 1 // skip '['
	negate := false
	if i < len(pattern) && pattern[i] == '^' {
		negate = true
		i++
	}

	matched := false
	for i < len(pattern) && pattern[i] != ']' {
		switch {
		case pattern[i] == '\\' && i+1 < len(pattern):
			if pattern[i+1] == c {
				matched = true
			}
			i += 2
		case i+2 < len(pattern) && pattern[i+1] == '-' && pattern[i+2] != ']':
			lo, hi := pattern[i], pattern[i+2]
			if lo > hi {
				lo, hi = hi, lo
			}
			if c >= lo && c <= hi {
				matched = true
			}
			i += 3
		default:
			if pattern[i] == c {
				matched = true
			}
			i++
		}
	}

	if i >= len(pattern) {
		// No closing bracket: treat the '[' as an ordinary byte.
		return c == '[', pattern[1:]
	}
	return matched != negate, pattern[i+1:]
}
