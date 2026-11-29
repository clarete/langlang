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

const noChild = ^NodeID(0)

type childRange struct{ start, end int32 }
type errorInfo struct{ label, message int32 }

type tree struct {
	// NodeID indexes each column. Traversals that only need the kind
	// and edges never have to load source positions.
	types  []NodeType
	starts []int
	ends   []int
	names  []int32  // rule ID, or an index into errors for recovery nodes
	links  []NodeID // child ID, or an index into childRanges for sequences

	children    []NodeID
	childRanges []childRange
	errors      []errorInfo
	strs        []string
	input       []byte
	root        NodeID
	posView     *posIndex
}

func newTree(capacity int) *tree {
	return &tree{
		types:       make([]NodeType, 0, capacity),
		starts:      make([]int, 0, capacity),
		ends:        make([]int, 0, capacity),
		names:       make([]int32, 0, capacity),
		links:       make([]NodeID, 0, capacity),
		children:    make([]NodeID, 0, capacity),
		childRanges: make([]childRange, 0, capacity/4),
	}
}

func (t *tree) bindInput(input []byte)    { t.input = input }
func (t *tree) bindStrings(strs []string) { t.strs = strs }
func (t *tree) reset() {
	t.types = t.types[:0]
	t.starts = t.starts[:0]
	t.ends = t.ends[:0]
	t.names = t.names[:0]
	t.links = t.links[:0]
	t.children = t.children[:0]
	t.childRanges = t.childRanges[:0]
	t.errors = t.errors[:0]
	t.posView = nil
	t.root = noChild
}

func (t *tree) Root() (NodeID, bool)    { return t.root, t.root < NodeID(len(t.types)) }
func (t *tree) SetRoot(id NodeID)       { t.root = id }
func (t *tree) Type(id NodeID) NodeType { return t.types[id] }
func (t *tree) MessageID(id NodeID) int32 {
	if t.types[id] == NodeType_Error {
		return t.errors[t.names[id]].message
	}
	return -1
}
func (t *tree) Message(id NodeID) string {
	if msg := t.MessageID(id); msg >= 0 {
		return t.strs[msg]
	}
	return ""
}
func (t *tree) NameID(id NodeID) int32 {
	if t.types[id] == NodeType_Error {
		return t.errors[t.names[id]].label
	}
	return t.names[id]
}
func (t *tree) Name(id NodeID) string {
	if name := t.NameID(id); name >= 0 {
		return t.strs[name]
	}
	return ""
}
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
	return Span{
		Start: t.posView.LocationAt(t.starts[id]),
		End:   t.posView.LocationAt(t.ends[id]),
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
	link := t.links[id]
	if link == noChild {
		return nil
	}
	if t.types[id] == NodeType_Sequence {
		cr := t.childRanges[link]
		return t.children[cr.start:cr.end:cr.end]
	}
	return t.links[id : id+1 : id+1]
}

func (t *tree) Child(id NodeID) (NodeID, bool) {
	child := t.links[id]
	if child == noChild || t.types[id] == NodeType_Sequence {
		return 0, false
	}
	return child, true
}

func (t *tree) Copy() Tree {
	if t == nil {
		return nil
	}
	// The string table and input are borrowed. The VM may reuse
	// every other slice on the next match.
	return &tree{
		types:       append([]NodeType(nil), t.types...),
		starts:      append([]int(nil), t.starts...),
		ends:        append([]int(nil), t.ends...),
		names:       append([]int32(nil), t.names...),
		links:       append([]NodeID(nil), t.links...),
		children:    append([]NodeID(nil), t.children...),
		childRanges: append([]childRange(nil), t.childRanges...),
		errors:      append([]errorInfo(nil), t.errors...),
		strs:        t.strs,
		input:       t.input,
		root:        t.root,
	}
}

func (t *tree) add(typ NodeType, name int32, link NodeID, start, end int) NodeID {
	id := NodeID(len(t.types))
	t.types = append(t.types, typ)
	t.starts = append(t.starts, start)
	t.ends = append(t.ends, end)
	t.names = append(t.names, name)
	t.links = append(t.links, link)
	return id
}

func (t *tree) AddString(start, end int) NodeID {
	return t.add(NodeType_String, -1, noChild, start, end)
}

