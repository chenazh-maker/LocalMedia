package main

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// Keep search/detail responses only for the current title, including failures.
type pageResult struct {
	body string
	err  error
}

func (l *Library) page(id, addr string) (string, error) {
	if l.pageID != id || l.pages == nil {
		l.pageID = id
		l.pages = map[string]pageResult{}
	}
	if prev, ok := l.pages[addr]; ok {
		return prev.body, prev.err
	}
	data, err := l.fetch(addr, 3<<20)
	item := pageResult{string(data), err}
	l.pages[addr] = item
	return item.body, item.err
}

var (
	dateRE     = regexp.MustCompile(`(?:^|[^0-9])((?:19|20)[0-9]{2})[-./年]([0-9]{1,2})[-./月]([0-9]{1,2})(?:日|$|[^0-9])`)
	yearRE     = regexp.MustCompile(`^((?:19|20)[0-9]{2})年?$`)
	dbTitleRE  = `<div\b[^>]*class=["'][^"']*\bvideo-title2?\b[^"']*["'][^>]*>(.*?)</div>`
	anyCodeRE  = regexp.MustCompile(`(?i)^[a-z0-9]{2,16}-[0-9]{2,10}(?:\s|$)`)
	siteTailRE = regexp.MustCompile(`(?i)\s*[-|–—]\s*(?:JavBus|JavDB)\b.*$`)
)

