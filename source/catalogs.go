package main

import (
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

const libBase = "https://www.javlibrary.com/ja/"
const r18Base = "https://r18.dev/videos/vod/movies/detail/-/"

var (
	libraryVideo = regexp.MustCompile(`^jav[a-zA-Z0-9]{3,48}$`)
	contentKey   = regexp.MustCompile(`^[a-zA-Z0-9_-]{2,80}$`)

	libraryID = regexp.MustCompile(`(?is)<div\b[^>]*class=["']id["'][^>]*>(.*?)</div>`)
)

func exactCode(id, value string) bool {
	tidy := func(s string) string {
		return strings.NewReplacer("-", "", "_", "", " ", "", "－", "").Replace(strings.ToUpper(strings.TrimSpace(s)))
	}
	return tidy(id) == tidy(value)
}
func librarySearch(id string) string {
	return libBase + "vl_searchbyid.php?keyword=" + url.QueryEscape(id)
}
func libraryLink(href string) string {
	base, _ := url.Parse(libBase)
	link, e := base.Parse(strings.TrimSpace(href))
	if e != nil || link.Scheme != "https" || link.User != nil || siteKey(link.Host) != "javlibrary.com" || link.Path != "/ja/" {
		return ""
	}
	key := link.Query().Get("v")
	if !libraryVideo.MatchString(key) {
		return ""
	}
	return libBase + "?v=" + key
}
func librarySection(body, key string) string {
	pat := regexp.MustCompile(`(?is)<div\b[^>]*\bid\s*=\s*["']` + key + `["'][^>]*>(.*?)</div>`)
	m := pat.FindStringSubmatch(body)
	if len(m) == 2 {
		return m[1]
	}
	return ""
}
func libCell(body, key string) string {
	return part(librarySection(body, key), `<td\b[^>]*class\s*=\s*["']text["'][^>]*>(.*?)</td>`)
}
func (l *Library) libraryDetail(id string) (string, string, error) {
	search := librarySearch(id)
	body, e := l.page(id, search)
	if e != nil {
		return "", "", e
	}
	addr := search
	if librarySection(body, "video_id") == "" {
		var found string
		for _, a := range anchorRE.FindAllStringSubmatch(body, -1) {
			match := libraryID.FindStringSubmatch(a[2])
			if len(match) != 2 || !exactCode(id, cleanText(match[1])) {
				continue
			}
			target := libraryLink(attr(a[1], "href"))
			if target == "" {
				continue
			}
			if found != "" && found != target {
				return "", "", fmt.Errorf("存在多条同号详情")
			}
			found = target
		}
		if found == "" {
			return "", "", fmt.Errorf("未查到精确番号")
		}
		addr = found
		body, e = l.page(id, addr)
		if e != nil {
			return "", "", e
		}
	}
	if !exactCode(id, libCell(body, "video_id")) {
		return "", "", fmt.Errorf("详情页番号不一致")
	}
	return addr, body, nil
}
func (l *Library) libraryMetadata(id string) (Metadata, error) {
	addr, body, e := l.libraryDetail(id)
	if e != nil {
		return Metadata{}, e
	}
	search := librarySearch(id)
	header := librarySection(body, "video_title")
	title := part(header, `<h3\b[^>]*>\s*<a\b[^>]*>(.*?)</a>`)
	if title == "" {
		title = part(header, `<a\b[^>]*>(.*?)</a>`)
	}
	if title == "" {
		title = part(header, `<h3\b[^>]*>(.*?)</h3>`)
	}
	title = titleText(id, title)

	if addr == search {
		for _, a := range anchorRE.FindAllStringSubmatch(header, -1) {
			if v := libraryLink(attr(a[1], "href")); v != "" {
				addr = v
				break
			}
		}
	}
	m := Metadata{ID: id, Original: title, Date: releaseDate(libCell(body, "video_date")), Page: addr}
	if s := libCell(body, "video_maker"); validName(s) {
		m.Studio = s
	}
	for _, a := range anchorRE.FindAllStringSubmatch(librarySection(body, "video_cast"), -1) {
		if strings.Contains(attr(a[1], "href"), "vl_star.php?") {
			m.addActor(cleanText(a[2]))
		}
	}
	if !validName(m.Original) {
		m.Original = ""
		return m, fmt.Errorf("未核实原名")
	}
	return m, nil
}

type castLink struct {
	Kanji string `json:"name_kanji"`
	Kana  string `json:"name_kana"`
	Roman string `json:"name_romaji"`
}
type dvdRecord struct {
	Tags       json.RawMessage `json:"tags"`
	Genres     json.RawMessage `json:"genres"`
	StudioEN   string          `json:"maker_name_en"`
	Directors  []castLink      `json:"directors"`
	Categories json.RawMessage `json:"categories"`
	Full       string          `json:"jacket_full_url"`
	Thumb      string          `json:"jacket_thumb_url"`
	Front      string          `json:"jacket_front_url"`
	DVD        string          `json:"dvd_id"`
	Content    string          `json:"content_id"`
	Original   string          `json:"title_ja"`
	TitleEN    string          `json:"title_en"`
	TitleZH    string          `json:"title_zh"`
	DescJA     string          `json:"description_ja"`
	DescEN     string          `json:"description_en"`
	DescZH     string          `json:"description_zh"`
	Date       string          `json:"release_date"`
	Studio     string          `json:"maker_name_ja"`
	Actresses  []castLink      `json:"actresses"`
	Actors     []castLink      `json:"actors"`
}

func r18Lookup(id string) string { return r18Base + "dvd_id=" + url.PathEscape(id) + "/json" }
func (l *Library) r18Record(id string, art bool) (dvdRecord, string, error) {
	addr := r18Lookup(id)
	raw, e := l.page(id, addr)
	if e != nil {
		return dvdRecord{}, "", e
	}
	var rec dvdRecord
	if json.Unmarshal([]byte(raw), &rec) != nil {
		return dvdRecord{}, "", fmt.Errorf("没有返回可读的条目")
	}
	if rec.DVD != "" && !exactCode(id, rec.DVD) {
		return dvdRecord{}, "", fmt.Errorf("查询结果番号冲突")
	}
	if contentKey.MatchString(rec.Content) && (art && (rec.Full == "" || rec.Thumb == "") || !validName(rec.Original) || rec.DVD == "" || rec.Date == "" || len(rec.Actresses)+len(rec.Actors) == 0) {
		detail := r18Base + "combined=" + rec.Content + "/json"
		data, err := l.page(id, detail)
		if err == nil {
			var item dvdRecord
			if json.Unmarshal([]byte(data), &item) == nil && exactCode(id, item.DVD) && (item.Content == "" || item.Content == rec.Content) && (validName(item.Original) || art && (item.Full != "" || item.Thumb != "" || item.Front != "")) {
				if item.Full == "" {
					item.Full = rec.Full
				}
				if item.Thumb == "" {
					item.Thumb = rec.Thumb
				}
				if item.Front == "" {
					item.Front = rec.Front
				}
				rec = item
				addr = detail
			}
		} else if !validName(rec.Original) && (!art || rec.Full == "" && rec.Thumb == "" && rec.Front == "") {
			return dvdRecord{}, "", err
		}
	}
	if !exactCode(id, rec.DVD) {
		return dvdRecord{}, "", fmt.Errorf("未核实 DVD 番号")
	}
	return rec, addr, nil
}
func (l *Library) r18Metadata(id string) (Metadata, error) {
	rec, addr, e := l.r18Record(id, false)
	if e != nil {
		return Metadata{}, e
	}
	original := titleText(id, strings.Join(strings.Fields(rec.Original), " "))

	m := Metadata{ID: id, Original: original, Date: releaseDate(rec.Date), Page: addr,
		EnglishTitle: rec.TitleEN, ChineseTitle: rec.TitleZH, JapanesePlot: rec.DescJA, EnglishPlot: rec.DescEN, ChinesePlot: rec.DescZH}
	if validName(rec.Studio) {
		m.Studio = strings.TrimSpace(rec.Studio)
	}
	m.EnglishStudio = rec.StudioEN
	for _, a := range rec.Directors {
		if name := m.recordName(a); name != "" {
			m.Directors = appendUnique(m.Directors, name)
		}
	}
	m.Genres = appendUnique(categoryNames(rec.Categories), categoryNames(rec.Genres)...)
	m.Tags = categoryNames(rec.Tags)
	for _, a := range append(rec.Actresses, rec.Actors...) {
		m.recordName(a)
		for _, name := range []string{a.Kanji, a.Kana, a.Roman} {
			if validName(name) {
				m.addActor(name)
				break
			}
		}
	}
	if !validName(m.Original) {
		m.Original = ""
		return m, fmt.Errorf("未找到日文原名")
	}
	return m, nil
}
func siteName(addr string) string {
	if u, e := url.Parse(addr); e == nil {
		for name, host := range extraHosts {
			if siteKey(u.Hostname()) == host {
				return name
			}
		}
	}
	switch {
	case strings.HasPrefix(addr, "https://javdb.com/"):
		return "JavDB"
	case strings.HasPrefix(addr, "https://www.javbus.com/"):
		return "JavBus"
	case strings.HasPrefix(addr, libBase):
		return "JavLibrary"
	case strings.HasPrefix(addr, r18Base):
		return "R18.dev"
	case addr != "":
		return "厂牌"
	}
	return ""
}
func catalogPage(id, addr string) bool {
	if extraPage(id, addr) {
		return true
	}
	if addr == productURL(id, "JavBus") || addr == r18Lookup(id) || addr == librarySearch(id) {
		return true
	}
	if strings.HasPrefix(addr, "https://javdb.com/") {
		return detailRE.MatchString(strings.TrimPrefix(addr, "https://javdb.com"))
	}
	if strings.HasPrefix(addr, libBase) {
		return libraryLink(addr) == addr
	}
	if strings.HasPrefix(addr, r18Base+"combined=") && strings.HasSuffix(addr, "/json") {
		return contentKey.MatchString(strings.TrimSuffix(strings.TrimPrefix(addr, r18Base+"combined="), "/json"))
	}
	return false
}
