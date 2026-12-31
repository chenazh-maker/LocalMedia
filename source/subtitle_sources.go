package main

import (
	"encoding/json"
	"fmt"
	"html"
	"net/url"
	"path"
	"regexp"
	"sort"
	"strings"
	"time"
)

var subDemo = regexp.MustCompile(`(?i)preview|demo|sample|trailer|预告|預告|试看|試看`)
var subHref = regexp.MustCompile(`(?i)\bhref\s*=\s*["']([^"'<>]+)["']`)
var subSimpleLink = regexp.MustCompile(`(?i)[-._](zh-CN|zh-Hans|chs)\.srt$`)
var subCN = regexp.MustCompile(`(?i)[-._](zh-CN|zh-TW|zh-Hans|zh-Hant|zh|chs|cht|zho|chi)\.srt$`)
var subHans = regexp.MustCompile(`(?i)zh[-.]cn|zh\.|[-.]C\.html|chs|zh-hans|简体|简中`)

type subProvider struct {
	name, paused string
	next         time.Time
	failures     int
	fetch        func(string) ([]byte, error)
}

func (p *subProvider) get(raw string) ([]byte, error) {
	if p.paused != "" {
		return nil, fmt.Errorf("%s", p.paused)
	}
	for hop := 0; hop < 4; hop++ {
		u, e := url.Parse(raw)
		if e != nil || u.Scheme != "https" || u.User != nil || len(raw) > 4096 || strings.ContainsAny(u.Path, "\\\x00\r\n") ||
			!(p.name == "迅雷" && (u.Host == "api-shoulei-ssl.xunlei.com" || u.Host == "subtitle.v.geilijiasu.com") || p.name == "SubtitleCat" && (u.Host == "www.subtitlecat.com" || u.Host == "subtitlecat.com")) {
			return nil, fmt.Errorf("非指定站点的链接，已跳过")
		}
		if p.fetch != nil {
			return p.fetch(u.String())
		}
		if d := time.Until(p.next); d > 0 {
			time.Sleep(d)
		}
		p.next = time.Now().Add(800 * time.Millisecond)
		var loc string
		status, b, e := getHTTPS(u.String(), subCap, &loc)
		if e != nil || status >= 500 {
			p.failures++
			if p.failures >= 3 {
				p.paused = "连接连续失败，本轮暂停"
			}
			if e != nil {
				return nil, fmt.Errorf("连接失败 %w", e)
			}
		} else {
			p.failures = 0
		}
		if status == 200 {
			return b, nil
		}
		if isRedirect(status) && loc != "" {
			next, err := u.Parse(loc)
			if err != nil {
				return nil, err
			}
			raw = next.String()
			continue
		}
		if status == 429 || status == 403 || status == 401 {
			p.paused = fmt.Sprintf("HTTP %d 访问受限，本轮暂停", status)
			return nil, fmt.Errorf("%s", p.paused)
		}
		return nil, fmt.Errorf("HTTP %d", status)
	}
	return nil, fmt.Errorf("重定向过多")
}

type subLink struct {
	raw, name string
	score     int
	ms        int64
}

