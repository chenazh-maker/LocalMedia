package main

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"unicode"
)

// Public HTML only. Search cards are used to locate a detail page, never as
// evidence for a cover or for an original title.
var extraHosts = map[string]string{
	"NJAV": "njav.com", "JavLand": "javland.com", "JavDatabase": "javdatabase.com",
	"JavTrailers": "javtrailers.com", "MGStage": "mgstage.com",
}
var mgsPrefix = regexp.MustCompile(`^[0-9]{1,5}[A-Z]`)

func extraSources(id string) []string {
	if !standardCode.MatchString(id) {
		return nil
	}
	s := []string{"NJAV", "JavLand", "JavTrailers", "JavDatabase"}
	if mgsPrefix.MatchString(id) {
		s = append([]string{"MGStage"}, s...)
	} else {
		s = append(s, "MGStage")
	}
	return s
}
func extraAddress(source, id string) string {
	switch source {
	case "NJAV":
		return "https://www.njav.com/zh/xvideos/" + strings.ToLower(id)
	case "JavLand":
		return "https://javland.com/" + id
	case "MGStage":
		return "https://www.mgstage.com/product/product_detail/" + id + "/"
	case "JavDatabase":
		return "https://www.javdatabase.com/movies/" + strings.ToLower(id) + "/"
	case "JavTrailers":
		return "https://javtrailers.com/search/" + id
	}
	return ""
}
func extraHost(host string) bool {
	for _, h := range extraHosts {
		if host == h {
			return true
		}
	}
	return false
}
func trailerPattern(id string) *regexp.Regexp {
	p, n, _ := strings.Cut(strings.ToLower(id), "-")
	prefix := `(?:h_[0-9]{1,5}|[0-9]{1,5})?`
	if p[0] >= '0' && p[0] <= '9' {
		prefix = ""
	}
	digits := strings.TrimLeft(n, "0")
	if digits == "" {
		digits = "0"
	}
	return regexp.MustCompile(`(?i)^/video/` + prefix + regexp.QuoteMeta(p) + `[-_]?0*` + regexp.QuoteMeta(digits) + `/?$`)
}
func extraPage(id, addr string) bool {
	if !standardCode.MatchString(id) {
		return false
	}
	for source := range extraHosts {
		if source != "JavTrailers" && addr == extraAddress(source, id) {
			return true
		}
	}
	return strings.HasPrefix(addr, "https://javtrailers.com/video/") && trailerPattern(id).MatchString(strings.TrimPrefix(addr, "https://javtrailers.com"))
}
func trailerDetail(id, body string) (string, error) {
	pathRE := trailerPattern(id)
	result := ""
	for _, a := range anchorRE.FindAllStringSubmatch(body, -1) {
		u, e := url.Parse(attr(a[1], "href"))
		if e != nil || u.User != nil || u.Host != "" && u.Host != "javtrailers.com" || !pathRE.MatchString(u.Path) {
			continue
		}
		label := cleanText(a[2])
		if anyCodeRE.MatchString(label) && !idPattern(id).MatchString(label) {
			continue
		}
		candidate := "https://javtrailers.com" + strings.TrimSuffix(u.Path, "/")
		if result != "" && candidate != result {
			return "", fmt.Errorf("多个详情页对应同一番号，跳过")
		}
		result = candidate
	}
	if result == "" {
		return "", fmt.Errorf("搜索结果无精确匹配")
	}
	return result, nil
}

var (
	extraMeta   = regexp.MustCompile(`(?is)<meta\b[^>]*>`)
	extraTimes  = regexp.MustCompile(`(?is)<time\b[^>]*>`)
	extraFields = []*regexp.Regexp{
		regexp.MustCompile(`(?is)<span\b[^>]*class=["'][^"']*\bheader\b[^"']*["'][^>]*>([^<]*)</span>\s*<span\b[^>]*>(.*?)</span>`),
		regexp.MustCompile(`(?is)<th\b[^>]*>(.*?)</th>\s*<td\b[^>]*>(.*?)</td>`),
		regexp.MustCompile(`(?is)<p\b[^>]*>\s*<(?:b|strong|span)\b[^>]*>(.*?)</(?:b|strong|span)>(.*?)</p>`),
		regexp.MustCompile(`(?is)<dt\b[^>]*>(.*?)</dt>\s*<dd\b[^>]*>(.*?)</dd>`),
	}
	extraPoster    = regexp.MustCompile(`(?is)<div\b[^>]*\bid=["']poster-container["'][^>]*>(.*?)</div>`)
	extraTitleCode = regexp.MustCompile(`(?i)^\s*\[?([a-z0-9]{1,15}-[0-9]{2,9})(?:$|[^a-z0-9_-])`)
)

