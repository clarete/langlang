package typescript

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/clarete/langlang/go"
	"github.com/clarete/langlang/go/corpus"

	"github.com/stretchr/testify/require"
)

const (
	grammarPath = "../../../grammars/typescript.peg"
	testdataDir = "../../../testdata/typescript"
)

func TestTypeScriptTestFiles(t *testing.T) {
	matcher, err := langlang.MatcherFromFilePath(grammarPath)
	require.NoError(t, err)
	corpus.RunTestFiles(t, matcher, testdataDir, ".ts")
}

func TestTypeScriptSnippets(t *testing.T) {
	matcher, err := langlang.MatcherFromFilePath(grammarPath)
	require.NoError(t, err)
	tests := []struct {
		name  string
		input string
	}{
		{"let with type", "let x: number = 5;\n"},
		{"const with type", "const name: string = \"hello\";\n"},
		{"micro sign identifier", "const µs = 1000;\n"},
		{"Greek mu identifier", "const μ = 0.000001;\n"},
		{"function with types", "function add(a: number, b: number): number { return a + b; }\n"},
		{"function overload signatures", "function choose(value: string): string;\nfunction choose(value: number): number;\nfunction choose(value: string | number): string | number { return value; }\n"},
		{"ambient function signature", "function ambient(value: string): void;\n"},
		{"export default ambient function", "export default function setup(options: Options): void;\n"},
		{"optional param", "function f(x?: string): void {}\n"},
		{"rest param typed", "function f(...args: string[]): void {}\n"},
		{"arrow with type", "const f = (x: number): number => x * 2;\n"},
		{"generic function", "function id<T>(x: T): T { return x; }\n"},
		{"interface", "interface Foo { x: number; y: string; }\n"},
		{"interface nested generics", "interface Filters { first: Required<SearchOptions<string>>; second: Required<SearchOptions<string>>; }\n"},
		{"interface repeated nested generics", "interface Filters {\n" + strings.Repeat("    field: Required<SearchOptions<string>>;\n", 20) + "}\n"},
		{"interface computed property", "interface State { [FEATURE.shortName]: Feature; [TOKEN]?: string; }\n"},
		{"interface computed method", "interface IterableState { [Symbol.iterator](): Iterator<string>; }\n"},
		{"interface this predicate", "interface Result { isOk(): this is ResultOk; }\n"},
		{"type alias", "type ID = string | number;\n"},
		{"type alias object", "type Point = { x: number; y: number };\n"},
		{"type object getter signature", "type Node = { get liveId(): string | undefined };\n"},
		{"type object computed method", "type IterableNode = { [Symbol.iterator](): IterableIterator<Node> };\n"},
		{"type property named readonly", "type Options = { readonly?: boolean };\n"},
		{"enum", "enum Color { Red, Green, Blue }\n"},
		{"const enum", "const enum Dir { Up, Down, Left, Right }\n"},
		{"string enum", "enum Status { Active = \"ACTIVE\", Inactive = \"INACTIVE\" }\n"},
		{"keyword enum members", "enum Token { default = 'default', function = 'function', true = 'true', delete = 'delete' }\n"},
		{"class with types", "class Foo { x: number; constructor(x: number) { this.x = x; } }\n"},
		{"abstract class", "abstract class Shape { abstract area(): number; }\n"},
		{"as expression", "let s = value as string;\n"},
		{"type assertion angle", "let n = <number>x;\n"},
		{"import type", "import type { Foo } from \"bar\";\n"},
		{"import with attributes", "import tokens from './tokens.json' with { type: 'json' };\n"},
		{"side effect import with attributes", "import './tokens.json' with { type: 'json' };\n"},
		{"export interface", "export interface Config { debug: boolean; }\n"},
		{"export type", "export type ID = string;\n"},
		{"namespace", "namespace Util { export function f(): void {} }\n"},
		{"dotted namespace", "export namespace google.protobuf { export interface Message { id: string; } }\n"},
		{"declare var", "declare var x: number;\n"},
		{"declare function", "declare function f(x: string): void;\n"},
		{"generic class", "class Box<T> { value: T; constructor(v: T) { this.value = v; } }\n"},
		{"covariant class parameter", "class Box<out T> { value!: T; }\n"},
		{"contravariant type parameter", "type Consumer<in T> = (value: T) => void;\n"},
		{"invariant interface parameter", "interface Slot<in out T extends Value> { value: T; }\n"},
		{"union type", "let val: string | number = \"hello\";\n"},
		{"comment before leading union", "type Feature =\n  // reserved for tests\n  | 'internal'\n  | 'public';\n"},
		{"comment before else", "if (ready) { run(); }\n// fallback\nelse { wait(); }\n"},
		{"comment before first switch case", "switch (kind) {\n  // first case\n  case 1: break;\n  default: break;\n}\n"},
		{"comment before closing parenthesis", "const supported = (\n  value !== 'attachment' // attachments need a separate flow\n);\n"},
		{"template comment delimiters", "const filter = value ? `path:*/${value}/*` : `path:*/${other}/*`;\n"},
		{"regex ending in escaped slashes in template interpolation", "describe('x', () => { it.each`\n  ${true} | ${'foreign'} | ${/^https:\\/\\//}\n`(() => {}); });\n"},
		{"division in template interpolation", "const ratio = `${left / right}`;\n"},
		{"regex literal with spaces", "const parts = line.split(/ *, */);\n"},
		{"regex literal with escaped dot", "const frames = lines.filter((entry) => !/ *at Object\\.getElementError/.test(entry));\n"},
		{"generic function type", "type Mapper = <T extends Value>(value: T) => T;\n"},
		{"generic assertion function type", "const assertValue: <N extends Name>(value: unknown, name: N) => asserts value is Config<N> = (value, name) => {};\n"},
		{"const generic function type", "type Mapper = <const T extends Value>(value: T) => T;\n"},
		{"constructor type", "type Factory = new (value: string) => Widget;\n"},
		{"abstract constructor type", "type Factory = abstract new (...args: any[]) => Widget;\n"},
		{"generic constructor type", "type Factory = new <Args extends unknown[] = []>(...args: Args) => Widget<Args>;\n"},
		{"constructor type in assertion", "const grown = new (array.constructor as new (length: number) => T)(length);\n"},
		{"intersection type", "type AB = A & B;\n"},
		{"tuple type", "let t: [string, number] = [\"a\", 1];\n"},
		{"array type", "let arr: number[] = [1, 2, 3];\n"},
		{"non-null assertion", "let x = obj!.prop;\n"},
		{"keyof", "type Keys = keyof { a: 1; b: 2 };\n"},
		{"typeof in type", "type T = typeof someVar;\n"},
		{"import type in parameter", "function f(x: typeof import('pkg')): void {}\n"},
		{"qualified import type in return", "function f(): typeof import('pkg').value { return value; }\n"},
		{"generic qualified import type", "type Scale = import('d3-scale').ScaleQuantize<string>;\n"},
		{"ambient global", "export {}; declare global { interface Window { x: string; } }\n"},
		{"ambient module declaration", "declare module 'pkg';\n"},
		{"type star re-export", "export type * from './types';\n"},
		{"named type star re-export", "export type * as Types from './types';\n"},
		{"explicit this parameter", "function f(this: Context, x: number): void {}\n"},
		{"explicit this in function type", "type F = (this: Context, x: number) => void;\n"},
		{"typed catch unknown", "try {} catch (error: unknown) {}\n"},
		{"typed catch any", "try {} catch (error: any) {}\n"},
		{"destructured catch", "try { run(); } catch ({ message }) { report(message); }\n"},
		{"brace in destructured parameter default", "const malformed = ({ input = '{not json', output = '{not json' }: { input?: string; output?: string } = {}) => input;\n"},
		{"bracket in array binding string default", "const [item = ']'] = values;\n"},
		{"postfix assertion", "const id = nextId++ as NodeId;\n"},
		{"qualified object type in assertion", "const value = object.metrics?.[metric as keyof typeof object.metrics];\n"},
		{"plain object keyword type", "let value: object = {};\n"},
		{"negative numeric parameter type", "function move(direction: -1 | 1): void {}\n"},
		{"negative numeric arrow parameter type", "const move = (direction: 1 | -1) => {};\n"},
		{"typed object method return", "const codec = { encode(message: Msg, writer: Writer = make()): Writer { return writer; } };\n"},
		{"generic object method", "const codec = { create<T>(value: T): T { return value; } };\n"},
		{"generic type call signature", "type Registry = { <const T extends Config>(value: T): Result<T>; };\n"},
		{"comment before typed parameter", "const f = (\n  // parameter comment\n  x: number,\n): void => {};\n"},
		{"comment before destructured parameter", "const f = (\n  /** options */\n  {enabled, staleTime = FIVE_MINUTES}: Options = {},\n): void => {};\n"},
		{"comment before chained call", "const x = [1]\n  // keep sorting\n  .sort((a, b) => a - b);\n"},
		{"comment before chained catch", "const x = foo()\n  // handle failure\n  .catch(() => undefined);\n"},
		{"conditional type", "type IsStr<T> = T extends string ? true : false;\n"},
		{"mapped type", "type RO<T> = { readonly [K in keyof T]: T[K] };\n"},
		{"mapped type remove optional", "type RequiredFields<T> = { [K in keyof T]-?: T[K] };\n"},
		{"mapped type remove readonly", "type Mutable<T> = { -readonly [K in keyof T]: T[K] };\n"},
		{"mapped type add modifiers", "type Locked<T> = { +readonly [K in keyof T]+?: T[K] };\n"},
		{"satisfies", "const cfg = {} satisfies Config;\n"},
		{"implements", "class Foo implements Bar { x: number = 0; }\n"},
		{"extends generic", "interface Foo<T extends string> { val: T; }\n"},
		{"default type param", "type Container<T = string> = { value: T };\n"},
		{"class access modifiers", "class C { public a: number = 0; private b: string = \"\"; protected c: boolean = true; }\n"},
		{"definite assignment", "let x!: number;\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			corpus.AssertParsesAll(t, matcher, []byte(tt.input), tt.name)
		})
	}
}

