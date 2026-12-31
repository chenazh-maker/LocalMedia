package main

import (
	"archive/zip"
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func exampleSRT() []byte {
	var b strings.Builder
	for i := 0; i < 32; i++ {
		t := int64(i) * 24000
		fmt.Fprintf(&b, "%d\n%s --> %s\n這是我們的測試字幕嗎？\n\n", i+1, subClock(t), subClock(t+2000))
	}
	return []byte(b.String())
}
func TestSubProviders(t *testing.T) {
	for _, name := range []string{"迅雷", "SubtitleCat"} {
		p := &subProvider{name: name, fetch: func(s string) ([]byte, error) {
			switch {
			case strings.Contains(s, "oracle/subtitle"):
				return []byte(`{"data":[{"name":"ABC-1234.srt","ext":"srt","url":"https://subtitle.v.geilijiasu.com/wrong"},{"name":"ABC-123.srt","languages":["简体"],"url":"https://subtitle.v.geilijiasu.com/good","ext":"srt"}]}`), nil
			case strings.Contains(s, "index.php"):
				return []byte(`<a href="subs/1/ABC-123-demo.html">demo</a><a href='subs/1/ABC-123%20jp.html'>go</a>`), nil
			case strings.HasSuffix(s, "jp.html"):
				return []byte(`<a href="/subs/1/ABC-123 jp-en.srt"></a><a href="/subs/1/ABC-123 jp-zh-CN.srt"></a>`), nil
			case strings.HasSuffix(s, "/good") || strings.HasSuffix(s, "%20jp-zh-CN.srt"):
				return exampleSRT(), nil
			}
			t.Fatalf("unexpected fetch %s", s)
			return nil, nil
		}}
		o, e := p.search("ABC-123")
		if e != nil || o == nil || o.Count != 32 || !bytes.Contains(o.data, []byte("这是我们的测试字幕吗")) {
			t.Fatal(name, e)
		}
		if _, e = p.get("https://untrusted.invalid/file"); e == nil {
			t.Fatal("allowed outside host")
		}
	}
}
func TestSubReject(t *testing.T) {
	for _, b := range [][]byte{[]byte("<html>error</html>"), bytes.ReplaceAll(exampleSRT(), []byte("這是我們的測試字幕嗎？"), []byte("English only")), exampleSRT()[:240]} {
		if _, e := subRead(b, "", "", false); e == nil {
			t.Fatal("invalid accepted")
		}
	}
	match := subMatcher("ABC-123")
	if !match("abc00123.zh.srt") || match("ZABC-123.srt") || match("ABC-123_ABC-456.srt") || match("ABC-123-preview.srt") || match("ABC-1234.srt") {
		t.Fatal("ambiguous code")
	}
}
func TestSubTimeRisk(t *testing.T) {
	a := &subOption{End: 7120000, Name: "ABC-123.srt"}
	b := &subOption{End: 910000, Name: "ABC-123.zh.srt"}
	r := &subRow{Video: "ABC-123.mp4"}
	r.rank([]subResult{{o: b}, {o: a}})
	if r.picked() != a {
		t.Fatal("did not exclude short version")
	}
	r = &subRow{}
	r.rank([]subResult{{o: &subOption{End: 5800000, Name: "ABC-123.srt"}}, {o: a}})
	if !r.Review || r.Pick != 0 {
		t.Fatal("conflict should require review")
	}
	r = &subRow{Part: 2, Parts: 2}
	r.rank([]subResult{{o: a}})
	if r.Pick != 0 || !r.Review {
		t.Fatal("whole film for segment")
	}
	if subSegment("ABC-123.part2_8K.zh.srt", 2) != 2 {
		t.Fatal("part")
	}
}
func TestSubSafeWrite(t *testing.T) {
	d := t.TempDir()
	movie := filepath.Join(d, "ABC-123-LTX.mp4")
	save := func(p string, b []byte) {
		if err := os.WriteFile(p, b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	save(movie, []byte("dummy"))
	save(subStem(movie)+".en.srt", []byte("1\n00:00:00,000 --> 00:00:01,000\nHello\n"))
	o, e := subRead(exampleSRT(), "本地", "ABC-123.srt", false)
	if e != nil {
		t.Fatal(e)
	}
	makeRow := func() *subRow {
		return &subRow{Video: movie, Stamp: subVideoStamp(movie), Target: subStem(movie) + ".zh-CN.srt", Options: []*subOption{o}, Pick: 1}
	}
	x := makeRow()
	x.inspect(false)
	if x.State != "缺失" {
		t.Fatal(x.State)
	}
	if e = x.commit(d); e != nil {
		t.Fatal(e)
	}
	if e = x.commit(d); e == nil {
		t.Fatal("overwrote file")
	}
	x = makeRow()
	x.inspect(false)
	if x.State != "已有字幕" {
		t.Fatal(x.State)
	}
	x = makeRow()
	x.inspect(true)
	x.Manual = true
	save(x.Target, []byte("changed"))
	if e = x.commit(d); e == nil {
		t.Fatal("ignored change")
	}
	x = makeRow()
	x.inspect(true)
	x.Manual = true
	if e = x.commit(d); e != nil {
		t.Fatal(e)
	}
	b, e := os.ReadFile(filepath.Join(d, "原件备份", filepath.Base(x.Target)))
	if e != nil || string(b) != "changed" {
		t.Fatal(e)
	}
	if b, _ := os.ReadFile(movie); string(b) != "dummy" {
		t.Fatal("changed video")
	}
	if yes, e := subConfirm(bufio.NewReader(strings.NewReader("2\n")), []*subRow{x}, "1"); e != nil || yes {
		t.Fatal("cancel")
	}
}
func TestSubRetryScope(t *testing.T) {
	logs := t.TempDir()
	d, e := newReport(logs)
	if e != nil {
		t.Fatal(e)
	}
	root := filepath.Join(logs, "film")
	b, _ := json.Marshal(subRetry{root, []string{filepath.Join(root, "sample.mp4")}})
	if e = createOnly(filepath.Join(d, "字幕待重试.json"), b); e != nil {
		t.Fatal(e)
	}
	if m, e := subPrevious(logs, root); e != nil || len(m) != 1 {
		t.Fatal(e)
	}
	if _, e := subPrevious(logs, logs); e == nil {
		t.Fatal("used another root")
	}
}
func TestSubArchive(t *testing.T) {
	d := t.TempDir()
	var data bytes.Buffer
	z := zip.NewWriter(&data)
	f, e := z.Create("test/ABC-123.chs.srt")
	if e != nil {
		t.Fatal(e)
	}
	f.Write(exampleSRT())
	if e = z.Close(); e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(filepath.Join(d, "source.zip"), data.Bytes(), 0600); e != nil {
		t.Fatal(e)
	}
	list, e := subIndex(d)
	if e != nil {
		t.Fatal(e)
	}
	a := subLocal(list, "ABC-123")
	if len(a) != 1 || a[0].o == nil {
		t.Fatal(a)
	}
	files, _ := os.ReadDir(d)
	if len(files) != 1 {
		t.Fatal("extracted archive")
	}
}
func TestSubOtherVersion(t *testing.T) {
	d := t.TempDir()
	for _, name := range []string{"ABC-123.mp4", "ABC-123.4k.mp4", "ABC-123.4k.zh-CN.srt"} {
		if e := os.WriteFile(filepath.Join(d, name), []byte("example"), 0600); e != nil {
			t.Fatal(e)
		}
	}
	if old, _, e := subExisting(filepath.Join(d, "ABC-123.mp4")); e != nil || old != "" {
		t.Fatal(e, old)
	}
	if old, h, e := subExisting(filepath.Join(d, "ABC-123.4k.mp4")); e != nil || old == "" || h == "" {
		t.Fatal(e, old)
	}
}
