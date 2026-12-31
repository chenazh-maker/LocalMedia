package main

import (
	"bytes"
	"fmt"
	"image"
	"image/jpeg"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCover322RightHalf(t *testing.T) {
	dir := t.TempDir()
	l := library(dir, true)
	pic := func(w, h int) Cover {
		im := image.NewGray(image.Rect(0, 0, w, h))
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				im.Pix[y*w+x] = byte((x/6+y*5)%190 + 30)
			}
		}
		var buf bytes.Buffer
		if e := jpeg.Encode(&buf, im, nil); e != nil {
			t.Fatal(e)
		}
		c := Cover{Source: "JavDB", CID: "ABC-999", URL: fmt.Sprint(w)}
		if err := decode(&c, buf.Bytes()); err != nil {
			t.Fatal(err)
		}
		c.path = filepath.Join(dir, c.SHA+".jpg")
		if err := os.WriteFile(c.path, buf.Bytes(), 0600); err != nil {
			t.Fatal(err)
		}
		return c
	}
	small, jacket, portrait := pic(147, 200), pic(800, 564), pic(700, 1000)
	for _, mode := range []string{"3", "4", "13"} {
		l.mode = mode
		for _, set := range [][]Cover{{small, jacket}, {jacket, small}, {small, jacket, portrait}} {
			x := &Item{ID: "ABC-999", RefreshArt: mode == "13"}
			l.catalogCovers(x, set, false)
			crossCheck([]*Item{x})
			c := x.cover()
			if len(set) == 3 {
				if c == nil || c.SHA != portrait.SHA {
					t.Fatal(mode, "portrait", x.Note)
				}
			} else {
				if c == nil || c.ParentSHA != jacket.SHA || c.W != 400 || c.H != 564 {
					t.Fatal(mode, "crop", x.Note, c)
				}
				if mode == "13" {
					p := changePlan{Item: x, oldArt: small}
					p.selectArt(false)
					if !p.replace {
						t.Fatal(p.artPlan)
					}
				}
			}
		}
	}
}
func TestSub322Match(t *testing.T) {
	m := subMatcher("JUL-123")
	for _, n := range []string{"JUL123_JUL124.srt", "JUL-123.DEF456.srt", "JUL-123 DEF 456.srt", "JUL-1234.srt", "JUL-123-preview.srt"} {
		if m(n) {
			t.Errorf("false positive %s", n)
		}
	}
	for _, n := range []string{"1www.98T.la@JUL-123_restored.ja-zh-CN.srt", "JUL-123LTX.zh-CN.srt", "LTXJUL-123.zh.srt", "JUL-123UC.srt", "JUL-123-LTX-1080p.zh.srt", "JUL-123.hd-720p.srt", "JUL-123-C-zh-CN (1).srt"} {
		if !m(n) {
			t.Errorf("miss %s", n)
		}
	}
	for _, n := range []string{"JUL-123-2-zh-CN.srt", "JUL-123-2.srt", "JUL-123.part2_8K.zh.srt"} {
		if subSegment(n, 2) != 2 {
			t.Error(n)
		}
	}
}
func TestSub322TimingsOnly(t *testing.T) {
	a := &subOption{Name: "ABC-123.srt", Source: "迅雷", End: 7020000, Count: 900}
	b := &subOption{Name: "ABC-123.zh.srt", Source: "SubtitleCat", End: 7199000, Count: 900}
	r := subRow{Video: "ABC-123.mp4"}
	r.rank([]subResult{{o: a}, {o: b}})
	if r.picked() != b {
		t.Fatal(r.Reason)
	}
	for _, test := range []struct {
		end    int64
		review bool
	}{{900000, false}, {5300000, true}} {
		x := subRow{Video: r.Video}
		short := *a
		short.End = test.end
		x.rank([]subResult{{o: &short}, {o: b}})
		if x.Review != test.review || !x.Review && x.picked() != b {
			t.Error(test, x.Reason)
		}
	}
	var text strings.Builder
	for i := 0; i < 20; i++ {
		start := int64(7180000 + i*1000)
		fmt.Fprintf(&text, "%d\n%s --> %s\n这是我们的测试字幕\n\n", i+1, subClock(start), subClock(start+1000))
	}
	if _, e := subRead([]byte(text.String()), "", "", false); e == nil {
		t.Error("accepted tail")
	}
	if _, e := subRead(bytes.ReplaceAll(exampleSRT(), []byte("嗎？"), []byte("嗎？\nこれは日本語のテストです。")), "", "", false); e != nil {
		t.Fatal(e)
	}
}
func TestSub322MultipleParts(t *testing.T) {
	a := &subRow{ID: "ABC-123", Video: "ABC-123.part1.mp4", Part: 1, Parts: 2}
	b := &subRow{ID: a.ID, Video: "ABC-123.part2.mp4", Part: 2, Parts: 2}
	p := &subProvider{name: "迅雷", fetch: func(s string) ([]byte, error) {
		if strings.Contains(s, "oracle/subtitle") {
			return []byte(`{"data":[{"name":"ABC-123.part1.srt","url":"https://subtitle.v.geilijiasu.com/1","ext":"srt"},{"name":"ABC-123.part2.srt","url":"https://subtitle.v.geilijiasu.com/2","ext":"srt"}]}`), nil
		}
		if strings.HasSuffix(s, "2") {
			return bytes.ReplaceAll(exampleSRT(), []byte("我們"), []byte("大家")), nil
		}
		return exampleSRT(), nil
	}}
	data := subSearch([]*subProvider{p}, a.ID, liveProgress{}, a, b)
	a.rank(data)
	b.rank(data)
	subCheckBatch([]*subRow{a, b})
	for _, x := range []*subRow{a, b} {
		if x.picked() == nil || subSegment(x.picked().Name, 2) != x.Part || !x.Downloaded || subOnlineSaved(x) {
			t.Fatal(x.label(), x.State, x.Reason)
		}
	}
	other := subRow{Video: b.Video, Part: 2, Parts: 2}
	other.rank([]subResult{{o: a.picked()}})
	if other.Downloaded || other.Pick != 0 {
		t.Fatal("part 1 attributed to part 2")
	}
}
func TestSub322DuplicateAndAlternate(t *testing.T) {
	opt := func(id, hash string) *subOption {
		return &subOption{Name: id + ".srt", Source: "本地", Hash: hash, End: 7000000, Count: 810}
	}
	a, b := &subRow{ID: "ABC-123", Video: "first.mp4"}, &subRow{ID: "ABC-124", Video: "second.mp4"}
	a.rank([]subResult{{o: opt(a.ID, "same")}})
	b.rank([]subResult{{o: opt(b.ID, "same")}, {o: opt(b.ID, "different")}})
	subCheckBatch([]*subRow{a, b})
	if !a.Review || a.Pick != 0 || b.Pick != 2 {
		t.Fatal(a, b)
	}
}

