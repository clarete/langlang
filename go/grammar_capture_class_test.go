package langlang

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestClassifyCapture(t *testing.T) {
	for _, test := range []struct {
		Name     string
		Expr     string
		Expected CaptureClass
	}{
		{
			Name:     "empty expression",
			Expr:     "",
			Expected: CaptureClass_Neutral,
		},
		{
			Name:     "empty literal",
			Expr:     "''",
			Expected: CaptureClass_Text,
		},
		{
			Name:     "literal",
			Expr:     "'hello'",
			Expected: CaptureClass_Text,
		},
		{
			Name:     "unicode literal",
			Expr:     "'λ'",
			Expected: CaptureClass_Text,
		},
		{
			Name:     "charset",
			Expr:     "[abc]",
			Expected: CaptureClass_Text,
		},
		{
			Name:     "range",
			Expr:     "[a-z]",
			Expected: CaptureClass_Text,
		},
		{
			Name:     "wildcard",
			Expr:     ".",
			Expected: CaptureClass_Text,
		},
		{
			Name:     "EOF",
			Expr:     "EOF",
			Expected: CaptureClass_Neutral,
		},
		{
			Name:     "ordinary reference",
			Expr:     "Letter",
			Expected: CaptureClass_Structural,
		},
		{
			Name:     "undefined reference",
			Expr:     "Unknown",
			Expected: CaptureClass_Structural,
		},
		{
			Name:     "recursive reference",
			Expr:     "G",
			Expected: CaptureClass_Structural,
		},
		{
			Name:     "negative predicate",
			Expr:     "!Keyword",
			Expected: CaptureClass_Neutral,
		},
		{
			Name:     "positive predicate",
			Expr:     "&Keyword",
			Expected: CaptureClass_Neutral,
		},
		{
			Name:     "optional predicate",
			Expr:     "(!Keyword)?",
			Expected: CaptureClass_Neutral,
		},
		{
			Name:     "repeated predicate",
			Expr:     "(!Keyword)*",
			Expected: CaptureClass_Neutral,
		},
		{
			Name:     "predicate with label",
			Expr:     "!('a'^Missing)",
			Expected: CaptureClass_Neutral,
		},
		{
			Name:     "guarded word",
			Expr:     "!Keyword [a-z]+",
			Expected: CaptureClass_Text,
		},
		{
			Name:     "positive lookahead and text",
			Expr:     "&Letter .",
			Expected: CaptureClass_Text,
		},
		{
			Name:     "labeled word",
			Expr:     "[a-z]+^Missing",
			Expected: CaptureClass_Structural,
		},
		{
			Name:     "label with EOF target",
			Expr:     "'a'^EOF",
			Expected: CaptureClass_Structural,
		},
		{
			Name:     "text concatenation",
			Expr:     "'a' 'b'",
			Expected: CaptureClass_Text,
		},
		{
			Name:     "text then reference",
			Expr:     "'a' B",
			Expected: CaptureClass_Structural,
		},
		{
			Name:     "reference then text",
			Expr:     "A 'b'",
			Expected: CaptureClass_Structural,
		},
		{
			Name:     "text and EOF",
			Expr:     "'a' EOF",
			Expected: CaptureClass_Text,
		},
		{
			Name:     "neutral concatenation",
			Expr:     "!A EOF",
			Expected: CaptureClass_Neutral,
		},
		{
			Name:     "text choice",
			Expr:     "'a' / 'b'",
			Expected: CaptureClass_Text,
		},
		{
			Name:     "mixed choice",
			Expr:     "'a' / B",
			Expected: CaptureClass_Structural,
		},
		{
			Name:     "reversed mixed choice",
			Expr:     "A / 'b'",
			Expected: CaptureClass_Structural,
		},
		{
			Name:     "unreachable reference",
			Expr:     "'' / Unknown",
			Expected: CaptureClass_Structural,
		},
		{
			Name:     "neutral choice",
			Expr:     "&A / !B",
			Expected: CaptureClass_Neutral,
		},
		{
			Name:     "text and neutral choice",
			Expr:     "'a' / &EOF",
			Expected: CaptureClass_Text,
		},
		{
			Name:     "empty branch",
			Expr:     "'a' /",
			Expected: CaptureClass_Text,
		},
		{
			Name:     "zero or more text",
			Expr:     "[a-z]*",
			Expected: CaptureClass_Text,
		},
		{
			Name:     "one or more text",
			Expr:     "[a-z]+",
			Expected: CaptureClass_Text,
		},
		{
			Name:     "optional text",
			Expr:     "'a'?",
			Expected: CaptureClass_Text,
		},
		{
			Name:     "zero or more references",
			Expr:     "Letter*",
			Expected: CaptureClass_Structural,
		},
		{
			Name:     "one or more references",
			Expr:     "Letter+",
			Expected: CaptureClass_Structural,
		},
		{
			Name:     "optional reference",
			Expr:     "Letter?",
			Expected: CaptureClass_Structural,
		},
		{
			Name:     "parentheses",
			Expr:     "('a' 'b')",
			Expected: CaptureClass_Text,
		},
		{
			Name:     "spacing suppression with text",
			Expr:     "#('a' 'b')",
			Expected: CaptureClass_Text,
		},
		{
			Name:     "spacing suppression with reference",
			Expr:     "#Letter",
			Expected: CaptureClass_Structural,
		},
		{
			Name:     "spacing suppression with predicate",
			Expr:     "#(!Letter)",
			Expected: CaptureClass_Neutral,
		},
	} {
		t.Run(test.Name, func(t *testing.T) {
			grammar, err := NewGrammarParser([]byte("G <- " + test.Expr)).Parse()
			require.NoError(t, err)
			expr := grammar.(*GrammarNode).Definitions[0].Expr
			before := expr.PrettyString()
			assert.Equal(t, test.Expected, classifyCapture(expr))
			assert.Equal(t, before, expr.PrettyString())
		})
	}
}