func TestTypeScriptAssertionPrecedence(t *testing.T) {
	matcher, err := langlang.MatcherFromFilePath(grammarPath)
	require.NoError(t, err)
	for _, tt := range []struct {
		input string
		head  string
		tail  string
	}{
		{"a + b as T", "a + b", ""},
		{"a as T + b", "a", "+ b"},
		{"a * b satisfies T", "a * b", ""},
		{"a satisfies T + b", "a", "+ b"},
		{"a < b as T", "a", ""},
		{"a as T < b", "a", "< b"},
		{"a << b as T", "a << b", ""},
		{"1 + 2 as number / 3", "1 + 2", "/ 3"},
		{"nextId++ as NodeId", "nextId++", ""},
	} {
		t.Run(tt.input, func(t *testing.T) {
			input := []byte("const value = " + tt.input + ";")
			tree, consumed, err := matcher.Match(input)
			require.NoError(t, err)
			require.Equal(t, len(input), consumed)
			root, ok := tree.Root()
			require.True(t, ok)
			var heads, tails []string
			tree.Visit(root, func(id langlang.NodeID) bool {
				if tree.Type(id) == langlang.NodeType_Node {
					switch tree.Name(id) {
					case "ShiftExpression":
						heads = append(heads, tree.Text(id))
					case "TsAfterAssertion":
						tails = append(tails, tree.Text(id))
					}
				}
				return true
			})
			require.NotEmpty(t, heads)
			require.Equal(t, tt.head, heads[0])
			if tt.tail != "" {
				require.Contains(t, tails, tt.tail)
			}
		})
	}
}

