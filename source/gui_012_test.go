package main

import (
	"localmedia/dedup"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const sampleCode = "【RCTD-404】【JA0.13.0-LTXD】【7.12G】【有水印】.mp4"

func TestGUI012Photo(t *testing.T) {
	f := newWorkbenchFixture(t)
	f.put(t, "a/JUQ-988.ltx.mp4", "test")
	f.put(t, "b/"+sampleCode, "test")
	if e := dedup.LoadRules(f.s.bin); e != nil {
		t.Fatal(e)
	}
	for _, r := range f.scan(t) {
		t.Log(r.Name, r.ID, r.Reason, r.Detail)
		if r.Review || r.ID == "" {
			t.Error("incorrect review")
		}
	}
	if _, e := os.Stat(filepath.Join(f.root, "b", sampleCode)); e != nil {
		t.Fatal(e)
	}
	if !strings.Contains(dedup.RecognitionCopy(sampleCode), "RCTD-404") {
		t.Fatal("incorrect masking")
	}
}

func TestGUI012Scope(t *testing.T) {
	bin, base, a := organizeFixture(t)
	b := t.TempDir()
	organizeSample(t, a, "ABC-123.mp4")
	organizeSample(t, a, "x/y/ABC-123.mkv")
	organizeSample(t, a, "z/DEF-456.mp4")
	organizeSample(t, b, "other/DEF-456.avi")
	for _, tc := range []struct {
		roots []string
		scope string
		want  string
		n     int
	}{
		{[]string{a}, "all", "ABC-123", 2}, {[]string{a, b}, "all", "", 4}, {[]string{a, b}, "within", "ABC-123", 2}, {[]string{a, b}, "across", "DEF-456", 2},
	} {
		p, e := guiOrganize(guiRequest{Op: "dedup", Roots: tc.roots, Scope: tc.scope}, bin, base)
		if e != nil {
			t.Fatal(e)
		}
		n := 0
		for _, r := range p.View.Rows {
			if r.Group == "重复影片" {
				n++
				if tc.want != "" && r.ID != tc.want {
					t.Fatal(r)
				}
			}
		}
		if n != tc.n {
			t.Fatalf("scope %s duplicates %d, wanted %d %s", tc.scope, n, tc.n, p.View.Message)
		}
	}
}
func TestGUI012CompleteParts(t *testing.T) {
	bin, base, a := organizeFixture(t)
	organizeSample(t, a, "x/ABC-123-CD1.mp4")
	organizeSample(t, a, "x/ABC-123-CD2.mp4")
	p, e := guiOrganize(guiRequest{Op: "dedup", Roots: []string{a}}, bin, base)
	if e != nil {
		t.Fatal(e)
	}
	if !strings.Contains(p.View.Message, "重复 0 组") || len(p.View.Rows) != 2 || !strings.Contains(p.View.Rows[0].Action, "分段") {
		t.Fatal(p.View)
	}
}
func TestGUI012Independent(t *testing.T) {
	f := newWorkbenchFixture(t)
	mediaSeed(t, f.s.base, "JUR-641", 1)
	f.put(t, "JUR-641.ltx.mp4", "fake")
	f.put(t, "JUQ-988.mkv", "fake2")
	shared := f.put(t, "movie.nfo", "shared")
	art := f.put(t, "poster.jpg", "shared art")
	rows := f.scan(t)
	q := guiRequest{Op: "review", Confirm: true, Edits: map[string]string{}}
	var k string
	for _, r := range rows {
		if r.Can || !r.Multi || !r.CanBatch {
			t.Fatalf("unexpected %+v", r)
		}
		q.Edits[r.Key] = r.ID
		q.Keys = append(q.Keys, r.Key)
		if r.ID == "JUR-641" {
			k = r.Key
		}
	}
	for _, r := range f.run(t, q).Rows {
		if r.Can || !r.Confirmed {
			t.Fatal("id alone insufficient", r)
		}
	}
	q.Solo = true
	for _, r := range f.run(t, q).Rows {
		if !r.Can || !r.Independent || r.Review {
			t.Fatal(r)
		}
	}
	p := f.run(t, guiRequest{Op: "fill", Mode: "both", Root: f.root, Keys: []string{k}})
	if !p.Rows[0].Multi || !strings.Contains(p.Rows[0].Action, "封面") {
		t.Fatal(p.Rows[0])
	}
	c := workbenchCommit(p)
	if _, e := f.s.dispatch(c); e == nil {
		t.Fatal("missing multi warning")
	}
	c.Ack = true
	out := f.run(t, c)
	for _, name := range []string{"JUR-641.ltx.nfo", "JUR-641.ltx-poster.jpg"} {
		if _, err := os.Stat(filepath.Join(f.root, name)); err != nil {
			t.Fatal(err, out.Rows[0])
		}
	}
	workbenchCheck(t, shared, "shared")
	workbenchCheck(t, art, "shared art")
	for _, r := range f.scan(t) {
		if !r.Independent {
			t.Fatal("lost pin", r)
		}
		if r.Key == k && r.Action != "已有" {
			t.Fatal(r)
		}
	}
	q.Mode = "undo"
	if f.run(t, q).Rows[0].Confirmed {
		t.Fatal("undo failed")
	}
}
func TestGUI012StaleReview(t *testing.T) {
	f := newWorkbenchFixture(t)
	f.put(t, "A/ABC-123.mp4", "test")
	r := f.scan(t)[0]
	f.put(t, "A/DEF-456.mkv", "sample")
	if _, e := f.s.dispatch(guiRequest{Op: "review", Confirm: true, Keys: []string{r.Key}, Solo: true, Edits: map[string]string{r.Key: r.ID}}); e == nil {
		t.Fatal("changed folder accepted")
	}
}
func TestGUI012Safety(t *testing.T) {
	f := newWorkbenchFixture(t)
	f.put(t, "same/ABC-123.mp4", "a")
	f.put(t, "same/ABC-123.mkv", "b")
	f.put(t, "part/ABC-987-CD2.mp4", "c")
	for _, r := range f.scan(t) {
		if _, e := f.s.dispatch(guiRequest{Op: "review", Confirm: true, Keys: []string{r.Key}, Solo: true, Edits: map[string]string{r.Key: "ABC-123"}}); e == nil {
			t.Fatal("collision/segment accepted", r)
		}
	}
}
func TestGUI012PinIdentity(t *testing.T) {
	f := newWorkbenchFixture(t)
	f.put(t, "sample.mp4", "test")
	r := f.scan(t)[0]
	q := guiRequest{Op: "review", Keys: []string{r.Key}, Edits: map[string]string{r.Key: "ABC-123"}, Confirm: true}
	if !f.run(t, q).Rows[0].Can {
		t.Fatal("manual id")
	}
	if !f.scan(t)[0].Confirmed {
		t.Fatal("not persistent")
	}
	f.put(t, "sample.nfo", "<movie><title>DEF-456 other</title><uniqueid>DEF-456</uniqueid></movie>")
	if !f.scan(t)[0].Review {
		t.Fatal("NFO mismatch bypassed")
	}
	f.put(t, "sample.mp4", "modified")
	if f.scan(t)[0].Confirmed {
		t.Fatal("retained stale id")
	}
}
