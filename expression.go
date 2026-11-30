package celplate

// celLexer follows just enough of CEL's lexical structure to tell where an
// expression ends: an expression may contain braces (map literals) and string
// literals with any characters in them, so it ends at the first "}}" outside
// of braces and string literals.
type celLexer struct {
	depth       int  // braces opened and not closed yet
	prev, prev2 rune // last two characters outside of string literals
	comment     bool // inside a "//" comment

	quote   rune // quote of the current string literal, 0 outside of string literals
	triple  bool // the string literal is triple-quoted
	raw     bool // the string literal is raw: backslashes don't escape
	escaped bool // the previous character was an escaping backslash
	quotes  int  // consecutive quotes seen at the end of a triple-quoted string literal
	empty   bool // the string literal has no characters yet

	// emptyQuote is the quote of an empty string literal that has just ended,
	// a third quote right after it opens a triple-quoted string literal.
	emptyQuote rune
	emptyRaw   bool
}

// closes consumes the next character of an expression and reports whether it
// is the "}" that starts the closing "}}".
func (c *celLexer) closes(char rune) bool {
	if c.quote != 0 {
		c.inString(char)
		return false
	}

	if c.comment {
		// A comment ends at the end of the line, but the closing "}}" must be
		// found in it, just like before expressions could contain braces.
		switch {
		case char == '\n':
			c.comment = false
		case char == closeChar && c.depth == 0:
			return true
		}
		return false
	}

	emptyQuote := c.emptyQuote
	c.emptyQuote = 0

	switch {
	case char == emptyQuote:
		c.openString(char, c.emptyRaw)
		c.triple = true
	case char == '\'' || char == '"':
		c.openString(char, c.rawPrefix())
	case char == '/' && c.prev == '/':
		c.comment = true
	case char == openChar:
		c.depth++
	case char == closeChar && c.depth == 0:
		return true
	case char == closeChar:
		c.depth--
	}

	c.prev2, c.prev = c.prev, char
	return false
}

// rawPrefix reports whether the characters before a quote make the string literal raw: r'', R'', rb'', br'' etc.
func (c *celLexer) rawPrefix() bool {
	isR := func(char rune) bool { return char == 'r' || char == 'R' }
	isB := func(char rune) bool { return char == 'b' || char == 'B' }

	return isR(c.prev) || (isB(c.prev) && isR(c.prev2))
}

func (c *celLexer) openString(quote rune, raw bool) {
	c.quote = quote
	c.raw = raw
	c.triple = false
	c.escaped = false
	c.quotes = 0
	c.empty = true
}

func (c *celLexer) inString(char rune) {
	empty := c.empty
	c.empty = false

	switch {
	case c.escaped:
		c.escaped = false
		c.quotes = 0
	case char == '\\' && !c.raw:
		c.escaped = true
		c.quotes = 0
	case char != c.quote:
		c.quotes = 0
	case !c.triple:
		if empty {
			c.emptyQuote, c.emptyRaw = c.quote, c.raw
		}
		c.closeString()
	default:
		c.quotes++
		if c.quotes == 3 {
			c.closeString()
		}
	}
}

func (c *celLexer) closeString() {
	c.prev2, c.prev = 0, c.quote
	c.quote = 0
}
