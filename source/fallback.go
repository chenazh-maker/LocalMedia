package main

import (
	"encoding/json"
	"fmt"
	"html"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
)

var (
	anchorRE = regexp.MustCompile(`(?is)<a\b([^>]*)>(.*?)</a\s*>`)
	imageRE  = regexp.MustCompile(`(?is)<img\b[^>]*>`)
	attrRE   = regexp.MustCompile(`(?is)(?:^|\s)([a-z0-9_-]+)\s*=\s*(?:"([^"]*)"|'([^']*)')`)
	detailRE = regexp.MustCompile(`^/v/[A-Za-z0-9]+(?:\?.*)?$`)
)

func attr(s, key string) string {
	for _, pair := range attrRE.FindAllStringSubmatch(s, -1) {
		if strings.EqualFold(pair[1], key) {
			return strings.TrimSpace(html.UnescapeString(pair[2] + pair[3]))
		}
	}
	return ""
}
func imageURL(base, raw string) (string, error) {
	bad := fmt.Errorf("图片地址不可用")
	if raw == "" || strings.ContainsAny(raw, "\x00\r\n\\") {
		return "", bad
	}
	b, _ := url.Parse(base)
	u, e := b.Parse(raw)
	if e != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" || u.Fragment != "" || len(u.String()) > 2048 {
		return "", bad
	}
	host := strings.ToLower(u.Hostname())
	allowed := []string{"javdb.com", "jdbstatic.com", "jdbimgs.com"}
	if b.Hostname() == "www.javbus.com" {
		allowed = []string{"javbus.com"}
	}
	for _, domain := range allowed {
		if host == domain || strings.HasSuffix(host, "."+domain) {
			return u.String(), nil
		}
	}
	return "", bad
}
func firstImage(body string) string {
	tag := imageRE.FindString(body)
	for _, name := range []string{"data-original", "data-src", "src"} {
		if v := attr(tag, name); v != "" {
			return v
		}
	}
	return ""
}
func idPattern(id string) *regexp.Regexp {
	ids := []string{id}
	if strings.HasPrefix(id, "FC2-PPV-") {
		ids = append(ids, strings.Replace(id, "-PPV-", "-", 1))
	}
	if strings.HasPrefix(id, "TOKYOHOT-") {
		ids = append(ids, strings.TrimPrefix(id, "TOKYOHOT-"))
	}
	var patterns []string
	for _, v := range ids {
		patterns = append(patterns, strings.ReplaceAll(regexp.QuoteMeta(v), "-", `[-_ ]*`))
	}
	return regexp.MustCompile(`(?i)^\s*(?:` + strings.Join(patterns, "|") + `)(?:$|[^a-z0-9_-])`)
}
func productURL(id, source string) string {
	if source == "JavDB" {
		return "https://javdb.com/search?q=" + url.QueryEscape(id) + "&f=all"
	}
	return "https://www.javbus.com/ja/" + id
}
func cardImage(source, id, page, body string) (string, error) {
	if source == "JavDB" {
		_, card, err := dbCard(id, body)
		if err != nil {
			return "", err
		}
		return imageURL(page, firstImage(card))
	}
	prefix := idPattern(id)
	result := ""
	if source == "JavBus" {
		title := part(body, `<title[^>]*>(.*?)</title>`)
		if !prefix.MatchString(title) {
			return "", fmt.Errorf("详情页番号不匹配")
		}
	}
	for _, link := range anchorRE.FindAllStringSubmatch(body, -1) {
		raw := ""
		if !strings.Contains(" "+attr(link[1], "class")+" ", " bigImage ") {
			continue
		}
		raw = attr(link[1], "href")
		if raw == "" {
			raw = firstImage(link[2])
		}
		u, e := imageURL(page, raw)
		if e != nil {
			continue
		}
		if result != "" && result != u {
			return "", fmt.Errorf("同番号出现多个不同结果")
		}
		result = u
	}
	if result == "" {
		return "", fmt.Errorf("未找到匹配图片")
	}
	return result, nil
}
func (l *Library) externalCover(id, source string) (Cover, error) {
	page := productURL(id, source)
	p := filepath.Join(l.dir, source+"-"+id+".jpg")
	var cached Cover
	if b, e := readSmall(p+".json", 4096); !l.fresh && e == nil && json.Unmarshal(b, &cached) == nil && cached.Source == source && cached.CID == id {
		if u, e := imageURL(page, cached.URL); e == nil && u == cached.URL {
			if data, e := readSmall(p, 10<<20); e == nil && digest(data) == cached.SHA && decode(&cached, data) == nil {
				cached.path = p
				l.hits++
				return cached, nil
			}
		}
	}
	data, e := l.page(id, page)
	if e != nil {
		return Cover{}, e
	}
	if l.mode == "4" {
		l.rememberText(id, source, page, data)
	}
	var u string
	if source == "JavDB" && l.landed[page] != "" {
		target := l.landed[page]
		if _, err := parseDB(id, target, data); err != nil {
			return Cover{}, err
		}
		for _, tag := range imageRE.FindAllString(data, -1) {
			if strings.Contains(" "+attr(tag, "class")+" ", " video-cover ") {
				u, e = imageURL(target, firstImage(tag))
				break
			}
		}
		if u == "" {
			return Cover{}, fmt.Errorf("已跳到详情页，未找到匹配封面")
		}
	} else {
		u, e = cardImage(source, id, page, data)
	}
	if e != nil {
		return Cover{}, e
	}
	return l.downloadCover(p, id, u, source)
}

