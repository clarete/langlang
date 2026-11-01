package langlang

import (
	"fmt"
	"strconv"
	"strings"
)

type FormatToken int

const (
	FormatToken_None FormatToken = iota
	FormatToken_Range
	FormatToken_Literal
	FormatToken_Error
)

func (nt NodeType) String() string {
	switch nt {
	case NodeType_String:
		return "string"
	case NodeType_Sequence:
		return "sequence"
	case NodeType_Node:
		return "node"
	case NodeType_Error:
		return "error"
	default:
		return "unknown"
	}
}

type node struct {
	typ        NodeType
	start      int
	end        int
	nameID     int32
	childStart int32
	childEnd   int32
	messageID  int32
}

type tree struct {
	nodes    []node
	children []NodeID
	strs     []string
	input    []byte
	root     NodeID
	posView  *posIndex
}

func (t *tree) bindInput(input []byte)    { t.input = input }
func (t *tree) bindStrings(strs []string) { t.strs = strs }
func (t *tree) reset() {
	t.nodes = t.nodes[:0]
	t.children = t.children[:0]
	t.posView = nil
	t.root = 0
}

func (t *tree) Root() (NodeID, bool)                { return t.root, int(t.root) < len(t.nodes) }
func (t *tree) SetRoot(id NodeID)                   { t.root = id }
func (t *tree) Type(id NodeID) NodeType             { return t.nodes[id].typ }
func (t *tree) MessageID(id NodeID) int32           { return t.nodes[id].messageID }
func (t *tree) Message(id NodeID) string            { return t.strs[t.MessageID(id)] }
func (t *tree) NameID(id NodeID) int32              { return t.nodes[id].nameID }
func (t *tree) Name(id NodeID) string               { return t.strs[t.NameID(id)] }
func (t *tree) IsType(id NodeID, typ NodeType) bool { return t.Type(id) == typ }
func (t *tree) IsNamed(id NodeID, nameID int32) bool {
	return t.Type(id) == NodeType_Node && t.NameID(id) == nameID
}

func (t *tree) Location(cursor int) Location {
	t.ensurePosView()
	return t.posView.LocationAt(cursor)
}

func (t *tree) Span(id NodeID) Span {
	t.ensurePosView()
	n := &t.nodes[id]
	return Span{
		Start: t.posView.LocationAt(n.start),
		End:   t.posView.LocationAt(n.end),
	}
}

func (t *tree) CursorU16(cursor int) int {
	t.ensurePosView()
	return t.posView.CursorU16(cursor)
}

func (t *tree) ensurePosView() {
	if t.posView == nil {
		t.posView = newPosIndex(t.input)
	}
}

func (t *tree) Children(id NodeID) []NodeID {
	n := &t.nodes[id]
	if n.childStart == n.childEnd {
		return nil
	}
	return t.children[n.childStart:n.childEnd]
}

func (t *tree) Child(id NodeID) (NodeID, bool) {
	n := &t.nodes[id]
	if n.childEnd-n.childStart != 1 {
		return 0, false
	}
	return t.children[n.childStart], true
}

func (t *tree) Copy() Tree {
	// Mostly here to prevent incorrect usage.  User can try to
	// use the tree without checking for errors, and in that case,
	// it's better for the panic to come from their code, instead
	// of the library's.
	if t == nil {
		return nil
	}

	// Clone arena-backed slices so future VM resets/matches can't
	// mutate the snapshot:
	var (
		nodes    = make([]node, len(t.nodes))
		children = make([]NodeID, len(t.children))
	)
	copy(nodes, t.nodes)
	copy(children, t.children)

	// Forward borrowed objects: strings table is immutable (comes
	// from the Bytecode), and input is borrowed.
	return &tree{
		nodes:    nodes,
		children: children,
		strs:     t.strs,
		input:    t.input,
		root:     t.root,
	}
}

func (t *tree) AddString(start, end int) NodeID {
	return t.addNode(NodeType_String, -1, -1, nil, start, end)
}

func (t *tree) AddSequence(children []NodeID, start, end int) NodeID {
	return t.addNode(NodeType_Sequence, -1, -1, children, start, end)
}

func (t *tree) AddNode(nameID int32, children []NodeID, start, end int) NodeID {
	return t.addNode(NodeType_Node, nameID, -1, children, start, end)
}

