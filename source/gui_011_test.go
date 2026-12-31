package main

import (
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGUI011NetworkAndPrivacy(t *testing.T) {
	f := newWorkbenchFixture(t)
	state := func(s *guiSession) map[string]any {
		r, e := s.settings()
		if e != nil {
			t.Fatal(e)
		}
		return r.Data.(map[string]any)
	}
	if state(f.s)["Network"] != "询问" || state(f.s)["Duration"] != false {
		t.Fatal("defaults")
	}
	if _, e := f.s.dispatch(guiRequest{Op: "resolve", Online: true}); e == nil {
		t.Fatal("bypassed prompt")
	}
	for _, m := range []string{"本次允许", "始终允许", "仅离线", "询问"} {
		f.run(t, guiRequest{Op: "set", Mode: m, Value: "1"})
		if state(f.s)["Network"] != m {
			t.Fatal(m)
		}
		n := &guiSession{bin: f.s.bin, base: f.s.base}
		next := m
		if m == "本次允许" {
			next = "询问"
		}
		if state(n)["Network"] != next {
			t.Fatal("persist", m)
		}
		_, e := f.s.dispatch(guiRequest{Op: "resolve", Online: true, Authorized: true, Query: "ABC-123"})
		if (e != nil) != (m == "仅离线") {
			t.Fatal(m, e)
		}
	}
}
func TestGUI011HistoryAndChanges(t *testing.T) {
	f := newWorkbenchFixture(t)
	f.put(t, "A/ABC-123.mp4", "v1")
	f.put(t, "A/movie.nfo", workbenchNFO)
	if f.scan(t)[0].New {
		t.Fatal("first snapshot")
	}
	r := f.run(t, guiRequest{Op: "scan", Root: f.root})
	if r.Data.(map[string]any)["Reused"] != 1 {
		t.Fatal(r.Data)
	}
	f.put(t, "B/ABC-456.mp4", "v2")
	r = f.run(t, guiRequest{Op: "scan", Root: f.root})
	if r.Data.(map[string]any)["Reused"] != 1 || r.Data.(map[string]any)["Added"] != 1 {
		t.Fatal(r.Data)
	}
	row := r.Rows[0]
	if row.ID != "ABC-123" {
		row = r.Rows[1]
	}
	plan := f.run(t, f.title(row, "新标题"))
	f.run(t, workbenchCommit(plan))
	changed := f.run(t, guiRequest{Op: "updateRows", Keys: []string{row.Key}})
	if len(changed.Rows) != 1 || changed.Rows[0].Title != "新标题" || len(f.s.rows) != 2 {
		t.Fatal(changed)
	}
	h := f.run(t, guiRequest{Op: "history"}).Data.([]historyHead)
	if len(h) != 1 {
		t.Fatal(h)
	}
	if err := os.Rename(f.root, f.root+"-detached"); err != nil {
		t.Fatal(err)
	}
	snap := f.run(t, guiRequest{Op: "history", Key: h[0].Key})
	if len(snap.Rows) != 2 || snap.Rows[0].Title != "新标题" || snap.Rows[0].Editable || snap.Rows[0].Can {
		t.Fatal(snap)
	}
	if _, e := f.s.dispatch(f.title(snap.Rows[0], "不可写")); e == nil {
		t.Fatal("offline write")
	}
	f.put(t, "A/ABC-123.mp4", "replacement")
	f.scan(t)
	if a := f.run(t, guiRequest{Op: "history"}).Data.([]historyHead); len(a) != 2 {
		t.Fatal("different root same path merged")
	}
	f.run(t, guiRequest{Op: "set", Mode: "询问", Value: "1", SessionOnly: true})
	if f.run(t, guiRequest{Op: "history"}).Data != nil {
		t.Fatal("history in session mode")
	}
}
func TestGUI011DurationHeaders(t *testing.T) {
	d := t.TempDir()
	check := func(name string, b []byte, ms int64) {
		p := filepath.Join(d, name)
		guiSubWrite(t, p, b)
		if got := videoDuration(p, subVideoStamp(p)); got != ms {
			t.Fatalf("%s %d expected %d", name, got, ms)
		}
		if videoDuration(p, "old stamp") != 0 {
			t.Fatal("changed video")
		}
		workbenchCheck(t, p, string(b))
	}
	mp := make([]byte, 80)
	copy(mp[4:], "mdat")
	binary.BigEndian.PutUint32(mp, 44)
	binary.BigEndian.PutUint32(mp[44:], 36)
	copy(mp[48:], "moov")
	binary.BigEndian.PutUint32(mp[52:], 28)
	copy(mp[56:], "mvhd")
	binary.BigEndian.PutUint32(mp[72:], 1000)
	binary.BigEndian.PutUint32(mp[76:], 1234500)
	check("a.mp4", mp, 1234500)
	mk := []byte{0x18, 0x53, 0x80, 0x67, 0xff, 0x15, 0x49, 0xa9, 0x66, 0x8b, 0x44, 0x89, 0x88, 0, 0, 0, 0, 0, 0, 0, 0}
	binary.BigEndian.PutUint64(mk[13:], math.Float64bits(6789000))
	check("a.mkv", mk, 6789000)
	avi := make([]byte, 52)
	copy(avi, "RIFF")
	copy(avi[8:], "AVI LIST")
	copy(avi[20:], "hdrlavih")
	binary.LittleEndian.PutUint32(avi[28:], 56)
	binary.LittleEndian.PutUint32(avi[32:], 40000)
	binary.LittleEndian.PutUint32(avi[48:], 30000)
	check("a.avi", avi, 1200000)
	check("broken.mov", mp[:40], 0)
	check("unknown.ts", mp, 0)
	f := newWorkbenchFixture(t)
	path := f.put(t, "ABC-123.mp4", string(mp))
	f.put(t, "ABC-123.zh-CN.srt", string(guiSubSRT()))
	q := guiRequest{Op: "sub", Root: f.root, Mode: "2", Duration: true}
	if x := f.run(t, q); strings.Contains(x.Rows[0].Action, "视频时长") {
		t.Fatal("read without preference")
	}
	f.run(t, guiRequest{Op: "set", Mode: "仅离线", Value: "1", Duration: true})
	if x := f.run(t, q); !strings.Contains(x.Rows[0].Action, "末尾差") {
		t.Fatal(x.Rows)
	}
	workbenchCheck(t, path, string(mp))
}
func TestGUI011SubSelectionAndSample(t *testing.T) {
	f := newWorkbenchFixture(t)
	f.put(t, "A/ABC-123.mp4", "1")
	f.put(t, "B/ABC-456.mp4", "2")
	src := t.TempDir()
	guiSubWrite(t, filepath.Join(src, "ABC-123.srt"), guiSubSRT())
	guiSubWrite(t, filepath.Join(src, "ABC-456.srt"), guiSubSRT())
	rows := f.scan(t)
	q := guiRequest{Op: "sub", Mode: "5", Root: f.root, Source: src, Keys: []string{rows[0].Key}}
	r := f.run(t, q)
	if len(r.Rows) != 1 || r.Rows[0].ID != rows[0].ID {
		t.Fatal("unselected subtitles")
	}
	x := guiRequest{Op: "sampleSub", Token: r.Token, Key: "1", Picks: map[string]int{"1": 1}}
	lines := f.run(t, x).Data.([]captionLine)
	if len(lines) != 40 || !strings.Contains(lines[18].Text, "19") {
		t.Fatal("content")
	}
	x.Token = "stale"
	if _, e := f.s.dispatch(x); e == nil {
		t.Fatal("old token")
	}
	f.run(t, guiRequest{Op: "cancel"})
	x.Token = r.Token
	if _, e := f.s.dispatch(x); e == nil {
		t.Fatal("cancelled sample")
	}
}
