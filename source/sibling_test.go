package main

import (
	"bufio"
	"encoding/json"
	"localmedia/dedup"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func sibling320(t *testing.T, names ...string) (string, *dedup.Report) {
	t.Helper()
	root := filepath.Join(t.TempDir(), "LTX")
	for _, s := range names {
		dir := filepath.Join(root, s)
		if e := os.MkdirAll(dir, 0700); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(filepath.Join(dir, s+".mp4"), []byte("fixture:"+s), 0600); e != nil {
			t.Fatal(e)
		}
	}
	r, e := dedup.MediaScan(root, t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	return root, r
}
func TestSiblingFour(t *testing.T) {
	root, r := sibling320(t, "juvr00284.part1_8K", "juvr00284.part2_8K")
	if len(r.All) != 2 {
		t.Fatal(len(r.All))
	}
	base := t.TempDir()
	cache := filepath.Join(base, "缓存")
	for _, d := range []string{"缓存", "记录"} {
		if err := os.Mkdir(filepath.Join(base, d), 0700); err != nil {
			t.Fatal(err)
		}
	}
	l := library(cache, true)
	id := "JUVR-284"
	m := Metadata{ID: id, Page: productURL(id, "JavBus"), Original: "春の朝の旅", Actors: []string{"Test"}}
	b, _ := json.Marshal(m)
	if err := saveCache(filepath.Join(cache, "extra-"+id+".json"), b); err != nil {
		t.Fatal(err)
	}
	pic := []byte("fixture-only")
	path := filepath.Join(cache, "pic.jpg")
	if err := os.WriteFile(path, pic, 0600); err != nil {
		t.Fatal(err)
	}
	var xs []*Item
	for i, v := range r.All {
		if v.ID != id || v.Reason != "" || v.SiblingKey == "" || v.SiblingKey != r.All[0].SiblingKey {
			t.Fatalf("%+v", v)
		}
		if i == 0 {
			l.siblingArt = map[string][]Cover{v.SiblingKey: {{Source: "DMM", SHA: digest(pic), path: path, W: 700, H: 1000}}}
		}
		x := prepare(l, v, "3", nil)
		if x.Blocked || len(x.NFOData) == 0 || !strings.HasSuffix(x.NFO, "_8K.nfo") {
			t.Fatal(x.Note)
		}
		xs = append(xs, x)
	}
	crossCheck(xs)
	for _, x := range xs {
		if x.Conflict || x.cover() == nil {
			t.Fatal("shared art must be allowed", x.Note)
		}
		if err := applyItem(x); err != nil {
			t.Fatal(err)
		}
		if !x.NFOWritten || !x.Written {
			t.Fatal(x.Note)
		}
	}
	if xs[0].Poster == xs[1].Poster || xs[0].NFO == xs[1].NFO {
		t.Fatal("shared target")
	}
	if e := updateTitles(bufio.NewReader(strings.NewReader("1\n")), base, r.All, true, false); e != nil {
		t.Fatal(e)
	}
	list, _ := filepath.Glob(filepath.Join(base, "记录", "*", "片名待精译.txt"))
	if len(list) != 1 {
		t.Fatal("export missing")
	}
	exp, _ := os.ReadFile(list[0])
	if strings.Count(string(exp), id) != 1 {
		t.Fatal("duplicate export")
	}
	for _, v := range r.All {
		x := prepare(l, v, "3", nil)
		if x.Blocked || x.ready() || x.Old.NFO == "" || x.Old.Poster == "" {
			t.Fatal("re-run changed plan", x.Note)
		}
	}
	sub, e := dedup.MediaScan(filepath.Dir(r.All[0].Path), t.TempDir())
	if e != nil || len(sub.All) != 1 || sub.All[0].Reason == "" {
		t.Fatal("single part must not expand outside selection", root)
	}
}
func TestSiblingHolds(t *testing.T) {
	for _, pair := range [][]string{
		{"juvr00284.part1_8K", "juvr00284.part3_8K"},
		{"juvr00284.part1_8K", "juvr00284.part2_4K"},
		{"juvr00284.part1_8K", "juvr00285.part2_8K"},
		{"juvr00284.part1_8K", "juvr00284.part2_8K", "juvr00284.part02_8K"},
	} {
		_, r := sibling320(t, pair...)
		for _, v := range r.All {
			if v.SiblingKey != "" || v.Reason == "" {
				t.Fatal("ambiguous", v)
			}
		}
	}
}
