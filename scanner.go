package celplate

import (
	"bytes"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/spacelift-io/celplate/source"
)

type Scanner struct {
	evaluator Evaluator
}

// Evaluator evaluates expressions nested inside supported blocks (${{ ... }}).
type Evaluator interface {
	// Evaluate evaluates the given expression and returns its result, and an
	// error, if any.
	Evaluate(expression string) (string, error)
}

// Segment is a part of the input; either text that is copied as is, or an expression
type Segment struct {
	RawText    string
	Expression bool
	Start      source.Location
	End        source.Location
}

type scannerState int

const (
	dollarChar = '$'
	openChar   = '{'
	closeChar  = '}'
)

const (
	ssDefault scannerState = iota
	ssDollar
	ssOpenChar
	ssExpression
	ssCloseChar
)

// NewScanner returns a new generic `Scanner` object.
func NewScanner(evaluator Evaluator) *Scanner {
	return &Scanner{evaluator: evaluator}
}

// Transform will transform a given byte slice by using the evaluator.
// It will continue even if it encounters an error gathering all
// errors and returning at the end of input.
func (s *Scanner) Transform(input []byte) ([]byte, error) {
	var output bytes.Buffer

	errs := scan(input, func(segment Segment) error {
		if !segment.Expression {
			output.WriteString(segment.RawText)
			return nil
		}

		result, err := s.evaluator.Evaluate(segment.RawText)
		if err != nil {
			return &source.Error{Location: segment.End, Message: err.Error()}
		}

		output.WriteString(result)
		return nil
	})

	if err := errs.ErrorOrNil(); err != nil {
		return nil, err
	}
	return output.Bytes(), nil
}

// ToSegments splits the input into text and expressions, following the same rules as Transform.
func ToSegments(input []byte) ([]Segment, error) {
	var segments []Segment

	errs := scan(input, func(segment Segment) error {
		segments = append(segments, segment)
		return nil
	})

	if err := errs.ErrorOrNil(); err != nil {
		return nil, err
	}
	return segments, nil
}

// scan splits the input into segments and passes them to emit in order.
// It continues after an error, gathering all of them.
func scan(input []byte, emit func(Segment) error) *source.Errors {
	l := &lexer{emit: emit, errs: &source.Errors{}, location: *source.Start()}

	for _, line := range bytes.SplitAfter(input, []byte("\n")) {
		isInString := l.state == ssExpression && l.cel.quote != 0
		if !isInString && bytes.HasPrefix(bytes.TrimSpace(line), []byte("#")) {
			l.comment(string(line))
			continue
		}

		for len(line) > 0 {
			char, size := utf8.DecodeRune(line)
			l.consume(char, string(line[:size]))
			line = line[size:]
		}
	}

	l.finish()

	return l.errs
}

type lexer struct {
	emit     func(Segment) error
	errs     *source.Errors
	location source.Location
	state    scannerState

	text      strings.Builder
	textStart source.Location
	textEnd   source.Location

	expression      strings.Builder
	expressionStart source.Location
	cel             celLexer
}

// consume handles the next character of the input. raw is the character as
// it is in the input, which differs from char for an invalid UTF-8 byte.
func (l *lexer) consume(char rune, raw string) {
	at := l.location
	defer l.location.AdvanceBy(char, len(raw))

	switch l.state {
	case ssDefault:
		l.onDefault(at, char, raw)

	case ssDollar:
		if char == openChar {
			l.state = ssOpenChar
			return
		}
		l.state = ssDefault
		l.writeText(l.expressionStart, string(dollarChar))
		l.writeText(at, raw)

	case ssOpenChar:
		if char == openChar {
			l.state = ssExpression
			l.cel = celLexer{}
			l.flushText()
			return
		}
		l.state = ssDefault
		l.writeText(l.expressionStart, string(dollarChar))
		l.writeText(l.openCharLocation(), string(openChar))
		l.writeText(at, raw)

	case ssExpression:
		switch l.cel.next(char) {
		case stepClose:
			l.state = ssCloseChar
		case stepUnterminated:
			// Stop at the end of the line, so that one missing quote doesn't
			// swallow the rest of the input.
			l.state = ssDefault
			l.expression.Reset()
			l.errs.Push(&source.Error{Location: at, Message: "unterminated string literal"})
		case stepContinue:
			l.expression.WriteRune(char)
		}

	case ssCloseChar:
		l.state = ssDefault
		defer l.expression.Reset()

		if char != closeChar {
			l.errs.Push(&source.Error{
				Location: at,
				Message:  fmt.Sprintf("unexpected character %q, expected %q", char, closeChar),
			})
			// The character is not part of the broken expression - scan it again, so that an expression it starts is not lost
			l.onDefault(at, char, raw)
			return
		}

		l.push(Segment{
			RawText:    l.expression.String(),
			Expression: true,
			Start:      l.expressionStart,
			End:        at,
		})
	}
}

// onDefault handles a character outside of expressions.
func (l *lexer) onDefault(at source.Location, char rune, raw string) {
	if char == dollarChar {
		l.state = ssDollar
		l.expressionStart = at
		return
	}
	l.writeText(at, raw)
}

// comment copies a comment line as is.
func (l *lexer) comment(line string) {
	start, end := l.location, l.location
	for rest := line; len(rest) > 0; {
		char, size := utf8.DecodeRuneInString(rest)
		end = l.location
		l.location.AdvanceBy(char, size)
		rest = rest[size:]
	}

	if l.state == ssDefault {
		if l.text.Len() == 0 {
			l.textStart = start
		}
		l.textEnd = end
		l.text.WriteString(line)
		return
	}

	// A comment line inside an expression is not part of it: it is copied in
	// front of the expression's result.
	l.push(Segment{RawText: line, Start: start, End: end})
}

func (l *lexer) finish() {
	switch l.state {
	case ssDollar:
		l.writeText(l.expressionStart, string(dollarChar))
	case ssOpenChar:
		l.writeText(l.expressionStart, string(dollarChar))
		l.writeText(l.openCharLocation(), string(openChar))
	case ssExpression, ssCloseChar:
		l.errs.Push(&source.Error{
			Location: l.location,
			Message:  "unexpected end of input",
		})
	}

	l.flushText()
}

// openCharLocation returns the location of the "{" right after the "$" that may start an expression.
func (l *lexer) openCharLocation() source.Location {
	at := l.expressionStart
	at.Advance(dollarChar)
	return at
}

// writeText appends a character of text, given as it is in the input, which
// starts at the given location.
func (l *lexer) writeText(at source.Location, char string) {
	if l.text.Len() == 0 {
		l.textStart = at
	}
	l.textEnd = at
	l.text.WriteString(char)
}

func (l *lexer) flushText() {
	if l.text.Len() == 0 {
		return
	}

	text := l.text.String()
	l.text.Reset()
	l.push(Segment{RawText: text, Start: l.textStart, End: l.textEnd})
}

func (l *lexer) push(segment Segment) {
	if err := l.emit(segment); err != nil {
		l.errs.Push(err)
	}
}
