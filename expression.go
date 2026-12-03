package celplate

// celLexer implements parts of CEL's lexical structure to tell where an expression ends
type celLexer struct {
	depth       int // braces opened and not closed yet
	prev, prev2 rune
	comment     bool

	quote        rune // quote of the current string literal, 0 outside of string literals
	quotes       int  // consecutive quotes seen at the end of a triple-quoted string literal
	emptyQuote   rune
	tripleQuoted bool
	raw          bool
	emptyRaw     bool
	escaped      bool
	empty        bool
}

type step int

const (
	stepContinue step = iota
	stepClose         // the character is the "}" that starts the closing "}}"
	stepUnterminated
)

func (c *celLexer) next(char rune) step {
	if c.quote != 0 {
		if char == '\n' && !c.tripleQuoted {
			return stepUnterminated
		}
		c.inString(char)
		return stepContinue
	}

	if c.comment {
		if char != '\n' {
			if char == closeChar && c.depth == 0 {
				return stepClose
			}
			return stepContinue
		}
		c.comment = false
	}

	emptyQuote := c.emptyQuote
	c.emptyQuote = 0

	switch {
	case char == emptyQuote:
		c.openString(char, c.emptyRaw)
		c.tripleQuoted = true
	case char == '\'' || char == '"':
		c.openString(char, c.rawPrefix())
	case char == '/' && c.prev == '/':
		c.comment = true
	case char == openChar:
		c.depth++
	case char == closeChar && c.depth == 0:
		return stepClose
	case char == closeChar:
		c.depth--
	}

	c.prev2, c.prev = c.prev, char
	return stepContinue
}

// rawPrefix reports whether the characters before a quote make the string literal raw: r'...', R'...', rb'...', br'...' etc.
func (c *celLexer) rawPrefix() bool {
	isR := func(char rune) bool { return char == 'r' || char == 'R' }
	isB := func(char rune) bool { return char == 'b' || char == 'B' }

	return isR(c.prev) || (isB(c.prev) && isR(c.prev2))
}

func (c *celLexer) openString(quote rune, raw bool) {
	c.quote = quote
	c.raw = raw
	c.tripleQuoted = false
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
	case !c.tripleQuoted:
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
