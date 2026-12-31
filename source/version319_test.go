package main

import (
	"encoding/json"
	"localmedia/dedup"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fixture319(t *testing.T, names ...string) (string, *dedup.Report) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "影片")
	if err := os.Mkdir(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, n := range names {
		if err := os.WriteFile(filepath.Join(dir, n), []byte("sample"+n), 0644); err != nil {
			t.Fatal(err)
		}
	}
	rep, err := dedup.MediaScan(dir, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return dir, rep
}
func Test319Parts(t *testing.T) {
	for _, pair := range [][2]string{{"juvr00284.part1_8K.mp4", "juvr00284.part2_8K.mp4"}, {"JUVR-284 上部.mp4", "JUVR-284 下部.mp4"}, {"JUVR-284.CD1.mp4", "JUVR-284.CD2.mp4"}, {"JUVR-284-A.mkv", "JUVR-284-B.mkv"}, {"JUVR-284-1.mp4", "JUVR-284-2.mp4"}, {"JUVR-284-LTX.part01.mp4", "JUVR-284-LTX.part02.mp4"}} {
		dir, r := fixture319(t, pair[1], pair[0])
		if len(r.All) != 1 || r.All[0].ID != "JUVR-284" || r.All[0].Reason != "" || r.All[0].PartProof == "" || !strings.Contains(r.All[0].MediaNotice, pair[1]) {
			t.Fatalf("unrecognized %v, got %+v (n=%d)", pair, r.All[0], len(r.All))
		}
		l := library(t.TempDir(), true)
		e := r.All[0]
		x := prepare(l, e, "12", nil)
		if x.Blocked || x.NFO != filepath.Join(dir, "movie.nfo") || x.Old.Count != 2 {
			t.Fatal(x)
		}
		raw, err := nfoBytes(Metadata{ID: e.ID, Original: "ある日の朝", Actors: []string{"Test"}}, "清晨")
		if err != nil {
			t.Fatal(err)
		}
		x.NFOData = raw
		data := []byte("verified test file")
		cache := filepath.Join(l.dir, "pic.jpg")
		if err = os.WriteFile(cache, data, 0644); err != nil {
			t.Fatal(err)
		}
		x.Selected = "A"
		x.A = Cover{SHA: digest(data), path: cache}
		if err = applyItem(x); err != nil {
			t.Fatal(err)
		}
		if err = applyItem(x); err == nil {
			t.Fatal("stale preview allowed")
		}
		again := prepare(l, e, "13", nil)
		if again.Blocked || again.Old.NFO != x.NFO || again.Old.Poster != x.Poster {
			t.Fatal(again)
		}
		title, err := inspectTitle(e, false)
		if err != nil {
			t.Fatal(err)
		}
		if err = title.plan("早晨"); err != nil {
			t.Fatal(err)
		}
		if err = title.writeTitle(); err != nil {
			t.Fatal(err)
		}
		for _, n := range pair {
			d, err := os.ReadFile(filepath.Join(dir, n))
			if err != nil || string(d) != "sample"+n {
				t.Fatal(n)
			}
		}
		title, err = inspectTitle(e, false)
		if err != nil {
			t.Fatal(err)
		}
		if err = title.plan("新的早晨"); err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(filepath.Join(dir, pair[1]), []byte("another"), 0644); err != nil {
			t.Fatal(err)
		}
		if title.writeTitle() == nil {
			t.Fatal("part2 change undetected")
		}
	}
}
func Test319Holds(t *testing.T) {
	for _, names := range [][]string{
		{"juvr00284.part1_8K.mp4"}, {"juvr00284.part1_8K.mp4", "juvr00284.part3_8K.mp4"},
		{"juvr00284.part1_8K.mp4", "juvr00284.part2_4K.mp4"},
		{"juvr00284.part1_8K.mp4", "juvr00284.part2_8K.mp4", "CJOD-123.mp4"},
		{"ABC-01.mp4", "ABC-02.mp4"}, {"ABC-123-CJOD-123.CD1.mp4", "ABC-123-CJOD-123.CD2.mp4"},
		{"ABC-123.part1.mp4", "ABC-123.part2.mp4", "a.nfo", "b.nfo"},
		{"ABC-123.part1.mp4", "ABC-123.part01.mp4"},
		{"ABC-123-上部.mp4", "ABC-124-下部.mp4"},
	} {
		_, r := fixture319(t, names...)
		for _, v := range r.All {
			if x := prepare(library(t.TempDir(), true), v, "12", nil); !x.Blocked {
				t.Fatal("unsafe", names, x)
			}
		}
	}
}
func Test319ThreeParts(t *testing.T) {
	_, r := fixture319(t, "ABC-123.上集.mp4", "ABC-123.中集.mp4", "ABC-123.下集.mp4")
	if len(r.All) != 1 || r.All[0].ID != "ABC-123" || r.All[0].PartProof == "" {
		t.Fatal(r)
	}
}
func Test319Translation(t *testing.T) {
	base := t.TempDir()
	cache := filepath.Join(base, "缓存")
	os.Mkdir(cache, 0755)
	l := library(cache, false)
	l.translate = true
	m := Metadata{ID: "ABC-123", Original: "ある日の朝"}
	seed := func(prefix, key, zh string) {
		b, _ := json.Marshal(translatedTitle{digest([]byte(key + "ja|zh-CN\n" + m.Original)), zh})
		if err := saveCache(filepath.Join(cache, prefix+m.ID+".json"), b); err != nil {
			t.Fatal(err)
		}
	}
	seed("zh-", "", "早晨")
	l.blocked[googleHost] = true
	if zh, _ := l.chinese(m); zh != "" {
		t.Fatal("unapproved fallback", zh)
	}
	l.engine = "3"
	if zh, _ := l.chinese(m); zh != "早晨" {
		t.Fatal(zh)
	}
	seed("zh-google-", "google|", "清晨")
	if zh, _ := l.chinese(m); zh != "清晨" {
		t.Fatal(zh)
	}
	l.engine = "2"
	if zh, _ := l.chinese(m); zh != "早晨" {
		t.Fatal(zh)
	}
	m.Original = "別の日"
	l.offline = true
	if zh, _ := l.chinese(m); zh != "" || l.google != nil || l.requests != 0 {
		t.Fatal(zh)
	}
}