func (t *tree) AddSequence(children []NodeID, start, end int) NodeID {
	link := noChild
	if len(children) > 0 {
		link = NodeID(len(t.childRanges))
		first := int32(len(t.children))
		t.children = append(t.children, children...)
		t.childRanges = append(t.childRanges, childRange{first, int32(len(t.children))})
	}
	return t.add(NodeType_Sequence, -1, link, start, end)
}

func (t *tree) AddNode(nameID int32, child NodeID, start, end int) NodeID {
	return t.add(NodeType_Node, nameID, child, start, end)
}

func (t *tree) AddNamedString(nameID int32, start, end int) NodeID {
	return t.AddNode(nameID, t.AddString(start, end), start, end)
}

func (t *tree) AddError(labelID, messageID int32, start, end int) NodeID {
	return t.AddErrorWithChild(labelID, messageID, noChild, start, end)
}

func (t *tree) AddErrorWithChild(labelID, messageID int32, childID NodeID, start, end int) NodeID {
	idx := int32(len(t.errors))
	t.errors = append(t.errors, errorInfo{labelID, messageID})
	return t.add(NodeType_Error, idx, childID, start, end)
}

func (t *tree) Visit(id NodeID, fn func(NodeID) bool) {
	if !fn(id) {
		return
	}
	switch t.types[id] {
	case NodeType_Sequence:
		for _, child := range t.Children(id) {
			t.Visit(child, fn)
		}
	case NodeType_Node, NodeType_Error:
		if child, ok := t.Child(id); ok {
			t.Visit(child, fn)
		}
	}
}

func (t *tree) Text(id NodeID) string {
	switch t.types[id] {
	case NodeType_String:
		return string(t.input[t.starts[id]:t.ends[id]])

	case NodeType_Sequence:
		var b strings.Builder
		for _, childID := range t.Children(id) {
			b.WriteString(t.Text(childID))
		}
		return b.String()

	case NodeType_Node:
		if child, ok := t.Child(id); ok {
			return t.Text(child)
		}
		return ""

	case NodeType_Error:
		if child, ok := t.Child(id); ok {
			return t.Text(child)
		}
		return fmt.Sprintf("error[%s]", t.Name(id))
	default:
		panic(fmt.Sprintf("Unknown node type: %v", t.types[id]))
	}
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
	s := vi.tree.Span(id)

	switch vi.tree.Type(id) {
	case NodeType_String:
		text := string(vi.input[vi.tree.starts[id]:vi.tree.ends[id]])
		escaped := strconv.Quote(text)
		vi.write(vi.format(escaped, FormatToken_Literal))
		vi.write(vi.format(fmt.Sprintf(" (%s)", s.String()), FormatToken_Range))

	case NodeType_Sequence:
		children := vi.tree.Children(id)
		seq := fmt.Sprintf("Sequence<%d> (%s)", len(children), s.String())
		vi.writel(vi.format(seq, FormatToken_Range))
		for i, child := range children {
			switch {
			case i == len(children)-1:
				vi.pwrite("└── ")
				vi.indent("    ")
				vi.visit(child)
				vi.unindent()
			default:
				vi.pwrite("├── ")
				vi.indent("│   ")
				vi.visit(child)
				vi.unindent()
				vi.write("\n")
			}
		}

	case NodeType_Node:
		name := vi.tree.Name(id)
		rgst := fmt.Sprintf(" (%s)", s.String())
		vi.write(vi.format(name, FormatToken_Literal))
		vi.writel(vi.format(rgst, FormatToken_Range))
		vi.pwrite("└── ")
		vi.indent("    ")
		if child, ok := vi.tree.Child(id); ok {
			vi.visit(child)
		}
		vi.unindent()

	case NodeType_Error:
		label := vi.tree.Name(id)
		vi.write(vi.format(fmt.Sprintf("Error<%s>", label), FormatToken_Error))
		vi.write(vi.format(fmt.Sprintf(" (%s)", s.String()), FormatToken_Range))

		if child, ok := vi.tree.Child(id); ok {
			vi.writel("")
			vi.pwrite("└── ")
			vi.indent("    ")
			vi.visit(child)
			vi.unindent()
		}
	}
}
