package main

import (
	"archive/zip"
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// All file reads and writes use new temp directories. All online-mode tests
// call the original provider parsers with an in-memory fetch function.
type guiSubFixture struct {
	bin, base, media, src, video, target string
}

func guiSubWrite(t *testing.T, path string, b []byte) {
	t.Helper()
	if err := os.WriteFile(path, b, 0600); err != nil {
		t.Fatal(err)
	}
}
func guiSubFixtureFor(t *testing.T) guiSubFixture {
	t.Helper()
	f := guiSubFixture{bin: t.TempDir(), media: t.TempDir(), src: t.TempDir()}
	f.base = filepath.Join(f.bin, "本机资料")
	if err := os.MkdirAll(filepath.Join(f.base, "记录"), 0700); err != nil {
		t.Fatal(err)
	}
	f.video = filepath.Join(f.media, "ABC-123.mp4")
	f.target = subStem(f.video) + ".zh-CN.srt"
	guiSubWrite(t, f.video, []byte("fixture"))
	return f
}

func guiSubSRT() []byte {
	var b strings.Builder
	for i := 0; i < 40; i++ {
		ms := int64(i * 45000)
		fmt.Fprintf(&b, "%d\n%s --> %s\n这是我们的第%d条测试字幕。\n\n", i+1, subClock(ms), subClock(ms+3000), i+1)
	}
	return []byte(b.String())
}

func (f guiSubFixture) plan(t *testing.T, q guiRequest, body []byte) *guiPlan {
	t.Helper()
	if q.Mode != "3" {
		q.Root = f.media
	}
	if q.Mode == "5" {
		q.Source = f.src
	}
	providers := []*subProvider{{name: "迅雷", fetch: func(url string) ([]byte, error) {
		switch url {
		case "https://api-shoulei-ssl.xunlei.com/oracle/subtitle?gcid=&cid=&name=ABC-123":
			if body == nil {
				return []byte(`{"data":[]}`), nil
			}
			return []byte(`{"data":[{"name":"ABC-123.srt","ext":"srt","url":"https://subtitle.v.geilijiasu.com/sample"}]}`), nil
		case "https://subtitle.v.geilijiasu.com/sample":
			return body, nil
		default:
			t.Errorf("unexpected search %q", url)
			return nil, fmt.Errorf("unexpected search")
		}
	}}}
	p, err := guiSubPlan(q, f.bin, f.base, providers)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.View.Rows) != 1 {
		t.Fatalf("expected one row: %+v", p.View)
	}
	return p
}

func guiSubConfirm() guiRequest {
	return guiRequest{Confirm: true, Keys: []string{"1"}, Picks: map[string]int{"1": 1}}
}
func guiSubCheckExcel(t *testing.T, name string) {
	t.Helper()
	z, err := zip.OpenReader(name)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	n := 0
	for _, entry := range z.File {
		if strings.HasPrefix(entry.Name, "xl/worksheets/sheet") {
			n++
		}
	}
	if n != 9 {
		t.Fatalf("expected 9 sheets, got %d", n)
	}
}

