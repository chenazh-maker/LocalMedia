package main

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"strings"
)

// Preserve unrelated fields byte for byte, including local Jellyfin metadata.
func updateXML(raw []byte, m Metadata, retitle bool, zh string) ([]byte, string, error) {
	var old Movie
	bad := fmt.Errorf("原 NFO 结构不明确，不覆盖")
	if xml.Unmarshal(raw, &old) != nil || m.Original == "" {
		return nil, "", bad
	}
	fields, closeAt, e := nfoSpans(raw)
	if e != nil {
		return nil, "", bad
	}
	counts := map[string]int{}
	for _, f := range fields {
		counts[f.key]++
	}
	localized := localizedInfo(m)
	values := map[string]string{"originaltitle": m.Original, "studio": localized.Studio}
	if old.Original != "" {
		delete(values, "originaltitle")
	}
	// Keep every existing plot, including descriptions edited by the user.
	if counts["plot"] == 0 && m.Plot != "" {
		values["plot"] = m.Plot
	}
	if retitle || strings.TrimSpace(old.Title) == "" {
		name := zh
		if name == "" {
			name = m.Original
		}
		_, name = splitNumber(m.ID, name)
		if name != "" {
			values["title"] = m.ID + " " + name
		}
	}
	date := releaseDate(m.Date)
	if len(date) >= 4 && (len(date) == 10 || old.Premiered == "" || strings.HasPrefix(old.Premiered, date)) {
		values["year"] = date[:4]
		if len(date) == 10 {
			values["premiered"] = date
		}
	}
	existing := map[string]string{"title": old.Title, "originaltitle": old.Original, "studio": old.Studio, "year": old.Year, "premiered": old.Premiered}
	replace := map[string]string{}
	var appendFields bytes.Buffer
	var changes []string
	labels := map[string]string{"plot": "简介", "title": "显示片名", "originaltitle": "日文原名", "year": "年份", "premiered": "发行日期", "studio": "厂牌"}
	for _, key := range []string{"title", "originaltitle", "studio", "year", "premiered", "plot"} {
		val := strings.TrimSpace(values[key])
		if val == "" || val == strings.TrimSpace(existing[key]) {
			continue
		}
		if counts[key] > 1 {
			if key == "studio" {
				continue
			}
			return nil, "", bad
		}
		if counts[key] == 1 {
			replace[key] = val
		} else {
			appendFields.WriteString("\r\n  <" + key + ">" + escapeNFO(val) + "</" + key + ">")
		}
		changes = append(changes, labels[key])
	}
	names := map[string]bool{}
	for _, a := range old.Actors {
		names[strings.ToLower(strings.TrimSpace(a.Name))] = true
		names[strings.ToLower(strings.TrimSpace(m.person(a.Name)))] = true
	}
	added := 0
	for _, name := range localized.Actors {
		key := strings.ToLower(strings.TrimSpace(name))
		if key == "" || names[key] {
			continue
		}
		names[key] = true
		var esc bytes.Buffer
		if e := xml.EscapeText(&esc, []byte(name)); e != nil {
			return nil, "", e
		}
		appendFields.WriteString("\r\n  <actor><name>" + esc.String() + "</name></actor>")
		added++
	}
	if added > 0 {
		changes = append(changes, fmt.Sprintf("补入演员 %d 名", added))
	}
	for _, field := range []struct {
		k    string
		list []string
	}{{"director", localized.Directors}, {"genre", localized.Genres}, {"tag", localized.Tags}} {
		if counts[field.k] > 0 && !(field.k == "tag" && len(old.Tags) == 1 && strings.EqualFold(old.Tags[0], m.ID)) {
			continue
		}
		for _, v := range field.list {
			if field.k == "tag" && strings.EqualFold(v, m.ID) {
				continue
			}
			appendFields.WriteString("\r\n  <" + field.k + ">" + escapeNFO(v) + "</" + field.k + ">")
			changes = append(changes, field.k)
		}
	}
	if len(changes) == 0 {
		return nil, "无字段变化", nil
	}
	var result bytes.Buffer
	pos := 0
	for _, f := range fields {
		if v, ok := replace[f.key]; ok {
			if f.complex || f.inner > f.stop || f.inner < pos {
				return nil, "", bad
			}
			pos = f.writeValue(&result, raw, pos, v)
		}
	}
	result.Write(raw[pos:closeAt])
	if appendFields.Len() > 0 {
		result.Write(appendFields.Bytes())
		result.WriteString("\r\n")
	}
	result.Write(raw[closeAt:])
	var check Movie
	if result.Len() > nfoLimit || xml.Unmarshal(result.Bytes(), &check) != nil || check.Title == "" || values["title"] != "" && check.Title != values["title"] || check.ID != old.ID || old.Original != "" && check.Original != old.Original || (!retitle && strings.TrimSpace(old.Title) != "" && check.Title != old.Title) || len(check.Actors) != len(old.Actors)+added {
		return nil, "", bad
	}
	return result.Bytes(), strings.Join(changes, "、"), nil
}