func TestSub322ArchiveIsolation(t *testing.T) {
	dir := t.TempDir()
	for _, sub := range []string{"#recycle", "原件备份", "backup"} {
		d := filepath.Join(dir, sub)
		if err := os.Mkdir(d, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(d, "ABC-123.zh.srt"), exampleSRT(), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "ABC-444.zip"), []byte("corrupt"), 0600); err != nil {
		t.Fatal(err)
	}
	list, err := subIndex(dir)
	if err != nil || len(subLocal(list, "ABC-123")) != 0 {
		t.Fatal(list, err)
	}
	if a := subLocal(list, "ABC-444"); len(a) != 1 || !a[0].failed {
		t.Fatal(a)
	}
}
func TestSub322Existing(t *testing.T) {
	dir := t.TempDir()
	put := func(name string, data string) string {
		path := filepath.Join(dir, name)
		if e := os.WriteFile(path, []byte(data), 0600); e != nil {
			t.Fatal(e)
		}
		return path
	}
	movie := put("JUL-123.mp4", "dummy")
	target := put("JUL-123.zh-CN.srt", "")
	row := &subRow{ID: "JUL-123", Video: movie, Target: target, Stamp: subVideoStamp(movie)}
	row.inspect(false)
	if row.Old == "" || row.ExistingIssue == "" || row.State != "已有字幕" {
		t.Fatal(row)
	}
	row.inspect(true)
	o, err := subRead(exampleSRT(), "本地", "JUL-123.zh.srt", false)
	if err != nil {
		t.Fatal(err)
	}
	row.Options = []*subOption{o}
	row.Pick = 1
	row.Manual = true
	logs := t.TempDir()
	if err = row.commit(logs); err != nil {
		t.Fatal(err)
	}
	backup, e := os.ReadFile(filepath.Join(logs, "原件备份", filepath.Base(target)))
	if e != nil || len(backup) > 0 {
		t.Fatal("empty backup", e)
	}
	put("JUL-123.nfo", "<movie><dvdid>JUL-124</dvdid></movie>")
	if err := row.verify(); err == nil || !strings.Contains(err.Error(), "NFO") {
		t.Fatal("missed conflict", err)
	}
	put("JUL-123.zh-CN.mp4", "dummy")
	if _, _, e := subExisting(movie); e == nil {
		t.Fatal("target collision")
	}
}
