package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"
	"unsafe"
)

var subDLL = syscall.NewLazyDLL(filepath.Join(os.Getenv("SystemRoot"), "System32", "kernel32.dll"))

func subDecode(b []byte, cp uintptr) string {
	if len(b) == 0 {
		return ""
	}
	if cp == 0 {
		if bytes.HasPrefix(b, []byte{255, 254}) || bytes.HasPrefix(b, []byte{254, 255}) {
			var order binary.ByteOrder = binary.LittleEndian
			if b[0] == 254 {
				order = binary.BigEndian
			}
			a := make([]uint16, len(b)/2-1)
			for i := range a {
				a[i] = order.Uint16(b[2+i*2:])
			}
			return string(utf16.Decode(a))
		}
		if utf8.Valid(b) {
			return strings.TrimPrefix(string(b), "\ufeff")
		}
		return ""
	}
	a := make([]uint16, len(b))
	n, _, _ := subDLL.NewProc("MultiByteToWideChar").Call(cp, 8, uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)), uintptr(unsafe.Pointer(&a[0])), uintptr(len(a)))
	return string(utf16.Decode(a[:n]))
}
func subSimplify(s string) string {
	in := utf16.Encode([]rune(s))
	if len(in) == 0 {
		return s
	}
	out := make([]uint16, len(in)*2)
	n, _, _ := subDLL.NewProc("LCMapStringW").Call(0x804, 0x02000000, uintptr(unsafe.Pointer(&in[0])), uintptr(len(in)), uintptr(unsafe.Pointer(&out[0])), uintptr(len(out)))
	if n == 0 {
		return s
	}
	return string(utf16.Decode(out[:n]))
}

type subCue struct {
	start, end int64
	line       string
}
type subOption struct {
	Source, Name, Format, Hash, Span, First, Middle, Last string
	Origin, Collision                                     string
	Count                                                 int
	Start, End, MaxGap                                    int64
	data                                                  []byte
}

const subCap = 4 << 20

var subTimeRE = regexp.MustCompile(`^(\d{1,3}):([0-5]\d):([0-5]\d)[.,](\d{1,3})$`)
var subTags = regexp.MustCompile(`<[^<>\n]{1,512}>|\{[^{}\n]{1,512}\}`)
var subBad = regexp.MustCompile(`(?i)<(?:html|!doctype|script|iframe)\b|\x00`)