func TestTypeScriptRejectsInvalidInterfaceMembers(t *testing.T) {
	matcher, err := langlang.MatcherFromFilePath(grammarPath)
	require.NoError(t, err)
	for _, input := range []string{
		"interface X { ??? }",
		"interface X { value: ; }",
		"interface X { method( }",
	} {
		t.Run(input, func(t *testing.T) {
			_, consumed, err := matcher.Match([]byte(input))
			require.True(t, err != nil || consumed != len(input), "accepted invalid interface: %q", input)
		})
	}
}

func BenchmarkParser(b *testing.B) {
	matcher, err := langlang.MatcherFromFilePath(grammarPath)
	if err != nil {
		b.Fatalf("failed to create matcher: %v", err)
	}

	entries, err := os.ReadDir(testdataDir)
	if err != nil {
		b.Fatalf("failed to read testdata dir: %v", err)
	}
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".ts" {
			continue
		}
		data, err := os.ReadFile(filepath.Join(testdataDir, entry.Name()))
		if err != nil {
			b.Fatalf("failed to read %s: %v", entry.Name(), err)
		}
		b.Run(entry.Name(), func(b *testing.B) {
			b.SetBytes(int64(len(data)))
			for i := 0; i < b.N; i++ {
				_, _, err := matcher.Match(data)
				if err != nil {
					b.Fatalf("match error on %s: %v", entry.Name(), err)
				}
			}
		})
	}
}
