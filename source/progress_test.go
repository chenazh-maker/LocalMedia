package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func requireLive(t *testing.T, b *bytes.Buffer, want ...string) {
	t.Helper()
	s := b.String()
	for _, w := range want {
		if !strings.Contains(s, w) {
			t.Fatalf("missing %q in %q", w, s)
		}
	}
	t.Log(strings.TrimSpace(s))
	b.Reset()
}
func TestLiveTitleBeforeCoverAndDuringRefresh(t *testing.T) {
	dir, r := fixture319(t, "ABC-123.mp4")
	v := r.All[0]
	m := Metadata{ID: v.ID, Original: "春の朝の旅", Date: "2021-01-02", Actors: []string{"Test"}, Page: productURL(v.ID, "JavBus")}
	l := library(t.TempDir(), true)
	var b bytes.Buffer
	l.live = liveProgress{&b, 3, 12, m.ID}
	save := func(filename string, a any) {
		data, err := json.Marshal(a)
		if err != nil {
			t.Fatal(err)
		}
		if err = saveCache(filepath.Join(l.dir, filename), data); err != nil {
			t.Fatal(err)
		}
	}
	save("extra-"+m.ID+".json", m)
	save("zh-google-"+m.ID+".json", translatedTitle{digest([]byte("google|ja|zh-CN\n" + m.Original)), "春日晨行"})
	for _, mode := range []string{"3", "12"} {
		x := prepare(l, v, mode, nil)
		if x.Blocked || len(x.NFOData) == 0 {
			t.Fatal(x.Note)
		}
		requireLive(t, &b, "[3/12] ABC-123", "春日晨行", "谷歌网页版", "本地译文缓存", "JavBus", "待新增 NFO")
	}
	prepare(l, v, "12", map[string]string{m.ID: "人工录入"})
	requireLive(t, &b, "人工录入", "本地中文片名表")
	data, err := nfoBytes(m, "旧名")
	if err != nil {
		t.Fatal(err)
	}
	n := filepath.Join(dir, "movie.nfo")
	if err = os.WriteFile(n, data, 0644); err != nil {
		t.Fatal(err)
	}
	p := &changePlan{Item: prepare(l, v, "13", nil)}
	p.planNFO(l, false, true)
	l.live.refreshText(p, true, false)
	requireLive(t, &b, "ABC-123", "春日晨行", "谷歌网页版", "NFO 待确认")
	d, err := os.ReadFile(n)
	if err != nil || !bytes.Equal(d, data) {
		t.Fatal("preview altered NFO")
	}
	if l.requests != 0 || l.google != nil {
		t.Fatal("offline went online")
	}
}
func TestLiveTranslationFailures(t *testing.T) {
	l := library(t.TempDir(), false)
	var b bytes.Buffer
	l.live = liveProgress{&b, 2, 10, "ABC-123"}
	l.engine = "1"
	l.translate = true
	l.blocked[googleHost] = true
	l.googlePause = "谷歌翻译 · 网页超时或未识别到译文，本轮暂停该来源"
	m := Metadata{ID: "ABC-123", Original: "春の朝の旅"}
	l.chinese(m)
	requireLive(t, &b, "ABC-123", "翻译失败", "谷歌", "网页超时")
	l.engine = "3"
	d, _ := json.Marshal(translatedTitle{digest([]byte("ja|zh-CN\n" + m.Original)), "清晨出发"})
	if e := saveCache(filepath.Join(l.dir, "zh-ABC-123.json"), d); e != nil {
		t.Fatal(e)
	}
	l.chinese(m)
	requireLive(t, &b, "谷歌", "网页超时", "MyMemory", "清晨出发")
	l.engine = "2"
	l.visited = map[string]time.Time{}
	l.blocked["api.mymemory.translated.net"] = true
	l.reasons = map[string]string{"api.mymemory.translated.net": "HTTP 429 访问频率受限"}
	m.Original = "別の映画"
	l.chinese(m)
	requireLive(t, &b, "ABC-123", "翻译失败", "MyMemory", "429")
	if l.requests != 0 || l.google != nil {
		t.Fatal("blocked host contacted")
	}
}
func TestLiveCoverStages(t *testing.T) {
	var b bytes.Buffer
	l := library(t.TempDir(), true)
	l.live = liveProgress{&b, 1, 2, "ABC-123"}
	x := &Item{ID: "ABC-123"}
	l.findCovers(x)
	requireLive(t, &b, "搜索封面", "未找到封面", "仅用缓存")
	c := Cover{Source: "DMM", W: 400, H: 537, ParentW: 800, SHA: "example"}
	x.candidates = []Cover{c}
	x.A = c
	l.coverCandidates(x, 0)
	requireLive(t, &b, "候选图", "DMM", "800 × 537 → 400 × 537")
	crossCheck([]*Item{x})
	l.live.finalCover(x, "拟新增")
	requireLive(t, &b, "ABC-123", "选图", "单图", "封套右侧", "拟新增")
	y := &Item{ID: "XYZ-456", A: c}
	crossCheck([]*Item{x, y})
	l.live.finalCover(x, "拟新增")
	if strings.Contains(b.String(), "拟新增") {
		t.Fatal("cross-ID duplicate announced as approved")
	}
	requireLive(t, &b, "未选图", "跨番号重复图")
}
func TestLiveSafeText(t *testing.T) {
	var b bytes.Buffer
	liveProgress{&b, 1, 10, ""}.show("跳过", "标题\r\n\x1b[0m")
	if strings.Count(b.String(), "\n") != 1 || strings.ContainsAny(b.String(), "\r\x1b") {
		t.Fatal(b.String())
	}
	requireLive(t, &b, "编号待核对", "跳过")
}
