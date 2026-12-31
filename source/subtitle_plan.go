package main

import (
	"localmedia/dedup"
	"regexp"
	"strconv"
	"strings"
)

var subSegmentRE = regexp.MustCompile(`(?i)(?:^|[ ._\-\[(【])(?:part|pt|cd|disc|disk)[ ._\-]*(\d{1,2})(?:$|[ ._\-\])】])|([上中下])[部集篇卷]|第([0-9]{1,2})[部集段]`)

// A bare number or letter must follow the catalog number. A language tag
// following a dash is common for downloaded SRTs (ABC-123-2-zh-CN.srt).
var subBarePart = regexp.MustCompile(`(?i)\d{2,}[a-z]{0,3}[\]】)]*[ ._\-]+([ab]|0?[1-9]|[1-9]\d)(?:$|[ ._\-\])】])`)

func subSegment(n string, total int) int {
	n = dedup.RecognitionCopy(n)
	a := subSegmentRE.FindStringSubmatch(n)
	if a == nil {
		a = subBarePart.FindStringSubmatch(n)
	}
	if a == nil {
		return 0
	}
	s := strings.ToLower(strings.Join(a[1:], ""))
	switch s {
	case "a", "上":
		return 1
	case "b", "中":
		return 2
	case "下":
		return max(total, 2)
	}
	v, _ := strconv.Atoi(s)
	return v
}

func subDiff(a, b int64) int64 {
	if a > b {
		return a - b
	}
	return b - a
}

func (r *subRow) risk(o *subOption) string {
	part := subSegment(o.Name, r.Parts)
	if r.Part > 0 && part != r.Part {
		return "整片或其他分段字幕，不能直接套用"
	}
	if r.Part == 0 && part > 0 {
		return "疑似分段字幕"
	}
	span := o.End - o.Start
	if span < 600000 {
		return "字幕首末跨度不足 10 分钟"
	}
	if o.MaxGap > max(int64(600000), span/2) {
		return "字幕中间长时间空白，需核对完整性"
	}
	if o.Start > max(int64(300000), o.End/5) {
		return "首条时间明显偏晚，需核对是否为片段"
	}
	return ""
}
func (r *subRow) rank(a []subResult) {
	var valid []int
	var failed, incompatible bool
	var risks []string
	for _, res := range a {
		o := res.o
		// A shared search result is never offered to a different part.
		if o != nil && (r.Video != "" || r.Part > 0) && subSegment(o.Name, r.Parts) != r.Part {
			incompatible = true
			continue
		}
		if res.info != "" {
			r.Info = strings.TrimSpace(r.Info + "  " + res.info)
		}
		failed = failed || res.failed
		if o == nil {
			continue
		}
		r.Options = append(r.Options, o)
		if note := r.risk(o); note != "" {
			risks = append(risks, o.Source+" "+note)
			continue
		}
		if o.Source != "本地" {
			r.Downloaded = true
		}
		valid = append(valid, len(r.Options)-1)

	}
	if len(r.Options) == 0 {
		if incompatible {
			r.Review = true
			r.State = "待核对"
			r.Reason = "仅有整片或其他分段字幕，未套用"
			r.Failed = failed
		} else if failed {
			r.State = "获取失败"
			r.Failed = true
			r.Reason = "详见来源记录"
		} else {
			r.State = "未找到字幕"
			r.Reason = subtitleLabel("没有匹配的中文字幕")
		}
		return
	}
	if len(valid) == 0 {
		r.Review = true
		r.State = "待核对"
		r.Reason = strings.Join(risks, " · ")
		return
	}
	if len(valid) == 1 && r.Video != "" && r.Part == 0 && subSpan(r.Options[valid[0]]) < 20*60*1000 {
		r.State = "待核对"
		r.Review = true
		r.Reason = "仅一份整片候选且字幕跨度不足 20 分钟，可能是片段"
		return
	}
	r.Pick, r.Reason = subConsensus(r.Options, valid)
	if r.Pick == 0 {
		r.State = "待核对"
		r.Review = true
	} else {
		r.State = "待确认"
	}
	if len(risks) > 0 {
		r.Info += "  已排除 " + strings.Join(risks, " · ")
	}
}
