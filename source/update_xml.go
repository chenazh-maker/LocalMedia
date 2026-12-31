package main

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"strings"
)

type fieldSpan struct {
	key        string
	start, end int
}

// Preserve unrelated fields byte for byte, including local Jellyfin metadata.
func updateXML(raw []byte, m Metadata, retitle bool, zh string) ([]byte, string, error) {
	var old Movie
	bad := fmt.Errorf("原 NFO 结构不明确，不覆盖")
	if xml.Unmarshal(raw, &old) != nil || m.Original == "" {
		return nil, "", bad
	}
	b := bytes.TrimPrefix(raw, []byte{0xef, 0xbb, 0xbf})
	offset := len(raw) - len(b)
	d := xml.NewDecoder(bytes.NewReader(b))
	depth, root, closeAt := 0, 0, -1
	var fields []fieldSpan
	counts := map[string]int{}
	var cur fieldSpan
	for {
		before := int(d.InputOffset()) + offset
		tok, e := d.Token()
		if e == io.EOF {
			break
		}
		if e != nil {
			return nil, "", bad
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if depth == 0 {
				root++
				if root != 1 || t.Name.Local != "movie" || t.Name.Space != "" || bytes.HasSuffix(raw[before:int(d.InputOffset())+offset], []byte("/>")) {
					return nil, "", bad
				}
			}
			if depth == 1 {
				cur = fieldSpan{t.Name.Local, before, 0}
				if t.Name.Space != "" {
					cur.key = ""
				}
				counts[cur.key]++
			}
			depth++
		case xml.EndElement:
			depth--
			if depth == 1 {
				cur.end = int(d.InputOffset()) + offset
				fields = append(fields, cur)
			}
			if depth == 0 {
				closeAt = before
			}
		case xml.Directive:
			return nil, "", bad
		}
	}
	if depth != 0 || root != 1 || closeAt < 0 {
		return nil, "", bad
	}
	values := map[string]string{"originaltitle": m.Original, "studio": m.Studio}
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
	replace := map[string][]byte{}
	var appendFields bytes.Buffer
	var changes []string
	labels := map[string]string{"title": "显示片名", "originaltitle": "日文原名", "year": "年份", "premiered": "发行日期", "studio": "厂牌"}
	for _, key := range []string{"title", "originaltitle", "studio", "year", "premiered"} {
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
		var escaped bytes.Buffer
		if e := xml.EscapeText(&escaped, []byte(val)); e != nil {
			return nil, "", e
		}
		tag := []byte("<" + key + ">" + escaped.String() + "</" + key + ">")
		if counts[key] == 1 {
			replace[key] = tag
		} else {
			appendFields.WriteString("\r\n  ")
			appendFields.Write(tag)
		}
		changes = append(changes, labels[key])
	}
	names := map[string]bool{}
	for _, a := range old.Actors {
		names[strings.ToLower(strings.TrimSpace(a.Name))] = true
	}
	added := 0
	for _, name := range m.Actors {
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
	if len(changes) == 0 {
		return nil, "无字段变化", nil
	}
	var result bytes.Buffer
	pos := 0
	for _, f := range fields {
		if v, ok := replace[f.key]; ok {
			result.Write(raw[pos:f.start])
			result.Write(v)
			pos = f.end
		}
	}
	result.Write(raw[pos:closeAt])
	if appendFields.Len() > 0 {
		result.Write(appendFields.Bytes())
		result.WriteString("\r\n")
	}
	result.Write(raw[closeAt:])
	var check Movie
	if result.Len() > nfoLimit || xml.Unmarshal(result.Bytes(), &check) != nil || check.Title == "" || (!retitle && strings.TrimSpace(old.Title) != "" && check.Title != old.Title) || len(check.Actors) != len(old.Actors)+added {
		return nil, "", bad
	}
	return result.Bytes(), strings.Join(changes, "、"), nil
}
