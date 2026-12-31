package main

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"localmedia/dedup"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

const nfoLimit = 2 << 20

type titleEdit struct {
	Item
	raw                                                  []byte
	start, end                                           int
	left, right, old, original, prefix, proposed, backup string
}

func splitNumber(id, s string) (string, string) {
	re := regexp.MustCompile(`(?i)^\s*(?:\[|【)?` + regexp.QuoteMeta(id) + `(?:\]|】)?[\s　:：·_-]*`)
	p := re.FindString(s)
	if len(s) > len(p) && s[len(p)] >= '0' && s[len(p)] <= '9' && strings.HasSuffix(strings.ToUpper(p), id) {
		p = ""
	}
	return p, strings.TrimSpace(s[len(p):])
}
func inspectTitle(v *dedup.Entry, allowNew bool) (*titleEdit, error) {
	if v.Reason != "" || !supported.MatchString(v.ID) || v.FolderFallback && !strings.EqualFold(v.FolderAnchor, filepath.Dir(v.Path)) {
		return nil, fmt.Errorf("编号待核对 %s", v.Reason)
	}
	state, e := inspectFor(v)
	if e != nil {
		return nil, e
	}
	target := strings.TrimSuffix(v.Path, filepath.Ext(v.Path)) + ".nfo"
	t := &titleEdit{Item: Item{siblingKey: v.SiblingKey, segment: v.Segment, ID: v.ID, MediaNotice: v.MediaNotice, Video: v.Path, Size: v.Size, Time: v.M, Old: state, NFO: state.NFO}}
	if state.NFO == "" {
		if !allowNew {
			return nil, fmt.Errorf("无 NFO，可用菜单 6 → 1 补名")
		}
		t.NFO = target
		t.prefix = v.ID + " "

		return t, nil
	}
	if !strings.EqualFold(target, t.NFO) && !strings.EqualFold("movie.nfo", filepath.Base(t.NFO)) {
		return nil, fmt.Errorf("NFO 文件名与视频不符")
	}
	t.raw, e = readSmall(t.NFO, nfoLimit)
	if e != nil {
		return nil, e
	}
	if _, e = checkMediaNFOData(v, t.raw); e != nil {
		return nil, e
	}
	t.OldNFOHash = digest(t.raw)
	if e = t.locate(); e != nil {
		return nil, e
	}
	return t, nil
}

// Offsets refer to the original bytes. Never reserialize an existing movie.
func (t *titleEdit) locate() error {
	b := bytes.TrimPrefix(t.raw, []byte{0xef, 0xbb, 0xbf})
	offset := len(t.raw) - len(b)
	bad := fmt.Errorf("NFO 非标准 UTF-8 movie 或片名结构不明确")
	var m struct {
		XMLName  xml.Name `xml:"movie"`
		Title    string   `xml:"title"`
		Original []string `xml:"originaltitle"`
		IDs      []UID    `xml:"uniqueid"`
		DVD      []string `xml:"dvdid"`
	}
	if !utf8.Valid(b) || xml.Unmarshal(b, &m) != nil || len(m.Original) > 1 {
		return bad
	}
	for _, u := range m.IDs {
		if strings.EqualFold(u.Type, "catalog") || strings.EqualFold(u.Type, "dvdid") {
			m.DVD = append(m.DVD, u.Value)
		}
	}
	for _, id := range m.DVD {
		if !strings.EqualFold(strings.TrimSpace(id), t.ID) {
			return fmt.Errorf("NFO 编号冲突")
		}
	}
	d := xml.NewDecoder(bytes.NewReader(b))
	depth, roots := 0, 0
	found, inside := false, false
	for {
		before := offset + int(d.InputOffset())
		tok, e := d.Token()
		if e == io.EOF {
			break
		}
		if e != nil {
			return bad
		}
		after := offset + int(d.InputOffset())
		switch x := tok.(type) {
		case xml.StartElement:
			if inside {
				return bad
			}
			if depth == 0 {
				roots++
				if x.Name.Local != "movie" || x.Name.Space != "" || roots != 1 || bytes.HasSuffix(t.raw[before:after], []byte("/>")) {
					return bad
				}
				t.start = after
				t.end = after
				t.left = "\r\n  <title>"
				t.right = "</title>"
			}
			if depth == 1 && strings.EqualFold(x.Name.Local, "title") {
				if found || x.Name.Space != "" || x.Name.Local != "title" {
					return bad
				}
				found = true
				inside = true
				t.start = after
				t.left = ""
				t.right = ""
				if bytes.HasSuffix(t.raw[before:after], []byte("/>")) {
					t.start = after - 2
					t.left = ">"
					t.right = "</title>"
				}
			}
			depth++
		case xml.EndElement:
			if inside {
				t.end = before
				inside = false
			}
			depth--
		case xml.CharData:
			if depth == 0 && len(bytes.TrimSpace(x)) != 0 {
				return bad
			}
		case xml.Directive:
			return bad
		default:
			if inside {
				return bad
			}
		}
	}
	if roots != 1 || depth != 0 || t.start > t.end {
		return bad
	}
	t.old = m.Title
	var rest string
	t.prefix, rest = splitNumber(t.ID, t.old)
	if t.prefix != "" && rest == "" && strings.TrimSpace(t.prefix) == t.prefix {
		t.prefix += " "
	}
	if len(m.Original) > 0 {
		_, t.original = splitNumber(t.ID, m.Original[0])
	}
	if t.original == "" && hasKana(rest) {
		t.original = rest
	}
	return nil
}

