package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image/jpeg"
	"net/url"
	"regexp"
	"strings"

	"golang.org/x/image/webp"
)

var njScripts = regexp.MustCompile(`(?is)<script\b([^>]*)>(.*?)</script\s*>`)
var njLabels = regexp.MustCompile(`(?is)<span\b[^>]*>\s*([^<>]{1,45}?)\s*</span>\s*<span\b[^>]*>(.*?)</span>`)
var njSiteTail = regexp.MustCompile(`(?i)\s*[-–—|]\s*njav\b.*$`)

func njCover(id string) string {
	return "https://static.javcdn.vip/images/" + strings.ToLower(id) + "/thumb_h.webp"
}
func njValues(v any) []string {
	switch x := v.(type) {
	case string:
		return []string{x}
	case []any:
		var vs []string
		for _, val := range x {
			vs = append(vs, njValues(val)...)
		}
		return vs
	case map[string]any:
		for _, k := range []string{"name", "url", "contentUrl"} {
			if t, ok := x[k].(string); ok {
				return []string{t}
			}
		}
	}
	return nil
}

func parseNJAV(id, page, body string) (Metadata, string, error) {
	m := Metadata{ID: id, Page: page}
	title := part(body, `<title\b[^>]*>(.*?)</title>`)
	heading := part(body, `<h1\b[^>]*>(.*?)</h1>`)
	bad := fmt.Errorf("NJAV 详情页番号缺失或冲突")
	if !standardCode.MatchString(id) || page != extraAddress("NJAV", id) {
		return Metadata{}, "", bad
	}
	code := idPattern(id)
	matches := func(text string) bool {
		if code.MatchString(text) {
			return true
		}
		for _, v := range extraTitleCode.FindAllStringSubmatch(text, 1) {
			if exactCode(id, v[1]) {
				return true
			}
		}
		return false
	}
	conflicts := func(s string) bool {
		v := extraTitleCode.FindStringSubmatch(s)
		return len(v) > 0 && !exactCode(id, v[1])
	}
	if (!matches(title) && !matches(heading)) || conflicts(title) || conflicts(heading) {
		return Metadata{}, "", bad
	}
	setName := func(s string, explicit bool) {
		s = njSiteTail.ReplaceAllString(cleanText(s), "")
		if conflicts(s) {
			return
		}
		_, s = splitNumber(id, s)
		if m.Original == "" && validName(s) && (hasKana(s) || explicit) && !strings.HasSuffix(s, "...") && !strings.HasSuffix(s, "…") {
			m.Original = s
		}
	}
	var imgs []string
	for _, row := range njLabels.FindAllStringSubmatch(body, -1) {
		label := strings.ToLower(strings.Trim(cleanText(row[1]), " :："))
		v := cleanText(row[2])
		if !validName(v) {
			continue
		}
		switch label {
		case "番号", "品番", "識別碼", "识别码", "dvd id":
			if !exactCode(id, v) {
				return Metadata{}, "", bad
			}
		case "原名", "原題", "日文原名", "日文标题", "日文標題", "japanese title":
			setName(v, true)
		case "片商", "製作商", "制作商", "メーカー", "studio", "maker":
			if len(v) <= 240 {
				m.Studio = v
			}
		case "發售日", "发售日", "发行日期", "發行日期", "發行日", "发行日", "発売日", "release date":
			m.Date = releaseDate(v)
		case "主演", "演員", "演员", "女優", "女优", "出演者", "cast", "actresses":
			extraCast(&m, row[2])
		}
	}
	for _, script := range njScripts.FindAllStringSubmatch(body, 24) {
		if !strings.EqualFold(attr(script[1], "type"), "application/ld+json") {
			continue
		}
		var root any
		if json.Unmarshal([]byte(script[2]), &root) != nil {
			continue
		}
		nodes := []any{root}
		if list, ok := root.([]any); ok {
			nodes = list
		}
		if obj, ok := root.(map[string]any); ok {
			if list, ok := obj["@graph"].([]any); ok {
				nodes = list
			}
		}
		for _, node := range nodes {
			obj, ok := node.(map[string]any)
			if !ok {
				continue
			}
			typ, _ := obj["@type"].(string)
			if typ != "" && !strings.EqualFold(typ, "Movie") && !strings.EqualFold(typ, "VideoObject") {
				continue
			}
			name, _ := obj["name"].(string)
			if name == "" || conflicts(name) || len(nodes) > 1 && !matches(name) {
				continue
			}
			for _, v := range njValues(obj["alternateName"]) {
				setName(v, false)
			}
			setName(name, false)
			for _, v := range njValues(obj["actor"]) {
				m.addActor(cleanText(v))
			}
			if m.Studio == "" {
				for _, v := range njValues(obj["productionCompany"]) {
					if validName(v) && len(v) <= 240 {
						m.Studio = v
						break
					}
				}
			}
			// The date a user uploaded a file does not establish the release date.
			for _, key := range []string{"releaseDate", "datePublished"} {
				if v, ok := obj[key].(string); ok && m.Date == "" {
					m.Date = releaseDate(v)
				}
			}
			imgs = append(imgs, njValues(obj["thumbnailUrl"])...)
			imgs = append(imgs, njValues(obj["image"])...)
			break
		}
	}
	setName(heading, false)
	setName(title, false)
	for _, tag := range extraMeta.FindAllString(body, -1) {
		if strings.EqualFold(attr(tag, "property"), "og:image") {
			imgs = append(imgs, attr(tag, "content"))
		}
	}
	for _, raw := range imgs {
		address, e := catalogURL("NJAV", raw)
		if e != nil {
			continue
		}
		u, _ := url.Parse(address)
		path := strings.ToLower(u.Path)
		if strings.Contains(path, "/images/") && !strings.Contains(path, "/images/"+strings.ToLower(id)+"/") {
			continue
		}
		if strings.Contains(path, "/logo") || strings.Contains(path, "default.") || strings.Contains(path, "placeholder") || strings.Contains(path, "/avatar") {
			continue
		}
		return m, address, nil
	}
	return m, njCover(id), nil
}

// Decode only bounded, static images. The library and Jellyfin always receive JPEG.
func coverJPEG(d []byte) ([]byte, error) {
	if len(d) < 12 || string(d[:4]) != "RIFF" || string(d[8:12]) != "WEBP" {
		return d, nil
	}
	cfg, e := webp.DecodeConfig(bytes.NewReader(d))
	if e != nil || cfg.Width > 4800 || cfg.Height > 6000 || min(cfg.Width, cfg.Height) < 64 || cfg.Width*cfg.Height > 20000000 {
		return nil, fmt.Errorf("WebP 尺寸或格式不适用")
	}
	im, e := webp.Decode(bytes.NewReader(d))
	if e != nil {
		return nil, fmt.Errorf("WebP 解码失败")
	}
	var dst bytes.Buffer
	if jpeg.Encode(&dst, im, &jpeg.Options{Quality: 95}) != nil || dst.Len() > 10<<20 {
		return nil, fmt.Errorf("封面转 JPEG 失败或过大")
	}
	return dst.Bytes(), nil
}
