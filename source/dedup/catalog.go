package dedup

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// A seed list of common identifier prefixes; not an exhaustive verified title database.
// Full catalog entries and additional prefixes may be supplied locally next to the EXE.
var prefixSeeds = strings.Fields("ABP ABW ADN AUKS AVOP BDA BJ BOIN CAWD CEMD CESD CJOD CJD CMI CWP DASS DLDSS DLD DVAJ DSVR DTT DVDES EBOD EKDV ESDV FSDSS FSD FSET FSHO FJIN GVG GVH HUNTA HUNT HND HODV HOMA HRV IENE IESP IPX IPZ IPZZ IPIT IPR IQQQ JAC JBD JBDM JKS JDVA JUL JUQ JUR JUY JUX JUC KAWD KBI KIRD KSBJ KTB MADA MDYD MIDE MIDV MIFD MIMK MIRD MISM MIST MMKZ MUKD MUDR MXGS NACS NATR NHDTA NITR NTRD NTRJ NUKD OAE OBA OBAE OGP ORETD OREX PBD PRED PPMN PREST RBD RBB RBK RCT RCTD RION RKI ROE SABA SACE SDDM SDDE SDDM SDDL SDJS SDMT SDFK SDNM SDMU SERO SHKD SIVR SMD SMDV SNIS SOE SONE SORA SSPD SSIS SSNI STAR STARS SVDVD TKD TIKB TIKC TKW TTB VEC VENU VG VRKM WAAA WANZ WDI WNIT WSS YUJ YRH YS YTR YWAK ZEX ZUKO ZMZ ZOC ZUK HEYZO T28 S2M SIRO STP STN LUXU MIUM GANA MAAN SUKE SCUTE NTK POOZ")
var catalogPrefixes = map[string]bool{}
var catalogExact = map[string]bool{}
var catalogAliases = map[string]string{}

func init() { resetCatalog() }
func resetCatalog() {
	clear(catalogPrefixes)
	clear(catalogExact)
	clear(catalogAliases)
	for _, p := range prefixSeeds {
		catalogPrefixes[p] = true
	}
}

var fc2RE = regexp.MustCompile(`(?i)FC2[-_. ]*(?:PPV[-_. ]*)?([0-9]{4,10})([A-Z]{0,8})`)
var makerNumRE = regexp.MustCompile(`(?i)([0-9]{3})([A-Z]{2,12})[-_. ]*([0-9]{2,7})([A-Z]{0,8})`)
var digitPrefixRE = regexp.MustCompile(`(?i)(T28|S2M|[A-Z][0-9][A-Z])[-_. ]*([0-9]{2,7})([A-Z]{0,8})`)
var mediaCodeRE = regexp.MustCompile(`(?i)([0-9]{0,5}[A-Z][A-Z0-9]{0,10})[-_. ]+([0-9]{2,9})([A-Z]{0,8})`)
var mediaCompactRE = regexp.MustCompile(`(?i)([0-9]{1,5}[A-Z]{2,10})([0-9]{2,9})([A-Z]{0,8})`)
var dateCodeRE = regexp.MustCompile(`([0-9]{6})[-_]([0-9]{3})`)
var tokyoRE = regexp.MustCompile(`(?i)([NK])[-_ ]?([0-9]{4,6})([A-Z]{0,8})`)
var localTokenRE = regexp.MustCompile(`[A-Z0-9]+`)
var aliasKeyRE = regexp.MustCompile(`^[A-Z0-9]+(?:[-_][A-Z0-9]+)*$`)