func hasKana(s string) bool {
	return strings.IndexFunc(s, func(c rune) bool { return unicode.In(c, unicode.Hiragana, unicode.Katakana) }) >= 0
}
func (t *titleEdit) plan(title string) error {
	_, name := splitNumber(t.ID, strings.TrimSpace(title))
	if name == "" || !utf8.ValidString(name) || len(name) > 1500 || strings.IndexFunc(name, unicode.IsControl) >= 0 || strings.ContainsRune(name, '�') {
		return fmt.Errorf("片名为空、过长或包含无效字符")
	}
	if t.Old.NFO == "" {
		t.proposed = name
		return nil
	}
	full := t.prefix + name
	if full == t.old {
		t.NFOData = nil
		t.proposed = ""
		return nil
	}
	var out bytes.Buffer
	out.Write(t.raw[:t.start])
	out.WriteString(t.left)
	if e := xml.EscapeText(&out, []byte(full)); e != nil {
		return e
	}
	out.WriteString(t.right)
	out.Write(t.raw[t.end:])
	var check Movie
	if out.Len() > nfoLimit || xml.Unmarshal(bytes.TrimPrefix(out.Bytes(), []byte{0xef, 0xbb, 0xbf}), &check) != nil || check.Title != full {
		return fmt.Errorf("新片名未通过 XML 核对")
	}
	t.NFOData = out.Bytes()
	t.proposed = full
	return nil
}
func (t *titleEdit) writeTitle() error {
	if e := validateBefore(&t.Item); e != nil {
		return e
	}
	if t.Old.NFO == "" {
		return fmt.Errorf("无已有 NFO，不新建")
	}
	f, e := os.CreateTemp(filepath.Dir(t.NFO), ".title-*.tmp")
	if e != nil {
		return e
	}
	temp := f.Name()
	defer func() {
		if temp != "" {
			os.Remove(temp)
		}
	}()
	_, e = f.Write(t.NFOData)
	if e == nil {
		e = f.Sync()
	}
	cl := f.Close()
	if e != nil {
		return e
	}
	if cl != nil {
		return cl
	}
	d, e := readSmall(temp, nfoLimit)
	if e != nil || !bytes.Equal(d, t.NFOData) {
		return fmt.Errorf("临时文件回读失败")
	}
	if e = validateBefore(&t.Item); e != nil {
		return e
	}
	if e = os.Rename(temp, t.NFO); e != nil {
		return e
	}
	temp = ""
	d, e = readSmall(t.NFO, nfoLimit)
	if e != nil || !bytes.Equal(d, t.NFOData) {
		return fmt.Errorf("写后回读失败，请核对备份")
	}
	return nil
}