func subMS(s string) int64 {
	a := subTimeRE.FindStringSubmatch(strings.TrimSpace(s))
	if a == nil {
		return -1
	}
	num := func(s string) int64 { x, _ := strconv.ParseInt(s, 10, 64); return x }
	return ((num(a[1])*60+num(a[2]))*60+num(a[3]))*1000 + num((a[4] + "00")[:3])
}
func subClock(t int64) string {
	return fmt.Sprintf("%02d:%02d:%02d,%03d", t/3600000, t/60000%60, t/1000%60, t%1000)
}
func subDur(t int64) string {
	if t <= 0 {
		return "未知"
	}
	return strings.Split(subClock(t), ",")[0]
}
func subParse(s string) ([]subCue, int) {
	s = strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
	if s == "" || subBad.MatchString(s) || strings.Count(s, "\n") > 180000 {
		return nil, 1
	}
	lines := strings.Split(s, "\n")
	var cues []subCue
	bad := 0
	add := func(a, b, txt string) {
		st, en := subMS(a), subMS(b)
		txt = strings.TrimSpace(subTags.ReplaceAllString(txt, ""))
		txt = strings.Map(func(c rune) rune {
			if c != '\n' && (unicode.IsControl(c) || unicode.Is(unicode.Cf, c)) {
				return -1
			}
			return c
		}, txt)
		if txt == "" {
			return
		}
		if st < 0 || en <= st || en > 24*3600000 || len(txt) > 12000 {
			bad++
			return
		}
		if n := len(cues); n > 0 && cues[n-1].start > st+2000 {
			bad++
		}
		cues = append(cues, subCue{st, en, txt})
	}
	for i, l := range lines {
		l = strings.TrimSpace(l)
		if strings.HasPrefix(strings.ToLower(l), "dialogue:") {
			p := strings.SplitN(l, ",", 10)
			if len(p) == 10 {
				add(p[1], p[2], strings.NewReplacer(`\N`, "\n", `\n`, "\n", `\h`, " ").Replace(p[9]))
			}
			continue
		}
		a, b, ok := strings.Cut(l, "-->")
		if !ok {
			continue
		}
		f := strings.Fields(b)
		if len(f) == 0 {
			bad++
			continue
		}
		var text []string
		for j := i + 1; j < len(lines) && j <= i+12; j++ {
			v := strings.TrimSpace(lines[j])
			if v == "" || strings.Contains(v, "-->") {
				break
			}
			if j+1 < len(lines) && strings.Contains(lines[j+1], "-->") {
				if _, err := strconv.Atoi(v); err == nil {
					break
				}
			}
			text = append(text, v)
		}
		add(a, f[0], strings.Join(text, "\n"))
	}
	return cues, bad
}
func subScore(c []subCue) (float64, int, int64) {
	han, zh, common, broken := 0, 0, 0, 0
	var last int64
	for _, x := range c {
		h := han
		last = max(last, x.end)
		// Judge the Chinese line of a bilingual cue independently of the Japanese line.
		for _, line := range strings.FieldsFunc(x.line, func(r rune) bool { return r == '\n' || r == '|' || r == '／' || r == '/' }) {
			chars, frequent, kana := 0, 0, 0
			for _, r := range line {
				switch {
				case unicode.Is(unicode.Han, r):
					chars++
					if strings.ContainsRune("你我他她的了是就這这不會会嗎吗在很來来和也要没沒有說说麼么什對对想太去那知道吧啊好", r) {
						frequent++
					}
				case r >= 'ぁ' && r <= 'ヿ':
					kana++
				case r == '�':
					broken++
				}
			}
			if chars > kana*5 || (frequent >= 2 && chars >= 5 && strings.ContainsAny(line, "们嗎吗这說个她谁对认还过沒對你讓這裡來呢吧啊么什")) {
				han += chars
				common += frequent
			}
		}
		if han > h {
			zh++
		}
	}
	if zh*2 < len(c) || broken >= 5 {
		return 0, han, last
	}
	return float64(common) / float64(max(1, han)), han, last
}
func subRead(b []byte, source, name string, existing bool) (*subOption, error) {
	return readSubtitle(b, source, name, existing, subLanguage())
}
func readSubtitle(b []byte, source, name string, existing bool, lang string) (*subOption, error) {
	en := lang == "en"
	var best []subCue
	var end int64
	var score float64
	var enc string
	err := fmt.Errorf("无法解析字幕或编码")
	encodings := []uintptr{0, 54936, 950}
	if en {
		encodings = []uintptr{0, 1252}
	}
	for _, cp := range encodings {
		s := subDecode(b, cp)
		if s == "" {
			continue
		}
		cues, bad := subParse(s)
		var sc float64
		var han int
		var t int64
		if en {
			sc, han, t = englishScore(cues)
		} else {
			sc, han, t = subScore(cues)
		}
		switch {
		case len(cues) == 0 || bad*100 > len(cues)*3:
			err = fmt.Errorf("格式或时间码异常")
		case !existing && (len(cues) < 20 || t < 600000 || han < 60):
			err = fmt.Errorf("字幕过短，疑似片段")
		case sc <= .045:
			if en {
				err = fmt.Errorf("英文比例不足或乱码")
			} else {
				err = fmt.Errorf("中文比例不足或乱码")
			}
		case sc > score:
			best, score, end, enc = cues, sc, t, map[uintptr]string{0: "Unicode", 54936: "GB18030", 950: "Big5", 1252: "Windows-1252"}[cp]
		}
		if cp == 0 {
			break
		}
	}
	if len(best) == 0 {
		return nil, err
	}
	sort.SliceStable(best, func(i, j int) bool { return best[i].start < best[j].start })
	start := best[0].start
	if !existing && end-start < 600000 {
		return nil, fmt.Errorf("字幕首末跨度不足 10 分钟，疑似片段")
	}
	var gap, last int64
	var out strings.Builder
	out.WriteString("\ufeff")
	for i, x := range best {
		if i > 0 {
			gap = max(gap, x.start-last)
		}
		last = max(last, x.end)
		fmt.Fprintf(&out, "%d\r\n%s --> %s\r\n%s\r\n\r\n", i+1, subClock(x.start), subClock(x.end), strings.ReplaceAll(x.line, "\n", "\r\n"))
		if out.Len() > subCap {
			return nil, fmt.Errorf("字幕过大")
		}
	}
	raw := out.String()
	simp := raw
	if !en {
		simp = subSimplify(raw)
	}
	if simp != raw && strings.IndexFunc(raw, subKana) >= 0 {
		// Keep original Japanese dialogue intact when producing simplified Chinese.
		src, dst := strings.Split(raw, "\n"), strings.Split(simp, "\n")
		if len(src) == len(dst) {
			for i, s := range src {
				if strings.IndexFunc(s, subKana) >= 0 {
					dst[i] = s
				}
			}
			simp = strings.Join(dst, "\n")
		}
	}
	if simp != raw {
		enc += " · 繁转简"
	}
	b = []byte(simp)
	excerpt := func(i int) string {
		v := best[i]
		lines := strings.Split(v.line, "\n")
		for i, s := range lines {
			if !en && strings.IndexFunc(s, subKana) < 0 {
				lines[i] = subSimplify(s)
			}
		}
		r := []rune(strings.Join(lines, "\n"))
		return subClock(v.start) + "  " + string(r[:min(len(r), 110)])
	}
	return &subOption{Source: source, Name: name, Format: enc, Hash: digest(b), Span: subClock(start) + " — " + subClock(end), Count: len(best), Start: start, End: end, MaxGap: gap, First: excerpt(0), Middle: excerpt(len(best) / 2), Last: excerpt(len(best) - 1), data: b}, nil
}

func subKana(r rune) bool { return r >= 'ぁ' && r <= 'ヿ' }
