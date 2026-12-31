//go:build windows

package main

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func organizeFixture(t *testing.T) (bin, base, root string) {
	t.Helper()
	bin = t.TempDir()
	base = filepath.Join(bin, "本机资料")
	if err := os.MkdirAll(filepath.Join(base, "记录"), 0700); err != nil {
		t.Fatal(err)
	}
	root = filepath.Join(t.TempDir(), "临时媒体")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	return
}
func organizeSample(t *testing.T, root, name string) string {
	t.Helper()
	path := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("temporary fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestGUICompareRootsAndReports(t *testing.T) {
	bin, base, root := organizeFixture(t)
	root2 := filepath.Join(t.TempDir(), "另一个目录")
	a := organizeSample(t, root, "子目录/ABC-123.mp4")
	b := organizeSample(t, root2, "ABC-123.mkv")
	c := organizeSample(t, root, "CBA-456.mp4")
	q := guiRequest{Op: "dedup", Roots: []string{root, root2}, Mode: "创建时间", Suffix: "M"}
	p, err := guiOrganize(q, bin, base)
	if err != nil {
		t.Fatal(err)
	}
	if p.Commit != nil || p.View.Kind != "dedup" || len(p.View.Rows) != 3 || !strings.Contains(p.View.Message, "重复 1 组") {
		t.Fatal(p.View)
	}
	for _, r := range p.View.Rows {
		if r.Can || r.Selected || r.ID == "ABC-123" && (!r.Review || r.Group != "重复影片" || r.State != "待核对") {
			t.Fatal(r)
		}
	}
	for _, path := range []string{a, b, c, filepath.Join(p.View.Dir, "打开报告.html"), filepath.Join(p.View.Dir, "扫描范围.csv")} {
		if st, e := os.Stat(path); e != nil || st.Size() == 0 {
			t.Fatal(path, e)
		}
	}
	book, err := zip.OpenReader(filepath.Join(p.View.Dir, "影片查重报告.xlsx"))
	if err != nil {
		t.Fatal(err)
	}
	defer book.Close()
	sheets := 0
	for _, f := range book.File {
		if strings.HasPrefix(f.Name, "xl/worksheets/") {
			sheets++
		}
	}
	if sheets != 6 {
		t.Fatal("sheet count", sheets)
	}
	q.Mode = "修改时间"
	for _, more := range []string{root, filepath.Dir(a), bin, base} {
		q.Roots = []string{root, more}
		if _, e := guiOrganize(q, bin, base); e == nil {
			t.Fatal("accepted unsafe roots", q.Roots)
		}
	}
	q.Roots = []string{root}
	q.Suffix = "bad-99"
	if _, e := guiOrganize(q, bin, base); e == nil {
		t.Fatal("accepted invalid suffix")
	}
}

func TestGUIFoldersExplicitSelection(t *testing.T) {
	bin, base, root := organizeFixture(t)
	a := organizeSample(t, root, "ABC-123 中文.标题.MP4")
	b := organizeSample(t, root, "XYZ-456.mkv")
	c := organizeSample(t, root, "XYY-345.mp4")
	organizeSample(t, root, "XYY-345.srt")
	sub := organizeSample(t, root, "子目录/inside.mp4")
	p, err := guiOrganize(guiRequest{Op: "folder", Root: root}, bin, base)
	if err != nil {
		t.Fatal(err)
	}
	if p.View.Kind != "folder" || p.Commit == nil || len(p.View.Rows) != 3 {
		t.Fatal(p.View)
	}
	var move, blocked guiRow
	for _, r := range p.View.Rows {
		if r.Selected {
			t.Fatal("selection must be explicit")
		}
		if r.Path == a {
			move = r
		}
		if r.Path == c {
			blocked = r
		}
	}
	if !move.Can || blocked.Can || blocked.Reason == "" || move.Target != filepath.Join(root, "ABC-123 中文.标题", filepath.Base(a)) {
		t.Fatal(move, blocked)
	}
	for _, q := range []guiRequest{
		{Keys: []string{move.Key}},
		{Confirm: true},
		{Confirm: true, Keys: []string{move.Key, move.Key}},
		{Confirm: true, Keys: []string{blocked.Key}},
		{Confirm: true, Keys: []string{"bad-key"}},
	} {
		if _, e := p.Commit(q); e == nil {
			t.Fatal("invalid submission accepted")
		}
		if _, e := os.Stat(filepath.Dir(move.Target)); !os.IsNotExist(e) {
			t.Fatal("premature move")
		}
	}
	q := guiRequest{Confirm: true, Keys: []string{move.Key}}
	result, err := p.Commit(q)
	if err != nil || !strings.Contains(result.Message, "已移动并核验 1 / 1") {
		t.Fatal(result, err)
	}
	if _, e := p.Commit(q); e == nil {
		t.Fatal("replayed")
	}
	if _, e := os.Stat(a); !os.IsNotExist(e) {
		t.Fatal("source still present")
	}
	for _, path := range []string{b, c, sub, move.Target, filepath.Join(result.Dir, "整理预览.csv"), filepath.Join(result.Dir, "执行记录.csv")} {
		if _, e := os.Stat(path); e != nil {
			t.Fatal(path, e)
		}
	}
}

func TestGUIFoldersRejectStaleOrMissingProof(t *testing.T) {
	for _, change := range []string{"sidecar", "report", "journal", "newPeer", "sameSizeAndTime"} {
		t.Run(change, func(t *testing.T) {
			bin, base, root := organizeFixture(t)
			a := organizeSample(t, root, "AAA-123.mp4")
			organizeSample(t, root, "BBB-123.mp4")
			p, err := guiOrganize(guiRequest{Op: "folder", Root: root}, bin, base)
			if err != nil {
				t.Fatal(err)
			}
			switch change {
			case "sidecar":
				organizeSample(t, root, "BBB-123.nfo")
			case "report":
				organizeSample(t, p.View.Dir, "整理预览.csv")
			case "journal":
				organizeSample(t, p.View.Dir, "执行记录.csv")
			case "newPeer":
				organizeSample(t, root, "CCC-123.mkv")
			case "sameSizeAndTime":
				original, e := os.Stat(a)
				if e != nil {
					t.Fatal(e)
				}
				if e := os.Rename(a, filepath.Join(t.TempDir(), "original.tmp")); e != nil {
					t.Fatal(e)
				}
				organizeSample(t, root, filepath.Base(a))
				if e := os.Chtimes(a, original.ModTime(), original.ModTime()); e != nil {
					t.Fatal(e)
				}
			}
			if _, e := p.Commit(guiRequest{Confirm: true, Keys: []string{p.View.Rows[0].Key}}); e == nil {
				t.Fatal("stale preview used")
			}
			if _, e := os.Stat(a); e != nil {
				t.Fatal(e)
			}
			if _, e := os.Stat(filepath.Dir(p.View.Rows[0].Target)); !os.IsNotExist(e) {
				t.Fatal("created target")
			}
		})
	}
}
