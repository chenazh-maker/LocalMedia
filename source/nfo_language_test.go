package main

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func nfoScene(t *testing.T) (mediaScene, Metadata) {
	t.Helper()
	langFixture(t, languagePrefs{"zh", "en", "zh"})
	old := nfoPrefs
	nfoPrefs = defaultsNFO()
	t.Cleanup(func() { nfoPrefs = old })
	f := newMediaScene(t, 0)
	m := Metadata{ID: "JUR-641", Page: makerURL("JUR-641"), Original: "そよ風の午後", EnglishTitle: "A Breezy Afternoon", ChineseTitle: "微风午后", Studio: "青空映画", EnglishStudio: "Blue Sky Film", Date: "2025-05-12", Actors: []string{"山田花子", "没有对应名"}, Directors: []string{"青木光"}, Names: []namePair{{"山田花子", "Hanako Yamada"}, {"青木光", "Hikaru Aoki"}}, Genres: []string{"ドラマ", "恋愛"}, Tags: []string{"メイキング"}, JapanesePlot: "ある春の日の物語です。", EnglishPlot: "A story about spring.", ChinesePlot: "春天的故事。"}
	writeRecord(t, f, m)
	return f, m
}
func writeRecord(t *testing.T, f mediaScene, m Metadata) {
	t.Helper()
	d, _ := json.Marshal(m)
	mediaPut(t, filepath.Join(f.base, "缓存", m.ID+".json"), d)
}

const oldMultilingual = `<movie>
<title>JUR-641 微风午后</title><originaltitle>そよ風の午後</originaltitle>
<plot lang="custom">春天的故事。</plot><uniqueid type="catalog">JUR-641</uniqueid>
<actor><name>山田花子</name><role>不变</role><thumb>local.jpg</thumb></actor>
<director>青木光</director><studio>青空映画</studio><genre>剧情</genre>
<tag>JUR-641</tag><tag>幕后花絮</tag><tag>个人备注</tag>
<year>2020</year><premiered>2020-01-01</premiered><!--keep--><custom k="a">A &amp; B</custom>
</movie>`