// One path for new covers, retries, and refreshes. Never stop on a thumbnail.
func (l *Library) findCovers(x *Item) {
	l.live.show("搜索封面")
	defer l.coverCandidates(x, len(x.Note))
	// Never share material derived from another directory's existing jacket.
	if key := x.siblingKey; key != "" && !x.RefreshArt {
		if pics := l.siblingArt[key]; len(pics) > 0 {
			x.candidates = append([]Cover(nil), pics...)
			x.A, x.B = bestPair(x.candidates)
			x.SmallSource = x.A.Source == "DMM 小图" || x.B.Source == "DMM 小图"
			x.note("复用同组分段候选图")
			l.hits++
			return
		}
		defer func() {
			if len(x.candidates) > 0 {
				if l.siblingArt == nil {
					l.siblingArt = map[string][]Cover{}
				}
				l.siblingArt[key] = append([]Cover(nil), x.candidates...)
			}
		}()
	}
	var found []Cover
	collect := func(c Cover, label string, e error) bool {
		if e != nil {
			x.note(label + " " + e.Error())
			return false
		}
		if c.SHA != "" {
			found = append(found, c)
		}
		return portraitHD(c)
	}
	id := x.ID
	standard := standardCode.MatchString(id)
	a, b := channels(id)
	pair := func(small, wide bool) bool {
		label := "DMM 竖图 "
		if wide {
			label = "DMM 横图 "
		} else if small {
			label = "DMM 小图 "
		}
		ca, ea := l.cover("mono/movie", a, small, wide)
		cb, eb := l.cover("digital/video", b, small, wide)
		ha := collect(ca, label+"A", ea)
		hb := collect(cb, label+"B", eb)
		return ha || hb
	}
	ready := false
	if standard {
		ready = pair(false, false)
	}
	if !ready && standard {
		ready = pair(true, false)
	}
	if !ready {
		c, e := l.externalCover(id, "JavDB")
		ready = collect(c, "JavDB", e)
	}
	if !ready && standard {
		ready = pair(false, true)
		if !ready {
			ready = pair(true, true)
		}
	}
	if !ready {
		c, e := l.externalCover(id, "JavBus")
		ready = collect(c, "JavBus", e)
	}
	l.catalogCovers(x, found, standard && !ready)
}
