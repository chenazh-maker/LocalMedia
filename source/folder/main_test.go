package folder

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func put(t *testing.T, p string, s string) {
	t.Helper()
	if e := os.WriteFile(p, []byte(s), 0600); e != nil {
		t.Fatal(e)
	}
}
func testMove(a, b string) error {
	if _, e := os.Lstat(b); !os.IsNotExist(e) {
		return fmt.Errorf("exists")
	}
	return os.Rename(a, b)
}
func TestPlanExecutionAndNoOverwrite(t *testing.T) {
	root := t.TempDir()
	report := t.TempDir()
	names := []string{"ABC-123UC 中文标题.版本一.mp4", "保留 空格.MP4", "DUP.mp4", "DUP.mkv", "HAS-SIDE.mp4", "HAS-SIDE.nfo", "EXIST.mp4", "A.txt", "zero.mp4"}
	for _, n := range names {
		if n == "zero.mp4" {
			put(t, filepath.Join(root, n), "")
		} else {
			put(t, filepath.Join(root, n), n)
		}
	}
	if e := os.Mkdir(filepath.Join(root, "EXIST"), 0700); e != nil {
		t.Fatal(e)
	}
	if e := os.Mkdir(filepath.Join(root, "nested"), 0700); e != nil {
		t.Fatal(e)
	}
	put(t, filepath.Join(root, "nested", "already.mp4"), "nested")
	p, ri, e := plan(root)
	if e != nil {
		t.Fatal(e)
	}
	a := ready(p)
	if len(a) != 2 {
		t.Fatalf("ready %v", p)
	}
	for _, x := range a {
		if filepath.Base(x.Folder) != strings.TrimSuffix(filepath.Base(x.Source), filepath.Ext(x.Source)) {
			t.Fatal(x)
		}
	}
	if e = preview(report, p); e != nil {
		t.Fatal(e)
	}
	for _, n := range names {
		if _, e := os.Stat(filepath.Join(root, n)); e != nil {
			t.Fatal("preview changed", n, e)
		}
	}
	if _, e = os.Stat(a[0].Folder); !os.IsNotExist(e) {
		t.Fatal("preview created folder")
	}
	if e = execute(root, ri, p, report, testMove, io.Discard); e != nil {
		t.Fatal(e)
	}
	for _, x := range a {
		data, e := os.ReadFile(x.Destination)
		if e != nil || string(data) != filepath.Base(x.Source) {
			t.Fatal("moved data changed", e)
		}
		if _, e = os.Stat(x.Source); !os.IsNotExist(e) {
			t.Fatal("source still exists")
		}
	}
	for _, n := range names[2:] {
		if _, e := os.Stat(filepath.Join(root, n)); e != nil {
			t.Fatal("skipped file changed", n, e)
		}
	}
	if b, e := os.ReadFile(filepath.Join(root, "nested", "already.mp4")); e != nil || string(b) != "nested" {
		t.Fatal("nested touched")
	}
	if p2, _, e := plan(root); e != nil || len(ready(p2)) != 0 {
		t.Fatal("rerun not safe", p2, e)
	}
}
func TestPlanChangesAbort(t *testing.T) {
	root := t.TempDir()
	report := t.TempDir()
	put(t, filepath.Join(root, "A.mp4"), "a")
	p, ri, e := plan(root)
	if e != nil {
		t.Fatal(e)
	}
	put(t, filepath.Join(root, "A.srt"), "side")
	if err := execute(root, ri, p, report, testMove, io.Discard); err == nil {
		t.Fatal("changed plan not blocked")
	}
	if _, e := os.Stat(filepath.Join(root, "A.mp4")); e != nil {
		t.Fatal(e)
	}
	if _, e := os.Stat(filepath.Join(root, "A")); !os.IsNotExist(e) {
		t.Fatal("folder created")
	}
}
func TestMoveFailureStopsAndLeavesSource(t *testing.T) {
	root := t.TempDir()
	report := t.TempDir()
	put(t, filepath.Join(root, "A.mp4"), "a")
	put(t, filepath.Join(root, "B.mp4"), "b")
	p, ri, e := plan(root)
	if e != nil {
		t.Fatal(e)
	}
	calls := 0
	if err := execute(root, ri, p, report, func(a, b string) error { calls++; return fmt.Errorf("simulated permission denial") }, io.Discard); err == nil || calls != 1 {
		t.Fatal("failure not held")
	}
	for _, n := range []string{"A.mp4", "B.mp4"} {
		if _, e = os.Stat(filepath.Join(root, n)); e != nil {
			t.Fatal("source disappeared")
		}
	}
	if _, e = os.Stat(filepath.Join(root, "B")); !os.IsNotExist(e) {
		t.Fatal("continued after failure")
	}
}
func TestExistingDestinationNeverUsed(t *testing.T) {
	root := t.TempDir()
	put(t, filepath.Join(root, "A.mp4"), "old")
	p, ri, e := plan(root)
	if e != nil {
		t.Fatal(e)
	}
	if e = os.Mkdir(filepath.Join(root, "A"), 0700); e != nil {
		t.Fatal(e)
	}
	put(t, filepath.Join(root, "A", "A.mp4"), "keep")
	called := false
	s, e := executeOne(root, ri, p[0], func(a, b string) error { called = true; return nil })
	if e == nil || s != "跳过" || called {
		t.Fatal("existing destination used")
	}
	if b, _ := os.ReadFile(filepath.Join(root, "A", "A.mp4")); string(b) != "keep" {
		t.Fatal("overwrite")
	}
}
func TestSharedSidecarAndInvalidNames(t *testing.T) {
	root := t.TempDir()
	put(t, filepath.Join(root, "A.mp4"), "a")
	put(t, filepath.Join(root, "movie.nfo"), "other")
	p, _, e := plan(root)
	if e != nil || len(ready(p)) != 0 {
		t.Fatal(p, e)
	}
	for _, x := range []string{"", "..", "CON", "COM1", "file.", "foo "} {
		if validStem(x) {
			t.Fatal(x)
		}
	}
	if !validStem("ABC123UC 中文.标题　完整") {
		t.Fatal("valid stem rejected")
	}
}
func TestExactNamePaths(t *testing.T) {
	root := t.TempDir()
	n := "ABC-123UC 中文 标题.2026.mp4"
	put(t, filepath.Join(root, n), "fixture")
	p, _, e := plan(root)
	if e != nil || len(p) != 1 {
		t.Fatal(p, e)
	}
	if !reflect.DeepEqual([]string{filepath.Base(p[0].Folder), filepath.Base(p[0].Destination)}, []string{"ABC-123UC 中文 标题.2026", n}) {
		t.Fatal(p)
	}
}