func releaseDate(s string) string {
	s = strings.TrimSpace(s)
	if m := dateRE.FindStringSubmatch(s); len(m) > 0 {
		if d, e := time.Parse("2006-1-2", strings.Join(m[1:], "-")); e == nil {
			return d.Format("2006-01-02")
		}
	}
	if m := yearRE.FindStringSubmatch(s); len(m) > 0 {
		return m[1]
	}
	return ""
}
func sourceName(m Metadata) string {
	name := siteName(m.Page)
	if extra := siteName(m.ExtraPage); extra != "" && extra != name {
		name += " + " + extra
	}
	return name
}
func incomplete(m Metadata) string {
	var gaps []string
	if m.Date == "" {
		gaps = append(gaps, "年份")
	}
	if len(m.Actors) == 0 {
		gaps = append(gaps, "演员")
	}
	return strings.Join(gaps, "、")
}
func dbCard(id, body string) (string, string, error) {
	var path, card string
	matches := idPattern(id)
	for _, a := range anchorRE.FindAllStringSubmatch(body, -1) {
		href := strings.TrimPrefix(attr(a[1], "href"), "https://javdb.com")
		if !detailRE.MatchString(href) {
			continue
		}
		code := part(a[2], `<strong\b[^>]*>(.*?)</strong>`)
		if code == "" {
			code = part(a[2], dbTitleRE)
		}
		if !matches.MatchString(code) {
			continue
		}
		href, _, _ = strings.Cut(href, "?")
		if path != "" && path != href {
			return "", "", fmt.Errorf("同一番号有多个详情页")
		}
		path = href
		card = a[2]
	}
	if card == "" {
		return "", "", fmt.Errorf("搜索结果无精确匹配")
	}
	return "https://javdb.com" + path, card, nil
}
func validName(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "-", "--", "n/a", "unknown", "null", "無", "暂无", "暫無", "未知", "不明", "未公開", "素人のみ":
		return false
	}
	return len(s) <= 3000 && !strings.ContainsAny(s, "\x00\ufffd")
}
func titleText(id, s string) string {
	s = strings.TrimSpace(siteTailRE.ReplaceAllString(s, ""))
	if idPattern(id).MatchString(s) {
		// The boundary might be the first Japanese character, so strip only the ID.
		pat := strings.TrimSuffix(idPattern(id).String(), `(?:$|[^a-z0-9_-])`)
		s = strings.TrimLeft(regexp.MustCompile(pat).ReplaceAllString(s, ""), " \t　:：|")
	} else if anyCodeRE.MatchString(s) {
		return ""
	}
	if !validName(s) {
		return ""
	}
	return s
}
func (m *Metadata) addActor(name string) {
	name = strings.TrimSpace(strings.Trim(name, " \t♀♂,，、"))
	if !validName(name) || len(name) > 240 || len(m.Actors) >= 100 {
		return
	}
	for _, a := range m.Actors {
		if strings.EqualFold(name, a) {
			return
		}
	}
	m.Actors = append(m.Actors, name)
}
func actorsIn(m *Metadata, body string) {
	for _, a := range anchorRE.FindAllStringSubmatch(body, -1) {
		href := attr(a[1], "href")
		if !strings.Contains(href, "/actors/") && !strings.Contains(href, "/star/") {
			continue
		}
		name := cleanText(a[2])
		if name == "" {
			name = attr(a[1], "title")
		}
		m.addActor(name)
	}
}
func parseDB(id, page, body string) (Metadata, error) {
	m := Metadata{ID: id, Page: page}
	heading := part(body, `<h2\b[^>]*>(.*?)</h2>`)
	if anyCodeRE.MatchString(heading) && !idPattern(id).MatchString(heading) {
		return Metadata{}, fmt.Errorf("详情页标题编号冲突")
	}
	verified := idPattern(id).MatchString(heading) || idPattern(id).MatchString(part(body, `<title\b[^>]*>(.*?)</title>`))
	for _, panel := range regexp.MustCompile(`(?is)<div\b[^>]*class=["'][^"']*\bpanel-block\b[^"']*["'][^>]*>(.*?)</div>`).FindAllStringSubmatch(body, -1) {
		fields := regexp.MustCompile(`(?is)<strong\b[^>]*>(.*?)</strong>(.*)$`).FindStringSubmatch(panel[1])
		if len(fields) < 3 {
			continue
		}
		label := strings.Trim(cleanText(fields[1]), " :：")
		rest := fields[2]
		value := part(rest, `<span\b[^>]*class=["'][^"']*\bvalue\b[^"']*["'][^>]*>(.*?)</span>`)
		if value == "" {
			value = cleanText(rest)
		}
		switch label {
		case "番號", "番号", "品番", "ID", "Code":
			if !idPattern(id).MatchString(value) {
				return Metadata{}, fmt.Errorf("详情页番号冲突")
			}
			verified = true
		case "日期", "發行日期", "发行日期", "発売日", "Released Date", "Date":
			m.Date = releaseDate(value)
		case "演員", "演员", "出演者", "女優", "Actors", "Actor", "Cast":
			actorsIn(&m, rest)
			if len(m.Actors) == 0 && !strings.Contains(rest, "<a") {
				for _, a := range strings.FieldsFunc(value, func(c rune) bool { return strings.ContainsRune(",，、♀♂", c) }) {
					m.addActor(a)
				}
			}
		case "導演", "导演", "監督", "Director", "Directors":
			m.Directors = appendUnique(m.Directors, annotationList(value)...)
		case "Tags", "Tag", "标签", "標籤", "タグ":
			m.Tags = appendUnique(m.Tags, annotationList(value)...)
		case "類別", "类别", "ジャンル", "Genres", "Genre":
			m.Genres = appendUnique(m.Genres, annotationList(value)...)
		case "片商", "メーカー", "Studio", "Maker":
			if validName(value) {
				m.Studio = value
			}
		}
	}
	if !verified {
		return Metadata{}, fmt.Errorf("详情页未显示匹配番号")
	}
	original := part(body, `<(?:strong|span|div)\b[^>]*class=["'][^"']*\b(?:origin-title|original-title)\b[^"']*["'][^>]*>(.*?)</(?:strong|span|div)>`)
	if original == "" {
		if h := regexp.MustCompile(`(?is)<h2\b[^>]*>(.*?)</h2>`).FindStringSubmatch(body); len(h) > 0 {
			original = part(h[1], `<strong\b[^>]*>(.*?)</strong>`)
			if titleText(id, original) == "" {
				original = ""
			}
		}
		if original == "" {
			original = heading
		}
		if !hasKana(original) && !strings.Contains(body, `lang="ja"`) {
			original = ""
		}
	}
	m.Original = titleText(id, original)
	return m, nil
}
func parseBus(id, page, body string) (Metadata, error) {
	m := Metadata{ID: id, Page: page}
	heading := part(body, `<h3\b[^>]*>(.*?)</h3>`)
	title := part(body, `<title\b[^>]*>(.*?)</title>`)
	verified := idPattern(id).MatchString(title) || idPattern(id).MatchString(heading)
	for _, p := range regexp.MustCompile(`(?is)<p\b[^>]*>\s*<span\b[^>]*>(.*?)</span>(.*?)</p>`).FindAllStringSubmatch(body, -1) {
		value := cleanText(p[2])
		switch strings.Trim(cleanText(p[1]), " :：") {
		case "品番", "識別碼", "识别码", "ID", "番号":
			if !idPattern(id).MatchString(value) {
				return Metadata{}, fmt.Errorf("详情页番号冲突")
			}
			verified = true
		case "発売日", "發行日期", "发行日期", "Release Date", "Released Date", "發售日期":
			m.Date = releaseDate(value)
		case "導演", "导演", "監督", "Director":
			m.Directors = appendUnique(m.Directors, annotationList(value)...)
		case "メーカー", "製作商", "制作商", "Studio":
			if validName(value) {
				m.Studio = value
			}
		}
	}
	if !verified {
		return Metadata{}, fmt.Errorf("详情页番号不匹配")
	}
	if heading != "" && anyCodeRE.MatchString(heading) && !idPattern(id).MatchString(heading) {
		return Metadata{}, fmt.Errorf("标题番号冲突")
	}
	if idPattern(id).MatchString(heading) {
		m.Original = titleText(id, heading)
	}
	if m.Original == "" && idPattern(id).MatchString(title) {
		m.Original = titleText(id, title)
	}
	if m.Original == "" {
		for _, a := range anchorRE.FindAllStringSubmatch(body, -1) {
			if strings.Contains(attr(a[1], "class"), "bigImage") {
				m.Original = titleText(id, attr(imageRE.FindString(a[2]), "title"))
				break
			}
		}
	}
	for _, block := range regexp.MustCompile(`(?is)<(?:div|span)\b[^>]*class=["'][^"']*\b(?:star-name|genre)\b[^"']*["'][^>]*>(.*?)</(?:div|span)>`).FindAllStringSubmatch(body, -1) {
		actorsIn(&m, block[1])
		for _, a := range anchorRE.FindAllStringSubmatch(block[1], -1) {
			if strings.Contains(attr(a[1], "href"), "/genre/") {
				m.Genres = appendUnique(m.Genres, cleanText(a[2]))
			}
		}
	}
	if m.Original == "" {
		return m, fmt.Errorf("未提取到原名")
	}
	return m, nil
}
func (l *Library) dbMetadata(id string) (Metadata, error) {
	search, e := l.page(id, productURL(id, "JavDB"))
	if e != nil {
		return Metadata{}, e
	}
	if direct := l.landed[productURL(id, "JavDB")]; direct != "" {
		m, err := parseDB(id, direct, search)
		if err != nil {
			return Metadata{}, err
		}
		if m.Original == "" {
			return m, fmt.Errorf("已跳到详情页，未确认原名")
		}
		return m, nil
	}
	addr, card, e := dbCard(id, search)
	if e != nil {
		return Metadata{}, e
	}
	name := titleText(id, part(card, dbTitleRE))
	date := releaseDate(part(card, `<div\b[^>]*class=["'][^"']*\bmeta\b[^"']*["'][^>]*>(.*?)</div>`))
	m := Metadata{ID: id, Page: addr}
	detail, e := l.page(id, addr)
	if e == nil {
		if dst := l.landed[addr]; dst != "" {
			addr = dst
		}
		m, e = parseDB(id, addr, detail)
		if e != nil {
			return Metadata{}, e
		}
	}
	if m.Original == "" && hasKana(name) && !strings.HasSuffix(name, "...") {
		m.Original = name
	}
	if m.Date == "" {
		m.Date = date
	}
	if m.Original == "" {
		return m, fmt.Errorf("没有可确认的原名")
	}
	return m, nil
}
func (l *Library) metadata(id string) (Metadata, error) {
	l.inMetadata = true
	defer func() { l.inMetadata = false }()
	path := filepath.Join(l.dir, "extra-"+id+".json")
	var best Metadata
	if data, e := readSmall(path, 131072); !l.fresh && e == nil && json.Unmarshal(data, &best) == nil && best.ID == id && validName(best.Original) && catalogPage(id, best.Page) && (best.ExtraPage == "" || catalogPage(id, best.ExtraPage)) {
		if l.offline || incomplete(best) == "" {
			l.hits++
			return best, nil
		}
	} else {
		best = Metadata{}
	}
	var maker Metadata
	var err error
	if l.retryOnly == nil || l.retryOnly[makerSite(id)] {
		maker, err = l.makerMetadata(id)
	} else {
		err = fmt.Errorf("未加入补查")
	}

	if err == nil {
		return maker, nil
	}
	if l.offline {
		return Metadata{}, fmt.Errorf("离线，未命中文字缓存")
	}
	failures := []string{"厂牌 " + err.Error()}
	quality := func(m Metadata) int {
		if m.Original == "" {
			return 0
		}
		n := 1
		if m.Date != "" {
			n += 2
		}
		if len(m.Actors) > 0 {
			n += 3
		}
		return n
	}
	sources := []string{"JavDB", "JavBus"}
	if standardCode.MatchString(id) {
		sources = []string{"R18.dev", "JavDB", "JavLibrary", "JavBus"}
	}
	sources = append(sources, extraSources(id)...)
	var supplements []Metadata
	for _, source := range sources {
		if l.retryOnly != nil && !l.retryOnly[catalogHost(source)] {
			continue
		}
		var m Metadata
		var e error
		switch source {
		case "NJAV", "JavLand", "JavDatabase", "JavTrailers", "MGStage":
			m, _, e = l.extraRecord(id, source)
			if e == nil && m.Original == "" {
				e = fmt.Errorf("番号匹配，缺可确认的日文原名")
			}
		case "R18.dev":
			m, e = l.r18Metadata(id)
		case "JavLibrary":
			m, e = l.libraryMetadata(id)
		case "JavDB":
			m, e = l.dbMetadata(id)
		default:
			addr := productURL(id, source)
			var body string
			body, e = l.page(id, addr)
			if e == nil {
				m, e = parseBus(id, addr, body)
			}
		}
		if e != nil {
			if m.ID == id && m.Original == "" && catalogPage(id, m.Page) && partialScore(m) > 0 {
				supplements = append(supplements, m)
			}
			l.logStep(source, "文字未取得 · "+e.Error())
			failures = append(failures, source+" "+e.Error())
			continue
		}
		l.logStep(source, "番号与原名已核实")
		if best.Original != "" && strings.Join(strings.Fields(best.Original), "") == strings.Join(strings.Fields(m.Original), "") && (best.Date == "" || m.Date == "" || strings.HasPrefix(best.Date, m.Date) || strings.HasPrefix(m.Date, best.Date)) {
			changed := best.addLocalization(m)
			if len(m.Date) > len(best.Date) {
				changed = true
				best.Date = m.Date
			}
			if len(best.Actors) == 0 && len(m.Actors) > 0 {
				changed = true
				best.Actors = m.Actors
			}
			if best.Studio == "" && m.Studio != "" {
				changed = true
				best.Studio = m.Studio
			}
			if changed && best.Page != m.Page {
				best.ExtraPage = m.Page
			}
		} else if quality(m) > quality(best) {
			best = m
		}
		if incomplete(best) == "" {
			break
		}
	}
	if best.Original != "" && incomplete(best) != "" && best.ExtraPage == "" {
		// Use only one corroborating page so the report can attribute every field.
		var selected Metadata
		for _, m := range supplements {
			if m.ID != id || best.Date != "" && m.Date != "" && !strings.HasPrefix(m.Date, best.Date) && !strings.HasPrefix(best.Date, m.Date) {
				continue
			}
			candidate := best
			if len(candidate.Actors) == 0 {
				candidate.Actors = m.Actors
			}
			if candidate.Date == "" {
				candidate.Date = m.Date
			}
			if candidate.Studio == "" {
				candidate.Studio = m.Studio
			}
			candidate.ExtraPage = m.Page
			if quality(candidate) > quality(best) && quality(candidate) > quality(selected) {
				selected = candidate
			}
		}
		if selected.ExtraPage != "" {
			best = selected
			l.logStep(siteName(best.ExtraPage), "同番号补齐缺少的演员或日期")
		}
	}
	if best.Original == "" {
		// Keep one verified source. Do not combine unrelated untitled records.
		var partial Metadata
		for _, v := range supplements {
			if partialScore(v) > partialScore(partial) {
				partial = v
			}
		}
		return partial, fmt.Errorf("%s", strings.Join(failures, " · "))
	}
	if !l.offline {
		data, _ := json.Marshal(best)
		_ = saveCache(path, data)
	}
	return best, nil
}

