package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func langFixture(t *testing.T, p languagePrefs) {
	old := languages
	t.Cleanup(func() { languages = old })
	languages = p
}
func englishFixture() []byte {
	var b strings.Builder
	for i := 0; i < 40; i++ {
		ms := int64(i * 45000)
		fmt.Fprintf(&b, "%d\n%s --> %s\nThis is our English sample line number %d.\n\n", i+1, subClock(ms), subClock(ms+3000), i+1)
	}
	return []byte(b.String())
}
func Test016Preferences(t *testing.T) {
	langFixture(t, languagePrefs{})
	t.Setenv("LM_SYSTEM_UI", "en")
	f := newWorkbenchFixture(t)
	cfg := f.run(t, guiRequest{Op: "settings"}).Data.(map[string]any)
	if cfg["Subs"] != "en" || cfg["Meta"] != "en" || cfg["Network"] != "询问" || cfg["Duration"] != false {
		t.Fatal(cfg)
	}
	p := languagePrefs{"zh", "original", "en"}
	f.run(t, guiRequest{Op: "languages", Languages: p})
	languages = languagePrefs{}
	loadLanguages(f.s.base)
	if languages != p || subLanguage() != "en" || uiLanguage() != "zh" || metaLanguage() != "original" {
		t.Fatal(languages)
	}
	if _, e := f.s.dispatch(guiRequest{Op: "languages", Languages: languagePrefs{"en", "auto", "fr"}}); e == nil || languages != p {
		t.Fatal("unsupported")
	}
	f.s.plan = &guiPlan{}
	if _, e := f.s.dispatch(guiRequest{Op: "languages", Languages: languagePrefs{"en", "auto", "auto"}}); e == nil {
		t.Fatal("changed a live plan")
	}
}
func Test016Coexistence(t *testing.T) {
	langFixture(t, languagePrefs{"zh", "auto", "en"})
	f := guiSubFixtureFor(t)
	guiSubWrite(t, f.target, guiSubSRT())
	guiSubWrite(t, filepath.Join(f.src, "ABC-123.en-US.srt"), englishFixture())
	guiSubWrite(t, filepath.Join(f.src, "ABC-123.zh-CN.srt"), guiSubSRT())
	p := f.plan(t, guiRequest{Mode: "5"}, nil)
	dst := subStem(f.video) + ".en.srt"
	if p.Commit == nil || p.View.Rows[0].Target != dst || len(p.View.Rows[0].Options) != 1 {
		t.Fatal(p.View)
	}
	if _, e := os.Stat(dst); !os.IsNotExist(e) {
		t.Fatal("preview wrote file")
	}
	if _, e := p.Commit(guiSubConfirm()); e != nil {
		t.Fatal(e)
	}
	b, e := os.ReadFile(dst)
	if e != nil || !bytes.Contains(b, []byte("English sample")) {
		t.Fatal(e)
	}
	workbenchCheck(t, f.target, string(guiSubSRT()))
	workbenchCheck(t, f.video, "fixture")
	if old, _, _ := subExisting(f.video); old != dst {
		t.Fatal(old)
	}
	languages.Subs = "zh"
	if old, _, _ := subExisting(f.video); old != f.target {
		t.Fatal(old)
	}
}
func Test016BilingualIndex(t *testing.T) {
	langFixture(t, languagePrefs{"zh", "auto", "auto"})
	t.Setenv("LM_SYSTEM_UI", "zh")
	f := newWorkbenchFixture(t)
	f.put(t, "JUL-123.mp4", "placeholder")
	f.put(t, "JUL-123.eng.srt", string(englishFixture()))
	row := f.scan(t)[0]
	if row.SubZH != "缺中文" || row.SubEN != "已有英文" || row.Sub != row.SubZH {
		t.Fatal(row)
	}
	f.run(t, guiRequest{Op: "languages", Languages: languagePrefs{"en", "zh", "auto"}})
	if f.s.rows[0].Sub != "已有英文" {
		t.Fatal(f.s.rows)
	}
	export := f.run(t, guiRequest{Op: "export"})
	z, err := zip.OpenReader(filepath.Join(export.Dir, "影片清单.xlsx"))
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	for _, file := range z.File {
		if strings.HasSuffix(file.Name, "sheet1.xml") {
			r, _ := file.Open()
			defer r.Close()
			b, _ := io.ReadAll(r)
			if !bytes.Contains(b, []byte("Catalog ID")) || !bytes.Contains(b, []byte("English found")) {
				t.Fatal("workbook not translated")
			}
		}
	}
	if f.run(t, guiRequest{Op: "scan", Root: f.root}).Data.(map[string]any)["Reused"] != 1 {
		t.Fatal("did not reuse both languages")
	}
	h := f.run(t, guiRequest{Op: "history"}).Data.([]historyHead)
	if f.run(t, guiRequest{Op: "history", Key: h[0].Key}).Rows[0].Sub != "已有英文" {
		t.Fatal("history language")
	}
}
func Test016Subtitles(t *testing.T) {
	langFixture(t, languagePrefs{"en", "auto", "auto"})
	for _, name := range []string{".en.srt", ".eng.srt", ".English.ass", ".en-US.srt", ".en-GB.srt", ".srt"} {
		f := guiSubFixtureFor(t)
		target := subStem(f.video) + name
		b := englishFixture()
		if strings.HasSuffix(name, ".ass") {
			b = []byte("Dialogue: 0,0:00:00.00,0:00:05.00,Default,,0,0,0,,Hello everyone, this is a test.")
		}
		guiSubWrite(t, target, b)
		r := subRow{Video: f.video}
		r.inspect(false)
		if r.State != "已有字幕" || r.ExistingIssue != "" {
			t.Fatal(name, r)
		}
	}
	if _, e := subRead(guiSubSRT(), "", "", false); e == nil {
		t.Fatal("Chinese accepted as English")
	}
	if _, e := subRead([]byte("1\n00:00:00,000 --> 00:00:02,000\nBonjour tout le monde\n"), "", "", true); e == nil {
		t.Fatal("French accepted")
	}
	f := guiSubFixtureFor(t)
	guiSubWrite(t, subStem(f.video)+".srt", []byte("1\n00:00:00,000 --> 00:00:02,000\nBonjour tout le monde\n"))
	r := subRow{Video: f.video}
	r.inspect(true)
	if r.ExistingIssue == "" || r.OldHash != "" {
		t.Fatal("ambiguous replacement")
	}
}
func Test016OnlineWithoutInternet(t *testing.T) {
	langFixture(t, languagePrefs{"en", "auto", "auto"})
	f := guiSubFixtureFor(t)
	p := f.plan(t, guiRequest{Mode: "3", Query: "ABC-123", Online: true}, englishFixture())
	if p.Commit == nil || !strings.HasSuffix(p.View.Rows[0].Target, ".en.srt") {
		t.Fatal(p.View)
	}
	list := subPages("https://www.subtitlecat.com", []byte(`<a href="/subs/1/ABC-123-zh-CN.srt">z</a><a href="/subs/1/ABC-123-en.srt">e</a>`), func(string) bool { return true }, true)
	if len(list) != 1 || !strings.HasSuffix(list[0].name, "-en.srt") {
		t.Fatal(list)
	}
}
func Test016TranslationAndPlot(t *testing.T) {
	langFixture(t, languagePrefs{"zh", "en", "auto"})
	f := newWorkbenchFixture(t)
	l := library(filepath.Join(f.s.base, "缓存"), true)
	l.engine = "1"
	m := Metadata{ID: "JUL-123", Original: "映画の春", EnglishPlot: "A spring morning", ChinesePlot: "早春", EnglishTitle: "Spring Day"}
	if e := setTitle(f.s.base, m.ID, "My Title"); e != nil {
		t.Fatal(e)
	}
	val, _ := json.Marshal(translatedTitle{digest([]byte("google|ja|en\n" + m.Original)), "Spring"})
	guiSubWrite(t, filepath.Join(l.dir, "en-google-JUL-123.json"), val)
	if v, _ := l.translateOriginal(m); v != "Spring" {
		t.Fatal(v)
	}
	if v, _ := l.chinese(m); v != "Spring Day" {
		t.Fatal(v)
	}
	m.Plot = l.localizedPlot(m)
	b, e := nfoBytes(m, catalogTitle(m))
	var got Movie
	if e != nil || xml.Unmarshal(b, &got) != nil || got.Plot != "A spring morning" || got.Original != m.Original || !strings.Contains(got.Title, "Spring Day") {
		t.Fatal(string(b), e)
	}
	out, _, e := updateXML([]byte("<movie><title>Custom</title><plot>My plot</plot></movie>"), m, false, "")
	if e != nil || !strings.Contains(string(out), "<plot>My plot</plot>") {
		t.Fatal(e, string(out))
	}
	languages.Meta = "zh"
	if v, _ := l.translateOriginal(m); v != "" {
		t.Fatal("translation leaked")
	}
	if a, _ := titleMap(f.s.base); a[m.ID] != "" {
		t.Fatal("title leaked")
	}
	if l.localizedPlot(m) != "早春" {
		t.Fatal("Chinese plot")
	}
	languages.Meta = "original"
	if v, _ := l.chinese(m); v != "" {
		t.Fatal(v)
	}
}

