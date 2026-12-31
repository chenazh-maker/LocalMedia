package main

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"strings"
)

type nfoDelta struct{ Field, Before, After string }
type nfoSpan struct {
	key                     string
	start, inner, stop, end int
	complex                 bool
}

func nfoSpans(raw []byte) ([]nfoSpan, int, error) {
	bad := fmt.Errorf("原 NFO 结构不明确，不覆盖")
	data := bytes.TrimPrefix(raw, []byte{0xef, 0xbb, 0xbf})
	base := len(raw) - len(data)
	d := xml.NewDecoder(bytes.NewReader(data))
	var stack []nfoSpan
	var spans []nfoSpan
	closeAt := -1
	seen := map[string]bool{}
	for {
		from := int(d.InputOffset()) + base
		tok, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, 0, bad
		}
		to := int(d.InputOffset()) + base
		depth := len(stack)
		switch x := tok.(type) {
		case xml.StartElement:
			k := x.Name.Local
			if depth == 0 && (k != "movie" || x.Name.Space != "" || closeAt >= 0 || bytes.HasSuffix(raw[from:to], []byte("/>"))) {
				return nil, 0, bad
			}
			if depth > 0 {
				stack[depth-1].complex = true
			}
			if x.Name.Space != "" {
				k = ""
			}
			if depth == 2 && stack[1].key == "actor" && k == "name" {
				k = "actor.name"
			}
			if depth == 1 && (k == "title" || k == "plot" || k == "originaltitle") {
				if seen[k] {
					return nil, 0, bad
				}
				seen[k] = true
			}
			stack = append(stack, nfoSpan{key: k, start: from, inner: to})
		case xml.EndElement:
			if depth == 0 {
				return nil, 0, bad
			}
			s := stack[depth-1]
			stack = stack[:depth-1]
			s.stop = from
			s.end = to
			if depth == 1 {
				closeAt = from
			}
			if depth == 2 || depth == 3 && s.key == "actor.name" {
				spans = append(spans, s)
			}
		case xml.Directive:
			return nil, 0, bad
		case xml.Comment, xml.ProcInst:
			if depth > 0 {
				stack[depth-1].complex = true
			}
		case xml.CharData:
			if depth == 0 && len(bytes.TrimSpace(x)) != 0 {
				return nil, 0, bad
			}
		}
	}
	if len(stack) != 0 || closeAt <= 0 {
		return nil, 0, bad
	}
	return spans, closeAt, nil
}
func escapeNFO(v string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(v))
	return b.String()
}

// Only edit text, preserving the original element, attributes and adjacent bytes.
// Callers must exclude nested markup and use non-overlapping spans in input order.
func (s nfoSpan) writeValue(out *bytes.Buffer, raw []byte, pos int, value string) int {
	if bytes.HasSuffix(raw[s.start:s.inner], []byte("/>")) {
		out.Write(raw[pos : s.inner-2])
		out.WriteString(">" + escapeNFO(value) + "</" + s.key + ">")
		return s.end
	}
	out.Write(raw[pos:s.inner])
	out.WriteString(escapeNFO(value))
	return s.stop
}

type fieldSelection map[string]bool