func convertQ() guiRequest { return guiRequest{Op: "refresh", Mode: "nfo", Text: "convert"} }
func TestNFO016ConvertAndReverse(t *testing.T) {
	f, _ := nfoScene(t)
	mediaPut(t, f.nfo, []byte(oldMultilingual))
	plan := f.plan(t, convertQ())
	row := plan.View.Rows[0]
	if len(row.NFOChanges) != 7 || !row.Can || row.Editable || row.Title != "JUR-641 A Breezy Afternoon" {
		t.Fatalf("%+v", row)
	}
	if string(mediaRead(t, f.nfo)) != oldMultilingual {
		t.Fatal("preview wrote files")
	}
	if _, err := plan.Commit(guiRequest{Keys: []string{"row"}}); err == nil {
		t.Fatal("unconfirmed")
	}
	out, err := plan.Commit(mediaConfirm())
	if err != nil {
		t.Fatal(err)
	}
	after := string(mediaRead(t, f.nfo))
	for _, s := range []string{"<title>JUR-641 A Breezy Afternoon</title>", "<originaltitle>そよ風の午後</originaltitle>", `<plot lang="custom">A story about spring.</plot>`, "<name>Hanako Yamada</name><role>不变</role><thumb>local.jpg</thumb>", "<director>Hikaru Aoki</director>", "<studio>Blue Sky Film</studio>", "<genre>Drama</genre>", "<tag>JUR-641</tag><tag>Behind the Scenes</tag><tag>个人备注</tag>", `<year>2020</year><premiered>2020-01-01</premiered><!--keep--><custom k="a">A &amp; B</custom>`} {
		if !strings.Contains(after, s) {
			t.Fatalf("missing %s in %s", s, after)
		}
	}
	backup := mediaRead(t, filepath.Join(out.Dir, "原件备份", "0001-JUR-641", "JUR-641.nfo"))
	if string(backup) != oldMultilingual {
		t.Fatal("bad backup")
	}
	languages.Meta = "zh"
	reverse := f.plan(t, convertQ())
	if _, err = reverse.Commit(mediaConfirm()); err != nil {
		t.Fatal(err)
	}
	if string(mediaRead(t, f.nfo)) != oldMultilingual {
		t.Fatal(string(mediaRead(t, f.nfo)))
	}
}
func TestNFO016NewAndGaps(t *testing.T) {
	f, _ := nfoScene(t)
	plan := f.plan(t, guiRequest{Op: "fill", Mode: "nfo"})
	if _, err := plan.Commit(mediaConfirm()); err != nil {
		t.Fatal(err)
	}
	m, e := infoFrom(mediaRead(t, f.nfo))
	if e != nil || m.Title != "JUR-641 A Breezy Afternoon" || m.Actors[0].Name != "Hanako Yamada" || m.Actors[1].Name != "没有对应名" || m.Genres[1] != "Romance" || m.Tags[0] != "JUR-641" || m.Tags[1] != "Behind the Scenes" || m.Directors[0] != "Hikaru Aoki" {
		t.Fatal(m, e)
	}
	raw := `<movie><title>Private</title><originaltitle>そよ風の午後</originaltitle><studio>Custom</studio><actor><name>My actor</name></actor><tag>JUR-641</tag></movie>`
	mediaPut(t, f.nfo, []byte(raw))
	q := convertQ()
	q.Text = "gaps"
	gaps := f.plan(t, q)
	if _, err := gaps.Commit(mediaConfirm()); err != nil {
		t.Fatal(err)
	}
	m, e = infoFrom(mediaRead(t, f.nfo))
	if e != nil || m.Title != "Private" || m.Studio != "Custom" || len(m.Actors) != 1 || m.Actors[0].Name != "My actor" || len(m.Genres) != 2 || m.Plot != "A story about spring." || len(m.Tags) != 2 {
		t.Fatal(m, e)
	}
	if next := f.plan(t, q); next.View.Rows[0].Can {
		t.Fatal("repeat changed existing fields")
	}
}
func TestNFO016Guard(t *testing.T) {
	f, _ := nfoScene(t)
	mediaPut(t, f.nfo, []byte(oldMultilingual))
	for _, q := range []guiRequest{{Op: "refresh", Mode: "both", Text: "convert"}, {Op: "refresh", Mode: "nfo", Text: "convert", NoBackup: true}, {Op: "fill", Mode: "nfo", Text: "gaps"}} {
		if _, e := guiMedia(q, f.entries, f.base); e == nil {
			t.Fatal(q)
		}
	}
	p := f.plan(t, convertQ())
	diff := []byte(strings.Replace(oldMultilingual, "春天的故事", "手动修改", 1))
	mediaPut(t, f.nfo, diff)
	if _, e := p.Commit(mediaConfirm()); e == nil || !bytes.Equal(mediaRead(t, f.nfo), diff) {
		t.Fatal("lost concurrent edit")
	}
	mediaPut(t, f.nfo, []byte(strings.Replace(oldMultilingual, "そよ風の午後", "他のタイトル", 1)))
	if f.plan(t, convertQ()).View.Rows[0].Can {
		t.Fatal("mismatched original")
	}
	languages.Meta = "original"
	if _, err := guiMedia(convertQ(), f.entries, f.base); err == nil {
		t.Fatal("converted in keep-original mode")
	}
}
func TestNFO016JapaneseToEnglishFallback(t *testing.T) {
	for _, engine := range []string{"1", "2", "3"} {
		f, m := nfoScene(t)
		m.EnglishTitle = ""
		m.EnglishPlot = ""
		writeRecord(t, f, m)
		mediaPut(t, f.nfo, []byte(oldMultilingual))
		for _, kind := range []string{"", "-plot"} {
			src := m.Original
			if kind != "" {
				src = m.JapanesePlot
			}
			prefix, key := "en-", "ja|en\n"
			if engine == "1" {
				prefix = "en-google-"
				key = "google|ja|en\n"
			}
			raw, _ := json.Marshal(translatedTitle{digest([]byte(key + src)), "English from Japanese" + kind})
			mediaPut(t, filepath.Join(f.base, "缓存", prefix+m.ID+kind+".json"), raw)
		}
		q := convertQ()
		q.Engine = engine
		plan := f.plan(t, q)
		r := plan.View.Rows[0]
		if r.Title != "JUR-641 English from Japanese" || r.Plot != "English from Japanese-plot" {
			t.Fatal(engine, r)
		}
		if _, e := plan.Commit(mediaConfirm()); e != nil {
			t.Fatal(e)
		}
		if !strings.Contains(string(mediaRead(t, f.nfo)), "<originaltitle>"+m.Original+"</originaltitle>") {
			t.Fatal("lost Japanese title")
		}
	}
}
func TestNFO016Settings(t *testing.T) {
	_, m := nfoScene(t)
	w := newWorkbenchFixture(t)
	t.Setenv("LM_SYSTEM_UI", "zh")
	opt := nfoSettings{Machine: true}
	prefs := languagePrefs{"zh", "en", "zh"}
	w.run(t, guiRequest{Op: "languages", Languages: prefs, NFO: &opt})
	loadLanguages(w.s.base)
	if nfoPrefs != opt || languages != prefs || catalogTitle(m) != "" {
		t.Fatal(nfoPrefs, languages)
	}
	got := localizedInfo(m)
	if got.Actors[0] != "山田花子" || got.Genres[0] != "ドラマ" {
		t.Fatal(got)
	}
	os.Remove(filepath.Join(w.s.base, "languages.json"))
	mediaPut(t, filepath.Join(w.s.base, "languages.json"), []byte(`{"UI":"en","Meta":"zh","Subs":"en"}`))
	loadLanguages(w.s.base)
	if languages.Meta != "zh" || nfoPrefs != defaultsNFO() {
		t.Fatal("legacy settings")
	}
}
func TestNFO016GlossaryAndSources(t *testing.T) {
	_, m := nfoScene(t)
	for _, r := range termRows {
		languages.Meta = "en"
		if localizedTerm(r.Ja) != r.En {
			t.Fatal(r)
		}
		languages.Meta = "zh"
		if localizedTerm(r.En) != r.Zh {
			t.Fatal(r)
		}
	}
	if localizedTerm("My Drama") != "My Drama" {
		t.Fatal("substring translated")
	}
	var d dvdRecord
	if json.Unmarshal([]byte(`{"categories":[{"name_ja":"ドラマ"},"SF"],"directors":[{"name_kanji":"山田花子","name_romaji":"Hanako Yamada"}]}`), &d) != nil || len(categoryNames(d.Categories)) != 2 || m.recordName(d.Directors[0]) != "山田花子" {
		t.Fatal(d)
	}
	x, e := parseDB("JUR-641", "", `<h2>JUR-641 そよ風の午後</h2><div class="panel-block"><strong>Genres:</strong><span class="value">ドラマ, 恋愛</span></div><div class="panel-block"><strong>Director:</strong>青木光</div>`)
	if e != nil || len(x.Genres) != 2 || len(x.Directors) != 1 {
		t.Fatal(x, e)
	}
	var existing Movie
	_ = xml.Unmarshal([]byte(oldMultilingual), &existing)
	if missingInfo(existing, m.ID) {
		t.Fatal("complete work marked incomplete")
	}
}

