package main

import (
	"archive/zip"
	"encoding/json"

	"io"
	"localmedia/dedup"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func Test316Suffix(t *testing.T) {
	dir := t.TempDir()
	cache := t.TempDir()
	for _, p := range []string{"CJOD-369-CJULIA/CJOD-369.mp4", "CJOD-402/CJOD-402-RESTORED.mkv", "CJOD-304-CJULIA/movie.mp4", "CJOD-990-OTHER/CJOD-991.mkv", "CJOD-992/CJOD-992-PART1.mp4", "CJOD-993-TEST/CJOD-993.mp4", "CJOD-993-TEST/extra.mkv"} {
		file := filepath.Join(dir, p)
		os.MkdirAll(filepath.Dir(file), 0700)
		if e := os.WriteFile(file, []byte("synthetic"), 0600); e != nil {
			t.Fatal(e)
		}
	}
	rep, e := dedup.MediaScan(dir, cache)
	if e != nil {
		t.Fatal(e)
	}
	var all []*Item
	l := library(cache, true)
	l.mode = "12"
	count := 0
	for _, v := range rep.All {
		m := Metadata{ID: v.ID, Original: "テスト", Actors: []string{"Example"}, Date: "1999-01-03", Page: productURL(v.ID, "JavBus")}
		d, _ := json.Marshal(m)
		os.WriteFile(filepath.Join(cache, "extra-"+v.ID+".json"), d, 0600)
		x := prepare(l, v, "12", nil)
		switch v.ID {
		case "CJOD-369", "CJOD-402", "CJOD-304":
			if x.Blocked || len(x.NFOData) == 0 || v.MediaNotice == "" || !strings.Contains(x.Note, v.MediaNotice) {
				t.Fatalf("%+v %s", v, x.Note)
			}
			if e := applyItem(x); e != nil || !x.NFOWritten {
				t.Fatalf("%v %v", x, e)
			}
			count++
		default:
			if !x.Blocked {
				t.Fatalf("expected stop: %+v", v)
			}
		}
		all = append(all, x)
	}
	if count != 3 || len(rep.All) != 7 || l.requests != 0 {
		t.Fatalf("count %d", count)
	}
	if e = nfoReport(cache, all, false); e != nil {
		t.Fatal(e)
	}
	if e = coverReport(cache, all, false); e != nil {
		t.Fatal(e)
	}
	if e = report(cache, all, "preview", l); e != nil {
		t.Fatal(e)
	}
	for _, f := range []string{"NFO处理报告.xlsx", "封面处理报告.xlsx"} {
		z, e := zip.OpenReader(filepath.Join(cache, f))
		if e != nil {
			t.Fatal(e)
		}
		var data string
		for _, entry := range z.File {
			if strings.HasSuffix(entry.Name, "sheet3.xml") {
				r, _ := entry.Open()
				b, _ := io.ReadAll(r)
				r.Close()
				data = string(b)
			}
		}
		z.Close()
		for _, term := range []string{"CJULIA", "RESTORED", "CJOD-369", "CJOD-402", "CJOD-304"} {
			if !strings.Contains(data, term) {
				t.Fatal(f, term)
			}
		}
	}
}
func Test317NoPartial(t *testing.T) {
	id := "WAAA-615"
	l := library(t.TempDir(), false)
	l.mode = "12"
	l.pageID = id
	l.pages = map[string]pageResult{}
	for _, url := range []string{r18Lookup(id), librarySearch(id), productURL(id, "JavDB"), productURL(id, "JavBus")} {
		l.pages[url] = pageResult{body: ""}
	}
	for _, s := range extraSources(id) {
		l.pages[extraAddress(s, id)] = pageResult{body: ""}
	}
	l.pages[productURL(id, "JavBus")] = pageResult{body: `<h3>WAAA-615</h3><p><span>発売日</span>2001-04-02</p>`}
	x := &Item{ID: id}
	x.ZH = "本地中文"
	if err := l.fillText(x); err == nil || x.ready() || len(x.NFOData) > 0 || x.Info.Date == "" || l.requests != 0 {
		t.Fatal(x, err)
	}
	for _, title := range []string{"", id, " " + id + " ", "-"} {
		if _, err := nfoBytes(Metadata{ID: id, Original: title, Date: "2001-04-02", Actors: []string{"A"}}, "已有中文"); err == nil {
			t.Fatal(title)
		}
	}
}
func Test317Existing(t *testing.T) {
	id := "ABC-999"
	path := filepath.Join(t.TempDir(), "movie.nfo")
	for _, title := range []string{"", id, "旅の記録"} {
		raw := []byte("<movie><title>" + id + "</title><originaltitle>" + title + "</originaltitle></movie>")
		if e := os.WriteFile(path, raw, 0600); e != nil {
			t.Fatal(e)
		}
		if missing, e := missingOriginal(path, id); e != nil || missing != (title != "旅の記録") {
			t.Fatal(missing, e)
		}
	}
	v := &titleEdit{Item: Item{ID: id}}
	if err := v.plan("测试"); err != nil || v.proposed != "测试" || len(v.NFOData) != 0 {
		t.Fatal("manual created a new NFO")
	}
}
