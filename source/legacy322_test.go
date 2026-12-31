package main

import (
	"bufio"
	"bytes"
	"image"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"localmedia/dedup"
)

func TestMedia322ChecksContentAndOwnership(t *testing.T) {
	dir := t.TempDir()
	v := &dedup.Entry{ID: "ABC-123", Path: filepath.Join(dir, "ABC-123.mp4")}
	put := func(name string, data []byte) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	put("ABC-123.mp4", []byte("movie"))
	if c := checkMedia(v); !c.canFill() || !c.needNFO || !c.needPoster {
		t.Fatal(c)
	}
	put("poster.jpg", []byte("not an image"))
	if c := checkMedia(v); c.canFill() || !c.needNFO || !strings.Contains(c.message(), "主图损坏") {
		t.Fatal(c)
	}
	for _, field := range []string{`<uniqueid type="catalog">XYZ-345</uniqueid>`, `<dvdid>XYZ-345</dvdid>`, `<title>XYZ-345 其他片名</title>`} {
		put("movie.nfo", []byte("<movie>"+field+"<originaltitle>春の旅</originaltitle></movie>"))
		c := checkMedia(v)
		if c.canFill() || len(c.issues) != 2 || !strings.Contains(c.message(), "NFO") || !strings.Contains(c.message(), "主图损坏") {
			t.Fatal(c)
		}
	}
	im := image.NewRGBA(image.Rect(0, 0, 72, 96))
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, im, nil); err != nil {
		t.Fatal(err)
	}
	put("poster.jpg", buf.Bytes()[:buf.Len()-12])
	put("movie.nfo", []byte("<movie><title>春の旅</title></movie>"))
	if c := checkMedia(v); !c.needOriginal || !strings.Contains(c.message(), "完整解码") {
		t.Fatal(c)
	}
	put("poster.jpg", buf.Bytes())
	if c := checkMedia(v); !c.needOriginal || c.canFill() || len(c.issues) != 0 {
		t.Fatal(c)
	}
	put("movie.nfo", []byte("<movie><dvdid>ABC-123</dvdid><originaltitle>春の旅</originaltitle></movie>"))
	if c := checkMedia(v); c.message() != "已有文字与主图" {
		t.Fatal(c)
	}
	if err := os.Rename(filepath.Join(dir, "movie.nfo"), filepath.Join(dir, "different.nfo")); err != nil {
		t.Fatal(err)
	}
	if c := checkMedia(v); !strings.Contains(c.message(), "文件名") {
		t.Fatal(c)
	}
	v.FolderFallback = true
	v.FolderAnchor = filepath.Dir(dir)
	if c := checkMedia(v); !strings.Contains(c.message(), "非直属") {
		t.Fatal(c)
	}
}

func TestMedia322PNG(t *testing.T) {
	var data bytes.Buffer
	if err := png.Encode(&data, image.NewRGBA(image.Rect(0, 0, 72, 96))); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "poster.png")
	if err := os.WriteFile(path, data.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	if err := checkMediaPoster(path); err != nil {
		t.Fatal(err)
	}
}

func TestTitle322LocalOneNamePerMovie(t *testing.T) {
	_, r := sibling320(t, "juvr00284.part1_8K", "juvr00284.part2_8K")
	if len(r.All) != 2 || r.All[0].SiblingKey == "" {
		t.Fatal("not a complete group")
	}
	base := t.TempDir()
	if err := os.Mkdir(filepath.Join(base, "记录"), 0700); err != nil {
		t.Fatal(err)
	}
	in := bufio.NewReader(strings.NewReader("共同标题\n1\n"))
	if err := updateTitles(in, base, r.All, false, true); err != nil {
		t.Fatal(err)
	}
	titles, err := titleMap(base)
	if err != nil || len(titles) != 1 || titles["JUVR-284"] != "共同标题" {
		t.Fatal(titles, err)
	}
	records, _ := filepath.Glob(filepath.Join(base, "记录", "*", "片名执行记录.txt"))
	if len(records) != 1 {
		t.Fatal(records)
	}
	data, err := os.ReadFile(records[0])
	if err != nil || strings.Count(string(data), "JUVR-284") != 1 || !strings.Contains(string(data), "共 2 段") {
		t.Fatal(err, string(data))
	}
	for _, v := range r.All {
		files, err := os.ReadDir(filepath.Dir(v.Path))
		if err != nil || len(files) != 1 {
			t.Fatal(files, err)
		}
	}
}

func TestTitle322UnrelatedEditsStaySeparate(t *testing.T) {
	var edits []*titleEdit
	for _, v := range []struct{ key, nfo string }{{"one", ""}, {"two", ""}, {"one", "A.nfo"}, {"one", "B.nfo"}, {"", ""}, {"", ""}} {
		edits = append(edits, &titleEdit{Item: Item{ID: "ABC-123", siblingKey: v.key, Old: existing{NFO: v.nfo}}})
	}
	if got, multi := manualTitleGroups(edits); len(got) != len(edits) || len(multi) != 0 {
		t.Fatal(len(got), multi)
	}
}
