package main

import (
	"bufio"
	"fmt"
	"localmedia/dedup"
	"localmedia/internal/session"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func (t *titleEdit) display() string {
	if t.Old.NFO == "" {
		return "无 NFO，仅存本机片名表"
	}
	if strings.TrimSpace(t.old) == "" {
		return "未填片名"
	}
	return strings.Join(strings.Fields(t.old), " ")
}

// The local title list is keyed by catalog ID, not by segment. Only
// combine segments proven to belong to the same movie by the scanner.
// Segments with NFOs remain separate edits to their own files.
func manualTitleGroups(items []*titleEdit) ([]*titleEdit, map[*titleEdit][]*titleEdit) {
	first := map[string]*titleEdit{}
	others := map[*titleEdit][]*titleEdit{}
	var grouped []*titleEdit
	for _, t := range items {
		if t.Old.NFO == "" && t.siblingKey != "" {
			key := t.ID + "\x00" + t.siblingKey
			if leader := first[key]; leader != nil {
				others[leader] = append(others[leader], t)
				leader.segment = fmt.Sprintf("共 %d 段，共用一个本机片名", len(others[leader])+1)
				continue
			}
			first[key] = t
		}
		grouped = append(grouped, t)
	}
	return grouped, others
}

func manualNames(r *bufio.Reader, items []*titleEdit) error {
	fmt.Println("按序号或番号选片。可连续修改多部，最后一起确认。")
	for i, t := range items {
		fmt.Printf("%4d  %-12s  %s\n", i+1, t.displayID(), t.display())
	}
	for {
		idx := 0
		if len(items) > 1 {
			key, e := answer(r, "输入序号或番号（空行结束选片）\n> ")
			if e != nil || key == "" {
				return e
			}
			n, _ := strconv.Atoi(key)
			if n >= 1 && n <= len(items) {
				idx = n - 1
			} else {
				idx = -1
				for i, t := range items {
					if strings.EqualFold(t.ID, key) {
						if idx >= 0 {
							idx = -2
							break
						}
						idx = i
					}
				}
				if idx < 0 {
					fmt.Println("未找到唯一匹配，请输入列表序号。")
					continue
				}
			}
		}
		t := items[idx]
		fmt.Printf("\n%s  %s\n当前片名  %s\n", t.displayID(), t.NFO, t.display())
		if t.original != "" {
			fmt.Println("原名     ", t.original)
		}
		if t.proposed != "" {
			fmt.Println("待写入   ", t.proposed)
		}
		if t.Old.NFO == "" {
			fmt.Println("将按番号保存至本机中文片名表。下次菜单 3 查到原名后才会新建 NFO。")
		}
		fmt.Print("键入新片名（不必输入番号，空行跳过，输入 /撤销 可撤销此项）\n> ")
		s, e := r.ReadString('\n')
		if e != nil {
			return e
		}
		s = strings.TrimSpace(s)
		if s == "/撤销" {
			t.proposed = ""
			t.NFOData = nil
		} else if s != "" {
			if e = t.plan(s); e != nil {
				fmt.Println(e)
				continue
			}
			if t.proposed != "" {
				fmt.Println(t.ID, " 已加入预览  |  "+consoleText(t.proposed)+"  |  手动输入")
			} else {
				fmt.Println("与原名一致，无需写入。")
			}
		}
		if len(items) == 1 {
			return nil
		}
	}
}

func updateTitles(r *bufio.Reader, base string, entries []*dedup.Entry, online, manual bool) error {
	action := "5"
	var e error
	var names map[string]string
	var lib *Library
	if !manual {
		prompt := "1 = 只导出番号和原名，供精译\n2 = 导入精修片名 TXT（番号=中文名）\n3 = 使用本机中文片名表\n5 = 手动键入已有 NFO 片名"
		keys := "12350"
		if online {
			prompt += "\n4 = 机翻日文片名（会把待翻译的原名发给 " + translationName(base) + "）"
			keys += "4"
		}
		action, e = choice(r, prompt+"\n0 = 返回主菜单\n> ", keys)
		if e == nil && action == "0" {
			return session.Home
		}
		if e != nil {
			return e
		}
		switch action {
		case "2":
			p, err := answer(r, "拖入或粘贴 UTF-8 译名 TXT 的路径，空行取消\n> ")
			if err != nil || p == "" {
				return err
			}
			if !strings.EqualFold(filepath.Ext(p), ".txt") {
				return fmt.Errorf("请选择 TXT 文件")
			}
			if _, err = os.Lstat(p); err != nil {
				return err
			}
			names, e = readTitles(p)
		case "3":
			names, e = titleMap(base)
		case "4":
			names, e = titleMap(base)
			lib = library(filepath.Join(base, "缓存"), false)
			lib.translate = true
			defer lib.closeGoogle()
		}
		if e != nil {
			return e
		}
	}
	dir, e := newReport(filepath.Join(base, "记录"))
	if e != nil {
		return e
	}
	var items []*titleEdit
	var notes, export, notices strings.Builder
	counts := map[string]int{}
	groupOriginal := map[string]string{}
	exported := map[string]bool{}
	for i, v := range entries {
		if v.MediaNotice != "" {
			fmt.Fprintf(&notices, "%s  %s  %s\r\n", v.ID, v.MediaNotice, v.Path)
		}
		t, err := inspectTitle(v, manual)
		if err != nil {
			progressAt(i+1, len(entries), v.DisplayID()).show("跳过", err.Error())
			fmt.Fprintf(&notes, "%s  %v  %s\r\n", v.ID, err, v.Path)
			continue
		}
		if v.SiblingKey != "" {
			original, seen := groupOriginal[v.SiblingKey]
			if !seen {
				groupOriginal[v.SiblingKey] = t.original
			}
			if !seen || original != t.original {
				counts[t.ID]++
			}
		} else {
			counts[t.ID]++
		}
		items = append(items, t)
	}
	var grouped map[*titleEdit][]*titleEdit
	if action == "5" && len(items) > 0 {
		items, grouped = manualTitleGroups(items)
		if e = manualNames(r, items); e != nil {
			return e
		}
	} else {
		for i, t := range items {
			live := progressAt(i+1, len(items), t.displayID())
			if counts[t.ID] > 1 {
				live.show("跳过", "同号多部，请用 6 → 1 按序号修改")
				fmt.Fprintf(&notes, "%s  同号多部，请用菜单 6 → 1 按序号修改  %s\r\n", t.ID, t.Video)
				continue
			}
			name := names[t.ID]
			switch action {
			case "1":
				if t.original == "" {
					live.show("跳过", "未找到原名")
					fmt.Fprintf(&notes, "%s  未找到原名，可手动补名\r\n", t.ID)
					continue
				}
				if exported[t.ID] {
					live.show("同组分段，原名已列入导出")
					continue
				}
				exported[t.ID] = true
				live.show("待导出原名", t.original)
				fmt.Fprintf(&export, "%s\t%s\r\n", t.ID, strings.Join(strings.Fields(t.original), " "))
				continue
			case "4":
				_, current := splitNumber(t.ID, t.old)
				skip := ""
				switch {
				case name != "":
					skip = "本机片名表已有中文名"
				case t.original == "":
					skip = "没有可翻译的原名"
				case !hasKana(t.original):
					skip = "原名未识别到日文假名"
				case current != "" && current != t.original:
					skip = "现有显示名与原名不同，保留"
				}
				if skip != "" {
					live.show("跳过翻译", skip, current)
					fmt.Fprintf(&notes, "%s  %s\r\n", t.ID, skip)
					continue
				}
				lib.live = live
				live.show("翻译中")
				var reason string
				lib.workingID = t.ID
				name, reason = lib.chinese(Metadata{ID: t.ID, Original: t.original})
				if name == "" {
					fmt.Fprintf(&notes, "%s  %s\r\n", t.ID, reason)
					continue
				}
			}
			if name == "" {
				live.show("跳过", "没有匹配的中文片名")
				continue
			}
			if action == "2" {
				live.show("中文片名", name, "导入 TXT")
			} else if action == "3" {
				live.show("中文片名", name, "本机中文片名表")
			}
			if err := t.plan(name); err != nil {
				live.show("片名校验失败", err.Error())

				fmt.Fprintf(&notes, "%s  %v\r\n", t.ID, err)
			} else if len(t.NFOData) == 0 {
				live.show("显示名一致，无需写入")
			}
		}
	}
	save := func(file, data string) error {
		return createOnly(filepath.Join(dir, file+".txt"), []byte("\ufeff"+data))
	}
	if lib != nil && len(lib.trace) > 0 {
		if e = save("翻译诊断", strings.Join(lib.trace, "\r\n")); e != nil {
			return e
		}
	}
	if notices.Len() > 0 {
		if e = save("编号提示", notices.String()); e != nil {
			return e
		}
	}
	if notes.Len() > 0 {
		if e = save("跳过说明", notes.String()); e != nil {
			return e
		}
		fmt.Println("部分影片已跳过，详见", filepath.Join(dir, "跳过说明.txt"))
	}
	if action == "1" {
		if export.Len() == 0 {
			fmt.Println("没有可导出的原名。")
			return nil
		}
		if e = save("片名待精译", export.String()); e != nil {
			return e
		}
		fmt.Println("只导出了番号与原名。译好后按 番号=中文名 保存为 TXT，再用 6 → 3 → 2 导入。")
		fmt.Println(filepath.Join(dir, "片名待精译.txt"))
		openPreview(dir)
		return nil
	}
	var edits []*titleEdit
	var preview strings.Builder
	added := 0
	for _, t := range items {
		if len(t.NFOData) == 0 && (t.Old.NFO != "" || t.proposed == "") {
			continue
		}
		edits = append(edits, t)
		if t.Old.NFO == "" {
			added++
			t.backup = "仅保存本机片名，不新建 NFO"
			if counts[t.ID] > 1 {
				return fmt.Errorf("同一番号有多部，不能按编号单独保存 %s", t.ID)
			}
			fmt.Fprintf(&preview, "%s  保存到本机中文片名表（同号覆盖）  %s\r\n", t.displayID(), t.proposed)
			continue
		} else {
			t.backup = fmt.Sprintf("%04d-%s.nfo", len(edits), t.ID)
		}
		fmt.Fprintf(&preview, "%s  %s\r\n旧  %s\r\n新  %s\r\n备份  %s\r\n\r\n", t.ID, t.NFO, t.display(), t.proposed, t.backup)
	}
	if len(edits) == 0 {
		fmt.Println("没有待写入的新片名。")
		return nil
	}
	if e = save("片名预览", preview.String()); e != nil {
		return e
	}
	fmt.Print(preview.String())
	fmt.Println("记录目录", dir)
	if len(edits) > 1 {
		openPreview(dir)
	}
	fmt.Printf("已有 NFO 先备份再改名 %d 项，仅保存至本机片名表 %d 项。不新建 NFO，不改视频或封面。\n", len(edits)-added, added)
	opt, e := choice(r, "1 = 确认写入以上项目，2 = 取消全部\n> ", "12")
	if e != nil || opt != "1" {
		return e
	}
	backup := filepath.Join(dir, "原始NFO")
	if len(edits) > added {
		if e = os.Mkdir(backup, 0700); e != nil {
			return e
		}
	}
	for i, t := range edits {
		progressAt(i+1, len(edits), t.displayID()).show("写前检查", t.backup)
		if e = validateBefore(&t.Item); e != nil {
			return fmt.Errorf("%s %w", t.ID, e)
		}
		for _, part := range grouped[t] {
			if e = validateBefore(&part.Item); e != nil {
				return fmt.Errorf("%s %w", part.displayID(), e)
			}
		}
		if t.Old.NFO != "" {
			if e = createOnly(filepath.Join(backup, t.backup), t.raw); e != nil {
				return fmt.Errorf("备份失败，未写入影片目录 %w", e)
			}
		}
	}
	var log strings.Builder
	for i, t := range edits {
		live := progressAt(i+1, len(edits), t.displayID())
		if t.Old.NFO == "" {
			e = setTitle(base, t.ID, t.proposed)
			if e != nil {
				live.show("本机片名保存失败", e.Error())
				fmt.Fprintf(&log, "%s  本机片名保存失败 %v\r\n", t.ID, e)
				break
			}
			live.show("已保存至本机片名表", t.proposed)
			fmt.Fprintf(&log, "%s  仅保存本机片名，未新建 NFO\r\n", t.displayID())
			continue
		}
		e = t.writeTitle()
		if e != nil {
			live.show("片名写入失败", e.Error())
			fmt.Fprintf(&log, "%s  处理停止，请核对  %v\r\n", t.NFO, e)
			break
		}
		fmt.Fprintf(&log, "%s  已写入并回读\r\n", t.NFO)
		live.show("已写入并回读", t.proposed)
	}
	if err := save("片名执行记录", log.String()); err != nil {
		fmt.Println("无法保存执行记录", err)
		if e == nil {
			return err
		}
	}
	if e != nil {
		return fmt.Errorf("已完成的修改保留，请检查记录与备份 %w", e)
	}
	fmt.Println("片名已更新。记录与备份目录", dir)
	return nil
}
