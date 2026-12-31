package main

import (
	_ "embed"
	"encoding/json"
	"encoding/xml"
	"path/filepath"
	"strings"
	"unicode"
)

//go:embed locales/nfo-terms.json
var termJSON []byte

type termRow struct {
	Zh, En, Ja string
	Aliases    []string
}

var termRows []termRow
var termIndex = map[string]termRow{}

func termKey(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }
func init() {
	if err := json.Unmarshal(termJSON, &termRows); err != nil {
		panic(err)
	}
	for _, r := range termRows {
		if r.En == "" || r.Zh == "" {
			panic("incomplete NFO dictionary")
		}
		for _, name := range append([]string{r.Zh, r.En, r.Ja}, r.Aliases...) {
			k := termKey(name)
			if k == "" {
				continue
			}
			if old, ok := termIndex[k]; ok && old.En != r.En {
				panic("ambiguous NFO dictionary entry " + k)
			}
			termIndex[k] = r
		}
	}
}
func localizedTerm(v string) string {
	r, ok := termIndex[termKey(v)]
	if !ok || !nfoPrefs.Terms {
		return v
	}
	switch metaLanguage() {
	case "en":
		return r.En
	case "zh":
		return r.Zh
	}
	return v
}
func appendUnique(list []string, items ...string) []string {
	for _, s := range items {
		s = strings.TrimSpace(s)
		if !validName(s) || len(s) > 240 || len(list) >= 100 || safePlot(s) == "" {
			continue
		}
		found := false
		for _, v := range list {
			if strings.EqualFold(s, v) {
				found = true
				break
			}
		}
		if !found {
			list = append(list, s)
		}
	}
	return list
}
func annotationList(s string) []string {
	return strings.FieldsFunc(s, func(c rune) bool { return strings.ContainsRune("、,，/;；|", c) })
}
func categoryNames(raw []byte) []string {
	var values []json.RawMessage
	if json.Unmarshal(raw, &values) != nil {
		return nil
	}
	var result []string
	for _, x := range values {
		var n string
		if json.Unmarshal(x, &n) != nil {
			var k struct {
				Ja   string `json:"name_ja"`
				En   string `json:"name_en"`
				Name string `json:"name"`
			}
			if json.Unmarshal(x, &k) != nil {
				continue
			}
			n = k.Ja
			if n == "" {
				n = k.En
			}
			if n == "" {
				n = k.Name
			}
		}
		result = appendUnique(result, n)
	}
	return result
}

type namePair struct{ Native, Roman string }

func romanName(v string) bool {
	if !validName(v) || len(v) > 240 || safePlot(v) == "" || strings.IndexFunc(v, unicode.IsControl) >= 0 {
		return false
	}
	latin := false
	for _, c := range v {
		if unicode.IsLetter(c) {
			if !unicode.Is(unicode.Latin, c) {
				return false
			}
			latin = true
		}
	}
	return latin
}
func (m *Metadata) recordName(a castLink) string {
	for _, s := range []string{a.Kanji, a.Kana, a.Roman} {
		s = strings.TrimSpace(s)
		if !validName(s) || len(s) > 240 || safePlot(s) == "" {
			continue
		}
		if romanName(a.Roman) && !strings.EqualFold(s, a.Roman) && len(m.Names) < 200 {
			m.Names = append(m.Names, namePair{s, strings.TrimSpace(a.Roman)})
		}
		return s
	}
	return ""
}

