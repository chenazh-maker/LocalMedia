package dedup

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// One recognition copy for video names, folder labels and subtitle names.
// Never use this string as a filesystem path. Keep all masked offsets stable.
var numberedWWW = regexp.MustCompile(`(?i)^[0-9]{1,3}(www[0-9]*\.)`)
var qualityLabel = regexp.MustCompile(`(?i)\b(?:(?:LTX|UHD|FHD|HD|HDR|SD|WEB|HEVC|AVC|DVD)[._ -]*)?(?:360|480|540|576|720|1080|1440|1920|2160|3840|4320|7680)[ip]\b`)
var jasnaLabel = regexp.MustCompile(`(?i)jasna(?:[ ._-]*v?[ ]*[0-9]{1,5}(?:\.[0-9]{1,6}){1,4})?`)
var fileSizeLabel = regexp.MustCompile(`(?i)(?:【[ ]*\d{1,4}(?:\.\d{1,4})?[ ]*[gmt]i?b?[ ]*】|\[[ ]*\d{1,4}(?:\.\d{1,4})?[ ]*[gmt]i?b?[ ]*\])`)
var SupportedID = regexp.MustCompile(`^(?:[A-Z0-9]{0,6}[A-Z][A-Z0-9]{0,11}-[0-9]{2,9}|FC2-PPV-[0-9]{4,10}|(?:1PONDO|CARIBBEAN|10MUSUME|PACOPACOMAMA)-[0-9]{6}-[0-9]{3}|TOKYOHOT-[NK][0-9]{4,6})$`)
var emptyTag = regexp.MustCompile(`(?:【[-._ ]*】|\[[-._ ]*\]|\([-._ ]*\))`)
var versionTag = regexp.MustCompile(`(?i)(?:【|\[|\()[ ]*(?:JA(?:SNA|O)?[ ._-]*)?v?[0-9]{1,3}(?:\.[0-9]{1,4}){2,3}[-_. ]*LTXD?[ ]*(?:】|\]|\))`)
var watermarkLabel = regexp.MustCompile(`(?:【[ ]*[有无]水印[ ]*】|\[[ ]*[有无]水印[ ]*\])`)
var separators = strings.NewReplacer("−", "-", "﹣", "-", "ー", "-")
var standardRules = knownSuffixes(true)

func knownSuffixes(media bool) map[string]bool {
	m := map[string]bool{"#media": media, "C": true, "UC": true}
	for _, v := range strings.Fields("CH CHS CHT SUB U UNC CN HD FHD UHD HDTC UNCENSORED CZ CCH HACK LEAK MOSAIC") {
		m[v] = true
	}
	return m
}
func spaces(s string) string { return strings.Repeat(" ", len(s)) }
func maskJasna(s string) string {
	hits := jasnaLabel.FindAllStringIndex(s, -1)
	if len(hits) == 0 {
		return s
	}
	b := []byte(s)
	for _, pair := range hits {
		i, j := pair[0], pair[1]
		if i > 0 && asciiAlnum(s[i-1]) && !tagAfterCode.MatchString(s[:i]) {
			continue
		}
		// JASNA-123 and JASNA123 are still plausible catalog IDs.
		if j-i == 5 && ltxPrefix.MatchString(s[j:]) {
			continue
		}
		if j < len(s) && asciiAlnum(s[j]) {
			next := s[j:]
			if len(next) >= 3 && strings.EqualFold(next[:3], "LTX") && (len(next) == 3 || !asciiAlnum(next[3])) {
				j += 3
			} else if a := linkedPrefix.FindStringSubmatch(next); len(a) == 0 || !catalogPrefixes[strings.ToUpper(a[1])] {
				continue
			}
		}
		copy(b[i:j], spaces(s[i:j]))
	}
	return string(b)
}
func maskAnnotations(s string) string {
	s = separators.Replace(norm(s))
	if idx := numberedWWW.FindStringSubmatchIndex(s); idx != nil {
		s = spaces(s[:idx[2]]) + s[idx[2]:]
	}
	s = qualityLabel.ReplaceAllStringFunc(s, spaces)
	s = fileSizeLabel.ReplaceAllStringFunc(s, spaces)
	s = versionTag.ReplaceAllStringFunc(s, spaces)
	return maskJasna(watermarkLabel.ReplaceAllStringFunc(s, spaces))
}

// RecognitionCopy also shields the part detector from decimal version numbers.
func RecognitionCopy(name string) string { return recognitionText(name, standardRules) }

// ResolveName returns a unique code only. Conflicting candidates at any
// priority must be reviewed. The scanner retains all candidates in its reports.
func ResolveName(name string) string {
	if name == "" || len(name) > 4096 {
		return ""
	}
	codes := parseCatalog(name, "", standardRules)
	a, multi := distinct(codes)
	if multi || lowerConflict(codes, a) || strings.HasPrefix(a.ID, "DATE-") {
		return ""
	}
	return a.ID
}
func LoadRules(bin string) error {
	if err := loadLocalCatalog(bin, os.Stdout); err != nil {
		resetCatalog()
		return err
	}
	return nil
}

// Leading zeroes can be added to a product number, but never to the
// provider-specific date codes or to the series prefix.
func MatchKey(id string) string {
	id = strings.ToUpper(id)
	if strings.Count(id, "-") != 1 {
		return id
	}
	pre, num, _ := strings.Cut(id, "-")
	v := strings.TrimLeft(num, "0")
	if v == "" {
		return id
	}
	return pre + "-" + v
}

// InputID handles a bare catalog ID and a pasted video or subtitle basename.
// Keep explicit provider IDs intact, including date-based formats.
func InputID(raw string) string {
	name := filepath.Base(strings.Trim(strings.TrimSpace(raw), "\""))
	if IsVideo(name) {
		name = strings.TrimSuffix(name, filepath.Ext(name))
	}
	switch strings.ToLower(filepath.Ext(name)) {
	case ".srt", ".ass", ".ssa", ".vtt", ".nfo":
		name = strings.TrimSuffix(name, filepath.Ext(name))
	}
	exact := strings.ToUpper(norm(name))
	if alias := catalogAliases[exact]; alias != "" && SupportedID.MatchString(alias) {
		return alias
	}
	if id := ResolveName(name); SupportedID.MatchString(id) {
		return id
	}
	if SupportedID.MatchString(exact) && len(parseCatalog(name, "", standardRules)) == 0 {
		return exact
	}
	return ""
}
