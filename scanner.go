package celplate

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/spacelift-io/celplate/source"
)

// Scanner transforms text by evaluating the expressions nested inside it.
type Scanner struct {
	evaluator Evaluator
}

// Evaluator evaluates expressions nested inside supported blocks (${{ ... }}).
type Evaluator interface {
	// Evaluate evaluates the given expression and returns its result, and an
	// error, if any.
	Evaluate(expression string) (string, error)
}

// Segment is a part of the input: either text that is copied as is, or an expression.
type Segment struct {
	// Text is the text of the segment. For an expression it is the expression
	// without the surrounding "${{" and "}}".
	Text string

	// Expression tells whether the segment is an expression.
	Expression bool

	// Start is the location of the first character of the segment, which is
	// the "$" for an expression.
	Start source.Location

	// End is the location of the last character of the segment, which is the
	// last "}" for an expression.
	End source.Location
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
			output.WriteString(segment.Text)
			return nil
		}

		result, err := s.evaluator.Evaluate(segment.Text)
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

// Segments splits the input into text and expressions, following the same
// rules as Transform.
func Segments(input []byte) ([]Segment, error) {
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
		// If the line starts with a comment, we don't want to evaluate it.
		// We currently only support comments starting with a hash (#).
		if bytes.HasPrefix(bytes.TrimSpace(line), []byte("#")) {
			l.comment(string(line))
			continue
		}

		for _, char := range string(line) {
			l.consume(char)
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

func (l *lexer) consume(char rune) {
	at := l.location
	defer l.location.Advance(char)

	switch l.state {
	case ssDefault:
		if char == dollarChar {
			l.state = ssDollar
			l.expressionStart = at
			return
		}
		l.writeText(at, char)

	case ssDollar:
		if char == openChar {
			l.state = ssOpenChar
			return
		}
		l.state = ssDefault
		l.writeText(l.expressionStart, dollarChar)
		l.writeText(at, char)

	case ssOpenChar:
		if char == openChar {
			l.state = ssExpression
			l.cel = celLexer{}
			l.flushText()
			return
		}
		l.state = ssDefault
		l.writeText(l.expressionStart, dollarChar)
		l.writeText(l.expressionStart, openChar)
		l.writeText(at, char)

	case ssExpression:
		if l.cel.closes(char) {
			l.state = ssCloseChar
			return
		}
		l.expression.WriteRune(char)

	case ssCloseChar:
		l.state = ssDefault
		defer l.expression.Reset()

		if char != closeChar {
			l.errs.Push(&source.Error{
				Location: at,
				Message:  fmt.Sprintf("unexpected character %q, expected %q", char, closeChar),
			})
			return
		}

		l.push(Segment{
			Text:       l.expression.String(),
			Expression: true,
			Start:      l.expressionStart,
			End:        at,
		})
	}
}

// comment copies a comment line as is.
func (l *lexer) comment(line string) {
	if l.state == ssDefault {
		for _, char := range line {
			l.writeText(l.location, char)
			l.location.Advance(char)
		}
		return
	}

	// A comment line inside an expression is not part of it: it is copied in
	// front of the expression's result.
	start, end := l.location, l.location
	for _, char := range line {
		end = l.location
		l.location.Advance(char)
	}
	l.push(Segment{Text: line, Start: start, End: end})
}

func (l *lexer) finish() {
	switch l.state {
	case ssDollar:
		l.writeText(l.expressionStart, dollarChar)
	case ssOpenChar:
		l.writeText(l.expressionStart, dollarChar)
		l.writeText(l.expressionStart, openChar)
	case ssExpression, ssCloseChar:
		l.errs.Push(&source.Error{
			Location: l.location,
			Message:  "unexpected end of input",
		})
	}

	l.flushText()
}

func (l *lexer) writeText(at source.Location, char rune) {
	if l.text.Len() == 0 {
		l.textStart = at
	}
	l.textEnd = at
	l.text.WriteRune(char)
}

func (l *lexer) flushText() {
	if l.text.Len() == 0 {
		return
	}

	text := l.text.String()
	l.text.Reset()
	l.push(Segment{Text: text, Start: l.textStart, End: l.textEnd})
}

func (l *lexer) push(segment Segment) {
	if err := l.emit(segment); err != nil {
		l.errs.Push(err)
	}
}
