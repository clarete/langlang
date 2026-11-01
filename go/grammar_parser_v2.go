package langlang

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

//go:generate go run ./cmd/langlang -grammar ../grammars/langlang.peg -output-language go -output-path ./grammar_parser_bootstrap.go -go-remove-lib -go-package langlang -go-parser GrammarParserBootstrap --disable-capture-spaces --grammar-source-map

type GrammarParserV2 struct {
	input     []byte
	file      string
	fileID    FileID
	tree      Tree
	showFails bool
	errors    []*ErrorNode
	parseErr  error
}

// Human readable messages for recovery labels from langlang.peg
var langlangLabelMsgs = bytecodeForGrammarParserBootstrap.CompileErrorLabels(map[string]string{
	"eof":                   "Expected EOF",
	"MissingImportName":     "Missing import name",
	"MissingImportFrom":     "Missing `from` in import statement",
	"MissingImportSrc":      "Missing import source string",
	"MissingLabel":          "Missing label after `^`",
	"MissingClosingParen":   "Missing closing `)`",
	"MissingClosingCurly":   "Missing closing `}`",
	"MissingClosingSQuote":  "Missing closing `'`",
	"MissingClosingDQuote":  "Missing closing `\"`",
	"MissingClosingBracket": "Missing closing `]`",
	"MissingRightRange":     "Missing right side of range",
	"MissingUnicodeOpen":    "Missing `{` after `\\u` in Unicode escape",
	"MissingUnicodeDigits":  "Missing hex digits in `\\u{...}`",
	"MissingUnicodeClose":   "Missing `}` in Unicode escape",
})

func NewGrammarParserV2(grammar []byte) *GrammarParserV2 {
	return &GrammarParserV2{input: grammar}
}

func (p *GrammarParserV2) SetGrammarFile(file string) {
	p.file = file
}

func (p *GrammarParserV2) SetGrammarFileID(fileID FileID) {
	p.fileID = fileID
}

func (p *GrammarParserV2) SetShowFails(showFails bool) {
	p.showFails = showFails
}

func (p *GrammarParserV2) sloc(n NodeID) SourceLocation {
	return NewSourceLocation(p.fileID, p.tree.Span(n))
}

// parseErrorToNode converts a ParsingError to an ErrorNode AST node.
func (p *GrammarParserV2) parseErrorToNode(err error) *ErrorNode {
	var parsingErr ParsingError
	if errors.As(err, &parsingErr) {
		message := parsingErr.Message
		if len(parsingErr.Expected) > 0 {
			message = FormatExpectedMessage(parsingErr.Expected, p.input, parsingErr.End)
		}
		// Convert byte offsets to line/column positions
		pi := newPosIndex(p.input)
		startLoc := pi.LocationAt(parsingErr.Start)
		endLoc := pi.LocationAt(parsingErr.End)
		return &ErrorNode{
			src: SourceLocation{
				FileID: p.fileID,
				Span:   Span{Start: startLoc, End: endLoc},
			},
			Code:     "syntax-error",
			Message:  message,
			Expected: parsingErr.Expected,
		}
	}
	// Generic error
	return &ErrorNode{
		Code:    "parse-error",
		Message: err.Error(),
	}
}

// parseErrorNode converts a NodeType_Error in the tree to an ErrorNode AST node.
func (p *GrammarParserV2) parseErrorNode(id NodeID) *ErrorNode {
	label := p.tree.Name(id)
	span := p.tree.Span(id)
	return &ErrorNode{
		src:     NewSourceLocation(p.fileID, span),
		Code:    labelToErrorCode(label),
		Message: p.tree.Message(id),
	}
}

// Parse kicks off parsing the input string and generates an AST
// describing a grammar.  Even if parsing fails, it attempts to build
// a partial AST from the recovered tree and collects errors as
// ErrorNode instances in the grammar.
func (p *GrammarParserV2) Parse() (AstNode, error) {
	parser := NewGrammarParserBootstrap()
	parser.SetInput(p.input)
	parser.SetShowFails(p.showFails)
	parser.SetLabelMessages(langlangLabelMsgs)
	tree, err := parser.Parse()
	p.parseErr = err

	// Even on error, the VM now returns a partial tree use it!
	// But the tree could be nil if no parsing happened at all
	if tree == nil {
		if err != nil {
			errNode := p.parseErrorToNode(err)
			return &GrammarNode{Errors: []*ErrorNode{errNode}}, nil
		}
		return nil, errors.New("Parse: no tree returned")
	}
	p.tree = tree
	root, ok := tree.Root()
	if !ok {
		if err != nil {
			errNode := p.parseErrorToNode(err)
			return &GrammarNode{Errors: []*ErrorNode{errNode}}, nil
		}
		return nil, errors.New("Parse: no root node found")
	}

	p.collectErrorNodes(root)

	grammar, astErr := p.parseGrammar(root)
	if astErr != nil {
		if grammar == nil {
			grammar = &GrammarNode{}
		}
		grammar.Errors = append(grammar.Errors, &ErrorNode{
			Code:    "ast-error",
			Message: astErr.Error(),
		})
	}
	if p.parseErr != nil {
		grammar.Errors = append(grammar.Errors, p.parseErrorToNode(p.parseErr))
	}
	grammar.Errors = append(grammar.Errors, p.errors...)
	return grammar, nil
}

