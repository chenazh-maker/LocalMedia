package main

import (
	"bufio"
	"encoding/xml"
	"localmedia/dedup"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestConfirmV3(t *testing.T) {
	v, e := choice(bufio.NewReader(strings.NewReader("\nwrong\n2\r\n")), "", "12")
	if e != nil || v != "2" {
		t.Fatal(v, e)
	}
	if _, e = choice(bufio.NewReader(strings.NewReader("1")), "", "12"); e == nil {
		t.Fatal("incomplete confirmation")
	}
}
func TestChannelPairs(t *testing.T) {
	for _, k := range [][3]string{{"JUR-863", "jur863", "jur00863"}, {"DLDSS-542", "1dldss542", "1dldss00542"}, {"HODV-22061", "41hodv22061", "5642hodv22061"}} {
		a, b := channels(k[0])
		if a != k[1] || b != k[2] {
			t.Fatal(a, b)
		}
	}
}
func TestSafeMedia(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "ABC-111-C.mp4")
	if e := os.WriteFile(path, []byte("standin"), 0600); e != nil {
		t.Fatal(e)
	}
	fi, _ := os.Stat(path)
	v := &dedup.Entry{Path: path, ID: "ABC-111", Size: fi.Size(), M: fi.ModTime()}
	l := library(t.TempDir(), true)
	x := prepare(l, v, "3", nil)
	if x.ready() || l.requests != 0 {
		t.Fatal("missing offline cache should not produce work")
	}
	original := "a & b <text>"
	d, e := nfoBytes(Metadata{ID: v.ID, Original: original, Studio: "sample", Date: "2024-05-01", Actors: []string{"A", "B"}}, "短标题")
	if e != nil {
		t.Fatal(e)
	}
	var movie Movie
	if e = xml.Unmarshal(d, &movie); e != nil || movie.Original != original || movie.Title != "ABC-111 短标题" || len(movie.Actors) != 2 {
		t.Fatal(movie)
	}
	x.NFOData = d
	if e = applyItem(x); e != nil {
		t.Fatal(e)
	}
	if e = applyItem(x); e == nil {
		t.Fatal("stale plan allowed")
	}
	if e = createOnly(x.NFO, []byte("bad")); e == nil {
		t.Fatal("overwrite")
	}
	if e = os.WriteFile(x.Poster, []byte("existing"), 0600); e != nil {
		t.Fatal(e)
	}
	y := prepare(l, v, "3", nil)
	if y.ready() || y.Blocked || l.requests != 0 {
		t.Fatal(y)
	}
	if e = os.WriteFile(filepath.Join(dir, "other.mkv"), []byte("second"), 0600); e != nil {
		t.Fatal(e)
	}
	if _, e = inspect(path); e == nil {
		t.Fatal("multiple videos")
	}
}
func TestSizeAndDuplicate(t *testing.T) {
	a := Cover{W: 147, H: 200}
	if a.hd() {
		t.Fatal("thumbnail accepted")
	}
	if decode(&a, []byte("not a jpeg")) == nil {
		t.Fatal("invalid JPEG")
	}
	x := &Item{ID: "AAA-101", A: Cover{SHA: "a"}, Selected: "A"}
	y := &Item{ID: "BBB-202", B: Cover{SHA: "a"}, Selected: "B"}
	crossCheck([]*Item{x, y})
	if !x.Conflict || !y.Conflict || x.cover() != nil || y.cover() != nil {
		t.Fatal("same image on multiple codes")
	}
}
func TestTimeConflict(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "ABC-123.mp4")
	if err := os.WriteFile(p, []byte("video"), 0600); err != nil {
		t.Fatal(err)
	}
	if validateBefore(&Item{Video: p, Size: 5, Time: time.Unix(1, 0)}) == nil {
		t.Fatal("changed timestamp")
	}
}
func TestMakerFields(t *testing.T) {
	body := `<h2 class="p-workPage__title">日文原題</h2><div class="th">女優</div><a href="/actress/detail/1">a</a><a href="/actress/detail/2">b</a><div class="th">発売日</div><a href="/works/list/date/2026-10-23"></a><div class="th">品番</div><p> JUR641 </p><div class="th">収録時間</div>cid=jur641/ cid=jur00641/`
	m, e := parseMaker("JUR-641", body)
	if e != nil || len(m.Actors) != 2 {
		t.Fatal(m, e)
	}
	if _, e = parseMaker("JUR-847", body); e == nil {
		t.Fatal("other ID accepted")
	}
}