func (f fieldSelection) includes(k string) bool {
	if k == "actor.name" {
		k = "actor"
	}
	return f == nil || f[k]
}
func changeLanguageXML(raw []byte, m Metadata, title string, gaps bool) ([]byte, error) {
	return selectedLanguageXML(raw, m, title, gaps, nil)
}
func selectedLanguageXML(raw []byte, m Metadata, title string, gaps bool, fields fieldSelection) ([]byte, error) {
	old, err := infoFrom(raw)
	if err != nil {
		return nil, err
	}
	spans, closeAt, err := nfoSpans(raw)
	if err != nil {
		return nil, err
	}
	target := localizedInfo(m)
	scalar := map[string]string{"title": title, "plot": m.Plot, "studio": target.Studio, "originaltitle": m.Original}
	if scalar["title"] != "" {
		_, name := splitNumber(m.ID, title)
		scalar["title"] = m.ID + " " + name
	}
	var out, tail bytes.Buffer
	pos := 0
	present := map[string]bool{}
	changed := false
	for _, s := range spans {
		k := s.key
		present[k] = true
		if !fields.includes(k) || s.complex || s.inner > s.stop || s.key == "" {
			continue
		}
		switch k {
		case "title", "plot", "studio", "originaltitle", "actor.name", "director", "genre", "tag":
		default:
			continue
		}
		var oldText string
		if xml.Unmarshal(raw[s.start:s.end], &oldText) != nil {
			continue
		}
		value := strings.TrimSpace(oldText)
		next := ""
		if value == "" {
			next = scalar[k]
		} else if !gaps {
			switch k {
			case "title", "plot":
				next = scalar[k]
			case "studio":
				next = m.studioName(value)
			case "director", "actor.name":
				next = m.person(value)
			case "tag", "genre":
				if !strings.EqualFold(value, m.ID) {
					next = localizedTerm(value)
				}
			}
		}
		if next == "" || next == value {
			continue
		}
		pos = s.writeValue(&out, raw, pos, next)
		changed = true
	}
	add := func(k, v string) {
		if !fields.includes(k) || strings.TrimSpace(v) == "" {
			return
		}
		tail.WriteString("\r\n  <" + k + ">")
		if k == "actor" {
			tail.WriteString("<name>" + escapeNFO(v) + "</name>")
		} else {
			tail.WriteString(escapeNFO(v))
		}
		tail.WriteString("</" + k + ">")
		changed = true
	}
	for _, k := range []string{"title", "originaltitle", "plot", "studio"} {
		if !present[k] {
			add(k, scalar[k])
		}
	}
	if !present["actor"] {
		for _, v := range target.Actors {
			add("actor", v)
		}
	}
	if !present["director"] {
		for _, v := range target.Directors {
			add("director", v)
		}
	}
	if !present["genre"] {
		for _, v := range target.Genres {
			add("genre", v)
		}
	}
	if len(old.Tags) == 0 || len(old.Tags) == 1 && strings.EqualFold(old.Tags[0], m.ID) {
		for _, v := range target.Tags {
			if !strings.EqualFold(v, m.ID) {
				add("tag", v)
			}
		}
	}
	if !changed {
		return nil, nil
	}
	out.Write(raw[pos:closeAt])
	if tail.Len() > 0 {
		out.Write(tail.Bytes())
		out.WriteString("\r\n")
	}
	out.Write(raw[closeAt:])
	check, e := infoFrom(out.Bytes())
	if e != nil || out.Len() > nfoLimit || check.Title == "" || strings.TrimSpace(old.Original) != "" && check.Original != old.Original || check.ID != old.ID || check.Year != old.Year || check.Premiered != old.Premiered || gaps && strings.TrimSpace(old.Title) != "" && check.Title != old.Title {
		return nil, fmt.Errorf("内容校验异常")
	}
	return out.Bytes(), nil
}
func changesBetween(a, b Movie) []nfoDelta {
	var rows []nfoDelta
	add := func(k, x, y string) {
		if x != y {
			rows = append(rows, nfoDelta{k, x, y})
		}
	}
	names := func(m Movie) string {
		var people []string
		for _, p := range m.Actors {
			people = append(people, p.Name)
		}
		return strings.Join(people, " · ")
	}
	add("title", a.Title, b.Title)
	add("originaltitle", a.Original, b.Original)
	add("plot", a.Plot, b.Plot)
	add("actor", names(a), names(b))
	add("director", strings.Join(a.Directors, " · "), strings.Join(b.Directors, " · "))
	add("studio", a.Studio, b.Studio)
	add("genre", strings.Join(a.Genres, " · "), strings.Join(b.Genres, " · "))
	add("tag", strings.Join(a.Tags, " · "), strings.Join(b.Tags, " · "))
	add("year", a.Year, b.Year)
	add("premiered", a.Premiered, b.Premiered)
	return rows
}
func (p *changePlan) planLanguage(l *Library, gaps bool, fields fieldSelection) {
	if p.Old.NFO == "" {
		p.fields = "没有已有 NFO，请改用补缺"
		return
	}
	p.NFO = p.Old.NFO
	raw, e := readSmall(p.NFO, nfoLimit)
	if e != nil || digest(raw) != p.OldNFOHash {
		p.fields = "旧 NFO 已变，跳过"
		return
	}
	old, e := infoFrom(raw)
	if e != nil {
		p.fields = "原件检查失败"
		return
	}
	if _, _, e = nfoSpans(raw); e != nil {
		p.fields = e.Error()
		return
	}
	current := strings.TrimSpace(old.Original)
	if current == "" {
		_, n := splitNumber(p.ID, old.Title)
		if hasKana(n) && usableOriginal(p.ID, n) {
			current = n
		}
	}
	local := Metadata{ID: p.ID, Original: current}
	m, err := l.itemMetadata(p.Item)
	if err != nil || m.ID != p.ID || !usableOriginal(p.ID, m.Original) {
		m = local
	} else if current != "" && !sameWork(local, m) {
		p.fields = "原名与来源不一致，跳过"
		return
	} else {
		m = l.augmentLanguage(m)
	}
	if !usableOriginal(p.ID, m.Original) {
		p.fields = "无可靠原名，跳过"
		return
	}
	// The original title is immutable. Never translate a translated display title.
	title := ""
	if fields.includes("title") && (!gaps || strings.TrimSpace(old.Title) == "") {
		if metaLanguage() != "original" {
			title = p.targetTitle(l, m)
		}
		if title == "" && strings.TrimSpace(old.Title) == "" {
			title = m.Original
			p.titleNotice = ""
		}
	}
	if fields.includes("plot") && (!gaps || strings.TrimSpace(old.Plot) == "") {
		if m.JapanesePlot == "" && hasKana(old.Plot) {
			m.JapanesePlot = old.Plot
		}
		m.Plot = l.localizedPlot(m)
		if strings.TrimSpace(old.Plot) != "" && m.Plot == safePlot(m.JapanesePlot) {
			m.Plot = ""
		}
	}
	p.Info = m
	data, e := selectedLanguageXML(raw, m, title, gaps, fields)
	if e != nil {
		p.fields = e.Error()
		return
	}
	if len(data) == 0 {
		p.fields = "无可用译文或字段无变化"
		return
	}
	movie, _ := infoFrom(data)
	changes := changesBetween(old, movie)
	if len(changes) == 0 {
		p.fields = "无字段变化"
		return
	}
	var keys []string
	for _, d := range changes {
		if !fields.includes(d.Field) {
			p.fields = "内容校验异常"
			return
		}
		keys = append(keys, d.Field)
	}
	p.fields = strings.Join(keys, ", ")
	p.NFOData = data
	p.newTitle = movie.Title
}