// collectErrorNodes walks the tree and converts all NodeType_Error nodes
// to ErrorNode AST nodes, storing them in p.errors.
func (p *GrammarParserV2) collectErrorNodes(root NodeID) {
	p.tree.Visit(root, func(id NodeID) bool {
		if p.tree.Type(id) == NodeType_Error {
			p.errors = append(p.errors, p.parseErrorNode(id))
		}
		return true
	})
}

// Grammar <- Import* Definition* EOF
func (p *GrammarParserV2) parseGrammar(id NodeID) (*GrammarNode, error) {
	var (
		imports    []*ImportNode
		defs       []*DefinitionNode
		defsByName = map[string]*DefinitionNode{}
		items      = p.tree.Children(id)
	)

	var entries []NodeID
	for _, itemID := range items {
		if p.tree.Type(itemID) == NodeType_Sequence {
			entries = append(entries, p.tree.Children(itemID)...)
		} else {
			entries = append(entries, itemID)
		}
	}
	for _, itemID := range entries {
		nodeType := p.tree.Type(itemID)

		// Handle error nodes - convert to ErrorNode and collect
		if nodeType == NodeType_Error {
			p.errors = append(p.errors, p.parseErrorNode(itemID))
			continue
		}

		if nodeType != NodeType_Node {
			continue
		}
		switch p.tree.Name(itemID) {
		case "Import":
			importNode, err := p.parseImport(itemID)
			if err != nil {
				return nil, err
			}
			imports = append(imports, importNode)
		case "Definition":
			def, err := p.parseDefinition(itemID)
			if err != nil {
				// Don't fail completely, collect the error and continue
				p.errors = append(p.errors, &ErrorNode{
					src:     p.sloc(itemID),
					Code:    "definition-error",
					Message: err.Error(),
				})
				continue
			}
			defs = append(defs, def)
			defsByName[def.Name] = def
		}
	}
	return NewGrammarNode(imports, defs, defsByName, p.sloc(id)), nil
}

// Import <- "@import" Identifier ("," Identifier)* "from" Literal
func (p *GrammarParserV2) parseImport(id NodeID) (*ImportNode, error) {
	items := p.tree.Children(id)
	name := items[1]
	names := []*LiteralNode{NewLiteralNode(p.tree.Text(name), p.sloc(name))}
	for _, row := range p.tree.Children(items[2]) {
		name := p.tree.Children(row)[1]
		names = append(names, NewLiteralNode(p.tree.Text(name), p.sloc(name)))
	}
	path, err := unescape(p.tree.Text(items[4]))
	if err != nil {
		return nil, err
	}
	path = path[1 : len(path)-1]
	return NewImportNode(NewLiteralNode(path, p.sloc(items[4])), names, p.sloc(id)), nil
}

// Definition <- Identifier LEFTARROW Expression
func (p *GrammarParserV2) parseDefinition(id NodeID) (*DefinitionNode, error) {
	items := p.tree.Children(id)
	expr, err := p.parseExpression(items[2])
	if err != nil {
		return nil, err
	}
	return NewDefinitionNode(p.tree.Text(items[0]), expr, p.sloc(id)), nil
}

// Expression <- Sequence ("/" Sequence)*
func (p *GrammarParserV2) parseExpression(id NodeID) (AstNode, error) {
	return p.parseChoice(id)
}

func (p *GrammarParserV2) parseChoice(seqID NodeID) (AstNode, error) {
	items := p.tree.Children(seqID)
	head, err := p.parseSequence(items[0])
	if err != nil {
		return nil, err
	}
	tail := make([]AstNode, 0, len(items))
	for _, row := range p.tree.Children(items[1]) {
		itemID := p.tree.Children(row)[1]
		seq, err := p.parseSequence(itemID)
		if err != nil {
			return nil, err
		}
		tail = append(tail, seq)
	}

	allItems := append([]AstNode{head}, tail...)

	accum := allItems[len(allItems)-1]

	for i := len(allItems) - 2; i >= 0; i-- {
		strsl := allItems[i].SourceLocation()
		start := strsl.Span.Start
		end := accum.SourceLocation().Span.End
		newsl := NewSourceLocation(strsl.FileID, NewSpan(start, end))
		accum = NewChoiceNode(allItems[i], accum, newsl)
	}

	return accum, nil
}

