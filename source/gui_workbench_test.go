package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"encoding/xml"
	"io"
	"localmedia/dedup"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Bind a session directly to a fresh fake installation. Do not start a
// browser, inspect the desktop, or open a real media directory in these tests.
type workbenchFixture struct {
	s    *guiSession
	root string
}

func newWorkbenchFixture(t *testing.T) workbenchFixture {
	t.Helper()
	bin := t.TempDir()
	base := filepath.Join(bin, "本机资料")
	root := filepath.Join(t.TempDir(), "测试 影片")
	for _, dir := range []string{root, filepath.Join(base, "记录"), filepath.Join(base, "缓存")} {
		if e := os.MkdirAll(dir, 0700); e != nil {
			t.Fatal(e)
		}
	}
	return workbenchFixture{&guiSession{bin: bin, base: base}, root}
}

func (f workbenchFixture) put(t *testing.T, name, contents string) string {
	t.Helper()
	p := filepath.Join(f.root, name)
	if e := os.MkdirAll(filepath.Dir(p), 0700); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(p, []byte(contents), 0600); e != nil {
		t.Fatal(e)
	}
	return p
}

func workbenchCheck(t *testing.T, path, expected string) {
	t.Helper()
	if b, e := os.ReadFile(path); e != nil || string(b) != expected {
		t.Fatalf("unexpected change to %s: %v %q", filepath.Base(path), e, b)
	}
}

func (f workbenchFixture) run(t *testing.T, q guiRequest) guiResult {
	t.Helper()
	out, e := f.s.dispatch(q)
	if e != nil {
		t.Fatalf("%s: %v", q.Op, e)
	}
	return out
}

func (f workbenchFixture) scan(t *testing.T) []guiRow {
	t.Helper()
	out := f.run(t, guiRequest{Op: "scan", Root: f.root})
	if out.Kind != "scan" || len(out.Rows) == 0 {
		t.Fatal(out)
	}
	return out.Rows
}

func (f workbenchFixture) title(row guiRow, title string) guiRequest {
	return guiRequest{Op: "titles", Mode: "apply", Root: f.root, Keys: []string{row.Key}, Edits: map[string]string{row.Key: title}}
}

func workbenchCommit(plan guiResult) guiRequest {
	return guiRequest{Op: "commit", Confirm: true, Token: plan.Token, Keys: []string{plan.Rows[0].Key}}
}

const workbenchNFO = "\ufeff<?xml version=\"1.0\" encoding=\"UTF-8\"?>\r\n<movie>\r\n  <title>ABC-123 旧标题</title>\r\n  <originaltitle>春の旅</originaltitle>\r\n  <!-- keep -->\r\n  <actor><name>甲</name></actor>\r\n  <custom x=\"1\">A &amp; B</custom>\r\n</movie>\r\n"

func TestGUIWorkbenchExactTitleAndBackup(t *testing.T) {
	f := newWorkbenchFixture(t)
	video := f.put(t, "ABC-123.mp4", "video fixture")
	subtitle := f.put(t, "ABC-123.zh-CN.srt", string(exampleSRT()))
	nfo := f.put(t, "movie.nfo", workbenchNFO)
	row := f.scan(t)[0]
	if !row.Editable || row.ID != "ABC-123" || row.Title != "旧标题" || row.Original != "春の旅" || row.Sub != "已有中文" {
		t.Fatal(row)
	}
	plan := f.run(t, f.title(row, "新片名 & <测试>"))
	if plan.Token == "" || plan.Kind != "titles" || plan.Rows[0].Title != "ABC-123 新片名 & <测试>" || plan.Rows[0].Target != nfo {
		t.Fatal(plan)
	}
	workbenchCheck(t, nfo, workbenchNFO)
	q := workbenchCommit(plan)
	q.NoBackup = true
	q.Edits = map[string]string{row.Key: "not previewed"}
	done := f.run(t, q)
	if len(done.Rows) != 1 || done.Rows[0].State != "已写入" {
		t.Fatal(done)
	}
	workbenchCheck(t, nfo, strings.Replace(workbenchNFO, "旧标题", "新片名 &amp; &lt;测试&gt;", 1))
	workbenchCheck(t, video, "video fixture")
	workbenchCheck(t, subtitle, string(exampleSRT()))
	backups, e := filepath.Glob(filepath.Join(done.Dir, "*.nfo"))
	if e != nil || len(backups) != 1 {
		t.Fatal("missing backup", backups, e)
	}
	workbenchCheck(t, backups[0], workbenchNFO)
	if _, e := f.s.dispatch(q); e == nil {
		t.Fatal("same plan was committed twice")
	}
}