func extraCast(m *Metadata, fragment string) {
	links := anchorRE.FindAllStringSubmatch(fragment, -1)
	if len(links) == 0 {
		for _, n := range strings.FieldsFunc(cleanText(fragment), func(r rune) bool { return strings.ContainsRune(",、，/", r) }) {
			m.addActor(n)
		}
		return
	}
	for _, a := range links {
		extraActor(m, a)
	}
}
func extraActor(m *Metadata, a []string) {
	img := imageRE.FindString(a[2])
	for _, s := range []string{cleanText(a[2]), attr(img, "title"), attr(img, "alt"), attr(a[1], "title")} {
		if validName(s) {
			m.addActor(s)
			return
		}
	}
}
func parseExtra(id, source, page, body string) (Metadata, string, error) {
	m := Metadata{ID: id, Page: page}
	heading := part(body, `<h1\b[^>]*>(.*?)</h1>`)
	if source == "JavLand" {
		heading = part(body, `<h3\b[^>]*>(.*?)</h3>`)
	}
	ogTitle, ogImg, cover, original := "", "", "", ""
	for _, tag := range extraMeta.FindAllString(body, -1) {
		switch strings.ToLower(attr(tag, "property")) {
		case "og:title":
			ogTitle = attr(tag, "content")
		case "og:image", "og:image:url":
			if ogImg == "" {
				ogImg = attr(tag, "content")
			}
		}
	}
	matched, fieldMatch := false, false
	code := idPattern(id)
	for _, title := range []string{heading, ogTitle, part(body, `<title\b[^>]*>(.*?)</title>`)} {
		if v := extraTitleCode.FindStringSubmatch(title); len(v) > 0 && !exactCode(id, v[1]) {
			return Metadata{}, "", fmt.Errorf("标题番号冲突")
		}
		if code.MatchString(title) {
			matched = true
		}
	}
	for _, pattern := range extraFields {
		for _, f := range pattern.FindAllStringSubmatch(body, -1) {
			v := cleanText(f[2])
			if v == "" {
				continue
			}
			switch strings.ToLower(strings.Trim(cleanText(f[1]), " :：")) {
			case "dvd id", "品番", "商品番号", "識別碼", "识别码", "番号", "id", "product code", "product number":
				if !exactCode(id, v) {
					return Metadata{}, "", fmt.Errorf("资料页番号冲突")
				}
				fieldMatch = true
			case "発売日", "配信開始日", "発売開始日", "販売開始日", "release date", "released date", "发行日期", "發行日期":
				if m.Date == "" {
					m.Date = releaseDate(v)
				}
			case "出演", "出演者", "出演女優", "主演", "女優", "idols", "actress", "actresses", "idol(s)/actress(es)", "cast":
				extraCast(&m, f[2])
			case "メーカー", "studio", "maker", "製作商", "制作商":
				if validName(v) && len(v) <= 240 {
					m.Studio = v
				}
			case "原題", "日文原名", "日文原題", "日文标题", "日文標題", "japanese title", "original japanese title":
				original = v
			}
		}
	}
	if !matched && !fieldMatch || source == "JavDatabase" && !fieldMatch || source == "JavTrailers" && !code.MatchString(heading) {
		return Metadata{}, "", fmt.Errorf("未能核实详情页番号")
	}
	if v := extraTitleCode.FindStringSubmatch(original); len(v) > 0 && !exactCode(id, v[1]) {
		return Metadata{}, "", fmt.Errorf("原名番号冲突")
	}
	if source == "JavDatabase" {
		if v := extraPoster.FindStringSubmatch(body); len(v) > 0 {
			cover = firstImage(v[1])
		}
	}
	for _, a := range anchorRE.FindAllStringSubmatch(body, -1) {
		href := attr(a[1], "href")
		if source == "JavLand" && strings.Contains(" "+strings.ToLower(attr(a[1], "class"))+" ", " bigimage ") {
			cover = firstImage(a[2])
			if cover == "" {
				cover = href
			}
		}
		if source == "MGStage" && strings.EqualFold(attr(a[1], "id"), "EnlargeImage") {
			cover = href
		}
		if source == "JavLand" && (strings.HasPrefix(href, "/star/") || strings.HasPrefix(href, "https://javland.com/star/")) ||
			source == "JavTrailers" && (strings.HasPrefix(href, "/casts/") || strings.HasPrefix(href, "https://javtrailers.com/casts/")) {
			extraActor(&m, a)
		}
	}
	if m.Date == "" && source == "JavTrailers" {
		if dates := extraTimes.FindAllString(body, 2); len(dates) == 1 {
			m.Date = releaseDate(attr(dates[0], "datetime"))
		}
	}
	if cover == "" {
		cover = ogImg
	}
	if low := strings.ToLower(cover); strings.Contains(low, "/logo") || strings.Contains(low, "placeholder") || strings.Contains(low, "noimage") || strings.Contains(low, "default.") {
		cover = ""
	}
	for i, t := range []string{original, heading, ogTitle} {
		s := strings.TrimSpace(strings.TrimLeft(titleText(id, t), " -–—:：|"))
		if !validName(s) || strings.HasSuffix(s, "...") || strings.HasSuffix(s, "…") {
			continue
		}
		if hasKana(s) || (i == 0 || source == "MGStage" && i == 1 && fieldMatch) && strings.IndexFunc(s, func(r rune) bool { return unicode.Is(unicode.Han, r) }) >= 0 {
			m.Original = s
			break
		}
	}
	if cover != "" {
		base, _ := url.Parse(page)
		if u, e := base.Parse(cover); e == nil {
			cover = u.String()
		} else {
			cover = ""
		}
	}
	return m, cover, nil
}
func (l *Library) extraRecord(id, source string) (Metadata, string, error) {
	page := extraAddress(source, id)
	if page == "" || !standardCode.MatchString(id) {
		return Metadata{}, "", fmt.Errorf("不适用的编号")
	}
	body, e := l.page(id, page)
	if e != nil {
		return Metadata{}, "", e
	}
	if source == "JavTrailers" {
		page, e = trailerDetail(id, body)
		if e != nil {
			return Metadata{}, "", e
		}
		body, e = l.page(id, page)
		if e != nil {
			return Metadata{}, "", e
		}
	}
	if source == "NJAV" {
		return parseNJAV(id, page, body)
	}
	return parseExtra(id, source, page, body)
}