func norm(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= 0xFF01 && r <= 0xFF5E {
			return r - 0xFEE0
		}
		switch r {
		case 0x3000:
			return ' '
		case 0x2010, 0x2011, 0x2012, 0x2013, 0x2014, 0x2212:
			return '-'
		}
		return r
	}, s)
}
func providerName(context string) string {
	u := strings.ToUpper(norm(context))
	providers := []struct {
		terms []string
		id    string
	}{
		{[]string{"1PONDO", "1PON", "一本道"}, "1PONDO"},
		{[]string{"CARIBBEANCOM", "CARIBBEAN", "CARIB-", "加勒比"}, "CARIBBEAN"},
		{[]string{"10MUSUME", "10MUSU"}, "10MUSUME"},
		{[]string{"PACOPACOMAMA", "PACO-PACO"}, "PACOPACOMAMA"},
	}
	hit := ""
	for _, v := range providers {
		for _, t := range v.terms {
			if strings.Contains(u, t) {
				if hit != "" && hit != v.id {
					return ""
				}
				hit = v.id
				break
			}
		}
	}
	return hit
}
func validDateToken(s string) bool {
	if len(s) != 6 {
		return false
	}
	m, _ := strconv.Atoi(s[:2])
	d, _ := strconv.Atoi(s[2:4])
	y, _ := strconv.Atoi(s[4:])
	if m < 1 || m > 12 || d < 1 || d > 31 {
		return false
	}
	return time.Date(2000+y, time.Month(m), d, 0, 0, 0, 0, time.UTC).Day() == d
}
func normalizeCandidate(id string, rank int) (string, int, string) {
	id = strings.ToUpper(id)
	if alias, ok := catalogAliases[id]; ok {
		return alias, 4, "本地完整番号库（别名）"
	}
	if catalogExact[id] {
		return id, 4, "本地完整番号库"
	}
	if len(id) == 10 && strings.HasPrefix(id, "JUVR-00") {
		return "JUVR-" + id[7:], 2, "JUVR 商品编号"
	}
	if rank == 3 {
		return id, rank, "特殊番号格式"
	}
	if rank == 2 {
		return id, rank, "本地前缀规则库"
	}
	return id, rank, "通用格式"
}
func parseCatalog(s, context string, known map[string]bool) []Code {
	s = recognitionText(s, known)
	context = maskSites(norm(context))
	return parseRaw(s, context, known)
}
func parseRaw(s, context string, known map[string]bool) []Code {
	out := []Code{}
	used := make([]bool, len(s))
	available := func(m []int) bool {
		if m[0] > 0 && asciiAlnum(s[m[0]-1]) || m[1] < len(s) && asciiAlnum(s[m[1]]) {
			return false
		}
		for j := m[0]; j < m[1]; j++ {
			if used[j] {
				return false
			}
		}
		return true
	}
	add := func(m []int, id, suf string, rank int, bad bool) {
		for j := m[0]; j < m[1]; j++ {
			used[j] = true
		}
		suf = strings.ToUpper(suf)
		if suf == "" && m[1] < len(s) {
			tail := separatedSuffix.FindStringSubmatch(s[m[1]:])
			if len(tail) > 1 && known[strings.ToUpper(tail[1])] {
				suf = strings.ToUpper(tail[1])
			} else if u := unknownSeparated.FindStringSubmatch(s[m[1]:]); len(u) > 1 {
				v := strings.ToUpper(u[1])
				switch v {
				case "HD", "FHD", "UHD", "HDR", "HEVC", "AVC", "WEB", "WEBRIP", "BLURAY", "REMUX":
				default:
					suf = v
				}
			}
		}
		canonical, r, source := normalizeCandidate(id, rank)
		out = append(out, Code{ID: canonical, Suffix: suf, Bad: bad || suf != "" && !known[suf], Rank: r, Evidence: source, End: m[1]})
	}
	// Try user-supplied exact IDs and aliases before format heuristics. Token windows
	// are bounded, so a large local catalog does not require scanning its whole list per file.
	if len(catalogExact) > 0 || len(catalogAliases) > 0 {
		u := strings.ToUpper(s)
		tokens := localTokenRE.FindAllStringIndex(u, -1)
		for i := 0; i < len(tokens); i++ {
			for j := i + 4; j >= i; j-- {
				if j >= len(tokens) {
					continue
				}
				m := []int{tokens[i][0], tokens[j][1]}
				if !available(m) {
					continue
				}
				joined := u[m[0]:m[1]]
				c := strings.NewReplacer("_", "-", " ", "-").Replace(joined)
				if !catalogExact[joined] && catalogAliases[joined] == "" {
					joined = c
				}
				if catalogExact[joined] || catalogAliases[joined] != "" {
					add(m, joined, "", 4, false)
					break
				}
			}
		}
	}
	for _, m := range fc2RE.FindAllStringSubmatchIndex(s, -1) {
		if available(m) {
			add(m, "FC2-PPV-"+s[m[2]:m[3]], s[m[4]:m[5]], 3, false)
		}
	}
	for _, m := range makerNumRE.FindAllStringSubmatchIndex(s, -1) {
		if available(m) {
			p := strings.ToUpper(s[m[4]:m[5]])
			if catalogPrefixes[p] {
				add(m, s[m[2]:m[3]]+p+"-"+s[m[6]:m[7]], s[m[8]:m[9]], 3, false)
			}
		}
	}
	for _, m := range digitPrefixRE.FindAllStringSubmatchIndex(s, -1) {
		if available(m) {
			p := strings.ToUpper(s[m[2]:m[3]])
			rank := 1
			if catalogPrefixes[p] {
				rank = 2
			}
			add(m, p+"-"+s[m[4]:m[5]], s[m[6]:m[7]], rank, false)
		}
	}
	provider := providerName(s + " " + context)
	for _, m := range dateCodeRE.FindAllStringSubmatchIndex(s, -1) {
		if !available(m) || !validDateToken(s[m[2]:m[3]]) {
			continue
		}
		if provider != "" {
			add(m, provider+"-"+s[m[2]:m[3]]+"-"+s[m[4]:m[5]], "", 3, false)
		} else {
			add(m, "DATE-"+s[m[2]:m[3]]+"-"+s[m[4]:m[5]], "", 1, true)
		}
	}
	u := strings.ToUpper(s + " " + context)
	if strings.Contains(u, "TOKYO HOT") || strings.Contains(u, "TOKYO-HOT") || strings.Contains(u, "TOKYOHOT") {
		for _, m := range tokyoRE.FindAllStringSubmatchIndex(s, -1) {
			if available(m) {
				add(m, "TOKYOHOT-"+strings.ToUpper(s[m[2]:m[3]])+s[m[4]:m[5]], s[m[6]:m[7]], 3, false)
			}
		}
	}
	for _, pattern := range []*regexp.Regexp{mediaCodeRE, mediaCompactRE} {
		for _, m := range pattern.FindAllStringSubmatchIndex(s, -1) {
			if !available(m) {
				continue
			}
			prefix := strings.ToUpper(s[m[2]:m[3]])
			if len(prefix) < 2 || strings.HasPrefix(prefix, "FC2") || providerName(prefix) != "" {
				continue
			}
			switch prefix {
			case "CD", "DISC", "DISK", "PART", "PT", "HEVC", "AVC", "XVID", "UHD", "HDR", "WEB", "JAVDB", "JAVBUS", "FHD", "MP", "MPEG", "H264", "X264", "X265", "H265", "HD", "AV1", "DVD", "VOL", "GB", "MB", "VR", "DATE", "EP":
				continue
			}
			rank := 1
			if catalogPrefixes[prefix] {
				rank = 2
			}
			add(m, prefix+"-"+s[m[4]:m[5]], s[m[6]:m[7]], rank, false)
		}
	}
	for _, m := range codePattern.FindAllStringSubmatchIndex(s, -1) {
		if !available(m) {
			continue
		}
		p := strings.ToUpper(s[m[2]:m[3]])
		num, suf := s[m[4]:m[5]], s[m[6]:m[7]]
		switch p {
		case "CD", "DISC", "PART", "PT", "HEVC", "AVC", "XVID", "UHD", "HDR", "WEB", "JAVDB", "JAVBUS", "FHD", "MP", "MPEG", "H264", "X264":
			continue
		}
		rank := 1
		if catalogPrefixes[p] {
			rank = 2
		}
		add(m, p+"-"+num, suf, rank, false)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Rank > out[j].Rank })
	return out
}
func validLocalID(s string) bool {
	return len(s) <= 60 && aliasKeyRE.MatchString(s) && strings.ContainsAny(s, "0123456789")
}
func loadLocalCatalog(dir string, w *os.File) error {
	resetCatalog()
	// Only the two small local text files next to the EXE are read. No NAS data or network lookup.
	for _, name := range []string{"prefixes.txt", "catalog.txt"} {
		path := filepath.Join(dir, name)
		f, e := os.Open(path)
		if os.IsNotExist(e) {
			continue
		}
		if e != nil {
			return e
		}
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 4096), 64*1024)
		count, line := 0, 0
		for sc.Scan() {
			line++
			v := strings.ToUpper(strings.TrimSpace(strings.TrimPrefix(sc.Text(), "\ufeff")))
			if v == "" || strings.HasPrefix(v, "#") {
				continue
			}
			if name == "prefixes.txt" {
				if !regexp.MustCompile(`^[A-Z0-9]{1,15}$`).MatchString(v) {
					f.Close()
					return fmt.Errorf("%s 第%d行前缀不合法", name, line)
				}
				catalogPrefixes[v] = true
			} else {
				sides := strings.Split(v, "=")
				if len(sides) > 2 || !validLocalID(sides[0]) || (len(sides) == 2 && !validLocalID(sides[1])) {
					f.Close()
					return fmt.Errorf("%s 第%d行须为完整番号，或 别名=完整番号", name, line)
				}
				if len(sides) == 1 {
					catalogExact[v] = true
				} else {
					if old, ok := catalogAliases[sides[0]]; ok && old != sides[1] {
						f.Close()
						return fmt.Errorf("%s 第%d行别名重复且指向不同番号", name, line)
					}
					catalogAliases[sides[0]] = sides[1]
					catalogExact[sides[1]] = true
				}
			}
			count++
		}
		e = sc.Err()
		f.Close()
		if e != nil {
			return e
		}
		fmt.Fprintf(w, "载入本地 %s：%d 条规则\n", name, count)
	}
	for a, b := range catalogAliases {
		if _, ok := catalogAliases[b]; ok && a != b {
			return fmt.Errorf("本地完整番号库别名存在链式指向：%s=%s；请直接指向最终番号", a, b)
		}
	}

	return nil
}
