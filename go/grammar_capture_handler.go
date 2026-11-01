package langlang

import "fmt"

func AddCaptures(n AstNode, cfg *Config) (*GrammarNode, error) {
	grammar, ok := n.(*GrammarNode)
	if !ok {
		return nil, fmt.Errorf("grammar expected, but got %#v", n)
	}
	var (
		rg         = newRuleGraph(grammar)
		spacing    = rg.SpacingClosure()
		enabled    = cfg.GetBool("grammar.capture_spaces")
		uncaptured map[string]struct{}
		recovery   = map[string]struct{}{}
		defs       = make([]*DefinitionNode, 0, len(grammar.Definitions))
	)
	if !enabled {
		uncaptured = spacing
	}
	Inspect(grammar, func(n AstNode) bool {
		if labeled, ok := n.(*LabeledNode); ok {
			recovery[labeled.Label] = struct{}{}
		}
		return true
	})
	for _, def := range grammar.Definitions {
		if _, skip := uncaptured[def.Name]; skip || def.Name == "EOF" {
			defs = append(defs, def)
			continue
		}
		expr := def.Expr
		_, isRecovery := recovery[def.Name]
		if def.CaptureClass == CaptureClass_Text && !isRecovery {
			expr = NewCaptureNode("", expr, expr.SourceLocation())
		} else {
			expr, _ = addStructuralCaptures(expr, uncaptured)
		}
		defs = append(defs, def.withExpr(NewCaptureNode(def.Name, expr, def.SourceLocation())))
	}
	return grammar.withDefinitions(defs), nil
}

// The slot count is saturated at two: only zero and exactly one need
// distinct handling. Choices with different counts also return two.
func addStructuralCaptures(expr AstNode, uncaptured map[string]struct{}) (AstNode, int) {
	switch e := expr.(type) {
	case *SequenceNode:
		var (
			count = 0
			items = make([]AstNode, len(e.Items))
		)
		for i, item := range e.Items {
			var slots int
			items[i], slots = addStructuralCaptures(item, uncaptured)
			count = min(2, count+slots)
		}
		return NewSequenceNode(items, e.SourceLocation()), count

	case *ChoiceNode:
		left, leftSlots := addStructuralCaptures(e.Left, uncaptured)
		right, rightSlots := addStructuralCaptures(e.Right, uncaptured)
		choice := NewChoiceNode(left, right, e.SourceLocation())
		if leftSlots == rightSlots {
			return choice, leftSlots
		}
		return choice, 2

	case *ZeroOrMoreNode:
		body := NewZeroOrMoreNode(captureOccurrence(e.Expr, uncaptured), e.SourceLocation())
		return NewListNode(body, e.SourceLocation()), 1

	case *OneOrMoreNode:
		body := NewOneOrMoreNode(captureOccurrence(e.Expr, uncaptured), e.SourceLocation())
		return NewListNode(body, e.SourceLocation()), 1

	case *OptionalNode:
		body := NewOptionalNode(captureOccurrence(e.Expr, uncaptured), e.SourceLocation())
		return NewListNode(body, e.SourceLocation()), 1

	case *ListNode:
		body, _ := addStructuralCaptures(e.Expr, uncaptured)
		return NewListNode(body, e.SourceLocation()), 1

	case *LexNode:
		body, slots := addStructuralCaptures(e.Expr, uncaptured)
		return NewLexNode(body, e.SourceLocation()), slots

	case *PrecedenceNode:
		body, slots := addStructuralCaptures(e.Expr, uncaptured)
		return NewPrecedenceNode(body, e.Level, e.SourceLocation()), slots

	case *LabeledNode:
		body, slots := addStructuralCaptures(e.Expr, uncaptured)
		labeled := NewLabeledNode(e.Label, body, e.SourceLocation())
		// Recovery contributes one error value instead of the body's slots.
		if slots == 1 {
			return labeled, 1
		}
		return labeled, 2

	case *NotNode, *AndNode:
		return expr, 0

	case *IdentifierNode:
		if e.Value == "EOF" {
			return e, 0
		}
		if _, skip := uncaptured[e.Value]; skip {
			return e, 0
		}
		return e, 1

	case *CaptureNode:
		return e, 1

	case *LiteralNode, *CharsetNode, *ClassNode, *RangeNode, *AnyNode:
		return NewCaptureNode("", e, e.SourceLocation()), 1

	default:
		panic(fmt.Sprintf("addStructuralCaptures: unknown node type %T", e))
	}
}

func captureOccurrence(expr AstNode, uncaptured map[string]struct{}) AstNode {
	expr, slots := addStructuralCaptures(expr, uncaptured)
	if slots != 1 {
		return NewListNode(expr, expr.SourceLocation())
	}
	return expr
}
