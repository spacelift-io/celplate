package celplate_test

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/spacelift-io/celplate"
	"github.com/spacelift-io/celplate/source"
)

// echoEvaluator returns the expression in angle brackets.
type echoEvaluator struct{}

func (echoEvaluator) Evaluate(expression string) (string, error) {
	return "<" + expression + ">", nil
}

func TestScanner_Transform_ExpressionBoundaries(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{name: "map literal", input: `a ${{ {'k': 1} }} b`, want: `a < {'k': 1} > b`},
		{name: "nested map literals", input: `${{ {'a': {'b': 1}} }}`, want: `< {'a': {'b': 1}} >`},
		{name: "closing braces in string literals", input: `${{ '}}' + "}" }}`, want: `< '}}' + "}" >`},
		{name: "opening brace in a string literal", input: `${{ x + '{' }}`, want: `< x + '{' >`},
		{name: "escaped quote", input: `${{ 'it\'s }}' }}`, want: `< 'it\'s }}' >`},
		{name: "escaped backslash", input: `${{ '\\' + '}}' }}`, want: `< '\\' + '}}' >`},
		{name: "other quote inside a string literal", input: `${{ "it's }}" }}`, want: `< "it's }}" >`},
		{name: "raw string literal", input: `${{ r'\' + '}}' }}`, want: `< r'\' + '}}' >`},
		{name: "raw bytes literals", input: `${{ rb'\' + '}}' }} ${{ BR'\' }}`, want: `< rb'\' + '}}' > < BR'\' >`},
		{name: "triple-quoted string literal", input: `${{ '''it's }}''' }}`, want: `< '''it's }}''' >`},
		{name: "triple double-quoted string literal", input: `${{ """a "b" }}""" }}`, want: `< """a "b" }}""" >`},
		{name: "raw triple-quoted string literal", input: `${{ r'''\''' + '}}' }}`, want: `< r'''\''' + '}}' >`},
		{name: "empty string literal", input: `${{ '' + '}}' }}`, want: `< '' + '}}' >`},
		{name: "comment", input: `${{ x // it's {{ }}`, want: `< x // it's {{ >`},
		{name: "comment ends at the end of the line", input: "${{ x // it's\n + '}}' }}", want: "< x // it's\n + '}}' >"},
		{name: "slash at the start of the line after a comment", input: "${{ 4 // c\n/ 2 + size('}}') }}", want: "< 4 // c\n/ 2 + size('}}') >"},
		{name: "line break in a triple-quoted string literal", input: "${{ '''a\n}}''' }}", want: "< '''a\n}}''' >"},
		{name: "hash line in a triple-quoted string literal", input: "a: ${{ '''p\n  # not a comment\nq''' }}", want: "a: < '''p\n  # not a comment\nq''' >"},
		{name: "division", input: `${{ 4 / 2 }}`, want: `< 4 / 2 >`},
		{name: "several expressions", input: `a${{x}}b${{ {'y': 1} }}c`, want: `a<x>b< {'y': 1} >c`},
		{name: "dollar sign at the end of the input", input: `price $`, want: `price $`},
		{name: "dollar sign and brace at the end of the input", input: `price ${`, want: `price ${`},
		{name: "dollar sign followed by a multi-byte character", input: `$ą ${ą`, want: `$ą ${ą`},
		{name: "two dollar signs", input: `$${{ x }}`, want: `$${{ x }}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			output, err := celplate.NewScanner(echoEvaluator{}).Transform([]byte(tt.input))

			require.NoError(t, err)
			assert.Equal(t, tt.want, string(output))
		})
	}
}

func TestScanner_Transform_UnclosedExpression(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{name: "map literal not closed", input: `${{ {'a': 1 }}`, want: "line 1, column 15: unexpected end of input"},
		{name: "string literal not closed", input: `${{ 'a }}`, want: "line 1, column 10: unexpected end of input"},
		{name: "string literal not closed before the end of the line", input: "${{ x == 'a }}\nk: ${{ y }}", want: "line 1, column 15: unterminated string literal"},
		{name: "escaped line break in a string literal", input: "${{ 'a\\\n' }}", want: "line 1, column 8: unterminated string literal"},
		{name: "every unclosed string literal is reported", input: "${{ 'a }}\n${{ \"b }}\n", want: "line 1, column 10: unterminated string literal; line 2, column 10: unterminated string literal"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			output, err := celplate.NewScanner(echoEvaluator{}).Transform([]byte(tt.input))

			assert.EqualError(t, err, tt.want)
			assert.Nil(t, output)
		})
	}
}

// failingEvaluator fails on every expression.
type failingEvaluator struct{}

func (failingEvaluator) Evaluate(expression string) (string, error) {
	return "", errors.New("cannot evaluate" + expression)
}

func TestScanner_Transform_ExpressionAfterSingleClosingBrace(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "expression right after the brace",
			input: "${{ a }${{ b }}",
			want:  "line 1, column 8: unexpected character '$', expected '}'; line 1, column 15: cannot evaluate b ",
		},
		{
			name:  "expression later on the line",
			input: "${{ a }! ${{ b }}",
			want:  "line 1, column 8: unexpected character '!', expected '}'; line 1, column 17: cannot evaluate b ",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			output, err := celplate.NewScanner(failingEvaluator{}).Transform([]byte(tt.input))

			assert.EqualError(t, err, tt.want)
			assert.Nil(t, output)
		})
	}
}

