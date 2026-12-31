package dedup

import (
	"crypto/sha256"
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var ltxRE = regexp.MustCompile(`(?i)LTXD?`)
var ltxPrefix = regexp.MustCompile(`^[-_. ]*[0-9]{2,9}`)
var linkedPrefix = regexp.MustCompile(`(?i)^([a-z]{2,12})[-_. ]*[0-9]{2,7}`)
var tagAfterCode = regexp.MustCompile(`(?i)[0-9]{2,9}(?:UC|CHS|CHT|C|U)?$`)

// Mask tag bytes on the recognition copy, never on a filesystem path.
func maskPersonal(s string) string {
	if !strings.Contains(strings.ToUpper(s), "LTX") {
		return s
	}
	b := []byte(s)
	for _, m := range ltxRE.FindAllStringIndex(s, -1) {
		i, j := m[0], m[1]
		if i > 0 && asciiAlnum(s[i-1]) && !tagAfterCode.MatchString(s[:i]) {
			continue
		}
		if ltxPrefix.MatchString(s[j:]) && (i == 0 || !tagAfterCode.MatchString(s[:i])) {
			continue
		}
		if j < len(s) && asciiAlnum(s[j]) {
			a := linkedPrefix.FindStringSubmatch(s[j:])
			if len(a) == 0 || !catalogPrefixes[strings.ToUpper(a[1])] || catalogPrefixes["LTX"+strings.ToUpper(a[1])] {
				continue
			}
		}
		copy(b[i:j], spaces(s[i:j]))
	}
	return string(b)
}

var partSuffix = regexp.MustCompile(`(?i)^(.*?)(?:[ ._\-\[【(]*)(?:(part|pt|cd|disc|disk)[ ._\-]*([0-9]{1,2})|([上中下])([部集篇卷])|第([0-9]{1,2})([部集段])|[ ._\-]+([ab]|[0-9]{1,2}))[\]】)]*([ ._\-]*(?:8k|4k|2k|1080p|2160p|4320p))?$`)

// PartSet accepts only a single family, shared stem, extension and quality,
// numbered continuously from 1. The returned paths always retain their spelling.
func PartSet(paths []string) (ordered []string, stem string, ok bool) {
	n := len(paths)
	if n < 2 || n > 99 {
		return
	}
	order := make([]string, n)
	key := ""
	// Preserve quality evidence before RecognitionCopy masks standalone labels.
	resolution := ""
	for _, p := range paths {
		ext := filepath.Ext(p)
		tag := strings.ToUpper(strings.Join(qualityLabel.FindAllString(norm(strings.TrimSuffix(filepath.Base(p), ext)), -1), " "))
		if key != "" && tag != resolution {
			return
		}
		resolution = tag
		raw := strings.TrimRight(strings.TrimSpace(RecognitionCopy(strings.TrimSuffix(filepath.Base(p), ext))), " ._-")
		m := partSuffix.FindStringSubmatch(raw)
		if m == nil {
			return
		}
		base := strings.TrimRight(m[1], " ._-")
		family := strings.ToUpper(m[2])
		num, _ := strconv.Atoi(m[3])
		switch {
		case m[4] != "":
			family = "中文" + m[5]
			if n > 3 {
				return
			}
			switch m[4] {
			case "上":
				num = 1
			case "中":
				if n != 3 {
					return
				}
				num = 2
			case "下":
				num = n
			}
		case m[6] != "":
			family = "第" + m[7]
			num, _ = strconv.Atoi(m[6])
		case m[8] != "":
			family = "数字"
			num, _ = strconv.Atoi(m[8])
			if m[8] == "A" || m[8] == "B" || m[8] == "a" || m[8] == "b" {
				family = "AB"
				num = 1
				if strings.EqualFold(m[8], "B") {
					num = 2
				}
			}
			// A pair of bare film IDs such as ABC-01 and ABC-02 is never a split.
			if len(parseCatalog(base, "", standardRules)) == 0 {
				return
			}
		}
		if num < 1 || num > n || order[num-1] != "" {
			return
		}
		k := strings.ToUpper(strings.Join([]string{filepath.Dir(p), base, family, m[9], ext}, "\x00"))
		if key == "" {
			key = k
			stem = base
		} else if k != key {
			return
		}
		order[num-1] = p
	}
	return order, stem, true
}

func PartStamp(path string, size int64, mod time.Time) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprintf("%s\x00%d\x00%d", path, size, mod.UnixNano()))))
}
func joinMediaParts(entries []*Entry, root string, known map[string]bool) []*Entry {
	groups := map[string][]string{}
	byPath := map[string]*Entry{}
	for _, e := range entries {
		d := filepath.Dir(e.Path)
		groups[d] = append(groups[d], e.Path)
		byPath[e.Path] = e
	}
	linkSiblingParts(groups, byPath, root, known)
	skip := map[string]bool{}
	for d, paths := range groups {
		if len(paths) < 2 {
			continue
		}
		order, stem, ok := PartSet(paths)
		if !ok {
			continue
		}
		leader := byPath[order[0]]
		trial := &Entry{Path: filepath.Join(d, stem+".mp4"), Size: leader.Size}
		identify(trial, root, known)
		if trial.ID == "" || trial.Reason != "" || len(trial.CandidateIDs) != 1 || trial.FolderFallback && !samePath(trial.FolderAnchor, d) {
			continue
		}
		names := []string{}
		for _, p := range order {
			if byPath[p].Size <= 0 {
				ok = false
				break
			}
			names = append(names, filepath.Base(p))
			trial.PartProof += PartStamp(p, byPath[p].Size, byPath[p].M)
		}
		if !ok {
			continue
		}
		trial.Path = leader.Path
		trial.Size = leader.Size
		trial.M = leader.M
		trial.C = leader.C
		trial.Root = leader.Root
		trial.Rel = leader.Rel
		trial.Site = leader.Site
		trial.MediaNotice = strings.TrimSpace(trial.MediaNotice + fmt.Sprintf(" 同一影片共 %d 段，共用一份 NFO 和封面：%s", len(order), strings.Join(names, " / ")))
		*leader = *trial
		for _, p := range order[1:] {
			skip[p] = true
		}
	}
	out := make([]*Entry, 0, len(entries))
	for _, e := range entries {
		if !skip[e.Path] {
			out = append(out, e)
		}
	}
	return out
}

