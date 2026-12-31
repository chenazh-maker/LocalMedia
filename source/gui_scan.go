package main

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"image"
	"localmedia/dedup"
	"os"
	"path/filepath"
	"strings"
)

func (s *guiSession) scan(root string, st os.FileInfo, force bool) (guiResult, error) {
	var r guiResult
	guiProgress(0, 0, "正在读取文件名与目录结构…")
	rep, e := dedup.MediaScanProgress(root, s.bin, func(n int) bool {
		if n%50 == 0 {
			guiProgress(n, 0, fmt.Sprintf("已识别 %d 个文件", n))
		}
		return !guiStopped()
	})
	if e != nil {
		return r, e
	}
	applyPins(s.base, rep.All)
	return s.inspectRows(root, st, rep, force, true)
}
func (s *guiSession) inspectRows(root string, st os.FileInfo, rep *dedup.Report, force, full bool) (guiResult, error) {
	var r guiResult
	names, e := titleMap(s.base)
	if e != nil {
		return r, e
	}
	hist, cached, fresh := prepareHistory(root, s.bin, s.base, rep, names, force, full && !s.flag("仅会话.txt"))
	skip := map[string]bool{}
	for _, v := range rep.All {
		if _, ok := cached[v.Path]; ok {
			skip[v.Path] = true
			if v.PartProof != "" {
				skip[filepath.Dir(v.Path)] = true
			}
		}
	}
	type group struct{ n, has, bad int }
	subs := map[string]*group{}
	englishSubs := map[string]*group{}
	if len(rep.All) > 0 {
		guiProgress(0, 0, "核对中英文外挂字幕…")
		subrows, er := subRowsForReport(rep)
		if er != nil {
			return r, er
		}
		for i, sr := range subrows {
			if guiStopped() {
				return r, fmt.Errorf("已停止扫描")
			}
			guiProgress(i+1, len(subrows), "检查外挂字幕 · "+sr.label())
			if skip[sr.Video] || skip[filepath.Dir(sr.Video)] {
				continue
			}
			// Share directory entries, read-only checks and file bytes only for this pair.
			snapshot := &sideSnapshot{raw: map[string][]byte{}}
			for _, lang := range []string{"zh", "en"} {
				oneRow := *sr
				oneRow.lang = lang
				oneRow.snapshot = snapshot
				sr := &oneRow
				index := subs
				if lang == "en" {
					index = englishSubs
				}
				sr.inspect(false)
				one := &group{n: 1}
				if sr.State == "已有字幕" {
					one.has = 1
				}
				if sr.ExistingIssue != "" || sr.State != "已有字幕" && sr.State != "缺失" {
					one.bad = 1
				}
				index[sr.Video] = one
				k := filepath.Dir(sr.Video)
				g := index[k]
				if g == nil {
					g = &group{}
					index[k] = g
				}
				g.n++
				if sr.ExistingIssue != "" {
					g.bad++
					continue
				}
				switch sr.State {
				case "已有字幕":
					g.has++
				case "缺失":
				default:
					g.bad++
				}
			}
		}
	}
	groups := map[string][]string{}
	all := rep.All
	if !full && len(s.entries) > 0 {
		all = nil
		for _, en := range s.entries {
			all = append(all, en.V)
		}
	}
	for _, v := range all {
		d := filepath.Dir(v.Path)
		if len(groups[d]) < 8 {
			groups[d] = append(groups[d], filepath.Base(v.Path))
		}
	}
	count, files := 0, 0
	seen := map[string]bool{}
	var list []guiEntry
	for i, v := range rep.All {
		if guiStopped() {
			return r, fmt.Errorf("已停止扫描")
		}
		if !subPlain(filepath.Dir(v.Path)) {
			return r, fmt.Errorf("扫描期间目录发生变化")
		}
		recoverID(v)
		guiProgress(i+1, len(rep.All), "核对归属与图片 · "+v.DisplayID())
		row := guiRow{Key: fmt.Sprintf("v%d", i), ID: v.ID, Name: filepath.Base(v.Path), Path: v.Path, Group: v.Segment, Reason: v.Reason, State: "待核对", Sub: "未知", Art: "未知", Action: "未知", Review: true, Detail: strings.TrimSpace(v.Source + "  " + v.RuleEvidence + "  " + v.MediaNotice)}
		row.Neighbors = groups[filepath.Dir(v.Path)]
		row.Multi = len(row.Neighbors) > 1
		row.Independent = v.Solo
		row.Candidates = v.CandidateIDs
		row.Confirmed = v.Pinned != ""
		row.Pinned = v.Pinned
		row.CanReview = mayPin(v)
		row.CanBatch = mayBatch(v)
		if v.SiblingKey == "" || !seen[v.SiblingKey] {
			count++
			seen[v.SiblingKey] = true
		}
		if v.PartProof != "" {
			files += len(v.PartProof) / 64
			row.Group = fmt.Sprintf("共 %d 段", len(v.PartProof)/64)
		} else {
			files++
		}
		if old, hit := cached[v.Path]; hit {
			old.Key = row.Key
			r.Rows = append(r.Rows, old)
			list = append(list, guiEntry{row.Key, v})
			continue
		}
		row.New = fresh[v.Path]
		subkey := v.Path
		if v.PartProof != "" {
			subkey = filepath.Dir(v.Path)
		}
		stateFor := func(g *group, language string) string {
			if g == nil {
				return "未知"
			}
			if g.bad != 0 {
				return "待核对"
			}
			if g.has == g.n {
				return "已有" + language
			}
			if g.has == 0 {
				return "缺" + language
			}
			return fmt.Sprintf("缺%s %d 段", language, g.n-g.has)
		}
		row.SubZH = stateFor(subs[subkey], "中文")
		row.SubEN = stateFor(englishSubs[subkey], "英文")
		projectSub(&row)
		if len(v.CandidateIDs) > 1 {
			row.Detail += " · 候选 " + strings.Join(v.CandidateIDs, " / ")
		}
		check := checkMedia(v)
		if len(check.issues) > 0 {
			row.Reason = check.message()
		}
		if v.Reason == "" && supported.MatchString(v.ID) {
			old, err := inspectFor(v)
			if err == nil {
				row.Action = "缺 NFO"
				row.Art = "缺图"
				row.Old = names[v.ID]
				if old.NFO != "" {
					row.Action = "已有"
					if check.needOriginal {
						row.Action = "缺原名"
					}
					if t, er := inspectTitle(v, false); er == nil {
						_, row.Title = splitNumber(v.ID, t.old)
						row.Original = t.original
						var film Movie
						if xml.Unmarshal(t.raw, &film) == nil {
							row.Plot = film.Plot
							row.Gaps = missingInfo(film, v.ID)
							var a []string
							for _, ac := range film.Actors {
								a = append(a, ac.Name)
							}
							row.Detail = strings.TrimSpace(strings.Join([]string{film.Premiered, film.Studio, strings.Join(a, "、"), strings.Join(film.Directors, "、"), strings.Join(film.Genres, "、"), strings.Join(film.Tags, "、"), row.Detail}, "  "))
						}
					} else {
						row.Action = "异常"
					}
				} else {
					row.Title = names[v.ID]
				}
				if old.Poster != "" {
					row.Art = "异常"
					if old.Posters == 1 {
						if raw, er := readSmall(old.Poster, 10<<20); er == nil {
							if cfg, _, err := image.DecodeConfig(bytes.NewReader(raw)); err == nil {
								cv := Cover{W: cfg.Width, H: cfg.Height}
								row.Art = fmt.Sprintf("%d×%d", cv.W, cv.H)
								if !cv.clearSize() {
									row.Art += " 低清"
								}
								row.Image = guiImage(old.Poster)
							}
						}
					}
				}
				if len(check.issues) == 0 {
					row.Review = false
					row.Can = true
					row.Editable = true
					row.Reason = ""
					row.State = "齐全"
					if check.needPoster || check.needNFO || check.needOriginal {
						row.State = "待补全"
					}
				} else if row.Action != "异常" && v.Size > 0 {
					row.Can = true
					row.Editable = true
				}
			}
		}
		if v.Size == 0 {
			row.Can = false
			row.Editable = false
			row.Review = true
			row.Reason = "空文件"
			row.State = "待核对"
		}
		r.Rows = append(r.Rows, row)
		list = append(list, guiEntry{row.Key, v})
	}
	if e = s.guard(root, st); e != nil {
		return guiResult{}, e
	}
	r.Kind = "scan"
	r.Data = map[string]any{"Root": root, "Films": count, "Files": files, "Reused": len(cached), "Added": len(fresh), "Volume": hist.Volume}
	r.Message = fmt.Sprintf("%d 部影片 · %d 个文件 · %d 个资料目标", count, files, len(r.Rows))
	if full && guiStopped() {
		return guiResult{}, fmt.Errorf("已停止扫描")
	}
	if hist.Key != "" {
		hist.Count = len(r.Rows)
		hist.Files = files
		for _, row := range r.Rows {
			rel, _ := filepath.Rel(root, row.Path)
			x := hist.Items[rel]
			x.Row = row
			hist.Items[rel] = x
		}
		if err := hist.save(historyDir(s.base)); err != nil {
			r.Message += " · 索引未保存"
		} else {
			r.Message += fmt.Sprintf(" · 新增 %d · 复用 %d", len(fresh), len(cached))
		}
	}
	s.rows = r.Rows
	s.entries = list
	s.root = root
	s.rootInfo = st
	return r, nil
}