func TestNFO016EmptyFieldsAndDuplicateGuards(t *testing.T) {
	_, m := nfoScene(t)
	m.Plot = "A & B"
	raw := []byte(`<movie><title>Mine</title><plot local="1"/><originaltitle/><genre>Action</genre><x:plot xmlns:x="urn:test">custom</x:plot></movie>`)
	v, e := changeLanguageXML(raw, m, "", true)
	if e != nil || !bytes.Contains(v, []byte(`<plot local="1">A &amp; B</plot><originaltitle>そよ風の午後</originaltitle><genre>Action</genre><x:plot xmlns:x="urn:test">custom</x:plot>`)) {
		t.Fatal(e, string(v))
	}
	if _, e = changeLanguageXML([]byte(`<movie><title>Title</title><plot>old</plot><plot>two</plot></movie>`), m, "", false); e == nil {
		t.Fatal("duplicate plot allowed")
	}
}

func TestNFO016TitleOnlyJapaneseToEnglish(t *testing.T) {
	f, m := nfoScene(t)
	before := strings.Replace(oldMultilingual, "微风午后", m.Original, 1)
	mediaPut(t, f.nfo, []byte(before))
	data, _ := json.Marshal(translatedTitle{digest([]byte("google|ja|en\n" + m.Original)), "An Afternoon Breeze"})
	mediaPut(t, filepath.Join(f.base, "缓存", "en-google-"+m.ID+".json"), data)
	p, err := guiTitles(guiRequest{Op: "titles", Mode: "translate", Engine: "1"}, f.entries, f.base)
	if err != nil || !p.View.Rows[0].Can {
		t.Fatal(err, p)
	}
	if _, err = p.Commit(mediaConfirm()); err != nil {
		t.Fatal(err)
	}
	if got := string(mediaRead(t, f.nfo)); got != strings.Replace(before, m.Original, "An Afternoon Breeze", 1) {
		t.Fatal(got)
	}
}
func TestNFO016EnglishFallbackNoExternalRequests(t *testing.T) {
	_, m := nfoScene(t)
	m.EnglishTitle = ""
	l := library(t.TempDir(), false)
	l.engine = "3"
	l.translate = true
	l.blocked[googleHost] = true
	l.blocked["api.mymemory.translated.net"] = true
	data, _ := json.Marshal(translatedTitle{digest([]byte("ja|en\n" + m.Original)), "A Soft Breeze"})
	mediaPut(t, filepath.Join(l.dir, "en-"+m.ID+".json"), data)
	title, source := l.chinese(m)
	if title != "A Soft Breeze" || !strings.Contains(source, "MyMemory") || l.requests != 0 || l.google != nil {
		t.Fatal(title, source)
	}
	if targetCode() != "en" {
		t.Fatal(targetCode())
	}
	languages.Meta = "zh"
	if targetCode() != "zh-CN" {
		t.Fatal(targetCode())
	}
}

