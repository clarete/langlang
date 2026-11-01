package langlang

import "fmt"

// CaptureClass classifies an expression before capture insertion.
// Only text enables definition-level joining. Neutral expressions can
// still produce containers, such as an optional predicate.
type CaptureClass uint8

const (
	CaptureClass_Neutral CaptureClass = iota
	CaptureClass_Text
	CaptureClass_Structural
)

// Structural wins over text and text wins over neutral.
func (c CaptureClass) combine(other CaptureClass) CaptureClass {
	if other > c {
		return other
	}
	return c
}

// classifyCapture inspects syntax without following rule references
// or looking inside predicates.  It does not change the expression.
func classifyCapture(expr AstNode) CaptureClass {
	switch e := expr.(type) {
	case *LiteralNode, *CharsetNode, *ClassNode, *RangeNode, *AnyNode:
		return CaptureClass_Text
	case *IdentifierNode:
		if e.Value == "EOF" {
			return CaptureClass_Neutral
		}
		return CaptureClass_Structural
	case *AndNode, *NotNode:
		return CaptureClass_Neutral
	case *LabeledNode:
		// A recovery target is a rule reference even on normal success.
		return CaptureClass_Structural
	case *ListNode, *CaptureNode:
		return CaptureClass_Structural
	case *SequenceNode:
		result := CaptureClass_Neutral
		for _, item := range e.Items {
			result = result.combine(classifyCapture(item))
		}
		return result
	case *ChoiceNode:
		return classifyCapture(e.Left).combine(classifyCapture(e.Right))
	case *ZeroOrMoreNode:
		return classifyCapture(e.Expr)
	case *OneOrMoreNode:
		return classifyCapture(e.Expr)
	case *OptionalNode:
		return classifyCapture(e.Expr)
	case *LexNode:
		return classifyCapture(e.Expr)
	case *PrecedenceNode:
		return classifyCapture(e.Expr)
	default:
		panic(fmt.Sprintf("classifyCapture: unknown node type %T", e))
	}
}
