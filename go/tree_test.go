package langlang

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestTreeColumnsSurviveGrowthAndCopy(t *testing.T) {
	tr := newTree(1)
	tr.bindStrings([]string{"Item", "Missing", "expected item"})
	tr.bindInput([]byte("a\nβ"))
	first := tr.AddNamedString(0, 0, 1)
	second := tr.AddNamedString(0, 2, 4)
	recovery := tr.AddErrorWithChild(1, 2, second, 2, 4)
	missing := tr.AddError(1, 2, 4, 4)
	root := tr.AddSequence([]NodeID{first, recovery, missing}, 0, 4)
	tr.SetRoot(root)

	snapshot := tr.Copy()
	tr.reset()
	_, ok := tr.Root()
	require.False(t, ok)
	tr.bindInput([]byte("new"))
	for i := 0; i < 10; i++ {
		tr.AddSequence([]NodeID{tr.AddError(0, 0, 0, 3)}, 0, 3)
	}

	id, ok := snapshot.Root()
	require.True(t, ok)
	require.Equal(t, root, id)
	require.Equal(t, []NodeID{first, recovery, missing}, snapshot.Children(root))
	_, ok = snapshot.Child(root)
	require.False(t, ok)
	require.Empty(t, snapshot.Name(root))
	require.Equal(t, "Item", snapshot.Name(first))
	require.Empty(t, snapshot.Message(first))
	require.Equal(t, "a", snapshot.Text(first))
	require.Equal(t, NodeType_Error, snapshot.Type(recovery))
	require.Equal(t, "Missing", snapshot.Name(recovery))
	require.Equal(t, "expected item", snapshot.Message(recovery))
	require.Equal(t, []NodeID{second}, snapshot.Children(recovery))
	require.Equal(t, "β", snapshot.Text(second))
	require.Equal(t, NewSpan(NewLocation(2, 1, 2), NewLocation(2, 2, 4)), snapshot.Span(second))
	require.Nil(t, snapshot.Children(missing))
	_, ok = snapshot.Child(missing)
	require.False(t, ok)
}

func BenchmarkTreeChildren(b *testing.B) {
	tr := newTree(256)
	items := make([]NodeID, 100)
	for i := range items {
		items[i] = tr.AddNamedString(0, i, i+1)
	}
	root := tr.AddSequence(items, 0, len(items))
	var visit func(Tree, NodeID) int
	visit = func(t Tree, id NodeID) int {
		count := 1
		for _, child := range t.Children(id) {
			count += visit(t, child)
		}
		return count
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if count := visit(tr, root); count != 201 {
			b.Fatalf("visited %d nodes", count)
		}
	}
}
