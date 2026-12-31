package dedup

import (
	"regexp"
	"strings"
)

// Operate only on a normalized recognition string. Preserve byte offsets
// for suffix / part detection. Never return a replacement filesystem path.
var siteToken = regexp.MustCompile(`(?i)(?:[a-z0-9][a-z0-9-]*\.)+(?:com|net|org|cc|tv|xyz|info|me|top|cn|jp|io|site|vip|live|club|biz|download|pw|co|to|pro|app|online|video|fun|link|cloud|work|shop|asia|tw|hk|us|win|ws|one|best|today|world|ink|dev|icu)`)
var dashedNumber = regexp.MustCompile(`(?i)^[a-z0-9]{1,15}[-_][0-9]{2,9}(?:-[a-z]{1,8})?$`)
var compactCandidate = regexp.MustCompile(`(?i)^([a-z]{2,12})[0-9]{2,9}[a-z]{0,8}$`)
var taggedWWW = regexp.MustCompile(`(?i)^(?:www[0-9]*\.)[a-z0-9-]+(?:\.[a-z0-9-]+)*\.[a-z]{2,16}$`)

func codeLabel(v string) bool {
	if dashedNumber.MatchString(v) || catalogExact[strings.ToUpper(v)] || catalogAliases[strings.ToUpper(v)] != "" {
		return true
	}
	for _, m := range codePattern.FindAllStringSubmatch(v, -1) {
		if catalogPrefixes[strings.ToUpper(m[1])] {
			return true
		}
	}
	return false
}
func maskSites(s string) string {
	if !strings.Contains(s, ".") {
		return s
	}
	b := []byte(s)
	for _, idx := range siteToken.FindAllStringIndex(s, -1) {
		a, z := idx[0], idx[1]
		if z < len(s) && asciiAlnum(s[z]) {
			continue
		}
		// A movie stem may be joined to a trailing domain with a dot or dash.
		low := strings.ToLower(s[a:z])
		if i := strings.Index(low, "www."); i > 0 && (low[i-1] == '.' || low[i-1] == '-') {
			a += i
		}
		for {
			k := strings.IndexByte(s[a:z], '.')
			if k < 1 || !strings.Contains(s[a+k+1:z], ".") || !codeLabel(s[a:a+k]) {
				break
			}
			a += k + 1
		}
		if codeLabel(s[a:strings.IndexByte(s[a:z], '.')+a]) && !strings.HasPrefix(strings.ToLower(s[a:z]), "www.") {
			continue
		}
		for i := a; i < z; i++ {
			b[i] = ' '
		}
	}
	return string(b)
}
func recognitionText(s string, known map[string]bool) string {
	s = maskAnnotations(s)
	// Keep genuine competing codes even when separated by an @ sign.
	parts := strings.SplitN(s, "@", 3)
	if len(parts) == 3 && uploadDomain.MatchString(parts[1]) && uploaderTag.MatchString(parts[0]) && !codeLabel(parts[0]) && !codeLabel(strings.Split(parts[1], ".")[0]) {
		n := len(parts[0]) + len(parts[1]) + 2
		s = strings.Repeat(" ", n) + s[n:]
	} else if len(parts) > 1 && taggedWWW.MatchString(strings.TrimSpace(parts[0])) {
		s = strings.Repeat(" ", len(parts[0])+1) + s[len(parts[0])+1:]
	}
	s = emptyTag.ReplaceAllStringFunc(maskPersonal(maskSites(s)), spaces)
	if at := strings.Index(s, "@"); at > 0 && at < 100 {
		left := strings.TrimSpace(s[:at])
		isUploader := uploaderTag.MatchString(left) && !codeLabel(left)
		if v := compactCandidate.FindStringSubmatch(left); len(v) > 0 {
			switch strings.ToUpper(v[1]) {
			case "JAV", "SITE", "WWW", "USER", "UPLOAD":
			default:
				isUploader = false
			}
		}
		if isUploader {
			right := parseRaw(s[at+1:], "", known)
			if len(right) > 0 && right[0].Rank >= 2 {
				s = strings.Repeat(" ", at+1) + s[at+1:]
			}
		}
	}
	return s
}
