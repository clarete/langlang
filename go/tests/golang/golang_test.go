package golang

import (
	"fmt"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/clarete/langlang/go"

	"github.com/stretchr/testify/require"
)

const (
	grammarPath = "../../../grammars/go.peg"
	corpusRoot  = "../.."
)

var goSnippets = []struct {
	name string
	src  string
}{
	{"package-import-func", "package p\nimport \"fmt\"\nfunc main(){fmt.Println(1)}\n"},
	{"struct-interface", "package p\ntype S struct{N int}\ntype I interface{M()}\n"},
	{"generic-func", "package p\nfunc Sum[T ~int|~int64](xs []T) T { var z T; for _,v := range xs { z += v }; return z }\n"},
	{"select-chan", "package p\nfunc f(ch chan int){ select { case v := <-ch: _ = v; default: } }\n"},
	{"type-switch", "package p\nfunc f(x any){ switch v := x.(type) { case int: _ = v; default: } }\n"},
	{"supplementary-letter-identifier", "package p\nvar 𐐀 = 1\n"},
	// Go's parser accepts this array type; type checking rejects the conversion.
	{"ellipsis-array-conversion", "package p\nvar _ = [ ... /* comment */ ]byte(\"foo\")\n"},
}

func TestGoGrammarDifferentialSnippets(t *testing.T) {
	cfg := langlang.NewConfig()
	cfg.SetBool("grammar.handle_spaces", false)
	matcher, err := langlang.MatcherFromFilePathWithConfig(grammarPath, cfg)
	require.NoError(t, err)
	fset := token.NewFileSet()
	for _, tc := range goSnippets {
		t.Run(tc.name, func(t *testing.T) {
			data := []byte(tc.src)
			_, stdErr := parser.ParseFile(fset, tc.name+".go", data, parser.AllErrors|parser.ParseComments)
			if stdErr != nil {
				t.Fatalf("stdlib parser rejected snippet %s: %v", tc.name, stdErr)
			}
			_, n, err := matcher.Match(data)
			if err != nil {
				t.Fatalf("langlang grammar rejected snippet %s: %v", tc.name, err)
			}
			if n != len(data) {
				t.Fatalf("langlang parser did not consume all snippet input %s: consumed %d of %d", tc.name, n, len(data))
			}
		})
	}
}

// Older go/parser versions reject method type parameters during parsing;
// newer versions leave that check to the type checker. Keep this acceptance
// test separate from the version-dependent parser comparison.
func TestGoGrammarMethodTypeParameters(t *testing.T) {
	cfg := langlang.NewConfig()
	cfg.SetBool("grammar.handle_spaces", false)
	matcher, err := langlang.MatcherFromFilePathWithConfig(grammarPath, cfg)
	require.NoError(t, err)

	source := []byte("package p\ntype S[T any] struct{}\nfunc (s S[T]) M[U any](u U) {}\n")
	_, n, err := matcher.Match(source)
	require.NoError(t, err)
	require.Equal(t, len(source), n)
}

func TestGoGrammarNumericSeparators(t *testing.T) {
	cfg := langlang.NewConfig()
	cfg.SetBool("grammar.handle_spaces", false)
	matcher, err := langlang.MatcherFromFilePathWithConfig(grammarPath, cfg)
	require.NoError(t, err)

	for _, literal := range []string{
		"1_2", "0_7", "0b_1", "0o_7", "0x_1", "1.2_3", "1e1_2", "0x1_f.fp1_2", "1_2i",
		"1__2", "0__7", "0b1__0", "0o7__1", "0x1__2", "1e1__2",
		"1_", "0b_", "0x_", "1_.0", "1._0", "1e_2", "0x1__fp2", "0x1p1__2", "1__2i",
	} {
		t.Run(literal, func(t *testing.T) {
			data := []byte("package p\nvar _ = " + literal + "\n")
			_, stdErr := parser.ParseFile(token.NewFileSet(), literal+".go", data, parser.AllErrors)
			_, n, llErr := matcher.Match(data)
			if (llErr == nil && n == len(data)) != (stdErr == nil) {
				t.Fatalf("acceptance differs for %s: go/parser=%v langlang=%v consumed=%d/%d", literal, stdErr, llErr, n, len(data))
			}
		})
	}
}

func TestGoGrammarExpressionPrecedence(t *testing.T) {
	cfg := langlang.NewConfig()
	cfg.SetBool("grammar.handle_spaces", false)
	matcher, err := langlang.MatcherFromFilePathWithConfig(grammarPath, cfg)
	require.NoError(t, err)

	for _, tc := range []struct {
		expression string
		parent     string
		child      string
		want       []string
	}{
		{"a + b * c - d", "AddExpr", "MulExpr", []string{"a", "b * c", "d"}},
		{"a - b - c", "AddExpr", "MulExpr", []string{"a", "b", "c"}},
		{"a << b + c", "AddExpr", "MulExpr", []string{"a << b", "c"}},
		{"a || b && c", "LogicalOrExpr", "LogicalAndExpr", []string{"a", "b && c"}},
		{"-a * b", "MulExpr", "UnaryExpr", []string{"-a", "b"}},
	} {
		t.Run(tc.expression, func(t *testing.T) {
			data := []byte("package p\nvar _ = " + tc.expression + "\n")
			tree, n, err := matcher.Match(data)
			require.NoError(t, err)
			require.Equal(t, len(data), n)
			root, ok := tree.Root()
			require.True(t, ok)

			var find func(langlang.NodeID) (langlang.NodeID, bool)
			find = func(id langlang.NodeID) (langlang.NodeID, bool) {
				if tree.Type(id) == langlang.NodeType_Node && tree.Name(id) == tc.parent {
					return id, true
				}
				for _, child := range tree.Children(id) {
					if found, ok := find(child); ok {
						return found, true
					}
				}
				return 0, false
			}
			parent, ok := find(root)
			require.True(t, ok, "missing %s", tc.parent)

			var got []string
			var collect func(langlang.NodeID)
			collect = func(id langlang.NodeID) {
				if tree.Type(id) == langlang.NodeType_Node && tree.Name(id) == tc.child {
					got = append(got, strings.TrimSpace(tree.Text(id)))
					return
				}
				for _, child := range tree.Children(id) {
					collect(child)
				}
			}
			for _, child := range tree.Children(parent) {
				collect(child)
			}
			require.Equal(t, tc.want, got)
		})
	}
}

