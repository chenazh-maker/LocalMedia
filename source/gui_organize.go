package main

import (
	"fmt"
	"localmedia/dedup"
	"localmedia/folder"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

func guiOrganize(q guiRequest, bin, base string) (*guiPlan, error) {
	roots := q.Roots
	if q.Op == "folder" {
		roots = []string{q.Root}
	} else if q.Op != "dedup" {
		return nil, fmt.Errorf("未知整理请求")
	}
	if len(roots) == 0 {
		return nil, fmt.Errorf("请先选择扫描目录")
	}
	logs := filepath.Join(base, "记录")
	for _, root := range roots {
		if !filepath.IsAbs(root) || dedup.Overlap(root, base) || dedup.Overlap(root, bin) {
			return nil, fmt.Errorf("请选择与程序和本机资料分离的绝对目录")
		}
		real, e := filepath.EvalSymlinks(root)
		if e != nil {
			return nil, e
		}
		if !strings.EqualFold(filepath.Clean(root), real) || !dedup.PlainDir(root) {
			return nil, fmt.Errorf("目录不可用或被重定向，请选择普通目录")
		}
	}
	if err := dedup.LocalDir(logs); err != nil {
		return nil, fmt.Errorf("无法使用本机记录目录：%w", err)
	}
	if err := dedup.LoadRules(bin); err != nil {
		return nil, err
	}
	if q.Op == "folder" {
		return guiPreviewMoves(q.Root, logs)
	}
	if q.Mode == "" {
		q.Mode = "修改时间"
	}
	last := -1
	report, err := dedup.CompareScoped(roots, q.Mode, q.Suffix, q.Scope, func(a []*dedup.Entry) { applyPins(base, a) }, func(n int) bool {
		if n != last && n%50 == 0 {
			guiProgress(n, 0, fmt.Sprintf("正在查重 · 已识别 %d 个文件", n))
			last = n
		}
		return !guiStopped()
	})
	if err != nil {
		return nil, err
	}
	if guiStopped() {
		return nil, fmt.Errorf("查重已停止")
	}
	guiProgress(len(report.All), len(report.All), "正在生成查重报告")
	dir, err := newReport(logs)
	if err != nil {
		return nil, err
	}
	if err = dedup.ExportComparison(dir, report); err != nil {
		return nil, fmt.Errorf("无法保存查重报告：%w", err)
	}
	v := guiResult{Kind: "dedup", Dir: dir, Rows: []guiRow{}, Message: report.ScopeName + fmt.Sprintf("%d 个文件 · 重复 %d 组 · 跨目录 %d 组 · 单独存在 %d 条 · 待核对 %d 条 · 扫描异常 %d 条。仅按%s比较，不判断文件内容。", len(report.All), report.GroupCount, report.BothCount, len(report.Unique), len(report.Review), len(report.Errors), q.Mode)}
	for i, bad := range report.Errors {
		if len(bad) < 3 {
			continue
		}
		v.Rows = append(v.Rows, guiRow{Key: fmt.Sprintf("err%d", i), Name: filepath.Base(bad[1]), Path: bad[1], State: "扫描异常", Reason: bad[2], Detail: bad[0], Review: true})
	}
	// A duplicate can also require manual review. Preserve both properties
	// but present each individual file just once, with related names together.
	seen := map[*dedup.Entry]bool{}
	add := func(x *dedup.Entry, group string) {
		if seen[x] {
			return
		}
		seen[x] = true
		state := group
		if x.Reason != "" {
			state = "待核对"
		}
		stamp := x.M
		if q.Mode == "创建时间" {
			stamp = x.C
		}
		date := "未知"
		if !stamp.IsZero() {
			date = stamp.Local().Format(time.DateTime)
		}
		info := []string{group, x.Site, q.Mode + " " + date, fmt.Sprintf("%d 字节", x.Size)}
		if x.Source != "" {
			info = append(info, x.Source)
		}
		if x.RuleEvidence != "" {
			info = append(info, x.RuleEvidence)
		}
		if len(x.CandidateIDs) > 1 {
			info = append(info, "候选 "+strings.Join(x.CandidateIDs, " / "))
		}
		v.Rows = append(v.Rows, guiRow{Key: "d" + strconv.Itoa(len(v.Rows)), ID: x.ID, Name: filepath.Base(x.Path), Path: x.Path, State: state, Reason: x.Reason, Action: x.Status, Detail: strings.Join(info, " · "), Review: x.Reason != "", Group: group})
	}
	for _, x := range report.Duplicates {
		add(x, "重复影片")
	}
	for _, x := range report.Review {
		add(x, "待核对")
	}
	for _, x := range report.All {
		add(x, "单独存在")
	}
	return &guiPlan{View: v}, nil
}

func guiPreviewMoves(root, logs string) (*guiPlan, error) {
	guiProgress(0, 0, "核对当前层视频、目标目录和附件")
	dir, err := newReport(logs)
	if err != nil {
		return nil, err
	}
	plan, err := folder.PrepareMoves(root, dir)
	if err != nil {
		return nil, err
	}
	v := guiResult{Kind: "folder", Dir: dir, Rows: []guiRow{}}
	allowed := map[string]int{}
	for i, x := range plan.Rows() {
		row := guiRow{Key: "m" + strconv.Itoa(i), Name: filepath.Base(x.Source), ID: dedup.InputID(filepath.Base(x.Source)), Path: x.Source, Target: x.Destination, Detail: "目标文件夹 " + filepath.Base(filepath.Dir(x.Destination)), Can: x.Reason == "", State: "拟移动", Action: "新建同名文件夹并移动", Reason: x.Reason}
		if row.Can {
			allowed[row.Key] = i
		} else {
			row.State = "跳过"
			row.Action = "保留原文件"
			row.Review = true
		}
		v.Rows = append(v.Rows, row)
	}
	v.Message = fmt.Sprintf("当前层共 %d 个视频 · 可移动 %d 个 · 跳过 %d 个。核对源和目标后逐项勾选，移动保留原文件名。", len(v.Rows), len(allowed), len(v.Rows)-len(allowed))
	p := &guiPlan{View: v}
	if len(allowed) == 0 {
		return p, nil
	}
	p.View.Confirm = "确认移动所选视频"
	p.Commit = func(confirm guiRequest) (guiResult, error) {
		if !confirm.Confirm || len(confirm.Keys) == 0 {
			return guiResult{}, fmt.Errorf("未核对并确认所选视频，未移动")
		}
		indices := make([]int, 0, len(confirm.Keys))
		chosen := map[int]bool{}
		for _, key := range confirm.Keys {
			i, ok := allowed[key]
			if !ok || chosen[i] {
				return guiResult{}, fmt.Errorf("勾选目标无效或重复，请重新预览")
			}
			indices = append(indices, i)
			chosen[i] = true
		}
		result := guiResult{Kind: "result", Dir: dir, Rows: append([]guiRow(nil), v.Rows...)}
		for i := range result.Rows {
			r := &result.Rows[i]
			if r.Can {
				r.Action = "保留原文件"
				if chosen[i] {
					r.State = "未执行"
				} else {
					r.State = "未选择"
				}
			}
			r.Can = false
		}
		moved := 0
		attempted := false
		err := plan.Commit(indices, func(i, n int) error {
			if guiStopped() {
				return fmt.Errorf("用户停止，未继续移动")
			}
			guiProgress(i, n, fmt.Sprintf("确认身份并移动 %d / %d", i, n))
			return nil
		}, func(i int, state, detail string) {
			attempted = true
			row := &result.Rows[i]
			row.Reason = detail
			row.State = state
			row.Action = state
			if state == "成功" {
				row.State = "已移动"
				row.Action = "已核验目标文件"
				moved++
			} else {
				row.Review = true
			}
		})
		result.Message = fmt.Sprintf("已移动并核验 %d / %d 个视频。", moved, len(indices))
		if err != nil {
			if !attempted {
				return guiResult{}, err
			}
			result.Message += "已停止，请核对执行记录。" + err.Error()
		}
		return result, nil
	}
	return p, nil
}