func Test016BilingualTrackProtected(t *testing.T) {
	langFixture(t, languagePrefs{"en", "auto", "auto"})
	for _, tag := range []string{".zh-CN.srt", ".en.srt", ".srt", ".zh.en.srt"} {
		f := guiSubFixtureFor(t)
		path := subStem(f.video) + tag
		b := bytes.ReplaceAll(englishFixture(), []byte("This is"), []byte("这是我们的中文字幕。\nThis is"))
		guiSubWrite(t, path, b)
		for _, lang := range []string{"zh", "en"} {
			languages.Subs = lang
			r := subRow{Video: f.video}
			r.inspect(true)
			if r.Old != path || r.OldHash != "" || r.State != "已有字幕" || r.ExistingIssue != "" {
				t.Fatalf("%s %s: %+v", tag, lang, r)
			}
		}
		workbenchCheck(t, path, string(b))
	}
}
func Test016ReloadAndFallback(t *testing.T) {
	langFixture(t, languagePrefs{})
	t.Setenv("LM_SYSTEM_UI", "zh")
	root := t.TempDir()
	guiSubWrite(t, filepath.Join(root, "languages.json"), []byte("{"))
	loadLanguages(root)
	if uiLanguage() != "zh" || metaLanguage() != "zh" || subLanguage() != "zh" {
		t.Fatal(languages)
	}
	languages = languagePrefs{"en", "zh", "en"}
	old := guiRow{Sub: "已有中文"}
	projectSub(&old)
	if old.Sub != "未检查" || old.SubZH != "已有中文" {
		t.Fatal(old)
	}
	languages.Subs = "zh"
	projectSub(&old)
	if old.Sub != "已有中文" {
		t.Fatal(old)
	}
}
func Test016NoCrossLanguageReplacement(t *testing.T) {
	langFixture(t, languagePrefs{"en", "auto", "auto"})
	f := guiSubFixtureFor(t)
	path := subStem(f.video) + ".en.srt"
	guiSubWrite(t, path, guiSubSRT())
	r := subRow{Video: f.video}
	r.inspect(true)
	if r.OldHash != "" || r.ExistingIssue == "" || r.State != "已有字幕" {
		t.Fatal(r)
	}
	workbenchCheck(t, path, string(guiSubSRT()))
}
