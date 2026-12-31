package dedup

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestReviewRegression(t *testing.T) {
	known := map[string]bool{"C": true, "UC": true}
	root := t.TempDir()
	makeE := func(site, rel string, dt int) *Entry {
		e := &Entry{Site: site, Path: filepath.Join(root, rel), Size: 100, M: time.Date(2025, 12, dt, 0, 0, 0, 0, time.UTC)}
		identify(e, root, known)
		return e
	}
	held := func(r *Report, es ...*Entry) {
		t.Helper()
		for _, e := range es {
			if e.Decision != "必须人工核对" || strings.Contains(e.Status, "时间较早") || strings.Contains(e.Status, "最新时间候选") || strings.Contains(e.Status, "仅一个扫描目录") {
				t.Fatalf("not safely held %+v", e)
			}
		}
		for _, e := range r.Unique {
			if e.Decision == "必须人工核对" {
				t.Fatalf("held row in one-side list: %+v", e)
			}
		}
	}
	t.Run("numeric parts and whole group", func(t *testing.T) {
		a, b, c := makeE("NAS", "XXX-123-1.mp4", 1), makeE("NAS", "XXX-123-2.mp4", 2), makeE("冷备份", "XXX123UC.mp4", 3)
		r := &Report{All: []*Entry{a, b, c}, Mode: "修改时间"}
		analyze(r)
		held(r, a, b, c)
		if len(r.Duplicates) != 3 || len(r.Review) != 3 {
			t.Fatal("all candidates need to be in report")
		}
	})
	t.Run("two candidate IDs and conflicts", func(t *testing.T) {
		a, b, c, d := makeE("NAS", "ABC333/DEF444.mp4", 1), makeE("冷备份", "ABC333.mp4", 2), makeE("冷备份", "DEF444.mp4", 3), makeE("NAS", "ABC333_DEF444.mp4", 4)
		r := &Report{All: []*Entry{a, b, c, d}, Mode: "修改时间"}
		analyze(r)
		held(r, a, b, c, d)
		if len(r.Review) != 4 || len(d.CandidateIDs) != 2 {
			t.Fatal("both candidate IDs must be held")
		}
	})
	t.Run("nested folder segments", func(t *testing.T) {
		for _, n := range []string{"ABC333/CD1/乱码.mp4", "ABC333/CD2/乱码.mp4", "DEF444/other1/乱码.mp4", "DEF444/other2/乱码.mp4"} {
			p := filepath.Join(root, n)
			os.MkdirAll(filepath.Dir(p), 0700)
			os.WriteFile(p, []byte("synthetic"), 0600)
		}
		r := &Report{Mode: "修改时间"}
		scan(root, "NAS", known, r, io.Discard)
		analyze(r)
		held(r, r.All...)
		if len(r.Review) != 4 || len(r.Duplicates) != 4 {
			t.Fatalf("nested records not included %d %d", len(r.Review), len(r.Duplicates))
		}
	})
	t.Run("future or missing times", func(t *testing.T) {
		a, b, c, d := makeE("NAS", "FUT123.mp4", 1), makeE("冷备份", "FUT123C.mp4", 2), makeE("NAS", "OLD123.mp4", 1), makeE("冷备份", "OLD123C.mp4", 2)
		a.M = time.Now().Add(48 * time.Hour)
		c.C = time.Date(1601, 1, 1, 0, 0, 0, 0, time.UTC)
		r := &Report{All: []*Entry{a, b, c, d}, Mode: "修改时间"}
		analyze(r)
		held(r, a, b, c, d)
		e := makeE("NAS", "ZIP123.mp4", 3)
		r2 := &Report{All: []*Entry{e}, Mode: "创建时间"}
		analyze(r2)
		held(r2, e)
	})
	t.Run("normal duplicate and unique", func(t *testing.T) {
		a, b, c := makeE("NAS", "XXX123C.mp4", 1), makeE("冷备份", "XXX-123UC 中文.mp4", 2), makeE("NAS", "XXX1234.mp4", 3)
		r := &Report{All: []*Entry{a, b, c}, Mode: "修改时间"}
		analyze(r)
		if len(r.Review) != 0 || len(r.Duplicates) != 2 || len(r.Unique) != 1 || !strings.Contains(b.Status, "全组最新时间候选") {
			t.Fatalf("normal grouping regressed: %+v %+v %+v", a, b, c)
		}
	})
	t.Run("partial scan", func(t *testing.T) {
		a, b := makeE("NAS", "XXX123.mp4", 1), makeE("冷备份", "XXX123C.mp4", 2)
		r := &Report{All: []*Entry{a, b}, Mode: "修改时间", Errors: [][]string{{"NAS", "some-dir", "access denied"}}}
		analyze(r)
		held(r, a, b)
	})
	t.Run("unknown separated token", func(t *testing.T) {
		a, b := makeE("NAS", "XXX123-RAW.mp4", 1), makeE("冷备份", "XXX123C.mp4", 2)
		r := &Report{All: []*Entry{a, b}, Mode: "修改时间"}
		analyze(r)
		held(r, a, b)
	})
}
func TestRootNamedCode(t *testing.T) {
	root := filepath.Join(t.TempDir(), "AAA123")
	e := &Entry{Site: "NAS", Path: filepath.Join(root, "BBB456.mp4"), Size: 10, M: time.Now()}
	identify(e, root, map[string]bool{"C": true, "UC": true})
	if e.Reason == "" || len(e.CandidateIDs) != 2 {
		t.Fatalf("selected code folder conflict lost: %+v", e)
	}
}
