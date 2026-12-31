package dedup

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/xml"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCodes(t *testing.T) {
	k := map[string]bool{"C": true, "UC": true}
	cases := map[string]string{"XXX123": "XXX-123", "xxx-123UC": "XXX-123", "XXX123C": "XXX-123", "XXX-123 一长串中文译名": "XXX-123", "XXX1234": "XXX-1234", "xxx_00123": "XXX-00123", "XXX-123 UC": "XXX-123"}
	for n, id := range cases {
		c, m := distinct(codes(n, k))
		if m || c.ID != id || c.Bad {
			t.Fatalf("%s: %#v", n, c)
		}
	}
	if c, _ := distinct(codes("XXX123M", k)); !c.Bad {
		t.Error("unknown suffix grouped")
	}
	if _, m := distinct(codes("XXX123 YYY987", k)); !m {
		t.Error("multiple ids not flagged")
	}
}
func TestSynthetic(t *testing.T) {
	d := t.TempDir()
	a, b := filepath.Join(d, "NAS"), filepath.Join(d, "Cold")
	os.MkdirAll(a, 0700)
	os.MkdirAll(b, 0700)
	type f struct {
		p   string
		day int
	}
	files := []f{{filepath.Join(a, "XXX123.mp4"), 1}, {filepath.Join(a, "XXX-123UC.mp4"), 3}, {filepath.Join(b, "XXX123C.mkv"), 2}, {filepath.Join(b, "XXX-123 中文译名.mp4"), 4}, {filepath.Join(a, "XXX1234.mp4"), 3}, {filepath.Join(b, "YYY123", "乱码.mp4"), 2}, {filepath.Join(a, "YYY-123UC.mp4"), 5}, {filepath.Join(a, "ZZZ900", "乱码1.mp4"), 3}, {filepath.Join(a, "ZZZ900", "乱码2.mp4"), 4}, {filepath.Join(a, "ABC777M.mp4"), 3}, {filepath.Join(a, "ABC777.mp4"), 2}, {filepath.Join(a, "DEF888", "GHI999.mp4"), 2}, {filepath.Join(b, "TIE888.mp4"), 2}, {filepath.Join(a, "TIE888C.mp4"), 2}}
	for _, f := range files {
		os.MkdirAll(filepath.Dir(f.p), 0700)
		os.WriteFile(f.p, []byte("synthetic metadata only"), 0600)
		ts := time.Date(2025, 1, f.day, 1, 0, 0, 0, time.UTC)
		os.Chtimes(f.p, ts, ts)
		// Keep synthetic file creation times distinct on Windows.
		time.Sleep(25 * time.Millisecond)
	}
	snap := func() map[string]string {
		m := map[string]string{}
		for _, f := range files {
			b, _ := os.ReadFile(f.p)
			i, _ := os.Stat(f.p)
			m[f.p] = string(b) + i.ModTime().String() + i.Mode().String() + string(sha256.New().Sum(nil))
		}
		return m
	}
	before := snap()
	r := &Report{Mode: "修改时间", Roots: []string{a, b}}
	k := map[string]bool{"C": true, "UC": true}
	scan(a, "NAS", k, r, io.Discard)
	scan(b, "冷备份", k, r, io.Discard)
	analyze(r)
	if len(r.All) != len(files) {
		t.Fatal(len(r.All))
	}
	if r.GroupCount != 5 {
		t.Fatalf("groups %d", r.GroupCount)
	}
	for _, e := range r.All {
		n := filepath.Base(e.Path)
		if e.Root != a && e.Root != b {
			t.Fatalf("missing scan root: %q", e.Root)
		}
		if row(e, "修改时间")[3] != n {
			t.Fatal("file-name column differs from original")
		}
		switch n {
		case "XXX-123 中文译名.mp4":
			if !strings.Contains(e.Status, "全组最新时间候选") {
				t.Fatal(e.Status)
			}
		case "XXX1234.mp4":
			if !strings.Contains(e.Status, "仅发现一个") {
				t.Fatal(e.Status)
			}
		case "乱码.mp4":
			if e.ID != "YYY-123" || !e.FolderFallback {
				t.Fatalf("%+v", e)
			}
		case "乱码1.mp4", "乱码2.mp4", "ABC777M.mp4", "GHI999.mp4":
			if e.Reason == "" {
				t.Fatalf("not reviewed %s", n)
			}
		case "TIE888.mp4", "TIE888C.mp4":
			if !strings.Contains(e.Reason, "并列") {
				t.Fatal(e.Reason)
			}
		}
	}
	out := filepath.Join(d, "report")
	os.Mkdir(out, 0700)
	if e := output(out, r); e != nil {
		t.Fatal(e)
	}
	z, e := zip.OpenReader(filepath.Join(out, "影片查重报告.xlsx"))
	if e != nil {
		t.Fatal(e)
	}
	defer z.Close()
	for _, f := range z.File {
		rd, e := f.Open()
		if e != nil {
			t.Fatal(e)
		}
		x := xml.NewDecoder(rd)
		for {
			_, e = x.Token()
			if e == io.EOF {
				break
			}
			if e != nil {
				t.Fatal(f.Name, e)
			}
		}
		rd.Close()
	}
	after := snap()
	for p, v := range before {
		if after[p] != v {
			t.Fatal("source changed", p)
		}
	}
	if _, e = os.Stat(filepath.Join(a, "影片查重报告.xlsx")); !os.IsNotExist(e) {
		t.Fatal("source was written")
	}
}
func TestInteropExport(t *testing.T) {
	d := os.Getenv("NAS_TEST_REPORT_DIR")
	if d == "" {
		return
	}
	r := &Report{Mode: "修改时间", Roots: []string{"sourceA", "sourceB"}, All: []*Entry{{ID: "XXX-123", Path: "=EXAMPLE", Rel: "=EXAMPLE", Status: "全组最新时间候选"}}}
	root := filepath.Join("source", "oldvideo")
	r.All = append(r.All, &Entry{ID: "ABC-123", Root: root, Path: filepath.Join(root, "一级", "二级", "三级", "ABC123.mp4"), Rel: filepath.Join("一级", "二级", "三级", "ABC123.mp4")})
	r.All = append(r.All, &Entry{ID: "ABC-123", Root: root, Path: filepath.Join(root, "一级", "ABC123C.mp4"), Rel: filepath.Join("一级", "ABC123C.mp4")})
	r.Duplicates = r.All
	if e := output(d, r); e != nil {
		t.Fatal(e)
	}
}
