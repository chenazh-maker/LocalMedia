package dedup

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestScanScopes(t *testing.T) {
	dir := t.TempDir()
	a, b, c := filepath.Join(dir, "allVideo"), filepath.Join(dir, "extraVideo"), filepath.Join(dir, "backup")
	for _, p := range []string{a, b, c} {
		if e := os.MkdirAll(p, 0700); e != nil {
			t.Fatal(e)
		}
	}
	fixtures := []struct {
		p   string
		day int
	}{{filepath.Join(a, "1暂存", "XXX123.mp4"), 1}, {filepath.Join(a, "2暂存", "XXX123UC.mp4"), 2}, {filepath.Join(a, "2暂存", "ZZZ345.mp4"), 1}, {filepath.Join(b, "XXX-123C.mp4"), 3}, {filepath.Join(c, "XXX123 新版.mp4"), 4}}
	for _, f := range fixtures {
		os.MkdirAll(filepath.Dir(f.p), 0700)
		os.WriteFile(f.p, []byte("synthetic"), 0600)
		at := time.Date(2025, 1, f.day, 1, 0, 0, 0, time.UTC)
		os.Chtimes(f.p, at, at)
		// Keep synthetic file creation times distinct on Windows.
		time.Sleep(25 * time.Millisecond)
	}
	known := map[string]bool{"C": true, "UC": true}
	t.Run("one total folder recursively", func(t *testing.T) {
		roots, e := prepareRoots([]string{a})
		if e != nil {
			t.Fatal(e)
		}
		r := &Report{Roots: roots, Mode: "修改时间"}
		scan(roots[0], siteLabel(0), known, r, io.Discard)
		analyze(r)
		if len(r.All) != 3 || len(r.Duplicates) != 2 || len(r.Unique) != 1 || r.GroupCount != 1 || r.BothCount != 0 {
			t.Fatalf("one root: %+v", r)
		}
		if !strings.Contains(r.Duplicates[0].Rel, "2暂存") || !strings.Contains(r.Duplicates[0].Status, "全组最新时间候选") {
			t.Fatal(r.Duplicates[0])
		}
		for _, e := range r.All {
			if e.Site != "目录 1" || strings.Contains(e.Status, "盘") {
				t.Fatal(e)
			}
		}
		out := filepath.Join(dir, "single-report")
		os.Mkdir(out, 0700)
		if e = output(out, r); e != nil {
			t.Fatal(e)
		}
	})
	t.Run("three independent roots", func(t *testing.T) {
		roots, e := prepareRoots([]string{a, b, c})
		if e != nil {
			t.Fatal(e)
		}
		r := &Report{Roots: roots, Mode: "修改时间"}
		for i, p := range roots {
			scan(p, siteLabel(i), known, r, io.Discard)
		}
		analyze(r)
		if len(r.All) != 5 || len(r.Duplicates) != 4 || len(r.Unique) != 1 || r.BothCount != 1 || r.Duplicates[0].Site != "目录 3" {
			t.Fatalf("three roots: %+v", r)
		}
		out := filepath.Join(dir, "multi-report")
		os.Mkdir(out, 0700)
		if e = output(out, r); e != nil {
			t.Fatal(e)
		}
		data, e := os.ReadFile(filepath.Join(out, "扫描范围.csv"))
		if e != nil || !strings.Contains(string(data), "目录 3") || !strings.Contains(string(data), c) {
			t.Fatal("missing third root mapping")
		}
	})
	for _, x := range [][]string{nil, {a, a}, {a, filepath.Join(a, "1暂存")}, {filepath.Join(a, "1暂存"), a}} {
		if _, e := prepareRoots(x); e == nil {
			t.Fatalf("overlapping or empty root not refused: %v", x)
		}
	}
}
