package sqlx

// Lexical states used while scanning an SQL query for bindvars.  Bindvar
// characters such as ':' and '?' only have meaning in ordinary SQL code;
// inside literals, quoted identifiers, dollar-quoted strings or comments they
// must be treated as inert text.
const (
	lexNormal = iota
	lexSingleQuote
	lexDoubleQuote
	lexLineComment
	lexBlockComment
	lexDollarQuote
)

// sqlLexer is a small, allocation-free lexical scanner that tracks whether the
// byte currently being consumed belongs to ordinary SQL code or to a literal,
// quoted identifier, dollar-quoted string or comment.  It is shared by
// compileNamedQuery, Rebind, In and fixBound so that all bindvar handling
// follows the same lexical rules.
type sqlLexer struct {
	state   int
	skip    int
	pending int
	tag     []byte
}

func newSqlLexer() *sqlLexer {
	return &sqlLexer{}
}

// readDollarTag checks whether s starts with a PostgreSQL dollar-quoting tag
// such as "$tag$" or "$$".  It returns the tag including both '$' delimiters
// and its length, or a zero length when s does not open a dollar quote.
func readDollarTag(s []byte) ([]byte, int) {
	if len(s) < 2 || s[0] != '$' {
		return nil, 0
	}
	for i := 1; i < len(s); i++ {
		b := s[i]
		if b == '$' {
			return s[:i+1], i + 1
		}
		if b != '_' &&
			!(b >= 'a' && b <= 'z') &&
			!(b >= 'A' && b <= 'Z') &&
			!(b >= '0' && b <= '9') {
			return nil, 0
		}
	}
	return nil, 0
}

// step consumes the byte at index i of qs and reports whether it is part of
// ordinary SQL code.  Bytes inside string literals, quoted identifiers,
// dollar-quoted strings and comments report false.
func (l *sqlLexer) step(i int, b byte, qs []byte) bool {
	if l.skip > 0 {
		l.skip--
		if l.skip == 0 {
			l.state = l.pending
		}
		return false
	}

	switch l.state {
	case lexSingleQuote:
		switch b {
		case '\\':
			l.skip = 1
			l.pending = lexSingleQuote
		case '\'':
			if i+1 < len(qs) && qs[i+1] == '\'' {
				l.skip = 1
				l.pending = lexSingleQuote
			} else {
				l.state = lexNormal
			}
		}
		return false

	case lexDoubleQuote:
		switch b {
		case '\\':
			l.skip = 1
			l.pending = lexDoubleQuote
		case '"':
			if i+1 < len(qs) && qs[i+1] == '"' {
				l.skip = 1
				l.pending = lexDoubleQuote
			} else {
				l.state = lexNormal
			}
		}
		return false

	case lexLineComment:
		if b == '\n' {
			l.state = lexNormal
			return true
		}
		return false

	case lexBlockComment:
		if b == '*' && i+1 < len(qs) && qs[i+1] == '/' {
			l.skip = 1
			l.pending = lexNormal
		}
		return false

	case lexDollarQuote:
		if b == '$' {
			if tag, n := readDollarTag(qs[i:]); n > 0 && string(tag) == string(l.tag) {
				l.skip = n - 1
				l.pending = lexNormal
			}
		}
		return false

	default:
		switch b {
		case '\'':
			l.state = lexSingleQuote
			return false
		case '"':
			l.state = lexDoubleQuote
			return false
		case '-':
			if i+1 < len(qs) && qs[i+1] == '-' {
				l.state = lexLineComment
				l.skip = 1
				l.pending = lexLineComment
			}
		case '/':
			if i+1 < len(qs) && qs[i+1] == '*' {
				l.state = lexBlockComment
				l.skip = 1
				l.pending = lexBlockComment
			}
		case '$':
			if tag, n := readDollarTag(qs[i:]); n > 0 {
				l.state = lexDollarQuote
				l.tag = tag
				l.skip = n - 1
				l.pending = lexDollarQuote
				return false
			}
		}
		return true
	}
}