func subSort(a []subLink) {
	sort.SliceStable(a, func(i, j int) bool { return a[i].score > a[j].score })
}
func subPages(base string, b []byte, match func(string) bool, detail bool) []subLink {
	root, _ := url.Parse(base)
	var list []subLink
	seen := map[string]bool{}
	for _, a := range subHref.FindAllSubmatch(b, 12000) {
		u, e := root.Parse(html.UnescapeString(string(a[1])))
		if e != nil || !strings.HasPrefix(u.Path, "/subs/") {
			continue
		}
		name := path.Base(u.Path)
		if seen[u.String()] || !match(name) {
			continue
		}
		target := subCN
		if subLanguage() == "en" {
			target = englishSRT
		}
		if detail && !target.MatchString(name) || !detail && !strings.HasSuffix(strings.ToLower(name), ".html") {
			continue
		}
		seen[u.String()] = true
		rank := 0
		if subLanguage() == "en" && englishTag.MatchString(name) || subLanguage() == "zh" && ((detail && subSimpleLink.MatchString(name)) || (!detail && subHans.MatchString(name))) {
			rank = 1
		}
		list = append(list, subLink{raw: u.String(), name: name, score: rank})
	}
	subSort(list)
	return list
}
func (p *subProvider) searchMany(id string, targets ...*subRow) ([]*subOption, error) {
	if !supported.MatchString(id) {
		return nil, fmt.Errorf("番号格式不支持")
	}
	match := subMatcher(id)
	cat := p.name == "SubtitleCat"
	query := "https://api-shoulei-ssl.xunlei.com/oracle/subtitle?gcid=&cid=&name=" + url.QueryEscape(id)
	if cat {
		query = "https://www.subtitlecat.com/index.php?search=" + url.QueryEscape(id)
	}
	b, e := p.get(query)
	if e != nil {
		return nil, e
	}
	var pages []subLink
	if cat {
		pages = subPages(query, b, match, false)
		if len(pages) == 0 && regexp.MustCompile(`(?i)captcha|just a moment|access denied`).Match(b) {
			p.paused = "网站验证，本轮暂停"
			return nil, fmt.Errorf("%s", p.paused)
		}
	} else {
		var x struct {
			Data []struct {
				Name, URL, Ext string
				Languages      []string
				Duration       float64
			}
		}
		if json.Unmarshal(b, &x) != nil || x.Data == nil {
			return nil, fmt.Errorf("检索响应异常")
		}
		for _, v := range x.Data {
			if !match(v.Name) || !strings.EqualFold(v.Ext, "srt") || !strings.HasPrefix(v.URL, "https://subtitle.v.geilijiasu.com/") {
				continue
			}
			score := 0
			lang := strings.Join(v.Languages, " ")
			if subLanguage() == "en" {
				if englishTag.MatchString(lang + " " + v.Name) {
					score = 6
				} else if subLabel.MatchString(lang+" "+v.Name) || foreignTag.MatchString(lang) {
					continue
				}
			} else if englishTag.MatchString(lang+" "+v.Name) && !subLabel.MatchString(lang+" "+v.Name) {
				continue
			} else if subHans.MatchString(lang + " " + v.Name) {
				score = 4
			} else if strings.Contains(lang, "繁体") {
				score = 2
			}
			if v.Duration > 0 {
				score++
			}
			pages = append(pages, subLink{raw: v.URL, name: v.Name, score: score, ms: int64(v.Duration)})
		}
		subSort(pages)
	}
	// Interleave parts. A site may list several releases of part 1 before
	// the first candidate for part 2. Stop once every requested timeline
	// has two distinct usable subtitle versions.
	if len(targets) == 0 {
		targets = []*subRow{{}}
	}
	maxFiles := min(16, max(6, 3*len(targets)))
	maxPages := min(12, max(4, 2*len(targets)))
	var out []*subOption
	seen, unique := map[string]bool{}, map[string]bool{}
	var last error
	for visit := 0; len(pages) > 0 && len(seen) < maxFiles && (!cat || visit < maxPages); visit++ {
		k := nextSubPage(pages, targets, out, cat)
		if k < 0 || p.paused != "" {
			break
		}
		pg := pages[k]
		pages = append(pages[:k], pages[k+1:]...)
		links := []subLink{pg}
		if cat {
			body, err := p.get(pg.raw)
			if err != nil {
				last = err
				continue
			}
			links = subPages(pg.raw, body, match, true)
		}
		versions := map[string]bool{}
		for _, a := range links {
			if len(seen) >= maxFiles || p.paused != "" {
				break
			}
			if seen[a.raw] || nextSubPage([]subLink{a}, targets, out, false) < 0 {
				continue
			}
			key := strings.ToLower(englishSRT.ReplaceAllString(subCN.ReplaceAllString(a.name, ""), ""))
			if cat && versions[key] {
				continue
			}
			seen[a.raw] = true
			body, err := p.get(a.raw)
			if err != nil {
				last = err
				continue
			}
			opt, err := subRead(body, p.name, a.name, false)
			if err != nil {
				last = err
				continue
			}
			versions[key] = true
			h := fmt.Sprintf("%d/%s", subSegment(opt.Name, 3), opt.Hash)
			if !unique[h] {
				unique[h] = true
				out = append(out, opt)
			}
		}
	}
	if len(out) > 0 && p.paused == "" {
		return out, nil
	}
	return out, last
}

// Count usable alternatives for a specific video, never for a whole number.
func subNeed(r *subRow, opts []*subOption) int {
	need := 2
	for _, o := range opts {
		if r.Part != subSegment(o.Name, r.Parts) {
			continue
		}
		if r.risk(o) != "" {
			continue
		}
		need--
	}
	return max(0, need)
}

func nextSubPage(pages []subLink, targets []*subRow, opts []*subOption, detail bool) int {
	best, idx := -1, -1
	for _, r := range targets {
		need := subNeed(r, opts)
		if need == 0 {
			continue
		}
		for k, p := range pages {
			part := subSegment(p.name, r.Parts)
			score := need*100 + p.score
			if part != r.Part {
				// A detail page without a part marker can expose part links.
				if !(detail && part == 0 || r.Video == "" && r.Part == 0) {
					continue
				}
				score = p.score
			} else if p.ms >= 600000 {
				score += 2
			}
			if score > best {
				idx, best = k, score
			}
		}
	}
	return idx
}

// Single-candidate API retained for the original source parser tests.
func (p *subProvider) search(id string) (*subOption, error) {
	options, e := p.searchMany(id)
	if len(options) > 0 {
		return options[0], nil
	}
	return nil, e
}

type subResult struct {
	o      *subOption
	info   string
	failed bool
}

func subSearch(providers []*subProvider, id string, pr liveProgress, targets ...*subRow) []subResult {
	type item struct {
		i int
		r []subResult
	}
	done := make(chan item, len(providers))
	for i, p := range providers {
		go func() {
			opts, e := p.searchMany(id, targets...)
			var got []subResult
			for _, o := range opts {
				info := fmt.Sprintf("%s 下载候选 · %d 条 · %s · %s", p.name, o.Count, o.Span, o.Format)
				got = append(got, subResult{o, info, false})
			}
			if e != nil {
				got = append(got, subResult{nil, p.name + " " + e.Error(), true})
			} else if len(got) == 0 {
				got = append(got, subResult{nil, p.name + subtitleLabel(" 未找到对应影片或分段的中文字幕"), false})
			}
			done <- item{i, got}
		}()
	}
	ordered := make([][]subResult, len(providers))
	for range providers {
		z := <-done
		ordered[z.i] = z.r
		for _, it := range z.r {
			pr.show("字幕", it.info)
		}
	}
	var out []subResult
	for _, l := range ordered {
		out = append(out, l...)
	}
	return out
}
