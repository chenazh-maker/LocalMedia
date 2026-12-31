package main

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"image"
	"image/color"
	"image/jpeg"
	"math"
	"localmedia/dedup"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func mediaPut(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
}
func mediaRead(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// Small procedurally drawn fixtures exercise real JPEG decoding, dimensions,
// hash checks and quality comparison. There is no external image request.
func mediaArtSample(t *testing.T, w, h, variant int) []byte {
	t.Helper()
	palettes := [][5]color.RGBA{
		{{16, 41, 67, 255}, {67, 164, 165, 255}, {255, 219, 146, 255}, {29, 95, 107, 255}, {12, 46, 67, 255}},
		{{116, 63, 107, 255}, {244, 145, 119, 255}, {255, 229, 159, 255}, {128, 55, 82, 255}, {50, 32, 72, 255}},
		{{24, 25, 70, 255}, {126, 137, 220, 255}, {214, 248, 251, 255}, {45, 56, 124, 255}, {15, 26, 71, 255}},
		{{60, 84, 78, 255}, {188, 199, 143, 255}, {248, 229, 160, 255}, {71, 128, 108, 255}, {26, 66, 70, 255}},
	}
	p := palettes[variant%len(palettes)]
	im := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		v := float64(y) / float64(h)
		mix := func(a, b uint8) uint8 { return uint8((1-v)*float64(a) + v*float64(b)) }
		sky := color.RGBA{mix(p[0].R, p[1].R), mix(p[0].G, p[1].G), mix(p[0].B, p[1].B), 255}
		for x := 0; x < w; x++ {
			u := float64(x) / float64(w)
			f := float64(variant)
			c := sky
			dx, dy := u-.5-.14*math.Sin(f*4), (v-.377)*float64(h)/float64(w)
			if dx*dx+dy*dy < .052 {
				c = p[2]
			}
			if v > .5+.07*math.Sin(6*u+f)+.03*math.Sin(11*u) {
				c = p[3]
			}
			if v > .65+.1*math.Cos(5*u+2*f) {
				c = p[4]
			}
			if v > .79 && v < .8 || v > .83 && v < .84 && u > .32 && u < .68 {
				c = p[1]
			}
			im.SetRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if e := jpeg.Encode(&buf, im, &jpeg.Options{Quality: 94}); e != nil {
		t.Fatal(e)
	}
	return buf.Bytes()
}

func mediaSeed(t *testing.T, base, id string, seeds int) [][]byte {
	t.Helper()
	cache := filepath.Join(base, "缓存")
	md := Metadata{ID: id, Page: makerURL(id), Date: "2025-05-12", Original: "そよ風の午後", Studio: "模拟工作室", Actors: []string{"示例演员"}}
	data, err := json.Marshal(md)
	if err != nil {
		t.Fatal(err)
	}
	mediaPut(t, filepath.Join(cache, id+".json"), data)
	a, b := channels(id)
	var pictures [][]byte
	for i := 0; i < seeds; i++ {
		channel, cid := "mono/movie", a
		if i%2 == 1 {
			channel, cid = "digital/video", b
		}
		u := "https://awsimgsrc.dmm.co.jp/pics_dig/" + channel + "/" + cid + "/" + cid + "ps.jpg"
		file := strings.Split(channel, "/")[0] + "-" + cid + ".jpg"
		if i >= 2 {
			u = "https://pics.dmm.co.jp/" + channel + "/" + cid + "/" + cid + "ps.jpg"
			file = "small-" + file
		}
		pic := mediaArtSample(t, 480-i*120, 640-i*160, i)
		c := Cover{CID: cid, URL: u, SHA: digest(pic)}
		raw, e := json.Marshal(c)
		if e != nil {
			t.Fatal(e)
		}
		mediaPut(t, filepath.Join(cache, file), pic)
		mediaPut(t, filepath.Join(cache, file+".json"), raw)
		pictures = append(pictures, pic)
	}
	return pictures
}

type mediaScene struct {
	base, root, dir, video, nfo, poster string
	entries                             []guiEntry
	pics                                [][]byte
}

func newMediaScene(t *testing.T, images int) mediaScene {
	t.Helper()
	var f mediaScene
	f.base = filepath.Join(t.TempDir(), "本机资料")
	f.root = filepath.Join(t.TempDir(), "离线样本")
	f.dir = filepath.Join(f.root, "JUR-641")
	f.video = filepath.Join(f.dir, "JUR-641.mp4")
	f.nfo = filepath.Join(f.dir, "JUR-641.nfo")
	f.poster = filepath.Join(f.dir, "poster.jpg")
	if e := os.MkdirAll(filepath.Join(f.base, "记录"), 0700); e != nil {
		t.Fatal(e)
	}
	mediaPut(t, f.video, []byte("synthetic file, not video content"))
	f.pics = mediaSeed(t, f.base, "JUR-641", images)
	scan, e := dedup.MediaScan(f.root, filepath.Dir(f.base))
	if e != nil || len(scan.All) != 1 || scan.All[0].ID != "JUR-641" {
		t.Fatal(e, scan)
	}
	f.entries = []guiEntry{{Key: "row", V: scan.All[0]}}
	return f
}
func (f mediaScene) plan(t *testing.T, q guiRequest) *guiPlan {
	t.Helper()
	p, e := guiMedia(q, f.entries, f.base)
	if e != nil || p == nil || p.View.Kind != "media" || len(p.View.Rows) != len(f.entries) || !strings.Contains(p.View.Message, "联网 0 次") {
		t.Fatal(e, p)
	}
	return p
}
func mediaConfirm() guiRequest { return guiRequest{Confirm: true, Keys: []string{"row"}} }
func mediaSwitch(t *testing.T, p *guiPlan, n int) *guiPlan {
	t.Helper()
	q := mediaConfirm()
	q.Picks = map[string]int{"row": n}
	next, e := p.Revise(q)
	if e != nil || next.View.Rows[0].Pick != n {
		t.Fatal(e, next)
	}
	return next
}

func TestGUIMediaFillOfflineAndChooseThird(t *testing.T) {
	f := newMediaScene(t, 3)
	p := f.plan(t, guiRequest{Op: "fill", Mode: "both"})
	r := p.View.Rows[0]
	if !r.Can || !r.Editable || r.Pick != 1 || len(r.Options) != 4 || r.Original != "そよ風の午後" || r.Options[3].Image == "" {
		t.Fatalf("%+v", r)
	}
	if _, e := p.Commit(guiRequest{Keys: []string{"row"}}); e == nil {
		t.Fatal("implicit confirmation accepted")
	}
	q := mediaConfirm()
	q.Edits = map[string]string{"row": "午后 & 微风"}
	q.Picks = map[string]int{"row": 3}
	if _, e := p.Commit(q); e == nil {
		t.Fatal("changed draft committed without preview")
	}
	p, e := p.Revise(q)
	if e != nil {
		t.Fatal(e)
	}
	if fs, e := os.ReadDir(f.dir); e != nil || len(fs) != 1 {
		t.Fatal("preview changed source", e, fs)
	}
	out, e := p.Commit(q)
	if e != nil || out.Rows[0].State != "已写入并回读" {
		t.Fatal(e, out)
	}
	var n Movie
	if xml.Unmarshal(mediaRead(t, f.nfo), &n) != nil || n.Original != r.Original || n.Title != "JUR-641 午后 & 微风" {
		t.Fatal(n)
	}
	if !bytes.Equal(mediaRead(t, f.poster), f.pics[2]) {
		t.Fatal("wrong manual selection")
	}
	for _, name := range []string{"封面处理报告.xlsx", "NFO处理报告.xlsx", "写入预览.json", "执行记录.html"} {
		mediaRead(t, filepath.Join(out.Dir, name))
	}
	if _, e := os.Stat(filepath.Join(f.base, "中文片名.txt")); !os.IsNotExist(e) {
		t.Fatal("local dictionary changed", e)
	}
	p = f.plan(t, guiRequest{Op: "fill", Mode: "both"})
	if p.View.Rows[0].Can {
		t.Fatal("fill offered to overwrite")
	}
}

func TestGUIMediaR3OriginalRemainsLocked(t *testing.T) {
	f := newMediaScene(t, 2)
	old := mediaArtSample(t, 120, 160, 3)
	mediaPut(t, f.poster, old)
	p := f.plan(t, guiRequest{Op: "refresh", Mode: "art", Manual: true})
	r := p.View.Rows[0]
	if !r.Can || r.Pick != 0 || r.Image == "" || len(r.Options) != 3 || r.Options[0].Image != r.Image {
		t.Fatal(r)
	}
	p = mediaSwitch(t, p, 2)
	if p.View.Rows[0].Action != "替换封面" {
		t.Fatal(p.View)
	}
	p = mediaSwitch(t, p, 0)
	if p.View.Rows[0].Action != "不写入" || !strings.Contains(p.View.Message, "0 张封面") {
		t.Fatal(p.View)
	}
	out, e := p.Commit(mediaConfirm())
	if e != nil || out.Dir != "" || !bytes.Equal(mediaRead(t, f.poster), old) {
		t.Fatal("R3", e, out)
	}
	batch := f.plan(t, guiRequest{Op: "refresh", Mode: "art"})
	if batch.View.Rows[0].Pick != 1 {
		t.Fatal(batch.View)
	}
	out, e = batch.Commit(mediaConfirm())
	if e != nil || !bytes.Equal(mediaRead(t, f.poster), f.pics[0]) {
		t.Fatal(e, out)
	}
	if !bytes.Equal(mediaRead(t, filepath.Join(out.Dir, "原件备份", "0001-JUR-641", "poster.jpg")), old) {
		t.Fatal("backup mismatch")
	}
	if _, e = os.Stat(f.nfo); !os.IsNotExist(e) {
		t.Fatal("art mode touched NFO")
	}
	mediaRead(t, filepath.Join(out.Dir, "覆盖执行记录.xlsx"))
}

func TestGUIMediaProtectStaleFiles(t *testing.T) {
	f := newMediaScene(t, 1)
	old := mediaArtSample(t, 120, 160, 3)
	mediaPut(t, f.poster, old)
	q := guiRequest{Op: "refresh", Mode: "art"}
	p := f.plan(t, q)
	other := mediaArtSample(t, 120, 160, 1)
	mediaPut(t, f.poster, other)
	if _, e := p.Commit(mediaConfirm()); e == nil || !bytes.Equal(mediaRead(t, f.poster), other) {
		t.Fatal("original changed", e)
	}
	p = f.plan(t, q)
	mediaPut(t, filepath.Join(f.base, "缓存", "mono-jur641.jpg"), []byte("corrupt"))
	if _, e := p.Commit(mediaConfirm()); e == nil || !bytes.Equal(mediaRead(t, f.poster), other) {
		t.Fatal("cache changed", e)
	}
	p = f.plan(t, guiRequest{Op: "fill", Mode: "nfo"})
	mediaPut(t, f.nfo, []byte("<movie><title>already there</title></movie>"))
	if _, e := p.Commit(mediaConfirm()); e == nil || !bytes.Contains(mediaRead(t, f.nfo), []byte("already there")) {
		t.Fatal("new existing file overwritten", e)
	}
}

func TestGUIMediaExistingNFOAndWrongID(t *testing.T) {
	f := newMediaScene(t, 1)
	old := []byte("<movie><title>保留手填片名</title><custom>原封保留</custom></movie>")
	mediaPut(t, f.nfo, old)
	q := guiRequest{Op: "refresh", Mode: "nfo", Text: "keep"}
	p := f.plan(t, q)
	if r := p.View.Rows[0]; !r.Can || r.Editable || r.Title != "保留手填片名" || len(r.Options) != 0 {
		t.Fatal(r)
	}
	out, e := p.Commit(mediaConfirm())
	if e != nil || !bytes.Equal(mediaRead(t, filepath.Join(out.Dir, "原件备份", "0001-JUR-641", "JUR-641.nfo")), old) {
		t.Fatal(out, e)
	}
	got := mediaRead(t, f.nfo)
	for _, want := range []string{"<title>保留手填片名</title>", "<custom>原封保留</custom>", "<originaltitle>そよ風の午後</originaltitle>"} {
		if !bytes.Contains(got, []byte(want)) {
			t.Fatal(want, string(got))
		}
	}
	if _, e = os.Stat(f.poster); !os.IsNotExist(e) {
		t.Fatal("NFO operation wrote art")
	}
	mediaPut(t, f.nfo, []byte("<movie><title>XYZ-345 标题冲突</title></movie>"))
	for _, op := range []string{"fill", "refresh"} {
		p = f.plan(t, guiRequest{Op: op, Mode: "both"})
		if r := p.View.Rows[0]; r.Can || !r.Review {
			t.Fatal("ownership conflict accepted", r)
		}
	}
}

func TestGUIMediaNoPartialNFOAndInvalidChoices(t *testing.T) {
	f := newMediaScene(t, 2)
	mediaPut(t, filepath.Join(f.base, "缓存", "JUR-641.json"), []byte("{}"))
	mediaPut(t, filepath.Join(f.base, "中文片名.txt"), []byte("JUR-641=仅本机名"))
	p := f.plan(t, guiRequest{Op: "fill", Mode: "both"})
	if r := p.View.Rows[0]; r.Action != "新增封面" || r.Editable {
		t.Fatal(r)
	}
	for _, q := range []guiRequest{
		{Keys: []string{"row", "row"}}, {Keys: []string{"other"}},
		{Picks: map[string]int{"row": 99}}, {Picks: map[string]int{"row": -1}},
		{Edits: map[string]string{"row": "无原名"}}} {
		if _, e := p.Revise(q); e == nil {
			t.Fatal("invalid request accepted", q)
		}
	}
	if _, e := p.Commit(mediaConfirm()); e != nil {
		t.Fatal(e)
	}
	if _, e := os.Stat(f.nfo); !os.IsNotExist(e) {
		t.Fatal("partial NFO created", e)
	}
	if !bytes.Equal(mediaRead(t, f.poster), f.pics[0]) {
		t.Fatal("independent fill failed")
	}
}
