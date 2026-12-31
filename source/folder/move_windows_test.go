package folder

import (
	"os"
	"path/filepath"
	"testing"
)

func TestActualMoveFileExWNoOverwrite(t *testing.T) {
	root := t.TempDir()
	a := filepath.Join(root, "测试中文.mp4")
	b := filepath.Join(root, "already.mp4")
	if e := os.WriteFile(a, []byte("a"), 0600); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(b, []byte("b"), 0600); e != nil {
		t.Fatal(e)
	}
	if e := moveNoReplace(a, b); e == nil {
		t.Fatal("unexpected overwrite")
	}
	if v, e := os.ReadFile(a); e != nil || string(v) != "a" {
		t.Fatal(e)
	}
	if v, e := os.ReadFile(b); e != nil || string(v) != "b" {
		t.Fatal(e)
	}
	c := filepath.Join(root, "new.mp4")
	if e := moveNoReplace(a, c); e != nil {
		t.Fatal(e)
	}
	if v, e := os.ReadFile(c); e != nil || string(v) != "a" {
		t.Fatal(e)
	}
}