func TestGUIWorkbenchRejectStaleAndWrongSelection(t *testing.T) {
	f := newWorkbenchFixture(t)
	f.put(t, "ABC-123.mp4", "fixture")
	nfo := f.put(t, "movie.nfo", workbenchNFO)
	row := f.scan(t)[0]
	prepare := f.title(row, "新片名")
	for _, keys := range [][]string{nil, {"unknown"}, {row.Key, row.Key}} {
		bad := prepare
		bad.Keys = keys
		if _, e := f.s.dispatch(bad); e == nil {
			t.Fatal("bad targets accepted", keys)
		}
	}
	start := func() guiRequest {
		p := f.run(t, prepare)
		if p.Token == "" {
			t.Fatal("missing plan", p)
		}
		return workbenchCommit(p)
	}
	reject := func(q guiRequest) {
		t.Helper()
		if _, e := f.s.dispatch(q); e == nil {
			t.Fatal("stale or unauthorized request accepted", q)
		}
	}
	q := start()
	q.Confirm = false
	reject(q)
	q = start()
	q.Token += "stale"
	reject(q)
	q = start()
	q.Keys = []string{"unknown"}
	reject(q)
	q = start()
	f.run(t, guiRequest{Op: "cancel"})
	reject(q)
	q = start()
	f.scan(t)
	reject(q)
	workbenchCheck(t, nfo, workbenchNFO)
	q = start()
	changed := strings.Replace(workbenchNFO, "旧标题", "外部改动", 1)
	f.put(t, "movie.nfo", changed)
	reject(q)
	workbenchCheck(t, nfo, changed)
}

func TestGUIWorkbenchRootIdentity(t *testing.T) {
	f := newWorkbenchFixture(t)
	f.put(t, "ABC-123.mp4", "fixture")
	f.put(t, "movie.nfo", workbenchNFO)
	row := f.scan(t)[0]
	plan := f.run(t, f.title(row, "改名"))
	if plan.Token == "" {
		t.Fatal(plan)
	}
	if err := os.Rename(f.root, f.root+".old"); err != nil {
		t.Fatal(err)
	}
	f.put(t, "ABC-123.mp4", "fixture")
	nfo := f.put(t, "movie.nfo", workbenchNFO)
	if e := f.s.guard(f.root, f.s.rootInfo); e == nil {
		t.Fatal("replaced root accepted")
	}
	if _, e := f.s.dispatch(workbenchCommit(plan)); e == nil {
		t.Fatal("stale root commit")
	}
	workbenchCheck(t, nfo, workbenchNFO)
}

func TestGUIWorkbenchR1(t *testing.T) {
	for _, x := range []struct {
		name, sep, last string
		sibling, match  bool
	}{
		{"dot", ".", "2160p", false, false},
		{"underscore", "_", "2160p", false, false},
		{"space", " ", "2160p", false, false},
		{"siblings", ".", "2160p", true, false},
		{"equal", ".", "1080p", false, true},
		{"equalSibling", ".", "1080p", true, true},
	} {
		t.Run(x.name, func(t *testing.T) {
			f := newWorkbenchFixture(t)
			names := []string{"ABC-123.part1" + x.sep + "1080p.mp4", "ABC-123.part2" + x.sep + x.last + ".mp4"}
			for _, name := range names {
				rel := name
				if x.sibling {
					rel = filepath.Join(strings.TrimSuffix(name, ".mp4"), name)
				}
				f.put(t, rel, "fixture")
			}
			rows := f.scan(t)
			if _, _, ok := dedup.PartSet(names); ok != x.match {
				t.Fatal("part evidence disagrees", names)
			}
			if x.match {
				want := 1
				if x.sibling {
					want = 2
				}
				if len(rows) != want {
					t.Fatal(rows)
				}
				for _, r := range rows {
					if !r.Can || r.Group == "" {
						t.Fatal("matching parts not grouped", r)
					}
				}
				return
			}
			if len(rows) != 2 {
				t.Fatal("mixed resolutions grouped", rows)
			}
			for _, r := range rows {
				if r.Can || !r.Review || r.Group != "" {
					t.Fatal("mixed parts eligible for shared write", r)
				}
			}
		})
	}
}

func TestGUIWorkbenchR2(t *testing.T) {
	for _, x := range []struct{ label, bad string }{
		{"title", "<title>XYZ-345 旧标题</title>"},
		{"square", "<title>[XYZ-345] 旧标题</title>"},
		{"brackets", "<title>【XYZ-345】旧标题</title>"},
		{"colon", "<title>XYZ-345：旧标题</title>"},
		{"original", "<title>ABC-123 旧标题</title><originaltitle>XYZ-345 春の旅</originaltitle>"},
		{"dvdid", "<title>旧标题</title><dvdid>XYZ-345</dvdid>"},
		{"catalog", "<title>旧标题</title><uniqueid type=\"catalog\">XYZ-345</uniqueid>"},
	} {
		t.Run(x.label, func(t *testing.T) {
			f := newWorkbenchFixture(t)
			f.put(t, "ABC-123.mp4", "fixture")
			body := "<movie>" + x.bad + "</movie>"
			nfo := f.put(t, "movie.nfo", body)
			row := f.scan(t)[0]
			if !row.Review || row.Can || row.Editable {
				t.Fatal("wrong title available", row)
			}
			if _, e := inspectTitle(f.s.entries[0].V, true); e == nil {
				t.Fatal("wrong catalog accepted")
			}
			view, e := f.s.dispatch(f.title(row, "新片名"))
			if e == nil && (view.Token != "" || view.Kind != "result") {
				t.Fatal("writable draft", view)
			}
			workbenchCheck(t, nfo, body)
		})
	}
}

