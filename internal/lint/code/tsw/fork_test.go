//go:build !vale_nocode

package tsw

import (
	"errors"
	"testing"
)

// A module built from upstream's shim lacks the fork's node operations, so it
// is refused when it loads rather than at the first tree walk that needs one.
func TestLoadRefusesModuleWithoutForkExports(t *testing.T) {
	_, err := Load("empty", []byte("\x00asm\x01\x00\x00\x00"))
	if !errors.Is(err, ErrNotForkGrammar) {
		t.Fatalf("got %v, want ErrNotForkGrammar", err)
	}
}

func TestForkNodeOperations(t *testing.T) {
	lang := grammar(t, "go")
	src := []byte("package main\n\nimport \"fmt\"\n\nvar x = \"a\"\n")
	tree, err := lang.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	defer tree.Close()

	root := tree.RootNode()
	if root.Parent() != nil {
		t.Error("the root should have no parent")
	}
	if root.HasError() {
		t.Error("valid source should parse without an error")
	}

	imp := root.NamedChild(1)
	if imp == nil || imp.Type() != "import_declaration" {
		t.Fatalf("second named child = %v, want import_declaration", imp)
	}
	if parent := imp.Parent(); parent == nil || parent.Type() != "source_file" {
		t.Errorf("parent = %v, want source_file", parent)
	}

	// The `import` keyword is a child of its own, unnamed.
	if imp.ChildCount() <= imp.NamedChildCount() {
		t.Errorf("child count %d should exceed named child count %d", imp.ChildCount(), imp.NamedChildCount())
	}
	keyword := imp.Child(0)
	if keyword == nil || keyword.Type() != "import" || keyword.IsNamed() {
		t.Errorf("first child = %v, want the unnamed import keyword", keyword)
	}
	if !imp.IsNamed() {
		t.Error("an import declaration is named")
	}

	next := imp.NextSibling()
	if next == nil || next.StartByte() < imp.EndByte() {
		t.Errorf("next sibling = %v, want a node after the import", next)
	}
	if end := imp.EndPoint(); end.Row != 2 || end.Column != uint32(len(`import "fmt"`)) {
		t.Errorf("end point = %+v, want row 2, column %d", end, len(`import "fmt"`))
	}

	broken, err := lang.Parse([]byte("package main\n\nfunc ( {\n"))
	if err != nil {
		t.Fatal(err)
	}
	defer broken.Close()
	if !broken.RootNode().HasError() {
		t.Error("broken source should report an error")
	}
}