// A sibling set has one independently owned video per matching child directory.
// Never scan the parent of the chosen root. Retain per-directory write checks.
func linkSiblingParts(groups map[string][]string, byPath map[string]*Entry, root string, known map[string]bool) {
	buckets := map[string][]*Entry{}
	for dir, paths := range groups {
		if samePath(dir, root) {
			continue
		}
		for _, path := range paths {
			e := byPath[path]
			if e.ID == "" {
				continue
			}
			key := strings.ToUpper(filepath.Dir(dir)) + "\x00" + e.ID
			buckets[key] = append(buckets[key], e)
		}
	}
	for _, set := range buckets {
		if len(set) < 2 || len(set) > 99 {
			continue
		}
		virtual := make([]string, 0, len(set))
		members := map[string]*Entry{}
		for _, e := range set {
			d := filepath.Dir(e.Path)
			name := filepath.Base(e.Path)
			videoStem := strings.TrimSuffix(name, filepath.Ext(name))
			if len(groups[d]) != 1 || e.Size <= 0 || e.FolderFallback || len(e.CandidateIDs) != 1 || e.CandidateIDs[0] != e.ID ||
				(e.Reason != "" && e.Reason != partBlock) || !strings.EqualFold(norm(filepath.Base(d)), norm(videoStem)) {
				break
			}
			v := filepath.Join(filepath.Dir(d), name)
			virtual = append(virtual, v)
			members[v] = e
		}
		if len(virtual) != len(set) {
			continue
		}
		order, stem, ok := PartSet(virtual)
		if !ok || stem == "" {
			continue
		}
		trial := &Entry{Path: filepath.Join(filepath.Dir(order[0]), stem+filepath.Ext(order[0])), Size: 1}
		identify(trial, root, known)
		if trial.ID != set[0].ID || trial.FolderFallback || trial.Reason != "" || len(trial.CandidateIDs) != 1 {
			continue
		}
		for i, p := range order {
			e := members[p]
			e.Reason = ""
			e.SiblingKey = order[0]
			e.Segment = fmt.Sprintf("第%d/%d段", i+1, len(order))
			e.MediaNotice = strings.TrimSpace(e.MediaNotice + " " + e.Segment + " · 并列分段目录，按本段目录单独处理资料")
		}
	}
}

func (e *Entry) DisplayID() string {
	return strings.TrimSpace(e.ID + " " + e.Segment)
}