func TestClassifyCaptureNodes(t *testing.T) {
	for _, test := range []struct {
		Name     string
		Expr     AstNode
		Expected CaptureClass
	}{
		{
			Name:     "optimized charset",
			Expr:     &CharsetNode{},
			Expected: CaptureClass_Text,
		},
		{
			Name: "range node",
			Expr: &RangeNode{
				Left:  'a',
				Right: 'z',
			},
			Expected: CaptureClass_Text,
		},
		{
			Name: "named capture",
			Expr: &CaptureNode{
				Name: "A",
				Expr: &LiteralNode{
					Value: "a",
				},
			},
			Expected: CaptureClass_Structural,
		},
		{
			Name: "anonymous capture",
			Expr: &CaptureNode{
				Expr: &LiteralNode{
					Value: "a",
				},
			},
			Expected: CaptureClass_Structural,
		},
		{
			Name: "precedence with text",
			Expr: &PrecedenceNode{
				Expr: &LiteralNode{
					Value: "a",
				},
				Level: 1,
			},
			Expected: CaptureClass_Text,
		},
		{
			Name: "precedence with reference",
			Expr: &PrecedenceNode{
				Expr: &IdentifierNode{
					Value: "A",
				},
				Level: 1,
			},
			Expected: CaptureClass_Structural,
		},
		{
			Name: "precedence with predicate",
			Expr: &PrecedenceNode{
				Expr: &NotNode{
					Expr: &IdentifierNode{
						Value: "A",
					},
				},
				Level: 1,
			},
			Expected: CaptureClass_Neutral,
		},
	} {
		t.Run(test.Name, func(t *testing.T) {
			assert.Equal(t, test.Expected, classifyCapture(test.Expr))
		})
	}
}

func TestCaptureClassCombine(t *testing.T) {
	for _, test := range []struct {
		Left     CaptureClass
		Right    CaptureClass
		Expected CaptureClass
	}{
		{
			Left:     CaptureClass_Neutral,
			Right:    CaptureClass_Neutral,
			Expected: CaptureClass_Neutral,
		},
		{
			Left:     CaptureClass_Neutral,
			Right:    CaptureClass_Text,
			Expected: CaptureClass_Text,
		},
		{
			Left:     CaptureClass_Neutral,
			Right:    CaptureClass_Structural,
			Expected: CaptureClass_Structural,
		},
		{
			Left:     CaptureClass_Text,
			Right:    CaptureClass_Neutral,
			Expected: CaptureClass_Text,
		},
		{
			Left:     CaptureClass_Text,
			Right:    CaptureClass_Text,
			Expected: CaptureClass_Text,
		},
		{
			Left:     CaptureClass_Text,
			Right:    CaptureClass_Structural,
			Expected: CaptureClass_Structural,
		},
		{
			Left:     CaptureClass_Structural,
			Right:    CaptureClass_Neutral,
			Expected: CaptureClass_Structural,
		},
		{
			Left:     CaptureClass_Structural,
			Right:    CaptureClass_Text,
			Expected: CaptureClass_Structural,
		},
		{
			Left:     CaptureClass_Structural,
			Right:    CaptureClass_Structural,
			Expected: CaptureClass_Structural,
		},
	} {
		assert.Equal(t, test.Expected, test.Left.combine(test.Right))
	}
}

