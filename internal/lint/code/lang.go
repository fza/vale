package code

import (
	"fmt"
	"regexp"
	"strings"
	"sync"

	"github.com/vale-cli/vale/v3/internal/core"
	"github.com/vale-cli/vale/v3/internal/lint/code/tsw"
)

type padding func(string) int

// Language represents a supported programming language.
//
// NOTE: What about haskell, less, perl, php, powershell, r, sass, swift?
type Language struct {
	Delims *regexp.Regexp
	// Grammar names the tree-sitter grammar the language is parsed with; see
	// Grammar.
	Grammar string
	// Prefix matches a block comment's per-line decoration -- the ` *` that
	// starts each line of a JSDoc or Javadoc block.
	//
	// This is not the same thing as Cutset. Decoration is noise of a known
	// width that has to come off for the body to be valid markup; indentation
	// is meaningful and only its common part comes off. Conflating them is why
	// a cutset of " *" cannot work: `*` is both the decoration and Markdown's
	// list and emphasis marker, so a cutset wide enough to remove the noise
	// also eats a list.
	//
	// The match is blanked rather than deleted, which keeps every column where
	// it was and leaves the dedent below to remove the whitespace it becomes.
	Prefix  *regexp.Regexp
	Queries []core.Scope
	Cutset  string
	Padding padding
	// Literals are the queries that capture the strings a program prints to
	// a person, held apart from Queries because they run only where a rule
	// asks for them.
	Literals []core.Scope

	// SkipLiteral reports whether a captured string literal holds something
	// the compiler reads rather than something a person does.
	//
	// A language writes more than prose as a string: Go spells an import path
	// and a struct tag that way, and neither is ever read aloud. They are
	// structural, so they are dropped here rather than left for a rule to
	// exclude by pattern.
	SkipLiteral func(node *tsw.Node) bool

	// LiteralSection names a section a captured string literal's scope
	// carries after `literal`, or "" for none. A PHP attribute's argument is
	// `literal.attribute.line`: `scope: literal` still reads it, and a rule
	// that must not see the configuration an attribute holds writes
	// `literal & ~attribute`.
	LiteralSection func(node *tsw.Node) string

	// LiteralText names the node types inside a string literal that hold the
	// literal's own text. Every other child is code interpolated into it --
	// PHP's `{$order->id}`, a template literal's `${count}` -- and is masked
	// the way a code span in a comment is, so the sentence around it still
	// reads and keeps its columns. Nil for a language whose strings
	// interpolate nothing.
	LiteralText map[string]bool

	// Isolate blanks what a grammar must not read in a file that holds more
	// than its language: the template and style of a Vue single-file
	// component around its script blocks. Every byte keeps its position, so
	// what the grammar reports is already a line and column in the file.
	Isolate func(source []byte) []byte

	// Embedded are the further grammars a file holds besides this one, each
	// read over the same source with an Isolate of its own: the markup
	// comments and the style of a Svelte component around its scripts.
	Embedded []*Language
	// CodeFrames are the code a commented-out line is wrapped in before the
	// grammar reads it, tried in order: a PHP line needs its `<?php` opener,
	// a Go or Java statement a function around it. Nil reads the line alone.
	CodeFrames [][2]string
	// CodeSignal, set for a grammar that reads an ordinary sentence as code,
	// is what a commented-out line has to hold besides parsing. See
	// commented.go.
	CodeSignal *regexp.Regexp
	// CodeUnparsed marks a language read with another language's grammar, as
	// R is with Bash's: its CodeSignal alone decides what is code.
	CodeUnparsed bool

	// Directive matches a comment addressed to a tool -- a build constraint,
	// a linter suppression -- which is dropped rather than read. It is
	// matched against the comment as written, delimiter included.
	Directive *regexp.Regexp
	// Doc masks what the language's documentation convention marks as code:
	// the tags of Javadoc, the links of rustdoc. See doc.go.
	Doc func(string) []Mask
	// DocName is the name a documentation comment is expected to open with,
	// read from the node it precedes; nil for a language with no such
	// convention.
	DocName func(*tsw.Node, []byte) string

	// OpensWithName reports a documentation convention in which a comment
	// opens with the bare name of what it documents, the one position
	// backticks cannot reach. Go and the C family follow it; a language that
	// does not would have a comment's first word blanked whenever the line
	// below happened to use the same word.
	OpensWithName bool
	// LiveCode reports whether a comment holds code the build reads, by the
	// language's own convention: Go's cgo preamble, the C above `import "C"`.
	LiveCode func(*tsw.Node, []byte) bool
}

// GetLanguageFromExt returns a Language based on the given file extension.
func GetLanguageFromExt(ext string) (*Language, error) {
	lang, _, err := newLanguage(ext)
	return lang, err
}

// Grammars lists every grammar the language reads a file with: its own and
// those of the languages embedded in it, as a Svelte component is read with
// the TypeScript, Svelte and CSS grammars.
func (l *Language) Grammars() []string {
	var names []string
	if l.Grammar != "" {
		names = append(names, l.Grammar)
	}
	for _, embedded := range l.Embedded {
		for _, name := range embedded.Grammars() {
			if !core.StringInSlice(name, names) {
				names = append(names, name)
			}
		}
	}
	return names
}