func (s *guiSession) export(q guiRequest) (guiResult, error) {
	var out guiResult
	if len(s.rows) == 0 {
		return out, fmt.Errorf("请先扫描")
	}
	set := map[string]bool{}
	for _, k := range q.Keys {
		set[k] = true
	}
	table := [][]string{{"番号", "文件名", "当前片名", "编辑草稿", "原名", "本机片名", "NFO", "封面", "外挂字幕", "分段", "状态", "说明", "依据", "路径"}}
	for _, r := range s.rows {
		if len(set) > 0 && !set[r.Key] {
			continue
		}
		table = append(table, []string{r.ID, r.Name, r.Title, q.Edits[r.Key], r.Original, r.Old, r.Action, r.Art, r.Sub, r.Group, r.State, r.Reason, r.Detail, r.Path})
	}
	if len(table) < 2 {
		return out, fmt.Errorf("无可导出行")
	}
	dir, e := newReport(filepath.Join(s.base, "记录"))
	if e != nil {
		return out, e
	}
	if e = dedup.WriteWorkbook(filepath.Join(dir, "影片清单.xlsx"), []string{"影片清单"}, [][][]string{table}, []int{18, 38, 40, 40, 40, 40, 14, 20, 20, 15, 15, 43, 50, 80}); e != nil {
		return out, e
	}
	return guiResult{Kind: "export", Dir: dir, Message: fmt.Sprintf("已导出 %d 个目标", len(table)-1)}, nil
}