func (p *GrammarParserV2) parseSequence(id NodeID) (AstNode, error) {
	childID, ok := p.tree.Child(id)
	if !ok {
		return nil, errors.New("parseSequence: no child node found")
	}
	children := p.tree.Children(childID)
	items := make([]AstNode, len(children))
	for i, expID := range children {
		var err error
		items[i], err = p.parsePrefix(expID)
		if err != nil {
			return nil, err
		}
	}
	return NewSequenceNode(items, p.sloc(id)), nil
}

func (p *GrammarParserV2) parsePrefix(id NodeID) (AstNode, error) {
	items := p.tree.Children(id)
	labeled, err := p.parseLabeled(items[1])
	if err != nil {
		return nil, err
	}
	prefix := p.tree.Children(items[0])
	if len(prefix) == 0 {
		return labeled, nil
	}
	switch p.tree.Text(prefix[0]) {
	case "!":
		return NewNotNode(labeled, p.sloc(id)), nil
	case "&":
		return NewAndNode(labeled, p.sloc(id)), nil
	case "#":
		return NewLexNode(labeled, p.sloc(id)), nil
	}
	panic("unreachable")
}

func (p *GrammarParserV2) parseLabeled(id NodeID) (AstNode, error) {
	items := p.tree.Children(id)
	suffix, err := p.parseSuffix(items[0])
	if err != nil {
		return nil, err
	}
	label := p.tree.Children(items[1])
	if len(label) == 0 {
		return suffix, nil
	}
	name := p.tree.Children(label[0])[1]
	return NewLabeledNode(p.tree.Text(name), suffix, p.sloc(id)), nil
}

func (p *GrammarParserV2) parseSuffix(id NodeID) (AstNode, error) {
	items := p.tree.Children(id)
	primary, err := p.parsePrimary(items[0])
	if err != nil {
		return nil, err
	}
	children := p.tree.Children(items[1])
	if len(children) == 0 {
		return primary, nil
	}
	suffix := p.tree.Text(children[0])
	switch suffix {
	case "?":
		return NewOptionalNode(primary, p.sloc(id)), nil
	case "*":
		return NewZeroOrMoreNode(primary, p.sloc(id)), nil
	case "+":
		return NewOneOrMoreNode(primary, p.sloc(id)), nil
	default:
		if level := superscriptToPrecedence[suffix]; level > 0 {
			return NewPrecedenceNode(primary, level, p.sloc(id)), nil
		}
	}
	panic("unreachable")
}

var superscriptToPrecedence = map[string]int{
	"¹": 1,
	"²": 2,
	"³": 3,
	"⁴": 4,
	"⁵": 5,
	"⁶": 6,
	"⁷": 7,
	"⁸": 8,
	"⁹": 9,
}

func (p *GrammarParserV2) parsePrimary(id NodeID) (AstNode, error) {
	items := p.tree.Children(id)
	if len(items) == 3 {
		return p.parseExpression(items[1])
	}
	childID := items[0]
	switch p.tree.Name(childID) {
	case "Identifier":
		return p.parseIdentifier(childID)
	case "Literal":
		return p.parseLiteral(childID)
	case "Class":
		return p.parseClass(childID)
	case "List":
		return p.parseList(childID)
	case "Any":
		return NewAnyNode(p.sloc(childID)), nil
	}
	panic("unreachable")
}

func (p *GrammarParserV2) parseList(id NodeID) (*ListNode, error) {
	items := p.tree.Children(id)
	expr, err := p.parseExpression(items[1])
	if err != nil {
		return nil, err
	}
	return NewListNode(expr, p.sloc(id)), nil
}

func (p *GrammarParserV2) parseLiteral(id NodeID) (*LiteralNode, error) {
	var (
		err  error
		text = p.tree.Text(id)
		sloc = p.sloc(id)
	)

	sloc.Span.Start.Cursor++
	sloc.Span.Start.Column++
	sloc.Span.End.Cursor--
	sloc.Span.End.Column--

	text, err = unescape(text[1 : len(text)-1])
	if err != nil {
		return nil, err
	}
	return NewLiteralNode(text, sloc), nil
}

func (p *GrammarParserV2) parseClass(id NodeID) (*ClassNode, error) {
	all := p.tree.Children(id)
	items := p.tree.Children(all[1])
	output := make([]AstNode, len(items))
	var err error

	for i, itemID := range items {
		output[i], err = p.parseSpan(itemID)
		if err != nil {
			return nil, err
		}
	}
	return NewClassNode(output, p.sloc(id)), nil
}