// Only use paired names from the same identified record. Do not match by position.
func (m Metadata) person(v string) string {
	if !nfoPrefs.Roman || metaLanguage() == "original" {
		return v
	}
	mapped := ""
	for _, p := range m.Names {
		if !romanName(p.Roman) || !validName(p.Native) || safePlot(p.Native) == "" {
			continue
		}
		a, b := p.Native, p.Roman
		if metaLanguage() == "zh" {
			a, b = b, a
		}
		if strings.EqualFold(strings.TrimSpace(v), a) {
			if mapped != "" && mapped != b {
				return v
			}
			mapped = b
		}
	}
	if mapped != "" {
		return mapped
	}
	return v
}
func (m Metadata) studioName(v string) string {
	if romanName(m.EnglishStudio) && validName(m.Studio) {
		if metaLanguage() == "en" && strings.EqualFold(v, m.Studio) {
			return m.EnglishStudio
		}
		if metaLanguage() == "zh" && strings.EqualFold(v, m.EnglishStudio) {
			return m.Studio
		}
	}
	return v
}
func mapNames(input []string, fn func(string) string) []string {
	var out []string
	for _, x := range input {
		out = appendUnique(out, fn(x))
	}
	return out
}
func localizedInfo(m Metadata) Metadata {
	m.Studio = m.studioName(m.Studio)
	m.Actors = mapNames(m.Actors, m.person)
	m.Directors = mapNames(m.Directors, m.person)
	m.Tags = mapNames(m.Tags, localizedTerm)
	m.Genres = mapNames(m.Genres, localizedTerm)
	return m
}
func (m *Metadata) addLocalization(other Metadata) bool {
	changed := false
	copyText := func(v *string, s string) {
		if *v == "" && s != "" {
			*v = s
			changed = true
		}
	}
	copyText(&m.EnglishTitle, other.EnglishTitle)
	copyText(&m.ChineseTitle, other.ChineseTitle)
	copyText(&m.EnglishPlot, other.EnglishPlot)
	copyText(&m.ChinesePlot, other.ChinesePlot)
	copyText(&m.JapanesePlot, other.JapanesePlot)
	if m.Studio == "" || m.Studio == other.Studio {
		copyText(&m.EnglishStudio, other.EnglishStudio)
	}
	if len(m.Names) == 0 && len(other.Names) > 0 {
		m.Names = other.Names
		changed = true
	}
	for _, pair := range []struct {
		to   *[]string
		from []string
	}{{&m.Genres, other.Genres}, {&m.Directors, other.Directors}, {&m.Tags, other.Tags}} {
		if len(*pair.to) == 0 && len(pair.from) > 0 {
			*pair.to = pair.from
			changed = true
		}
	}
	return changed
}
func sameWork(a, b Metadata) bool {
	_, x := splitNumber(a.ID, a.Original)
	_, y := splitNumber(b.ID, b.Original)
	return a.ID == b.ID && usableOriginal(a.ID, x) && strings.Join(strings.Fields(x), "") == strings.Join(strings.Fields(y), "") && (a.Date == "" || b.Date == "" || strings.HasPrefix(a.Date, b.Date) || strings.HasPrefix(b.Date, a.Date))
}

// Corroborate a maker result with just the matching record, never a bulk lookup.
func (l *Library) augmentLanguage(m Metadata) Metadata {
	if metaLanguage() == "original" || m.Page == "" || m.Page != makerURL(m.ID) || !standardCode.MatchString(m.ID) || l.retryOnly != nil {
		return m
	}
	var extra Metadata
	path := filepath.Join(l.dir, "extra-"+m.ID+".json")
	if b, e := readSmall(path, 131072); e == nil && json.Unmarshal(b, &extra) == nil && catalogPage(m.ID, extra.Page) && sameWork(m, extra) {
		if m.addLocalization(extra) {
			m.ExtraPage = extra.Page
			l.hits++
		}
	}
	if l.offline || m.ExtraPage != "" || !nfoPrefs.Source || catalogTitle(m) != "" {
		return m
	}
	if r, e := l.r18Metadata(m.ID); e == nil && sameWork(m, r) && m.addLocalization(r) {
		m.ExtraPage = r.Page
		// Keep the maker cache separate from the existing multi-source cache.
		if b, e := json.Marshal(m); e == nil && len(b) <= 131072 {
			_ = saveCache(filepath.Join(l.dir, m.ID+".json"), b)
		}
	}
	return m
}
func hasHanTitle(name string) bool {
	return strings.IndexFunc(name, func(r rune) bool { return unicode.Is(unicode.Han, r) }) >= 0
}
func missingInfo(m Movie, id string) bool {
	if m.Title == "" || m.Original == "" || strings.TrimSpace(m.Plot) == "" || m.Studio == "" || len(m.Actors) == 0 || len(m.Genres) == 0 || len(m.Directors) == 0 {
		return true
	}
	for _, t := range m.Tags {
		if t != "" && !strings.EqualFold(t, id) {
			return false
		}
	}
	return true
}
func infoFrom(raw []byte) (Movie, error) { var m Movie; err := xml.Unmarshal(raw, &m); return m, err }

// A display title may already be a translation. Use the verified original
// as the only machine translation input for both refresh and conversion.
func (p *changePlan) targetTitle(l *Library, m Metadata) string {
	_, original := splitNumber(p.ID, m.Original)
	if !usableOriginal(p.ID, m.Original) || m.ID != p.ID {
		p.titleNotice = "原名不可靠，已保留原显示标题"
		return ""
	}
	_, name := splitNumber(p.ID, p.ZH)
	if validName(name) && goodTranslation(name, original) && !anyCodeRE.MatchString(name) {
		p.TitleSource = "本机片名表"
		return name
	}
	m.Original = original
	if hasKana(original) || catalogTitle(m) != "" || m.Page != "" && hasHanTitle(original) {
		name, p.TitleSource = l.chinese(m)
		_, name = splitNumber(p.ID, name)
		if len(name) <= 1500 && validName(name) && goodTranslation(name, original) && !anyCodeRE.MatchString(name) {
			return name
		}
	}
	p.missingTitle(l)
	return ""
}
func (p *changePlan) missingTitle(l *Library) {
	switch {
	case l.offline:
		p.titleNotice = "离线未找到目标语言片名，已保留原显示标题"
	case !l.translate:
		p.titleNotice = "未找到目标语言片名，未启用联网翻译，已保留原显示标题"
	default:
		p.titleNotice = "未取得可靠译名，已保留原显示标题"
	}
	p.note(p.titleNotice)
}
