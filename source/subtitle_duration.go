package main

import "strings"

// All times below are parsed from subtitle cues. This comparison never
// opens video files or relies on a media duration.
func subSpan(o *subOption) int64 { return o.End - o.Start }
func subAgreement(a, b *subOption) bool {
	span := max(subSpan(a), subSpan(b))
	return subDiff(a.End, b.End) <= max(int64(120000), span/20) &&
		subDiff(a.Start, b.Start) <= max(int64(90000), span/25) &&
		subDiff(subSpan(a), subSpan(b)) <= max(int64(120000), span/20)
}
func subBetter(a, b *subOption) bool {
	if b == nil {
		return true
	}
	// When timelines are very close, do not reward an extra trailing credit.
	if subDiff(subSpan(a), subSpan(b)) > 15000 {
		return subSpan(a) > subSpan(b)
	}
	if a.Count > b.Count+b.Count/5 {
		return true
	}
	if b.Count > a.Count+a.Count/5 {
		return false
	}
	sa, sb := strings.Contains(a.Format, "繁转简"), strings.Contains(b.Format, "繁转简")
	if sa != sb {
		return !sa
	}
	if a.Count != b.Count {
		return a.Count > b.Count
	}
	return subSpan(a) > subSpan(b)
}

// Count independent matching timelines. Two editions from the same site
// do not outvote the other site. An obvious short excerpt can be dropped.
func subConsensus(options []*subOption, valid []int) (int, string) {
	var longest int64
	for _, i := range valid {
		longest = max(longest, subSpan(options[i]))
	}
	var ok []int
	for _, i := range valid {
		o := options[i]
		if subSpan(o)*2 < longest && o.End <= longest+120000 {
			continue
		}
		ok = append(ok, i)
	}
	if len(ok) == 0 {
		return 0, "没有完整字幕"
	}
	best := 0
	votes := 0
	for _, i := range ok {
		a := options[i]
		sources := map[string]bool{}
		for _, j := range ok {
			b := options[j]
			if subAgreement(a, b) {
				sources[b.Source] = true
			}
		}
		if len(sources) > votes || len(sources) == votes && subBetter(a, options[best]) {
			best = i
			votes = len(sources)
		}
	}
	for _, j := range ok {
		if subAgreement(options[best], options[j]) {
			continue
		}
		support := map[string]bool{}
		for _, i := range ok {
			if subAgreement(options[j], options[i]) {
				support[options[i].Source] = true
			}
		}
		if len(support) >= votes {
			return 0, "多份字幕起止时间或跨度分歧较大，请核对版本"
		}
	}
	if len(valid) > len(ok) {
		return best + 1, "已排除明显短于其他版本的字幕"
	}
	if len(ok) == 1 {
		return best + 1, "仅一份通过检查的字幕"
	}
	return best + 1, "按字幕起止时间、跨度和条数择优"
}