func TestGUIWorkbenchSubtitlesByVideo(t *testing.T) {
	f := newWorkbenchFixture(t)
	f.put(t, "ABC-123.mp4", "fixture")
	f.put(t, "XYZ-456.mp4", "fixture")
	f.put(t, "ABC-123.zh-CN.srt", string(exampleSRT()))
	rows := f.scan(t)
	if len(rows) != 2 {
		t.Fatal(rows)
	}
	for _, row := range rows {
		if row.Sub != map[string]string{"ABC-123": "已有中文", "XYZ-456": "缺中文"}[row.ID] {
			t.Fatal(row)
		}
	}
	f.put(t, "ABC-123.zh-CN.srt", "")
	for _, row := range f.scan(t) {
		if row.ID == "ABC-123" && row.Sub != "待核对" {
			t.Fatal("corrupt Chinese subtitle marked healthy", row)
		}
	}
}

func TestGUIWorkbenchExportAndPrivacy(t *testing.T) {
	f := newWorkbenchFixture(t)
	f.put(t, "one/ABC-123.mp4", "fixture")
	f.put(t, "two/XYZ-456.mp4", "fixture")
	const secret = "fixture-private-cache"
	if err := os.WriteFile(filepath.Join(f.s.base, "缓存", secret+".txt"), []byte(secret), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(f.s.base, "联网设置.txt"), []byte("仅离线"), 0600); err != nil {
		t.Fatal(err)
	}
	settings := f.run(t, guiRequest{Op: "settings"})
	b, _ := json.Marshal(settings)
	if bytes.Contains(b, []byte(secret)) || !bytes.Contains(b, []byte("仅离线")) {
		t.Fatal("settings leak or wrong network state")
	}
	if _, e := f.s.dispatch(guiRequest{Op: "resolve", Online: true, Query: "ABC-123"}); e == nil {
		t.Fatal("online request permitted")
	}
	if _, e := f.s.dispatch(guiRequest{Op: "scan", Root: f.s.base}); e == nil {
		t.Fatal("profile became a library")
	}
	rows := f.scan(t)
	if len(rows) != 2 {
		t.Fatal(rows)
	}
	if _, e := f.s.dispatch(guiRequest{Op: "image", Key: rows[0].Path}); e == nil {
		t.Fatal("arbitrary path accepted as image ID")
	}
	row := rows[0]
	out := f.run(t, guiRequest{Op: "export", Keys: []string{row.Key}, Edits: map[string]string{row.Key: "=1+1"}})
	if out.Kind != "export" || filepath.Dir(out.Dir) != filepath.Join(f.s.base, "记录") {
		t.Fatal(out)
	}
	z, e := zip.OpenReader(filepath.Join(out.Dir, "影片清单.xlsx"))
	if e != nil {
		t.Fatal(e)
	}
	defer z.Close()
	sheet, e := z.Open("xl/worksheets/sheet1.xml")
	if e != nil {
		t.Fatal(e)
	}
	data, e := io.ReadAll(sheet)
	sheet.Close()
	if e != nil || xml.Unmarshal(data, new(struct{})) != nil {
		t.Fatal("invalid Excel XML", e)
	}
	text := string(data)
	if strings.Contains(text, secret) || strings.Contains(text, rows[1].ID) || !strings.Contains(text, row.ID) || !strings.Contains(text, "=1+1") || strings.Contains(text, "<f>") {
		t.Fatal("wrong export selection or unsafe cell")
	}
}

func TestGUIWorkbenchLocalTitleWithoutNFO(t *testing.T) {
	f := newWorkbenchFixture(t)
	video := f.put(t, "ABC-123.mp4", "fixture")
	row := f.scan(t)[0]
	q := f.title(row, "手填中文片名")
	if plan := f.run(t, q); plan.Token != "" {
		t.Fatal("offered to create NFO", plan)
	}
	q.Mode = "local"
	plan := f.run(t, q)
	if plan.Token == "" {
		t.Fatal("no local title plan", plan)
	}
	f.run(t, workbenchCommit(plan))
	m, e := titleMap(f.s.base)
	if e != nil || m["ABC-123"] != "手填中文片名" {
		t.Fatal(m, e)
	}
	if items, e := os.ReadDir(f.root); e != nil || len(items) != 1 || items[0].Name() != filepath.Base(video) {
		t.Fatal("local title touched media")
	}
}