func (p *GrammarParserV2) parseSpan(id NodeID) (AstNode, error) {
	items := p.tree.Children(id)
	left, err := p.parseChar(items[0])
	if err != nil {
		return nil, err
	}
	if len(items) == 1 {
		return NewLiteralNode(left, p.sloc(id)), nil
	}
	right, err := p.parseChar(items[2])
	if err != nil {
		return nil, err
	}
	return NewRangeNode(r(left), r(right), p.sloc(id)), nil
}

// Identifier <- [a-zA-Z_][a-zA-Z0-9_]*
func (p *GrammarParserV2) parseIdentifier(id NodeID) (*IdentifierNode, error) {
	childID, ok := p.tree.Child(id)
	if !ok {
		return nil, errors.New("parseIdentifier: no child node found")
	}
	idText := p.tree.Text(childID)
	return NewIdentifierNode(idText, p.sloc(id)), nil
}

func (p *GrammarParserV2) parseChar(id NodeID) (string, error) {
	return unescape(p.tree.Text(id))
}

// Unescape takes a string and unescapes it
func unescape(value string) (string, error) {
	n := len(value)
	if n < 1 {
		return value, nil
	}
	// If there is nothing to escape, then return.
	if !strings.ContainsRune(value, '\\') {
		return value, nil
	}
	// Inspired by `strconv/quote.go`
	var runeTmp [utf8.UTFMax]byte
	buf := make([]byte, 0, 3*n/2)
	for len(value) > 0 {
		c, encode, rest, err := unescapeChar(value)
		if err != nil {
			return "", err
		}
		value = rest
		if c < utf8.RuneSelf || !encode {
			buf = append(buf, byte(c))
		} else {
			n := utf8.EncodeRune(runeTmp[:], c)
			buf = append(buf, runeTmp[:n]...)
		}
	}
	return string(buf), nil
}

func unescapeChar(s string) (value rune, encode bool, tail string, err error) {
	switch c := s[0]; {
	case c >= utf8.RuneSelf:
		r, size := utf8.DecodeRuneInString(s)
		return r, true, s[size:], nil
	case c != '\\':
		return rune(s[0]), false, s[1:], nil
	}
	if len(s) <= 1 {
		err = errors.New("unable to unescape string, found '\\' as last character")
		return
	}
	control := s[1]
	s = s[2:]

	switch control {
	case '-':
		value = '-'
	case 'n':
		value = '\n'
	case 'r':
		value = '\r'
	case 't':
		value = '\t'
	case '[':
		value = '['
	case ']':
		value = ']'
	case '\\':
		value = '\\'
	case '\'':
		value = '\''
	case '"':
		value = '"'
	case 'u':
		encode = true
		if len(s) > 0 && s[0] == '{' {
			s = s[1:]
			var v rune
			digits := 0
			for len(s) > 0 && digits < 6 {
				if s[0] == '}' {
					break
				}
				x, ok := unhex(s[0])
				if !ok {
					err = errors.New("unable to unescape string: invalid hex in \\u{...}")
					return
				}
				v = v<<4 | x
				s = s[1:]
				digits++
			}
			if v > utf8.MaxRune || v >= 0xD800 && v <= 0xDFFF {
				err = errors.New("unable to unescape string: invalid Unicode scalar value")
				return
			}
			if digits == 0 {
				err = errors.New("unable to unescape string: \\u{...} must have 1-6 hex digits")
				return
			}
			if len(s) == 0 || s[0] != '}' {
				err = errors.New("unable to unescape string: \\u{...} missing closing }")
				return
			}
			s = s[1:]
			value = v
		} else {
			n := 4
			var v rune
			if len(s) < n {
				err = errors.New("unable to unescape string")
				return
			}
			for j := 0; j < n; j++ {
				x, ok := unhex(s[j])
				if !ok {
					err = errors.New("unable to unescape string")
					return
				}
				v = v<<4 | x
			}
			s = s[n:]
			if v >= 0xD800 && v <= 0xDFFF {
				err = errors.New("unable to unescape string: invalid Unicode scalar value")
			}
			value = v
		}

	default:
		err = fmt.Errorf("unknown unescape sequence: %c", control)
	}

	tail = s
	return
}

func unhex(b byte) (rune, bool) {
	c := rune(b)
	switch {
	case '0' <= c && c <= '9':
		return c - '0', true
	case 'a' <= c && c <= 'f':
		return c - 'a' + 10, true
	case 'A' <= c && c <= 'F':
		return c - 'A' + 10, true
	}
	return 0, false
}

func r(s string) rune {
	for _, c := range s {
		return c
	}
	return 0
}
