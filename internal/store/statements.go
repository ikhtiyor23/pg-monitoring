package store

import "strings"

// splitStatements breaks a SQL file into individual statements on top-level
// semicolons. It is dollar-quote aware ($$ ... $$ and $tag$ ... $tag$) and
// skips line (--) and block (/* */) comments so semicolons inside them are not
// treated as terminators. Empty statements are dropped.
//
// This keeps each statement in its own implicit transaction, which TimescaleDB
// requires for continuous-aggregate DDL.
func splitStatements(sql string) []string {
	var (
		out     []string
		buf     strings.Builder
		i       int
		n       = len(sql)
		dollar  string // current dollar-quote tag, e.g. "$$" or "$tag$"; empty if none
	)

	flush := func() {
		s := strings.TrimSpace(buf.String())
		if s != "" {
			out = append(out, s)
		}
		buf.Reset()
	}

	for i < n {
		// Inside a dollar-quoted string: copy until the matching closing tag.
		if dollar != "" {
			if strings.HasPrefix(sql[i:], dollar) {
				buf.WriteString(dollar)
				i += len(dollar)
				dollar = ""
				continue
			}
			buf.WriteByte(sql[i])
			i++
			continue
		}

		// Line comment.
		if strings.HasPrefix(sql[i:], "--") {
			end := strings.IndexByte(sql[i:], '\n')
			if end < 0 {
				buf.WriteString(sql[i:])
				i = n
			} else {
				buf.WriteString(sql[i : i+end+1])
				i += end + 1
			}
			continue
		}

		// Block comment.
		if strings.HasPrefix(sql[i:], "/*") {
			end := strings.Index(sql[i+2:], "*/")
			if end < 0 {
				buf.WriteString(sql[i:])
				i = n
			} else {
				buf.WriteString(sql[i : i+2+end+2])
				i += 2 + end + 2
			}
			continue
		}

		// Start of a dollar-quote tag.
		if sql[i] == '$' {
			if tag := dollarTag(sql[i:]); tag != "" {
				buf.WriteString(tag)
				i += len(tag)
				dollar = tag
				continue
			}
		}

		if sql[i] == ';' {
			flush()
			i++
			continue
		}

		buf.WriteByte(sql[i])
		i++
	}
	flush()
	return out
}

// dollarTag returns the dollar-quote tag at the start of s (e.g. "$$" or
// "$tag$"), or "" if s does not begin with a valid tag.
func dollarTag(s string) string {
	if len(s) == 0 || s[0] != '$' {
		return ""
	}
	for j := 1; j < len(s); j++ {
		c := s[j]
		if c == '$' {
			return s[:j+1]
		}
		if !(c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')) {
			return ""
		}
	}
	return ""
}