func TestScanner_Transform_CommentLineWithInvalidUTF8(t *testing.T) {
	output, err := celplate.NewScanner(echoEvaluator{}).Transform([]byte("# caf\xe9\n${{ x }}"))

	require.NoError(t, err)
	assert.Equal(t, "# caf\xe9\n< x >", string(output))
}

func TestScanner_Transform_InvalidUTF8InText(t *testing.T) {
	output, err := celplate.NewScanner(echoEvaluator{}).Transform([]byte("caf\xe9 $\xff ${\xfe ${{ x }}"))

	require.NoError(t, err)
	assert.Equal(t, "caf\xe9 $\xff ${\xfe < x >", string(output))
}

func TestScanner_Transform_HashLineInsideExpression(t *testing.T) {
	output, err := celplate.NewScanner(echoEvaluator{}).Transform([]byte("a ${{ x +\n  # not a comment\n y }}"))

	require.NoError(t, err)
	assert.Equal(t, "a < x +\n  # not a comment\n y >", string(output))
}

func TestScanner_Transform_Reusable(t *testing.T) {
	sut := celplate.NewScanner(echoEvaluator{})

	_, err := sut.Transform([]byte("${{ a }}"))
	require.NoError(t, err)
	output, err := sut.Transform([]byte("${{ b }}"))

	require.NoError(t, err)
	assert.Equal(t, "< b >", string(output))
}

func TestSegments(t *testing.T) {
	segments, err := celplate.ToSegments([]byte("ab${{ {'x': 1} }}c\n${{ y }}"))

	require.NoError(t, err)
	assert.Equal(t, []celplate.Segment{
		{
			RawText: "ab",
			Start:   source.Location{Index: 0, Line: 1, Column: 1},
			End:     source.Location{Index: 1, Line: 1, Column: 2},
		},
		{
			RawText:    " {'x': 1} ",
			Expression: true,
			Start:      source.Location{Index: 2, Line: 1, Column: 3},
			End:        source.Location{Index: 16, Line: 1, Column: 17},
		},
		{
			RawText: "c\n",
			Start:   source.Location{Index: 17, Line: 1, Column: 18},
			End:     source.Location{Index: 18, Line: 1, Column: 19},
		},
		{
			RawText:    " y ",
			Expression: true,
			Start:      source.Location{Index: 19, Line: 2, Column: 1},
			End:        source.Location{Index: 26, Line: 2, Column: 8},
		},
	}, segments)
}

func TestSegments_DollarAndBraceAtTheEnd(t *testing.T) {
	segments, err := celplate.ToSegments([]byte("price ${"))

	require.NoError(t, err)
	assert.Equal(t, []celplate.Segment{
		{
			RawText: "price ${",
			Start:   source.Location{Index: 0, Line: 1, Column: 1},
			End:     source.Location{Index: 7, Line: 1, Column: 8},
		},
	}, segments)
}

func TestSegments_ByteOffsets(t *testing.T) {
	input := []byte("zażółć ${{ 'ą' }}ę\n  # komentarz é\xff\n${{ x }}\xffż")

	segments, err := celplate.ToSegments(input)
	require.NoError(t, err)
	require.Len(t, segments, 5)

	for i, segment := range segments {
		end := len(input)
		if i < len(segments)-1 {
			end = segments[i+1].Start.Index
		}
		slice := string(input[segment.Start.Index:end])

		if segment.Expression {
			assert.Equal(t, "${{"+segment.RawText+"}}", slice)
			assert.Equal(t, byte('}'), input[segment.End.Index])
		} else {
			assert.Equal(t, segment.RawText, slice)
		}
	}

	assert.Equal(t, source.Location{Index: 11, Line: 1, Column: 8}, segments[1].Start)
	assert.Equal(t, source.Location{Index: 43, Line: 3, Column: 1}, segments[3].Start)
}

func TestSegments_Error(t *testing.T) {
	segments, err := celplate.ToSegments([]byte("${{ x }!"))

	assert.EqualError(t, err, "line 1, column 8: unexpected character '!', expected '}'")
	assert.Nil(t, segments)
}

func TestScanner_Transform_LinesStartingWithHashAreEvaluated(t *testing.T) {
	output, err := celplate.NewScanner(echoEvaluator{}).Transform([]byte("#${{ a }}\n  # ${{ b }}\nc"))

	require.NoError(t, err)
	assert.Equal(t, "#< a >\n  # < b >\nc", string(output))
}
