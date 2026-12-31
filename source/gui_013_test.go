package main

import (
	"fmt"
	"localmedia/dedup"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGUI013Target366(t *testing.T) {
	f := newWorkbenchFixture(t)
	for i := 0; i < 365; i++ {
		f.put(t, fmt.Sprintf("collection%d/TEST-%03d.mp4", i, i+101), "test")
	}
	f.put(t, "picked/JUR-641.mp4", "placeholder")
	mediaSeed(t, f.s.base, "JUR-641", 1)
	rows := f.scan(t)
	if len(rows) != 366 {
		t.Fatal(len(rows))
	}
	var k string
	for _, r := range rows {
		if r.ID == "JUR-641" {
			k = r.Key
		}
	}
	sel, e := f.s.selectEntries([]string{k})
	if e != nil {
		t.Fatal(e)
	}
	visits := 0
	rep, e := dedup.MediaTargets(f.root, f.s.bin, []*dedup.Entry{sel[0].V}, false, func(n int) bool { visits++; return true })
	if e != nil || visits != 2 || len(rep.All) != 1 || rep.All[0].ID != "JUR-641" {
		t.Fatal(e, visits)
	}
	t.Logf("366 videos in 366 folders. Targeted recheck visited %d paths (one folder and one file), identified %d.", visits, len(rep.All))
	q := guiRequest{Op: "fill", Mode: "both", Root: f.root, Keys: []string{k}}
	p := f.run(t, q)
	if len(p.Rows) != 1 || !strings.Contains(p.Rows[0].Action, "封面") || !strings.Contains(p.Rows[0].Action, "NFO") {
		t.Fatal(p)
	}
	f.run(t, workbenchCommit(p))
	for _, ext := range []string{"*.nfo", "*.jpg"} {
		files, e := filepath.Glob(filepath.Join(f.root, "*", ext))
		if e != nil || len(files) != 1 || filepath.Base(filepath.Dir(files[0])) != "picked" {
			t.Fatal(e, files)
		}
	}
}

func TestGUI013RecheckChangedAnchor(t *testing.T) {
	f := newWorkbenchFixture(t)
	f.put(t, "JUR-641/JUR-641.mp4", "placeholder")
	r := f.scan(t)[0]
	f.put(t, "JUR-641/other/movie.mp4", "more")
	if err := f.s.refreshTargets([]string{r.Key}); err == nil {
		t.Fatal("missed new folder fallback")
	}
}
func TestGUI013SiblingScope(t *testing.T) {
	f := newWorkbenchFixture(t)
	for i := 1; i <= 2; i++ {
		id := fmt.Sprintf("JUR-641-CD%d", i)
		f.put(t, id+"/"+id+".mp4", "p")
	}
	row := f.scan(t)[0]
	if row.Group == "" || !row.Can {
		t.Fatal(row)
	}
	if e := f.s.refreshTargets([]string{row.Key}); e != nil {
		t.Fatal(e)
	}
	f.put(t, "JUR-641-CD3/JUR-641-CD3.mp4", "p")
	if e := f.s.refreshTargets([]string{row.Key}); e == nil {
		t.Fatal("extra sibling accepted")
	}
}
func TestGUI013FlatSubtitleScope(t *testing.T) {
	f := newWorkbenchFixture(t)
	for i := 100; i < 466; i++ {
		f.put(t, fmt.Sprintf("TEST-%03d.mp4", i), "fake")
	}
	rows := f.scan(t)
	if len(rows) != 366 {
		t.Fatal(len(rows))
	}
	q := guiRequest{Op: "sub", Root: f.root, Mode: "2", Keys: []string{rows[0].Key}}
	if e := f.s.refreshTargets(q.Keys, &q); e != nil {
		t.Fatal(e)
	}
	if len(q.checked.All) != 1 || !q.checked.All[0].Mixed {
		t.Fatal("scope size or owner")
	}
	p := f.run(t, q)
	if len(p.Rows) != 1 {
		t.Fatal(len(p.Rows))
	}
	f.put(t, strings.TrimSuffix(rows[0].Name, ".mp4")+".mkv", "other")
	if _, e := f.s.dispatch(q); e == nil {
		t.Fatal("same stem collision ignored")
	}
}
func TestGUI013Look(t *testing.T) {
	f := newWorkbenchFixture(t)
	if f.s.look() != "mint" {
		t.Fatal("default")
	}
	f.run(t, guiRequest{Op: "look", Value: "aurora-compact"})
	if f.s.look() != "aurora-compact" {
		t.Fatal("not saved")
	}
	if _, e := f.s.dispatch(guiRequest{Op: "look", Value: "../bad"}); e == nil {
		t.Fatal("not restricted")
	}
	if e := os.WriteFile(filepath.Join(f.s.base, "外观.txt"), []byte("xyz"), 0600); e != nil {
		t.Fatal(e)
	}
	if f.s.look() != "mint" {
		t.Fatal("fallback")
	}
}