func TestGUISubOfflineCheckAndLocal(t *testing.T) {
	f := guiSubFixtureFor(t)
	p := f.plan(t, guiRequest{Mode: "2"}, nil)
	if p.Commit != nil || p.View.Rows[0].State != "缺失" || p.View.Rows[0].Path != f.video {
		t.Fatal(p.View)
	}
	guiSubCheckExcel(t, filepath.Join(p.View.Dir, "字幕处理报告.xlsx"))
	origin := filepath.Join(f.src, "ABC-123.zh.srt")
	guiSubWrite(t, origin, guiSubSRT())
	p = f.plan(t, guiRequest{Mode: "5"}, nil)
	r := p.View.Rows[0]
	if !r.Selected || r.Pick != 1 || r.Target != f.target || len(r.Options) != 1 {
		t.Fatal(r)
	}
	guiSubCheckExcel(t, filepath.Join(p.View.Dir, "字幕预览.xlsx"))
	if _, err := os.Stat(f.target); !os.IsNotExist(err) {
		t.Fatal("preview wrote to media")
	}
	if _, err := p.Commit(guiRequest{Keys: []string{"1"}}); err == nil {
		t.Fatal("accepted unconfirmed write")
	}
	out, err := p.Commit(guiSubConfirm())
	if err != nil || out.Rows[0].State != "已写入" || strings.Contains(out.Message, "已下载") {
		t.Fatal(out, err)
	}
	guiSubCheckExcel(t, filepath.Join(out.Dir, "字幕处理报告.xlsx"))
	if b, err := os.ReadFile(f.target); err != nil || !bytes.Contains(b, []byte("我们的第40条")) {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(origin); err != nil || !bytes.Equal(b, guiSubSRT()) {
		t.Fatal("source changed", err)
	}
	if b, err := os.ReadFile(f.video); err != nil || string(b) != "fixture" {
		t.Fatal("video changed", err)
	}
	p = f.plan(t, guiRequest{Mode: "5"}, nil)
	if p.Commit != nil || p.View.Rows[0].State != "已有字幕" {
		t.Fatal("did not keep existing subtitle")
	}
}

func TestGUISubManualRiskAndChangedSource(t *testing.T) {
	f := guiSubFixtureFor(t)
	origin := filepath.Join(f.src, "ABC-123.srt")
	guiSubWrite(t, origin, exampleSRT())
	p := f.plan(t, guiRequest{Mode: "5"}, nil)
	r := p.View.Rows[0]
	if !r.Review || !r.Options[0].Review || r.Pick != 0 || r.Selected {
		t.Fatal("short timeline selected", r)
	}
	q := guiSubConfirm()
	if _, err := p.Commit(q); err == nil {
		t.Fatal("unconfirmed risk")
	}
	q.Manual = true
	guiSubWrite(t, origin, guiSubSRT())
	out, err := p.Commit(q)
	if err != nil || out.Rows[0].State != "写入失败" || !strings.Contains(out.Rows[0].Reason, "候选已变化") {
		t.Fatal(out, err)
	}
	if _, err := os.Stat(f.target); !os.IsNotExist(err) {
		t.Fatal("stale source written")
	}
}

func TestGUISubManualSaveAndConsent(t *testing.T) {
	f := guiSubFixtureFor(t)
	for _, mode := range []string{"1", "3", "4", "6", "unknown"} {
		if _, err := guiSubPlan(guiRequest{Mode: mode, Query: "ABC-123", Root: f.media, Key: f.video}, f.bin, f.base, nil); err == nil {
			t.Fatal("unapproved online mode", mode)
		}
	}
	if _, err := guiSubPlan(guiRequest{Mode: "3", Online: true, Query: "ABC-123 DEF-456.mkv"}, f.bin, f.base, nil); err == nil {
		t.Fatal("ambiguous id")
	}
	p := f.plan(t, guiRequest{Mode: "3", Online: true, Query: "ABC-123.mp4"}, guiSubSRT())
	out, err := p.Commit(guiSubConfirm())
	if err != nil || out.Rows[0].Target != filepath.Join(out.Dir, "ABC-123.zh-CN.srt") || out.Rows[0].State != "已写入" {
		t.Fatal(out, err)
	}
	if _, err := os.Stat(f.target); !os.IsNotExist(err) {
		t.Fatal("manual mode accessed media")
	}
}

func TestGUISubReplacedReportDir(t *testing.T) {
	f := guiSubFixtureFor(t)
	p := f.plan(t, guiRequest{Mode: "3", Online: true, Query: "ABC-123"}, guiSubSRT())
	dir := p.View.Dir
	if err := os.Rename(dir, dir+".original"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Commit(guiSubConfirm()); err == nil {
		t.Fatal("accepted changed record directory")
	}
	if ls, err := os.ReadDir(dir); err != nil || len(ls) != 0 {
		t.Fatal("wrote into changed directory", err)
	}
}

func TestGUISubReplaceOneWithBackup(t *testing.T) {
	f := guiSubFixtureFor(t)
	guiSubWrite(t, f.target, exampleSRT())
	q := guiRequest{Mode: "4", Online: true, Key: f.video}
	p := f.plan(t, q, guiSubSRT())
	if p.View.Rows[0].Selected || p.View.Rows[0].Pick != 0 || !strings.Contains(p.View.Confirm, "备份") {
		t.Fatal(p.View)
	}
	if _, err := p.Commit(guiRequest{Confirm: true, Keys: []string{"1"}}); err == nil {
		t.Fatal("missing user choice")
	}
	req := guiSubConfirm()
	req.NoBackup = true
	out, err := p.Commit(req)
	if err != nil || out.Rows[0].State != "已写入" {
		t.Fatal(out, err)
	}
	backup := filepath.Join(out.Dir, "原件备份", filepath.Base(f.target))
	if b, err := os.ReadFile(backup); err != nil || !bytes.Equal(b, exampleSRT()) {
		t.Fatal("missing original", err)
	}
	guiSubWrite(t, subStem(f.video)+".chs.srt", exampleSRT())
	if p = f.plan(t, q, nil); p.Commit != nil || p.View.Rows[0].State != "已有字幕" {
		t.Fatal("unsafe replacement")
	}
	q.Root = f.media
	q.Key = filepath.Join(f.src, "ABC-123.mp4")
	if _, err := guiSubPlan(q, f.bin, f.base, nil); err == nil {
		t.Fatal("outside path accepted")
	}
}

func TestGUISubBatchRetryAndStaleVideo(t *testing.T) {
	f := guiSubFixtureFor(t)
	p := f.plan(t, guiRequest{Mode: "1", Online: true}, nil)
	if p.Commit != nil || p.View.Rows[0].State != "未找到字幕" {
		t.Fatal(p.View)
	}
	if _, err := os.Stat(filepath.Join(p.View.Dir, "字幕待重试.json")); err != nil {
		t.Fatal(err)
	}
	q := guiRequest{Mode: "6", Online: true}
	p = f.plan(t, q, guiSubSRT())
	guiSubWrite(t, f.video, []byte("changed fixture"))
	if _, err := p.Commit(guiSubConfirm()); err == nil {
		t.Fatal("stale video")
	}
	p = f.plan(t, q, guiSubSRT())
	out, err := p.Commit(guiSubConfirm())
	if err != nil || !strings.Contains(out.Message, "已下载并回读 1 项") {
		t.Fatal(out, err)
	}
	if _, err := subPrevious(filepath.Join(f.base, "记录"), f.media); err == nil {
		t.Fatal("already succeeded entry retried")
	}
}