func TestDefinitionCaptureClassPipeline(t *testing.T) {
	for _, test := range []struct {
		Name       string
		Transforms bool
	}{
		{
			Name:       "enabled",
			Transforms: true,
		},
		{
			Name:       "disabled",
			Transforms: false,
		},
	} {
		t.Run(test.Name, func(t *testing.T) {
			loader := NewInMemoryImportLoader()
			loader.Add("test.peg", []byte(`
Empty   <-
Word    <- [a-z]+
Guarded <- !Word .
Wrapped <- Word
Labeled <- [a-z]+^Missing
Missing <- '?'
EOFOnly <- EOF
`))
			cfg := NewConfig()
			cfg.SetBool("grammar.add_charsets", test.Transforms)
			cfg.SetBool("grammar.handle_spaces", test.Transforms)
			cfg.SetBool("grammar.captures", test.Transforms)
			db := NewDatabase(cfg, loader)
			expected := map[string]CaptureClass{
				"Empty":   CaptureClass_Neutral,
				"Word":    CaptureClass_Text,
				"Guarded": CaptureClass_Text,
				"Wrapped": CaptureClass_Structural,
				"Labeled": CaptureClass_Structural,
				"Missing": CaptureClass_Text,
				"EOFOnly": CaptureClass_Neutral,
			}
			for _, stage := range []*Query[FilePath, *GrammarNode]{
				ParsedGrammarQuery,
				ResolvedImportsQuery,
				WithCharsetsQuery,
				WithWhitespaceQuery,
				WithCapturesQuery,
			} {
				t.Run(stage.Name, func(t *testing.T) {
					grammar, err := Get(db, stage, FilePath("test.peg"))
					require.NoError(t, err)
					require.Empty(t, grammar.Errors)
					for name, class := range expected {
						assert.Equal(t, class, grammar.DefsByName[name].CaptureClass, name)
					}
				})
			}
			if test.Transforms {
				grammar, err := Get(db, TransformedGrammarQuery, FilePath("test.peg"))
				require.NoError(t, err)
				word := grammar.DefsByName["Word"]
				assert.Equal(t, CaptureClass_Text, word.CaptureClass)
				assert.Equal(t, CaptureClass_Structural, classifyCapture(word.Expr))
			}
		})
	}
}

func TestDefinitionCaptureClassImports(t *testing.T) {
	loader := NewInMemoryImportLoader()
	loader.Add("word.peg", []byte(`Word <- [a-z]+`))
	loader.Add("main.peg", []byte(`
@import Word from "./word.peg"
Main <- Word
`))
	db := NewDatabase(NewConfig(), loader)
	grammar, err := Get(db, TransformedGrammarQuery, FilePath("main.peg"))
	require.NoError(t, err)
	assert.Equal(t, CaptureClass_Text, grammar.DefsByName["Word"].CaptureClass)
	assert.Equal(t, CaptureClass_Structural, grammar.DefsByName["Main"].CaptureClass)
	assert.Equal(t, CaptureClass_Neutral, grammar.DefsByName["EOF"].CaptureClass)
	assert.Equal(t, CaptureClass_Text, grammar.DefsByName["Spacing"].CaptureClass)
}

func TestDefinitionCaptureClassInvalidation(t *testing.T) {
	loader := NewInMemoryImportLoader()
	loader.Add("test.peg", []byte(`Word <- [a-z]+`))
	db := NewDatabase(NewConfig(), loader)
	grammar, err := Get(db, TransformedGrammarQuery, FilePath("test.peg"))
	require.NoError(t, err)
	assert.Equal(t, CaptureClass_Text, grammar.DefsByName["Word"].CaptureClass)

	loader.Add("test.peg", []byte("Word <- Letter+\nLetter <- [a-z]"))
	db.InvalidateFile("test.peg")
	grammar, err = Get(db, TransformedGrammarQuery, FilePath("test.peg"))
	require.NoError(t, err)
	assert.Equal(t, CaptureClass_Structural, grammar.DefsByName["Word"].CaptureClass)
	assert.Equal(t, CaptureClass_Text, grammar.DefsByName["Letter"].CaptureClass)
}