// AddNamedString appends a text value and its named parent together.
func (t *tree) AddNamedString(nameID int32, start, end int) NodeID {
	stringID := NodeID(len(t.nodes))
	childStart := int32(len(t.children))
	t.children = append(t.children, stringID)
	t.nodes = append(t.nodes, node{
		typ:       NodeType_String,
		start:     start,
		end:       end,
		nameID:    -1,
		messageID: -1,
	}, node{
		typ:        NodeType_Node,
		start:      start,
		end:        end,
		nameID:     nameID,
		childStart: childStart,
		childEnd:   childStart + 1,
		messageID:  -1,
	})
	return stringID + 1
}

func (t *tree) AddError(labelID, messageID int32, children []NodeID, start, end int) NodeID {
	return t.addNode(NodeType_Error, labelID, messageID, children, start, end)
}

func (t *tree) addNode(typ NodeType, nameID, messageID int32, children []NodeID, start, end int) NodeID {
	id := NodeID(len(t.nodes))
	childStart := int32(len(t.children))
	t.children = append(t.children, children...)
	t.nodes = append(t.nodes, node{
		typ:        typ,
		start:      start,
		end:        end,
		nameID:     nameID,
		childStart: childStart,
		childEnd:   int32(len(t.children)),
		messageID:  messageID,
	})
	return id
}

func (t *tree) Visit(id NodeID, fn func(NodeID) bool) {
	if !fn(id) {
		return
	}
	for _, child := range t.Children(id) {
		t.Visit(child, fn)
	}
}

func (t *tree) Text(id NodeID) string {
	n := &t.nodes[id]
	if n.typ == NodeType_String {
		return string(t.input[n.start:n.end])
	}
	children := t.Children(id)
	if n.typ == NodeType_Error && len(children) == 0 {
		return fmt.Sprintf("error[%s]", t.Name(id))
	}
	var b strings.Builder
	for _, child := range children {
		b.WriteString(t.Text(child))
	}
	return b.String()
}

func (t *tree) Pretty(id NodeID) string {
	vi := newPrettyPrinter(t, t.input, func(input string, _ FormatToken) string {
		return input
	})
	vi.visit(id)
	return vi.output.String()
}

func (t *tree) Highlight(id NodeID) string {
	vi := newPrettyPrinter(t, t.input, func(input string, token FormatToken) string {
		return treePrinterTheme[token] + input + treePrinterTheme[FormatToken_None]
	})
	vi.visit(id)
	return vi.output.String()
}

var treePrinterTheme = map[FormatToken]string{
	FormatToken_None:    "\033[0m",          // reset
	FormatToken_Range:   "\033[1;31;5;228m", // orange
	FormatToken_Literal: "\033[1;38;5;245m", // gray
	FormatToken_Error:   "\033[1;38;5;127m", // pink
}

type prettyPrinter struct {
	input []byte
	tree  *tree
	*treePrinter[FormatToken]
}

func newPrettyPrinter(tree *tree, input []byte, format FormatFunc[FormatToken]) *prettyPrinter {
	return &prettyPrinter{
		tree:        tree,
		input:       input,
		treePrinter: newTreePrinter(format),
	}
}

func (vi *prettyPrinter) visit(id NodeID) {
	n := &vi.tree.nodes[id]
	s := vi.tree.Span(id)

	switch n.typ {
	case NodeType_String:
		text := strconv.Quote(string(vi.input[n.start:n.end]))
		vi.write(vi.format(text, FormatToken_Literal))
		vi.write(vi.format(fmt.Sprintf(" (%s)", s.String()), FormatToken_Range))
		return
	case NodeType_Sequence:
		seq := fmt.Sprintf("Sequence<%d> (%s)", len(vi.tree.Children(id)), s.String())
		vi.write(vi.format(seq, FormatToken_Range))
	case NodeType_Node:
		vi.write(vi.format(vi.tree.Name(id), FormatToken_Literal))
		vi.write(vi.format(fmt.Sprintf(" (%s)", s.String()), FormatToken_Range))
	case NodeType_Error:
		vi.write(vi.format(fmt.Sprintf("Error<%s>", vi.tree.Name(id)), FormatToken_Error))
		vi.write(vi.format(fmt.Sprintf(" (%s)", s.String()), FormatToken_Range))
	}
	children := vi.tree.Children(id)
	for i, child := range children {
		vi.write("\n")
		if i == len(children)-1 {
			vi.pwrite("└── ")
			vi.indent("    ")
		} else {
			vi.pwrite("├── ")
			vi.indent("│   ")
		}
		vi.visit(child)
		vi.unindent()
	}
}
