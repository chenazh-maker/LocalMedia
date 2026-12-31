package main

import (
	"encoding/json"
	"fmt"
	"localmedia/locales"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// One desktop worker serializes all tasks and locks language changes during previews.
type languagePrefs struct{ UI, Meta, Subs string }

type nfoSettings struct{ Source, Roman, Terms, Machine bool }
type prefFile struct {
	languagePrefs
	NFO nfoSettings
}

func defaultsNFO() nfoSettings { return nfoSettings{Source: true, Roman: true, Terms: true} }

var nfoPrefs = defaultsNFO()
var languages = languagePrefs{"system", "auto", "auto"}

func (p languagePrefs) valid() bool {
	return (p.UI == "system" || p.UI == "zh" || p.UI == "en") && (p.Meta == "auto" || p.Meta == "zh" || p.Meta == "en" || p.Meta == "original") && (p.Subs == "auto" || p.Subs == "zh" || p.Subs == "en")
}
func systemLanguage() string {
	if os.Getenv("LM_SYSTEM_UI") == "en" {
		return "en"
	}
	return "zh"
}
func uiLanguage() string {
	if languages.UI == "system" {
		return systemLanguage()
	}
	return languages.UI
}
func metaLanguage() string {
	if languages.Meta == "auto" {
		return uiLanguage()
	}
	return languages.Meta
}
func subLanguage() string {
	if languages.Subs == "auto" {
		return uiLanguage()
	}
	return languages.Subs
}
func loadLanguages(base string) {
	f := prefFile{NFO: defaultsNFO()}
	b, e := readSmall(filepath.Join(base, "languages.json"), 512)
	if e != nil || json.Unmarshal(b, &f) != nil || !f.valid() {
		f = prefFile{languagePrefs{"system", "auto", "auto"}, defaultsNFO()}
	}
	languages, nfoPrefs = f.languagePrefs, f.NFO
}
func titleFile() string {
	return map[string]string{"zh": "中文片名.txt", "en": "English titles.txt", "original": "Original titles.txt"}[metaLanguage()]
}
func targetCode() string {
	if metaLanguage() == "en" {
		return "en"
	}
	return "zh-CN"
}
func subExtension() string {
	if subLanguage() == "en" {
		return ".en.srt"
	}
	return ".zh-CN.srt"
}
func retryFile() string {
	if subLanguage() == "en" {
		return "subtitles-retry-en.json"
	}
	return "字幕待重试.json"
}
func subtitleLabel(s string) string {
	if subLanguage() == "en" {
		return strings.NewReplacer("中文字幕", "英文字幕", "外挂中文", "外挂英文", "标注中文", "标注英文").Replace(s)
	}
	return s
}
func projectSub(r *guiRow) {
	if r.SubZH == "" {
		r.SubZH = r.Sub
	}
	if r.SubEN == "" {
		r.SubEN = "未检查"
	}
	r.Sub = r.SubZH
	if subLanguage() == "en" {
		r.Sub = r.SubEN
	}
}
func (s *guiSession) changeLanguages(p languagePrefs, options *nfoSettings) (guiResult, error) {
	if !p.valid() || s.plan != nil {
		return guiResult{}, fmt.Errorf("请先完成或取消待确认任务")
	}
	prev := languages
	languages = p
	titles, err := titleMap(s.base)
	if err != nil {
		languages = prev
		return guiResult{}, err
	}
	next := nfoPrefs
	if options != nil {
		next = *options
	}
	raw, _ := json.Marshal(prefFile{p, next})
	if err = saveCache(filepath.Join(s.base, "languages.json"), raw); err != nil {
		languages = prev
		return guiResult{}, err
	}
	nfoPrefs = next
	for i := range s.rows {
		r := &s.rows[i]
		projectSub(r)
		r.Old = titles[r.ID]
		if r.Action == "缺 NFO" {
			r.Title = r.Old
		}
	}
	out, e := s.settings()
	if e == nil && (prev.Meta != p.Meta || prev.UI != p.UI) {
		out.Data.(map[string]any)["TitleMap"] = titles
	}
	return out, e
}
func goodTranslation(t, original string) bool {
	if metaLanguage() == "original" {
		return false
	}
	if metaLanguage() != "en" {
		return goodChinese(t, original)
	}
	if strings.TrimSpace(t) == "" || strings.EqualFold(t, original) || !utf8.ValidString(t) || len(t) > 3000 || strings.ContainsAny(t, "<>\ufffd") || strings.Contains(strings.ToUpper(t), "MYMEMORY") {
		return false
	}
	n := 0
	for _, r := range t {
		if unicode.IsControl(r) || unicode.In(r, unicode.Hiragana, unicode.Katakana, unicode.Han) {
			return false
		}
		if unicode.Is(unicode.Latin, r) {
			n++
		}
	}
	return n >= 2
}

var englishTag = regexp.MustCompile(`(?i)(?:^|[ ._\-\[\(])(?:en(?:[-_.](?:gb|us|au|ca))?|eng|english)(?:$|[ ._\-\]\)])|英语|英文`)
var englishSRT = regexp.MustCompile(`(?i)[-._](?:en(?:[-_.](?:gb|us|au|ca))?|eng|english)\.srt$`)
var englishReplace = regexp.MustCompile(`(?i)^\.(?:en(?:[-_.](?:gb|us|au|ca))?|eng|english)(?:\.default)?$`)
var foreignTag = regexp.MustCompile(`(?i)(?:^|[._ -])(?:fr|fra|fre|french|de|deu|ger|it|es|spa|ko|kor|ja|jpn|jp|ru|pt|th|ar|vi|id)(?:$|[._ -])`)
var wordEN = regexp.MustCompile(`[a-z]+`)
var commonEN = map[string]bool{}

func init() {
	locales.English = func() bool { return uiLanguage() == "en" }
	for _, w := range strings.Fields("a the an i me my your you he him his she her we our they them this that it is are was were have has had do did don not no yes can will would could should now today come good here there when where what why how who which really please thank thanks sorry hello hi goodbye see time home back for and of to in on with at if but so very get go going want like love know think just let right left too from all out be been am make take tell say said wait stop look about up down over again still well then day night morning everyone world one two three line test english subtitle subtitles sample sentence more must need help never something nothing fine alone other only always before after first last just long much happy friends light movie these those start end into by as such") {
		commonEN[w] = true
	}
}

// Require English vocabulary across cues, not just a Latin alphabet or file tag.
func englishScore(cues []subCue) (float64, int, int64) {
	var last int64
	words, hits, lines, letters := 0, 0, 0, 0
	for _, c := range cues {
		last = max(last, c.end)
		hit := false
		for _, s := range strings.Split(c.line, "\n") {
			if strings.ContainsRune(s, '\ufffd') {
				return 0, 0, last
			}
			for _, w := range wordEN.FindAllString(strings.ToLower(s), -1) {
				words++
				letters += len(w)
				if commonEN[w] {
					hits++
					hit = true
				}
			}
		}
		if hit {
			lines++
		}
	}
	if words == 0 || hits < 1 || lines*3 < len(cues) || hits*6 < words || letters < 4 || (hits == 1 && words > 1 && hits*2 < words) {
		return 0, letters, last
	}
	return float64(hits) / float64(words), letters, last
}

func catalogTitle(m Metadata) string {
	if !nfoPrefs.Source {
		return ""
	}
	t := ""
	switch metaLanguage() {
	case "en":
		t = m.EnglishTitle
	case "zh":
		t = m.ChineseTitle
	}
	_, t = splitNumber(m.ID, strings.TrimSpace(t))
	if len(t) > 1500 || !validName(t) || !goodTranslation(t, m.Original) || anyCodeRE.MatchString(t) {
		return ""
	}
	return t
}
func safePlot(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > 3000 || strings.ContainsAny(s, "<>\ufffd") || strings.Contains(s, "://") || strings.IndexFunc(s, unicode.IsControl) >= 0 {
		return ""
	}
	return s
}
func (l *Library) localizedPlot(m Metadata) string {
	original := safePlot(m.JapanesePlot)
	if metaLanguage() == "original" {
		return original
	}
	candidate := safePlot(m.ChinesePlot)
	if metaLanguage() == "en" {
		candidate = safePlot(m.EnglishPlot)
	}
	if nfoPrefs.Source && goodTranslation(candidate, original) {
		return candidate
	}
	if original != "" && hasKana(original) {
		if t, _ := l.translateOriginal(Metadata{ID: m.ID + "-plot", Original: original}); t != "" {
			return safePlot(t)
		}
	}
	return original
}

func localTitleLabel() string {
	switch metaLanguage() {
	case "en":
		return "英文片名"
	case "original":
		return "片名"
	}
	return "中文片名"
}
