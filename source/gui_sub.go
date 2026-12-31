package main

import (
	"encoding/json"
	"fmt"
	"localmedia/dedup"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const guiSubNotice = "仅比较外挂字幕时间轴，未核实音画同步。"

// Keep paths, original hashes and subtitle bytes in the backend. The client
// can select only a row and one of its already parsed candidate numbers.
type guiSubTask struct {
	targets                    []*dedup.Entry
	durations                  map[*subRow]int64
	mode, root, bin, dir, base string
	rows                       []*subRow
	sources                    map[string]subLocalFile
	media, report              os.FileInfo
}

func guiSub(q guiRequest, bin, base string) (*guiPlan, error) {
	return guiSubPlan(q, bin, base, []*subProvider{{name: "迅雷"}, {name: "SubtitleCat"}})
}

func guiSubPlan(q guiRequest, bin, base string, providers []*subProvider) (*guiPlan, error) {
	switch q.Mode {
	case "1", "3", "4", "6":
		if !q.Online {
			return nil, fmt.Errorf("请先允许本轮向迅雷和 SubtitleCat 提交番号")
		}
	case "2", "5":
		// Offline by definition, regardless of the general network setting.
	default:
		return nil, fmt.Errorf("未知字幕操作")
	}
	logs := filepath.Join(base, "记录")
	if !subPlain(logs) {
		return nil, fmt.Errorf("本机记录目录不可用，未处理字幕")
	}
	if e := dedup.LocalDir(logs); e != nil {
		return nil, e
	}
	task := &guiSubTask{durations: map[*subRow]int64{}, mode: q.Mode, bin: bin, base: base}
	var err error
	var files []subLocalFile
	if q.Mode == "3" {
		if err = dedup.LoadRules(bin); err != nil {
			return nil, err
		}
		id := dedup.InputID(q.Query)
		if !supported.MatchString(id) {
			return nil, fmt.Errorf("请输入可唯一识别的番号或文件名")
		}
		task.rows = []*subRow{{No: 1, ID: id, State: "缺失"}}
	} else {
		if !filepath.IsAbs(q.Root) || dedup.Overlap(base, q.Root) {
			return nil, fmt.Errorf("请选择独立的影片目录")
		}
		task.root = filepath.Clean(q.Root)
		if task.media, err = guiSubDirectory(task.root); err != nil {
			return nil, err
		}
		task.targets = q.targets
		var rows []*subRow
		var e error
		if q.checked != nil {
			rows, e = subRowsForReport(q.checked)
		} else {
			rows, e = reviewSubScan(task.root, bin, base)
		}
		if e != nil {
			return nil, e
		}
		var retry map[string]bool
		if q.Mode == "6" {
			if retry, err = subPrevious(logs, task.root); err != nil {
				return nil, err
			}
		}
		for _, x := range rows {
			if q.scope != nil && !q.scope[x.Video] && !q.scope[filepath.Dir(x.Video)] {
				continue
			}
			if q.Mode == "4" && !strings.EqualFold(q.Key, x.Video) || q.Mode == "6" && !retry[strings.ToLower(x.Video)] {
				continue
			}
			x.No = len(task.rows) + 1
			task.rows = append(task.rows, x)
		}
		if q.Mode == "4" && len(task.rows) != 1 {
			return nil, fmt.Errorf("请重新检查外挂字幕并选择一个视频")
		}
		if len(task.rows) == 0 {
			return &guiPlan{View: guiResult{Kind: "result", Message: "该目录没有符合条件的视频。"}}, nil
		}
		if q.Mode == "5" {
			if !filepath.IsAbs(q.Source) || dedup.Overlap(q.Source, base) || dedup.Overlap(q.Source, bin) {
				return nil, fmt.Errorf("请另选字幕来源目录，避开程序和本机资料")
			}
			if files, err = subIndex(q.Source); err != nil {
				return nil, err
			}
			task.sources = make(map[string]subLocalFile, len(files))
			for _, f := range files {
				task.sources[f.origin()] = f
			}
		}
		for i, x := range task.rows {
			if guiStopped() {
				return nil, fmt.Errorf("已停止检查，未写入字幕")
			}
			guiProgress(i+1, len(task.rows), "检查外挂字幕 "+x.label())
			x.inspect(q.Mode == "4")
			if q.Duration && x.Block == "" {
				task.durations[x] = videoDuration(x.Video, x.Stamp)
			}
		}
	}
	groups := map[string][]*subRow{}
	for _, x := range task.rows {
		if x.State == "缺失" {
			groups[x.ID] = append(groups[x.ID], x)
		}
	}
	found := map[string][]subResult{}
	hasOptions := false
	for i, x := range task.rows {
		if q.Mode == "2" || x.State != "缺失" {
			continue
		}
		if guiStopped() {
			return nil, fmt.Errorf("已停止匹配，未写入字幕")
		}
		guiProgress(i+1, len(task.rows), "匹配字幕 "+x.label())
		if _, ok := found[x.ID]; !ok {
			if q.Mode == "5" {
				found[x.ID] = subLocal(files, x.ID)
			} else {
				found[x.ID] = subSearch(providers, x.ID, liveProgress{}, groups[x.ID]...)
			}
		}
		x.rank(found[x.ID])
		hasOptions = hasOptions || len(x.Options) > 0
	}
	if guiStopped() {
		return nil, fmt.Errorf("已停止，未写入字幕")
	}
	subCheckBatch(task.rows)
	if err = dedup.LocalDir(logs); err != nil {
		return nil, err
	}
	if task.dir, err = newReport(logs); err != nil {
		return nil, err
	}
	if task.report, err = guiSubDirectory(task.dir); err != nil {
		return nil, err
	}
	if q.Mode == "3" {
		task.rows[0].Target = filepath.Join(task.dir, task.rows[0].ID+subExtension())
	}
	if !hasOptions {
		return &guiPlan{View: task.finish()}, nil
	}
	// The GUI itself is the candidate comparison. The legacy HTML tells
	// users to press console menu numbers and is not a GUI control.
	if err = subExcel(task.dir, "字幕预览", task.rows); err != nil {
		return nil, err
	}
	view := guiResult{Kind: "sub", Dir: task.dir, Message: guiSubNotice + " 请核对候选及写入目标。", Confirm: "只新增所选字幕"}
	if q.Mode == "3" {
		view.Confirm = "仅保存到本机记录"
	}
	if q.Mode == "4" {
		view.Message += " 请手动选择一份字幕。"
		if task.rows[0].Old != "" {
			view.Confirm = "备份并替换这份 SRT"
		}
	}
	view.Rows = task.display(true)
	return &guiPlan{View: view, Commit: task.commit, ReadSub: task.samples}, nil
}

func guiSubOption(r *subRow, index int) guiOption {
	o := r.Options[index-1]
	risk := subRiskDisplay(r, o)
	review := r.Review || risk != ""
	if r.Review && risk == "" {
		risk = r.Reason
	}
	name := fmt.Sprintf("%s · %d 条 · %s", o.Source, o.Count, o.Span)
	if index == r.Pick {
		name = "推荐 · " + name
	}
	if review {
		name = "需核对 · " + name
	}
	detail := strings.TrimSpace(strings.Join([]string{risk, subDifference(r, o) + " · " + o.Format, subCandidatePath(o), o.First, o.Middle, o.Last}, "\n"))
	return guiOption{Index: index, Name: name, Detail: detail, Review: review, Disabled: r.Video != "" && subSegment(o.Name, r.Parts) != r.Part}
}

func (t *guiSubTask) display(preview bool) []guiRow {
	rows := make([]guiRow, 0, len(t.rows))
	for _, r := range t.rows {
		g := guiRow{Multi: r.multi && t.mode != "3" && t.mode != "2", Key: strconv.Itoa(r.No), ID: r.ID, Name: filepath.Base(r.Video), Path: r.Video, Group: r.Segment,
			Target: r.Target, Old: r.Old, State: r.State, Reason: r.Reason, Detail: strings.TrimSpace(r.Info + " " + r.Conflict), Review: r.Review || r.ExistingIssue != ""}
		if ms, ok := t.durations[r]; ok {
			g.Detail += " · " + durationHint(ms, 0)
		}
		if r.Video == "" {
			g.Name = r.ID
		}
		if r.ExistingIssue != "" && !strings.Contains(g.Reason, r.ExistingIssue) {
			g.Reason = strings.TrimSpace(g.Reason + " " + r.ExistingIssue)
		}
		if t.mode == "2" {
			g.Can = true
			g.Action = "仅检查"
			if ms, ok := t.durations[r]; ok {
				var end int64
				if r.Old != "" && subSide(r.Old) && subPlain(filepath.Dir(r.Old)) {
					if b, err := readSmall(r.Old, subCap); err == nil {
						if old, er := subRead(b, "本机", filepath.Base(r.Old), true); er == nil {
							end = old.End
						}
					}
				}
				g.Action = durationHint(ms, end)
			}
		}
		if preview && len(r.Options) > 0 {
			g.Can = true
			g.Action = "新增 SRT"
			if t.mode == "3" {
				g.Action = "仅保存到本机记录"
			}
			if r.Old != "" {
				g.Action = "备份并替换 SRT"
				g.Detail = "备份至 " + filepath.Join(t.dir, "原件备份", filepath.Base(r.Old)) + " " + g.Detail
			}
			for i := range r.Options {
				o := guiSubOption(r, i+1)
				if ms, ok := t.durations[r]; ok {
					o.Detail = durationHint(ms, r.Options[i].End) + "\n" + o.Detail
				}
				g.Options = append(g.Options, o)
			}
			if t.mode != "4" && !r.Review && r.picked() != nil {
				g.Pick = r.Pick
				g.Selected = true
			}
		} else if r.State == "已写入" {
			g.Action = r.picked().Source + " · " + r.picked().Span
			if r.Old != "" {
				g.Detail = "备份 " + filepath.Join(t.dir, "原件备份", filepath.Base(r.Old))
			}
		}
		rows = append(rows, g)
	}
	return rows
}

// On Windows os.Stat may look up file IDs lazily at the first SameFile
// comparison. Read identity from a directory handle while still previewing.
func guiSubDirectory(path string) (os.FileInfo, error) {
	if !subPlain(path) {
		return nil, fmt.Errorf("目录不可用或包含重解析点")
	}
	d, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer d.Close()
	return d.Stat()
}

func guiSubSameDir(path string, original os.FileInfo) bool {
	if !subPlain(path) {
		return false
	}
	now, err := os.Stat(path)
	return err == nil && os.SameFile(original, now)
}

func (t *guiSubTask) commit(q guiRequest) (guiResult, error) {
	if !q.Confirm || len(q.Keys) == 0 {
		return guiResult{}, fmt.Errorf("请勾选并确认要写入的字幕")
	}
	selected := map[*subRow]int{}
	for _, key := range q.Keys {
		n, e := strconv.Atoi(key)
		if e != nil || n < 1 || n > len(t.rows) || strconv.Itoa(n) != key {
			return guiResult{}, fmt.Errorf("无效的字幕目标")
		}
		r := t.rows[n-1]
		pick, ok := q.Picks[key]
		if !ok && t.mode != "4" && !r.Review {
			pick = r.Pick
		}
		if selected[r] != 0 || pick < 1 || pick > len(r.Options) || r.Block != "" || r.Failed || (r.Old != "" && t.mode != "4") {
			return guiResult{}, fmt.Errorf("请为 %s 选择一份可用字幕", r.label())
		}
		o := guiSubOption(r, pick)
		if o.Disabled || o.Review && !q.Manual {
			return guiResult{}, fmt.Errorf("请核对 %s 的候选风险后再确认", r.label())
		}
		selected[r] = pick
	}
	if !guiSubSameDir(t.dir, t.report) || dedup.LocalDir(t.dir) != nil {
		return guiResult{}, fmt.Errorf("记录目录已变化，请重新预览")
	}
	// A selected file may still exist after its segment group or recognition
	// has changed. Rescan once per batch, then retain commit's per-file checks.
	if t.mode != "3" {
		if !guiSubSameDir(t.root, t.media) {
			return guiResult{}, fmt.Errorf("影片目录已变化，请重新扫描")
		}
		var fresh []*subRow
		var err error
		if len(t.targets) > 0 {
			rep, e := dedup.MediaTargets(t.root, t.bin, t.targets, false, func(int) bool { return !guiStopped() })
			if e != nil {
				return guiResult{}, e
			}
			applyPins(t.base, rep.All)
			fresh, err = subRowsForReport(rep)
		} else {
			fresh, err = reviewSubScan(t.root, t.bin, t.base)
		}
		if err != nil {
			return guiResult{}, err
		}
		byVideo := map[string]*subRow{}
		for _, x := range fresh {
			byVideo[x.Video] = x
		}
		for r := range selected {
			v := byVideo[r.Video]
			if v == nil || v.multi != r.multi || v.ID != r.ID || v.Stamp != r.Stamp || v.Block != "" || v.Segment != r.Segment || v.group != r.group || v.fromNFO != r.fromNFO {
				return guiResult{}, fmt.Errorf("%s 的归属或分段已变化，请重新扫描", r.label())
			}
		}
	}
	for i, r := range t.rows {
		pick := selected[r]
		if pick == 0 {
			r.Pick = 0
			if len(r.Options) > 0 && !r.Review {
				r.State = "已跳过"
				r.Reason = "未勾选"
			}
			continue
		}
		if guiStopped() {
			r.Pick = 0
			r.State = "已停止"
			r.Reason = "未开始写入"
			continue
		}
		guiProgress(i+1, len(t.rows), "写入并回读字幕 "+r.label())
		opt := guiSubOption(r, pick)
		r.Manual = t.mode == "4" || pick != r.Pick || opt.Review
		r.Pick = pick
		if r.Manual {
			r.Reason = strings.TrimSpace("手选 " + subRiskDisplay(r, r.picked()))
			if opt.Review {
				r.Review = true
				r.Reason += " · 已手动确认风险"
			}
		}
		if err := t.write(r); err != nil {
			r.State = "写入失败"
			r.Failed = true
			r.Reason = err.Error()
		} else {
			r.State = "已写入"
		}
	}
	return t.finish(), nil
}

func (t *guiSubTask) write(r *subRow) error {
	if !guiSubSameDir(t.dir, t.report) {
		return fmt.Errorf("本机记录目录已变化")
	}
	if t.mode != "3" && !guiSubSameDir(t.root, t.media) {
		return fmt.Errorf("影片目录已变化")
	}
	if t.mode == "5" {
		o := r.picked()
		f, ok := t.sources[o.Origin]
		if !ok {
			return fmt.Errorf("本地候选不存在")
		}
		b, err := f.read()
		if err != nil {
			return err
		}
		now, err := subRead(b, "本地", f.name, false)
		if err != nil || now.Hash != o.Hash {
			return fmt.Errorf("本地候选已变化，请重新匹配")
		}
	}
	return r.commit(t.dir)
}

func (t *guiSubTask) finish() guiResult {
	out := guiResult{Kind: "result", Dir: t.dir, Rows: t.display(false)}
	retry := subRetry{Root: t.root}
	saved, downloaded, kept, failed, stopped := 0, 0, 0, 0, 0
	for _, r := range t.rows {
		if r.State == "已写入" {
			saved++
			if subOnlineSaved(r) {
				downloaded++
			}
		} else if r.Old != "" {
			kept++
		} else {
			retry.Paths = append(retry.Paths, r.Video)
		}
		if r.Failed {
			failed++
		}
		if r.State == "已停止" {
			stopped++
		}
	}
	out.Message = fmt.Sprintf("共 %d 项，保留已有 %d 项，已写入 %d 项，缺失或待处理 %d 项。", len(t.rows), kept, saved, len(retry.Paths))
	if t.mode == "2" {
		out.Message = fmt.Sprintf(subtitleLabel("离线检查 %d 项，已有外挂中文 %d 项，缺失或待核对 %d 项。"), len(t.rows), kept, len(retry.Paths))
	}
	if downloaded > 0 {
		out.Message += fmt.Sprintf("已下载并回读 %d 项。", downloaded)
	}
	if failed > 0 {
		out.Message += fmt.Sprintf("失败 %d 项，请查看原因。", failed)
	}
	if stopped > 0 {
		out.Message += fmt.Sprintf("已停止 %d 项。", stopped)
	}
	out.Message += guiSubNotice
	if !guiSubSameDir(t.dir, t.report) || dedup.LocalDir(t.dir) != nil {
		out.Message += "记录目录已变化，未保存结果报告或重试清单。"
		return out
	}
	if t.mode == "1" || t.mode == "6" {
		b, err := json.Marshal(retry)
		if err == nil {
			err = createOnly(filepath.Join(t.dir, retryFile()), b)
		}
		if err != nil {
			out.Message += "重试清单保存失败。" + err.Error()
		}
	}
	if err := subExcel(t.dir, "字幕处理报告", t.rows); err != nil {
		out.Message += "结果报告保存失败。" + err.Error()
	}
	return out
}
