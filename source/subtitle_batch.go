package main

import (
	"fmt"
	"sort"
	"strings"
)

// The same ID may have several copies or versions. Only different IDs or
// different segments conflict. A result can be shared by several rows.
func subOwners(rows []*subRow) map[string]string {
	owners := map[string]map[string]bool{}
	for _, r := range rows {
		if r.ID == "" {
			continue
		}
		for _, o := range r.Options {
			if o.Hash == "" || subSegment(o.Name, r.Parts) != r.Part {
				continue
			}
			if owners[o.Hash] == nil {
				owners[o.Hash] = map[string]bool{}
			}
			label := r.ID
			if r.Part > 0 {
				label += fmt.Sprintf(" 第%d段", r.Part)
			}
			owners[o.Hash][label] = true
		}
	}
	conflict := map[string]string{}
	for hash, ids := range owners {
		if len(ids) < 2 {
			continue
		}
		labels := make([]string, 0, len(ids))
		for id := range ids {
			labels = append(labels, id)
		}
		sort.Strings(labels)
		if len(labels) > 4 {
			labels = append(labels[:4], fmt.Sprintf("等 %d 项", len(labels)))
		}
		conflict[hash] = "相同字幕对应多个番号或分段 · " + strings.Join(labels, " / ")
	}
	return conflict
}

// Only rerank a previously selected result if a duplicate was ruled out.
// Keep all original option numbers for the comparison page and manual picks.
func subCheckBatch(rows []*subRow) {
	dup := subOwners(rows)
	if len(dup) == 0 {
		return
	}
	for _, r := range rows {
		var safe []subResult
		var reasons []string
		for i, o := range r.Options {
			if note := dup[o.Hash]; note != "" {
				o.Collision = note
				reasons = append(reasons, fmt.Sprintf("候选 %d %s", i+1, note))
			} else {
				safe = append(safe, subResult{o: o})
			}
		}
		if len(reasons) == 0 {
			continue
		}
		r.Conflict = strings.Join(reasons, " · ")
		if o := r.picked(); o == nil || o.Collision == "" {
			continue
		}
		r.Pick = 0
		if len(safe) > 0 {
			trial := &subRow{Video: r.Video, ID: r.ID, Part: r.Part, Parts: r.Parts, Segment: r.Segment}
			trial.rank(safe)
			if replacement := trial.picked(); replacement != nil && !trial.Review {
				for i, c := range r.Options {
					if c == replacement {
						r.Pick = i + 1
						break
					}
				}
			}
		}
		if r.Pick > 0 {
			r.Reason = "已排除跨番号或跨分段重复内容，改用其他匹配候选"
		} else {
			r.Review = true
			r.Reason = "字幕内容重复，需核对归属"
			r.State = "待核对"
		}
		progressAt(r.No, len(rows), r.label()).show("全批复核", r.Reason, r.Conflict)
	}
}
func subDifference(r *subRow, o *subOption) string {
	if o == nil {
		return ""
	}
	span := o.End - o.Start
	detail := "跨度 " + subDur(span)
	if sel := r.picked(); sel != nil && sel != o {
		detail += fmt.Sprintf(" · 与选中字幕末条相差 %.1f 秒", float64(subDiff(sel.End, o.End))/1000)
	}
	return detail
}
func subRiskDisplay(r *subRow, o *subOption) string {
	risk := r.risk(o)
	if o.Collision != "" {
		return strings.TrimSpace(risk + " " + o.Collision)
	}
	return risk
}
func subCandidatePath(o *subOption) string {
	if o.Origin != "" {
		return o.Origin
	}
	return o.Name
}
func subOnlineSaved(r *subRow) bool {
	return r.State == "已写入" && r.picked() != nil && r.picked().Source != "本地"
}
