package source

import (
	"fmt"
	"unicode/utf8"
)

const lineBreak = '\n'

// Location represents a location in the source code.
type Location struct {
	// Index is the byte offset of the location in the source.
	Index int
	// Line is the 1-based line number.
	Line int
	// Column is the 1-based column, counted in characters (runes).
	Column int
}

// Start creates a new starting location.
func Start() *Location {
	return &Location{Line: 1, Column: 1}
}

// Advance advances the location past a single character, assuming it is
// encoded in the source as valid UTF-8.
func (l *Location) Advance(char rune) {
	size := utf8.RuneLen(char)
	if size < 0 {
		size = 1
	}
	l.AdvanceBy(char, size)
}

// AdvanceBy advances the location past a single character that takes size
// bytes of the source, e.g. 1 for an invalid byte decoded as utf8.RuneError.
func (l *Location) AdvanceBy(char rune, size int) {
	l.Index += size

	if char != lineBreak {
		l.Column++
		return
	}

	l.Line++
	l.Column = 1
}

// Nested returns a new location that is nested within the current location.
func (l *Location) Nested(nested Location) Location {
	return Location{
		Index:  l.Index + nested.Index,
		Line:   l.Line + nested.Line - 1,
		Column: l.Column + nested.Column - 1,
	}
}

// String returns a string representation of the location.
func (l *Location) String() string {
	return fmt.Sprintf("line %v, column %v", l.Line, l.Column)
}