func TestNFO016BatchTitleSync(t *testing.T) {
	for _, scope := range []string{"both", "nfo"} {
		f, m := nfoScene(t)
		m.EnglishTitle = m.ID + " A Breezy Afternoon"
		writeRecord(t, f, m)
		mediaPut(t, f.nfo, []byte(oldMultilingual))
		q := guiRequest{Op: "refresh", Mode: scope, Text: "sync"}
		p := f.plan(t, q)
		v := p.View.Rows[0]
		if !v.Can || v.Old != "JUR-641 微风午后" || v.Title != "JUR-641 A Breezy Afternoon" || v.TitleNotice != "" || v.NFOChanges[0].Field != "title" {
			t.Fatalf("%s: %+v", scope, v)
		}
		if string(mediaRead(t, f.nfo)) != oldMultilingual {
			t.Fatal("preview wrote changes")
		}
		result, err := p.Commit(mediaConfirm())
		if err != nil {
			t.Fatal(err)
		}
		movie, err := infoFrom(mediaRead(t, f.nfo))
		if err != nil || movie.Title != v.Title || movie.Original != m.Original || movie.Plot != "春天的故事。" || result.Rows[0].Title != v.Title {
			t.Fatal(movie, err)
		}
		if string(mediaRead(t, filepath.Join(result.Dir, "原件备份", "0001-JUR-641", "JUR-641.nfo"))) != oldMultilingual {
			t.Fatal("wrong backup")
		}
		q.NoBackup = true
		if _, err = guiMedia(q, f.entries, f.base); err == nil {
			t.Fatal("unbacked sync accepted")
		}
	}
}
func TestNFO016BatchTitleProtection(t *testing.T) {
	f, m := nfoScene(t)
	old := strings.Replace(oldMultilingual, "微风午后", "My Custom Title", 1)
	mediaPut(t, f.nfo, []byte(old))
	q := guiRequest{Op: "refresh", Mode: "both", Text: "sync"}
	if r := f.plan(t, q).View.Rows[0]; r.Title != "JUR-641 My Custom Title" {
		t.Fatal(r)
	}
	mediaPut(t, f.nfo, []byte(oldMultilingual))
	q.Text = "keep"
	if r := f.plan(t, q).View.Rows[0]; r.Title != "JUR-641 微风午后" {
		t.Fatal(r)
	}
	q.Text = "sync"
	m.EnglishTitle = "ABC-123 Wrong film"
	writeRecord(t, f, m)
	p := f.plan(t, q)
	r := p.View.Rows[0]
	if r.TitleNotice == "" || r.Title != "JUR-641 微风午后" {
		t.Fatal(r)
	}
	result, err := p.Commit(mediaConfirm())
	if err != nil || result.Rows[0].TitleNotice == "" || !strings.Contains(result.Rows[0].Reason, r.TitleNotice) {
		t.Fatal(result, err)
	}
	data, _ := json.Marshal(translatedTitle{digest([]byte("google|ja|en\n" + m.Original)), "Japanese Original Translated"})
	mediaPut(t, filepath.Join(f.base, "缓存", "en-google-"+m.ID+".json"), data)
	if r = f.plan(t, q).View.Rows[0]; r.Title != "JUR-641 Japanese Original Translated" || r.TitleNotice != "" {
		t.Fatal(r)
	}
}
func TestNFO016BatchTitleReverse(t *testing.T) {
	f, _ := nfoScene(t)
	languages.Meta = "zh"
	old := strings.Replace(oldMultilingual, "微风午后", "Afternoon", 1)
	mediaPut(t, f.nfo, []byte(old))
	p := f.plan(t, guiRequest{Op: "refresh", Mode: "nfo", Text: "sync"})
	if row := p.View.Rows[0]; row.Title != "JUR-641 微风午后" || row.Old != "JUR-641 Afternoon" {
		t.Fatal(row)
	}
}