type guiTitleTarget struct {
	t   *titleEdit
	row guiRow
}

func guiTitles(q guiRequest, entries []guiEntry, base string) (*guiPlan, error) {
	names, e := titleMap(base)
	if e != nil {
		return nil, e
	}
	local := q.Mode == "local"
	if q.Mode == "translate" && metaLanguage() == "original" {
		return nil, fmt.Errorf("已选保留原文，未翻译")
	}
	lib := library(filepath.Join(base, "缓存"), !q.Online)
	defer lib.closeGoogle()
	lib.engine = q.Engine
	lib.translate = q.Mode == "translate" && q.Online
	out := guiResult{Kind: "titles", Confirm: "备份并修改显示标题", Message: "只修改所选 NFO 的 title，保留编号及其他字段。未选中的行不写入。"}
	if local {
		out.Confirm = "保存到本机片名表"
		out.Message = "按番号保存到本机，不创建或修改 NFO。同号的多个版本共用本机片名。"
	}
	lookup := map[string]guiTitleTarget{}
	for i, en := range entries {
		if guiStopped() {
			return nil, fmt.Errorf("已停止，未改动原件")
		}
		v := en.V
		row := guiRow{ID: v.DisplayID(), Key: en.Key, Path: v.Path, Name: filepath.Base(v.Path), State: "跳过"}
		guiProgress(i+1, len(entries), "标题预览 · "+v.DisplayID())
		process := func() error {
			if !subPlain(filepath.Dir(v.Path)) {
				return fmt.Errorf("路径不可用")
			}
			t, err := inspectTitle(v, true)
			if err != nil {
				return err
			}
			if err = validateBefore(&t.Item); err != nil {
				return err
			}
			row.Original = t.original
			row.Multi = t.Old.Solo && !local
			row.Old = t.old
			row.Target = t.Old.NFO
			if !local && t.Old.NFO == "" {
				return fmt.Errorf("无 NFO，请选择「保存本机」，不会新建 NFO")
			}
			value := strings.TrimSpace(q.Edits[en.Key])
			if local {
				row.Target = "本机片名表"
				row.Old = names[v.ID]
			}
			switch q.Mode {
			case "map":
				value = names[v.ID]
				row.Detail = "应用本机片名"
			case "translate":
				_, cur := splitNumber(v.ID, t.old)
				if !hasKana(t.original) || !usableOriginal(v.ID, t.original) {
					return fmt.Errorf("无可核实的日文原名，保留原显示标题")
				}
				if !q.Force && (names[v.ID] != "" || cur != "" && cur != t.original) {
					return fmt.Errorf("保护已录入或来源不明的标题")
				}
				lib.workingID = v.ID
				value, row.Detail = lib.chinese(Metadata{ID: v.ID, Original: t.original})
				if value == "" {
					return fmt.Errorf("翻译失败，旧名保留 · %s", row.Detail)
				}
			case "apply", "local":
			default:
				return fmt.Errorf("请选择编辑方式")
			}
			if value == "" {
				return fmt.Errorf("无已编辑的片名")
			}
			if titleConflict(v.ID, value) {
				return fmt.Errorf("片名开头的编号与影片不符")
			}
			if local {
				check := titleEdit{Item: Item{ID: v.ID}}
				if err = check.plan(value); err != nil {
					return err
				}
				row.Title = check.proposed
				if row.Title == row.Old {
					return fmt.Errorf("片名未变化")
				}
				row.Action = "保存本机"
			} else {
				if err = t.plan(value); err != nil {
					return err
				}
				if len(t.NFOData) == 0 {
					return fmt.Errorf("标题未变化")
				}
				row.Title = t.proposed
				row.Action = "备份后仅改 title"
			}
			row.Can = true
			row.Selected = true
			row.State = "待确认"
			lookup[en.Key] = guiTitleTarget{t, row}
			return nil
		}
		if er := process(); er != nil {
			row.Reason = er.Error()
		}
		out.Rows = append(out.Rows, row)
	}
	p := &guiPlan{View: out}
	if len(lookup) == 0 {
		p.View.Kind = "result"
		p.View.Confirm = ""
		p.View.Message = "没有需要修改的标题，请查看跳过原因。"
		return p, nil
	}
	p.Commit = func(c guiRequest) (guiResult, error) {
		r := guiResult{Kind: "result"}
		if !c.Confirm || len(c.Keys) == 0 {
			return r, fmt.Errorf("未确认")
		}
		dir, e := newReport(filepath.Join(base, "记录"))
		if e != nil {
			return r, e
		}
		r.Dir = dir
		save := map[string]string{}
		targets := []guiTitleTarget{}
		for i, k := range c.Keys {
			a, ok := lookup[k]
			if !ok {
				return r, fmt.Errorf("非法目标")
			}
			t := a.t
			if !subPlain(filepath.Dir(t.Video)) {
				return r, fmt.Errorf("目标失效")
			}
			if e = validateBefore(&t.Item); e != nil {
				return r, e
			}
			if local {
				if val, seen := save[t.ID]; seen && val != a.row.Title {
					return r, fmt.Errorf("同一番号有多个新片名，请单独选择")
				}
				save[t.ID] = a.row.Title
			} else {
				t.backup = filepath.Join(dir, fmt.Sprintf("%04d-%s.nfo", i+1, t.ID))
				if e = createOnly(t.backup, t.raw); e != nil {
					return r, fmt.Errorf("备份失败，未修改 NFO · %w", e)
				}
			}
			targets = append(targets, a)
		}
		if local {
			if raw, er := readSmall(filepath.Join(base, titleFile()), 4<<20); er == nil && len(raw) > 0 {
				if e = createOnly(filepath.Join(dir, "原始片名表.txt"), raw); e != nil {
					return r, e
				}
			} else if er != nil && !os.IsNotExist(er) {
				return r, er
			}
			now, er := titleMap(base)
			if er != nil {
				return r, er
			}
			for id := range save {
				if names[id] != now[id] {
					return r, fmt.Errorf("本机片名表已变化，请重新预览")
				}
			}
		}
		log, er := os.OpenFile(filepath.Join(dir, "片名执行记录.txt"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if er != nil {
			return r, er
		}
		defer log.Close()
		n := 0
		halt := false
		for i, a := range targets {
			t, row := a.t, a.row
			guiProgress(i+1, len(targets), "核验标题 · "+t.ID)
			if guiStopped() || halt {
				row.State = "已停止"
				row.Reason = "未执行"
				r.Rows = append(r.Rows, row)
				continue
			}
			if !subPlain(filepath.Dir(t.Video)) {
				er = fmt.Errorf("目录发生变化")
			} else {
				er = validateBefore(&t.Item)
			}
			if er == nil {
				if local {
					er = setTitle(base, t.ID, row.Title)
				} else {
					if raw, x := readSmall(t.backup, nfoLimit); x != nil || !bytes.Equal(raw, t.raw) {
						er = fmt.Errorf("备份复核失败")
					} else {
						er = t.writeTitle()
					}
				}
			}
			if er != nil {
				row.State = "失败"
				row.Reason = er.Error()
				halt = true
			} else {
				n++
				row.State = "已写入"
				row.Reason = "已完成"
			}
			if _, x := fmt.Fprintf(log, "%s\t%s\t%s\t%s\t%s\t%s\r\n", row.State, t.Video, row.Old, row.Title, row.Reason, t.backup); x != nil || log.Sync() != nil {
				halt = true
				row.Reason += " · 记录异常，核对后再继续"
			}
			r.Rows = append(r.Rows, row)
		}
		r.Message = fmt.Sprintf("标题已保存 %d / %d 项", n, len(targets))
		return r, nil
	}
	return p, nil
}