// Names lists every grammar Vale reads, as grammars/build.sh names them.
func Names() []string {
	return []string{
		"bash", "c", "cpp", "csharp", "css", "elixir", "elm", "go", "java",
		"javascript", "julia", "kotlin", "lua", "php", "proto", "python",
		"ruby", "rust", "svelte", "toml", "tsx", "typescript", "yaml",
	}
}

// Extensions lists every file extension a grammar reads, as languageFor
// knows them.
func Extensions() []string {
	return []string{
		".go", ".rs", ".py", ".rb", ".ex", ".cpp", ".c", ".cs", ".js", ".jsx",
		".hs", ".jl", ".java", ".kt", ".lua", ".php", ".ts", ".tsx", ".proto",
		".qml", ".r", ".yml", ".yaml", ".toml", ".css",
		".vue", ".svelte", ".sh", ".bash", ".zsh", ".ksh", ".mk", ".mak", ".make",
	}
}

// FileNames maps each bare file name a grammar reads, a build file named
// rather than suffixed, to the extension it is read as; see
// core.FormatByFilename.
func FileNames() map[string]string {
	return map[string]string{"Makefile": ".mk", "makefile": ".mk", "GNUmakefile": ".mk"}
}

// A NotInstalledError is a grammar the configuration has no module for.
type NotInstalledError struct {
	Name string
}

func (e *NotInstalledError) Error() string {
	return fmt.Sprintf("grammar %q is not installed; add 'Grammars = %s' to .vale.ini and run 'vale sync'", e.Name, e.Name)
}

// Loader finds the module for a grammar by name: the bytes of
// `<name>.wasm`, as grammars/build.sh writes it. The linter sets it from the
// configuration, which knows where grammars are installed.
var Loader = func(name string) ([]byte, error) {
	return nil, &NotInstalledError{Name: name}
}

// grammars holds each grammar's load: compiling a module is the costly
// step, and every file of a language shares the result.
var grammars sync.Map // name -> *grammarLoad

// A grammarLoad compiles a grammar once, however many files ask for it at
// the same time. A second compile of the same module in the shared runtime
// can hand a caller a module whose entry points aren't ready yet, which
// panics in the runtime.
type grammarLoad struct {
	once sync.Once
	lang *tsw.Language
	err  error
}

// Grammar returns the compiled grammar of the given name, loading it on
// first use.
func Grammar(name string) (*tsw.Language, error) {
	if !tsw.Built {
		return nil, tsw.ErrNotBuilt
	}
	v, _ := grammars.LoadOrStore(name, &grammarLoad{})
	l := v.(*grammarLoad) //nolint:errcheck // only *grammarLoad is stored
	l.once.Do(func() {
		wasm, err := Loader(name)
		if err == nil {
			l.lang, err = tsw.Load(name, wasm)
		}
		l.err = err
	})
	if l.err != nil {
		// Try again next time: a long run may see the grammar installed.
		grammars.CompareAndDelete(name, l)
	}
	return l.lang, l.err
}

// newLanguage returns the language for ext and the extension it was found
// under: ext itself when a grammar is specific to it, as the TSX grammar is
// to `.tsx`, else the normed extension it shares with others.
func newLanguage(ext string) (*Language, string, error) {
	ext = strings.ToLower(ext)
	if lang := languageFor(ext); lang != nil {
		return lang, ext, nil
	}
	if normed := core.GetNormedExt(ext); normed != "" {
		if lang := languageFor(normed); lang != nil {
			return lang, normed, nil
		}
	}
	return nil, "", fmt.Errorf("unsupported extension: '%s'", ext)
}

// languageFor returns the language whose grammar reads ext, or nil.
func languageFor(ext string) *Language {
	switch ext {
	case ".go":
		return Go()
	case ".rs":
		return Rust()
	case ".py":
		return Python()
	case ".rb":
		return Ruby()
	case ".ex":
		return Elixir()
	case ".cpp":
		return Cpp()
	case ".c":
		return C()
	case ".cs":
		return CSharp()
	case ".js", ".jsx":
		return JavaScript()
	case ".hs":
		return Haskell()
	case ".jl":
		return Julia()
	case ".java":
		return Java()
	case ".kt":
		return Kotlin()
	case ".lua":
		return Lua()
	case ".php":
		return PHP()
	case ".ts":
		return TypeScript()
	case ".tsx":
		return Tsx()
	case ".vue":
		return Vue()
	case ".svelte":
		return Svelte()
	case ".proto":
		return Protobuf()
	case ".qml":
		return QML()
	case ".r":
		return R()
	case ".yml", ".yaml":
		return YAML()
	case ".toml":
		return TOML()
	case ".css":
		return CSS()
	case ".sh":
		return Shell()
	case ".mk":
		return Makefile()
	default:
		return nil
	}
}