func Test016ConversionPageFieldsAndIsolation(t *testing.T) {
	f, _ := nfoScene(t)
	mediaPut(t, f.nfo, []byte(oldMultilingual))
	languages = languagePrefs{"zh", "original", "zh"}
	saved := languages
	q := convertQ()
	q.TargetLang = "en"
	q.NFOFields = []string{"title", "genre"}
	p := f.plan(t, q)
	r := p.View.Rows[0]
	if languages != saved || r.Title != "JUR-641 A Breezy Afternoon" || len(r.NFOChanges) != 2 || r.NFOChanges[0].Field != "title" || r.NFOChanges[1].Field != "genre" {
		t.Fatalf("preview: %+v %+v", languages, r)
	}
	if string(mediaRead(t, f.nfo)) != oldMultilingual {
		t.Fatal("preview touched NFO")
	}
	if _, e := p.Commit(mediaConfirm()); e != nil {
		t.Fatal(e)
	}
	want := strings.Replace(strings.Replace(oldMultilingual, "微风午后", "A Breezy Afternoon", 1), ">剧情<", ">Drama<", 1)
	if got := string(mediaRead(t, f.nfo)); got != want || languages != saved {
		t.Fatal("unselected fields changed", got)
	}
	q.TargetLang = "zh"
	q.NFOFields = []string{"title"}
	p = f.plan(t, q)
	if _, e := p.Commit(mediaConfirm()); e != nil {
		t.Fatal(e)
	}
	if got := string(mediaRead(t, f.nfo)); got != strings.Replace(want, "A Breezy Afternoon", "微风午后", 1) || languages != saved {
		t.Fatal(got)
	}
}
func Test016ConversionOnlySelected(t *testing.T) {
	for _, field := range []string{"title", "plot", "actor", "director", "studio", "genre", "tag"} {
		f, _ := nfoScene(t)
		mediaPut(t, f.nfo, []byte(oldMultilingual))
		q := convertQ()
		q.TargetLang = "en"
		q.NFOFields = []string{field}
		p := f.plan(t, q)
		changes := p.View.Rows[0].NFOChanges
		if len(changes) != 1 || changes[0].Field != field {
			t.Fatal(field, changes)
		}
		if _, e := p.Commit(mediaConfirm()); e != nil {
			t.Fatal(field, e)
		}
		if got := string(mediaRead(t, f.nfo)); got != strings.Replace(oldMultilingual, ">"+changes[0].Before+"<", ">"+changes[0].After+"<", 1) && field != "tag" && field != "actor" {
			t.Fatal(field, got)
		}
	}
}
func Test016ConversionSelectionGuards(t *testing.T) {
	f, _ := nfoScene(t)
	mediaPut(t, f.nfo, []byte(oldMultilingual))
	saved := languages
	for _, fields := range [][]string{{}, {"year"}, {"originaltitle"}, {"title", "title"}, {"actor.name"}, {"tag", "unknown"}} {
		q := convertQ()
		q.TargetLang = "zh"
		q.NFOFields = fields
		if _, err := guiMedia(q, f.entries, f.base); err == nil || languages != saved {
			t.Fatal(fields)
		}
	}
	q := convertQ()
	q.TargetLang = "fr"
	q.NFOFields = []string{"title"}
	if _, err := guiMedia(q, f.entries, f.base); err == nil || languages != saved {
		t.Fatal("invalid target")
	}
	q.TargetLang = "zh"
	q.Engine = "invalid"
	if _, err := guiMedia(q, f.entries, f.base); err == nil || languages != saved {
		t.Fatal("failed preview changed language")
	}
	if string(mediaRead(t, f.nfo)) != oldMultilingual {
		t.Fatal("unexpected write")
	}
}
func Test016FillNeverRewritesNFO(t *testing.T) {
	f, _ := nfoScene(t)
	mediaPut(t, f.nfo, []byte(oldMultilingual))
	for _, scope := range []string{"both", "nfo", "art"} {
		p := f.plan(t, guiRequest{Op: "fill", Mode: scope})
		row := p.View.Rows[0]
		if row.Can || len(row.NFOChanges) != 0 || string(mediaRead(t, f.nfo)) != oldMultilingual {
			t.Fatal(scope, row)
		}
	}
}