func TestGoGrammarDifferentialAgainstStdlibFullCorpus(t *testing.T) {
	cfg := langlang.NewConfig()
	cfg.SetBool("grammar.handle_spaces", false)
	matcher, err := langlang.MatcherFromFilePathWithConfig(grammarPath, cfg)
	require.NoError(t, err)
	files := collectGoFiles(corpusRoot)
	fset := token.NewFileSet()
	for _, filename := range files {
		rel := strings.TrimPrefix(filename, corpusRoot+"/")
		t.Run(rel, func(t *testing.T) {
			data, err := os.ReadFile(filename)
			if err != nil {
				t.Fatalf("failed to read %s: %v", rel, err)
			}

			_, stdErr := parser.ParseFile(fset, filename, data, parser.AllErrors|parser.ParseComments)
			if stdErr != nil {
				t.Fatalf("stdlib parser rejected file %s: %v", rel, stdErr)
			}

			tree, n, err := matcher.Match(data)
			if err != nil {
				t.Errorf("langlang grammar rejected file %s: %v", rel, err)
				if perr, ok := err.(langlang.ParsingError); ok {
					loc := tree.Location(perr.End)
					t.Logf("  error at %d:%d: %s", loc.Line, loc.Column, perr.Message)
				}
				return
			}
			if n != len(data) {
				t.Errorf("langlang parser did not consume all input for %s: consumed %d of %d bytes", rel, n, len(data))
			}
		})
	}
}

var sampledCorpusFiles = []string{
	"../../api.go",
	"../../grammar_import.go",
	"../../grammar_parser_bootstrap.go", // that bytecode table is big
	"../../query_analysis.go",
	"../../tests/arithmetic_leftrec/arithmetic_test.go",
}

// BenchmarkParser benchmarks the langlang matcher on Go snippets and
// real .go files.  This follows the naming convention used by the
// other benchmark suites so the rb script can pick it up.
func BenchmarkParser(b *testing.B) {
	cfg := langlang.NewConfig()
	cfg.SetBool("grammar.handle_spaces", false)
	matcher, err := langlang.MatcherFromFilePathWithConfig(grammarPath, cfg)
	if err != nil {
		b.Fatalf("failed to create matcher: %v", err)
	}
	for _, tc := range goSnippets {
		data := []byte(tc.src)
		b.Run(tc.name, func(b *testing.B) {
			b.SetBytes(int64(len(data)))
			for i := 0; i < b.N; i++ {
				_, _, err := matcher.Match(data)
				if err != nil {
					b.Fatalf("match error: %v", err)
				}
			}
		})
	}
	for _, filename := range sampledCorpusFiles {
		data, err := os.ReadFile(filename)
		if err != nil {
			b.Fatalf("failed to read %s: %v", filename, err)
		}
		rel := strings.TrimPrefix(filename, corpusRoot+"/")
		b.Run("file/"+rel, func(b *testing.B) {
			b.SetBytes(int64(len(data)))
			for i := 0; i < b.N; i++ {
				_, _, err := matcher.Match(data)
				if err != nil {
					b.Fatalf("match error on %s: %v", rel, err)
				}
			}
		})
	}
}

// BenchmarkStdlib benchmarks Go's standard library parser on the same
// inputs, for comparison with BenchmarkParser.
func BenchmarkStdlib(b *testing.B) {
	fset := token.NewFileSet()
	for _, tc := range goSnippets {
		data := []byte(tc.src)
		b.Run(tc.name, func(b *testing.B) {
			b.SetBytes(int64(len(data)))
			for i := 0; i < b.N; i++ {
				_, err := parser.ParseFile(fset, tc.name+".go", data, parser.AllErrors|parser.ParseComments)
				if err != nil {
					b.Fatalf("stdlib parse error: %v", err)
				}
			}
		})
	}
	for _, filename := range sampledCorpusFiles {
		data, err := os.ReadFile(filename)
		if err != nil {
			b.Fatalf("failed to read %s: %v", filename, err)
		}
		rel := strings.TrimPrefix(filename, corpusRoot+"/")
		b.Run("file/"+rel, func(b *testing.B) {
			b.SetBytes(int64(len(data)))
			for i := 0; i < b.N; i++ {
				_, err := parser.ParseFile(fset, filename, data, parser.AllErrors|parser.ParseComments)
				if err != nil {
					b.Fatalf("stdlib parse error on %s: %v", rel, err)
				}
			}
		})
	}
}

func collectGoFiles(root string) []string {
	var files []string
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if filepath.Ext(path) != ".go" {
			return nil
		}
		files = append(files, path)
		return nil
	})
	if err != nil {
		panic(fmt.Errorf("failed to walk corpus root %s: %v", root, err))
	}
	sort.Strings(files)
	if len(files) == 0 {
		panic(fmt.Errorf("no .go files found under %s", root))
	}
	return files
}
