package main

import (
	"encoding/json"
	"fmt"
	"net/url"
	"path/filepath"
	"sort"
	"strings"
)

func portraitHD(c Cover) bool { return c.SHA != "" && !c.wide() && c.hd() }

func catalogURL(source, raw string) (string, error) {
	bad := fmt.Errorf("无可用封面地址")
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > 2048 || strings.ContainsAny(raw, "\r\n\\\x00") {
		return "", bad
	}
	origin := libBase
	if source == "R18.dev" {
		origin = "https://r18.dev/"
	}
	if extraHosts[source] != "" {
		origin = extraAddress(source, "")
	}
	base, _ := url.Parse(origin)
	u, err := base.Parse(raw)
	if err != nil || u.User != nil || u.Port() != "" || u.Fragment != "" || u.Opaque != "" || u.Scheme != "https" && u.Scheme != "http" || u.Path == "" || strings.ContainsAny(u.Path, "\r\n\\\x00") {
		return "", bad
	}
	host := strings.ToLower(u.Host)
	if host != "pics.dmm.co.jp" && host != "pics.dmm.com" && host != "awsimgsrc.dmm.co.jp" && host != "awsimgsrc.dmm.com" && host != "img.r18.com" && host != "pics.r18.com" {
		dom := "javlibrary.com"
		if source == "R18.dev" {
			dom = "r18.dev"
		}
		if h := extraHosts[source]; h != "" {
			dom = h
		}
		if host != dom && !strings.HasSuffix(host, "."+dom) && !(source == "NJAV" && host == "static.javcdn.vip") {
			return "", bad
		}
	}
	u.Scheme = "https"
	return u.String(), nil
}
func (l *Library) catalogCovers(x *Item, found []Cover, expand bool) {
	id := x.ID
	var pics []Cover
	seen := map[string]bool{}
	add := func(c Cover) {
		if c.SHA == "" || seen[c.URL] {
			return
		}
		seen[c.URL] = true
		pics = append(pics, c)
	}
	for _, c := range found {
		add(c)
	}
	if expand {
		load := func(source, suffix, raw string) {
			path := filepath.Join(l.dir, source+"-"+suffix+"-"+id+".jpg")
			if l.offline {
				var c Cover
				data, err := readSmall(path+".json", 4096)
				if err != nil || json.Unmarshal(data, &c) != nil || c.Source != source || c.CID != id {
					return
				}
				raw = c.URL
			}
			if raw == "" {
				return
			}
			u, err := catalogURL(source, raw)
			if err != nil {
				x.note(source + " " + err.Error())
				return
			}
			if seen[u] {
				return
			}
			c, e := l.downloadCover(path, id, u, source)
			if e != nil {
				x.note(source + " " + e.Error())
				return
			}
			add(c)
			if !l.offline {
				l.logStep(source, "命中封面 "+resolution(&c))
			}
		}
		if l.offline {
			for _, suffix := range []string{"front", "full", "thumb"} {
				load("R18.dev", suffix, "")
			}
			load("JavLibrary", "jacket", "")
		} else {
			if rec, _, e := l.r18Record(id, true); e == nil {
				load("R18.dev", "front", rec.Front)
				load("R18.dev", "full", rec.Full)
				load("R18.dev", "thumb", rec.Thumb)
				if rec.Front == "" && rec.Full == "" && rec.Thumb == "" {
					x.note("R18.dev 未提供封面")
				}
			} else {
				x.note("R18.dev " + e.Error())
			}
			if _, body, e := l.libraryDetail(id); e == nil {
				raw := ""
				for _, tag := range imageRE.FindAllString(body, -1) {
					if strings.EqualFold(attr(tag, "id"), "video_jacket_img") {
						raw = firstImage(tag)
						break
					}
				}
				if raw == "" {
					x.note("JavLibrary 未提供封面")
				} else {
					load("JavLibrary", "jacket", raw)
				}
			} else {
				x.note("JavLibrary " + e.Error())
			}
		}
		for _, source := range extraSources(id) {
			if l.offline {
				load(source, "jacket", "")
				if source == "NJAV" {
					load(source, "thumb", "")
				}
				continue
			}
			ready := false
			for _, c := range pics {
				if portraitHD(c) {
					ready = true
					break
				}
			}
			if ready {
				break
			}
			_, raw, e := l.extraRecord(id, source)
			if e != nil {
				x.note(source + " " + e.Error())
				l.logStep(source, "封面未取得 · "+e.Error())
				continue
			}
			if raw == "" {
				x.note(source + " 未提供可识别封面")
				continue
			}
			before := len(pics)
			load(source, "jacket", raw)
			if source == "NJAV" && raw != njCover(id) && (before == len(pics) || !pics[len(pics)-1].clearSize()) {
				load(source, "thumb", njCover(id))
			}
		}
	}
	pics = l.panels(x, pics)
	if len(pics) == 0 {
		return
	}
	if len(pics) > 2 {
		qs := map[string]quality{}
		for _, p := range pics {
			if _, ok := qs[p.SHA]; !ok {
				qs[p.SHA], _ = measure(p)
			}
		}
		sort.SliceStable(pics, func(i, j int) bool {
			a, b := pics[i], pics[j]
			pick, _, _ := recommend(b, a, qs[b.SHA], qs[a.SHA])
			return pick == "B"
		})
	}
	x.candidates = pics
	x.A, x.B = bestPair(pics)
	x.SmallSource = x.A.Source == "DMM 小图" || x.B.Source == "DMM 小图"
	x.note(fmt.Sprintf("共 %d 个候选，A %s", len(pics), x.A.Source))
	if x.B.SHA != "" {
		x.note("B " + x.B.Source)
	}
}

// Different URLs can serve identical bytes. Keep a distinct runner-up
// when one is available, and retain the old identical-pair display otherwise.
func bestPair(pics []Cover) (Cover, Cover) {
	if len(pics) == 0 {
		return Cover{}, Cover{}
	}
	for _, c := range pics[1:] {
		if c.SHA != pics[0].SHA {
			return pics[0], c
		}
	}
	if len(pics) > 1 {
		return pics[0], pics[1]
	}
	return pics[0], Cover{}
}