func Test016UpgradePreservesFieldAttributes(t *testing.T) {
	_, m := nfoScene(t)
	for _, title := range []string{`<title lang="custom">旧片名</title>`, `<title lang="custom"/>`} {
		before := "\ufeff<movie>" + title + `<studio source="local">青空映画</studio><originaltitle>そよ風の午後</originaltitle><!--keep--></movie>`
		data, _, err := updateXML([]byte(before), m, true, "Sky & Wind")
		prefix := "\ufeff" + `<movie><title lang="custom">JUR-641 Sky &amp; Wind</title><studio source="local">Blue Sky Film</studio><originaltitle>そよ風の午後</originaltitle><!--keep-->`
		if err != nil || !bytes.HasPrefix(data, []byte(prefix)) {
			t.Fatalf("attribute or original lost: %v %s", err, data)
		}
	}
}

func Test016UpgradeRejectsAmbiguousTitle(t *testing.T) {
	_, m := nfoScene(t)
	for _, title := range []string{`<title>旧<!--keep-->片名</title>`, `<title>旧<extra>备注</extra></title>`, `<title>旧</title><title>另一个</title>`} {
		raw := []byte("<movie>" + title + "</movie>")
		if data, _, err := updateXML(raw, m, true, "Test"); err == nil || data != nil {
			t.Fatalf("unexpected update: %s", data)
		}
	}
}