// When the cover-only task already fetched a page, retain just its usable fields.
// No extra requests, no translation and no writes to the movie directory.
func (l *Library) rememberText(id, source, page, body string) {
	path := filepath.Join(l.dir, "extra-"+id+".json")
	var m Metadata
	if source == "JavDB" && l.landed[page] != "" {
		var e error
		m, e = parseDB(id, l.landed[page], body)
		if e != nil || !validName(m.Original) {
			return
		}
	} else if source == "JavBus" {
		var e error
		m, e = parseBus(id, page, body)
		if e != nil {
			return
		}
	} else {
		addr, card, e := dbCard(id, body)
		if e != nil {
			return
		}
		name := titleText(id, part(card, dbTitleRE))
		if !hasKana(name) {
			return
		}
		date := releaseDate(part(card, `<div\b[^>]*class=["'][^"']*\bmeta\b[^"']*["'][^>]*>(.*?)</div>`))
		m = Metadata{ID: id, Page: addr, Original: name, Date: date}
	}
	var prev Metadata
	if d, err := readSmall(path, 131072); err == nil && json.Unmarshal(d, &prev) == nil && prev.ID == id && validName(prev.Original) {
		if incomplete(prev) == "" || len(prev.Actors) > 0 || source == "JavDB" {
			return
		}
	}
	data, _ := json.Marshal(m)
	_ = saveCache(path, data)
}

func (l *Library) itemMetadata(x *Item) (Metadata, error) {
	key := x.siblingKey
	if key == "" {
		return l.metadata(x.ID)
	}
	if old, ok := l.siblingText[key]; ok && old.ID == x.ID {
		l.hits++
		x.note("复用同组分段资料")
		return old, nil
	}
	m, err := l.metadata(x.ID)
	if err == nil && m.ID == x.ID {
		if l.siblingText == nil {
			l.siblingText = map[string]Metadata{}
		}
		l.siblingText[key] = m
	}
	return m, err
}
