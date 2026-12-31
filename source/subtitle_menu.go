package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"localmedia/dedup"
	"localmedia/internal/session"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func subChoose(r *bufio.Reader, rows []*subRow) (*subRow, error) {
	for {
		s, e := answer(r, "输入影片序号或唯一番号，0 返回\n> ")
		if e != nil || s == "0" {
			return nil, e
		}
		var found *subRow
		id := dedup.InputID(s)
		for _, x := range rows {
			if strconv.Itoa(x.No) == s || s != "" && x.ID != "" && id == x.ID {
				if found != nil {
					found = nil
					break
				}
				found = x
			}
		}
		if found != nil {
			return found, nil
		}
		fmt.Println("未唯一定位，请输入序号。")
	}
}
func subAdjust(in *bufio.Reader, x *subRow) error {
	fmt.Println(x.label(), x.Video, "目标", x.Target)
	if len(x.Options) == 0 {
		fmt.Println("没有可选字幕")
		return nil
	}
	for j, o := range x.Options {
		fmt.Printf("%d  %s · %d 条 · %s · %s  %s\n", j+1, o.Source, o.Count, o.Span, consoleText(subCandidatePath(o)), subDifference(x, o)+"  "+subRiskDisplay(x, o))
	}
	for {
		s, e := answer(in, fmt.Sprintf("当前选择 %d。输入候选序号，0 跳过本片，回车保持\n> ", x.Pick))
		if e != nil || s == "" {
			return e
		}
		i, e := strconv.Atoi(s)
		if e != nil || i < 0 || i > len(x.Options) {
			continue
		}
		if i == 0 {
			x.Pick = 0
			x.State = "已跳过"
			x.Reason = "手动跳过"
			return nil
		}
		note := subRiskDisplay(x, x.Options[i-1])
		if note != "" && x.Part > 0 && subSegment(x.Options[i-1].Name, x.Parts) != x.Part {
			fmt.Println(note)
			continue
		}
		if note != "" || x.Review {
			fmt.Println("需核对", consoleText(note), subDifference(x, x.Options[i-1]))
			v, e := choice(in, "1 仍选用该候选，0 重新选择\n> ", "10")
			if e != nil {
				return e
			}
			if v == "0" {
				continue
			}
			x.Review = true
		}
		x.Pick = i
		x.Manual = true
		x.State = "待确认"
		x.Reason = strings.TrimSpace("手选 " + note)
		fmt.Println("已选", i, x.picked().Source, subDifference(x, x.picked()))
		return nil
	}
}
func subConfirm(in *bufio.Reader, rows []*subRow, mode string) (bool, error) {
	if mode == "4" {
		if e := subAdjust(in, rows[0]); e != nil {
			return false, e
		}
		if rows[0].Pick == 0 {
			return false, nil
		}
	}
	for {
		n, unverified, waiting := 0, 0, 0
		for _, r := range rows {
			if r.Pick == 0 && r.Review && r.State != "已跳过" {
				waiting++
			}
			if r.picked() != nil {
				n++
				if r.Review {
					unverified++
				}
			}
		}
		label := "写入已选字幕（只新增）"
		if mode == "3" {
			label = "仅保存到本次记录目录"
		}
		if mode == "4" && rows[0].Old != "" {
			label = "备份并替换这一份 SRT"
		}
		if waiting > 0 {
			fmt.Printf("另有 %d 项待核对，本次不会自动写入。按 3 可手选。\n", waiting)
		}
		if unverified > 0 {
			fmt.Printf("选中项中有 %d 项由你手动确认过风险，请留意。\n", unverified)
		}
		fmt.Printf("选中 %d 项。仅比较字幕时间轴，不打开视频，详见字幕对比.html。\n", n)
		k, e := choice(in, "1 "+label+"    2 取消    3 手动调整    0 返回主菜单\n> ", "1230")
		if e != nil {
			return false, e
		}
		switch k {
		case "0":
			return false, session.Home
		case "2":
			return false, nil
		case "1":
			if n == 0 {
				fmt.Println("未选中候选，未写入。")
				return false, nil
			}
			if mode == "4" {
				rows[0].Manual = true
			}
			return true, nil
		case "3":
			x := rows[0]
			if len(rows) > 1 {
				x, e = subChoose(in, rows)
				if e != nil {
					return false, e
				}
				if x == nil {
					continue
				}
			}
			if e = subAdjust(in, x); e != nil {
				return false, e
			}
		}
	}
}
func runSubtitles(in *bufio.Reader, state *session.State) error {
	mode, e := choice(in, "\n中文字幕管理与下载\n1  批量检查并下载缺失中文字幕\n2  仅检查外挂中文字幕缺失情况（离线）\n3  输入番号检索及下载（仅存本机）\n4  单片手动选择或更换字幕（更换前备份）\n5  本地字幕文件自动匹配（离线）\n6  重试上次批量未成功的影片\n0  返回主菜单\n> ", "1234560")
	if e != nil {
		return e
	}
	if mode == "0" {
		return session.Home
	}
	bin, base, e := menuRoot()
	if e != nil {
		return e
	}
	logs := filepath.Join(base, "记录")
	online := mode != "2" && mode != "5"
	if online {
		b, err := readSmall(filepath.Join(base, "联网设置.txt"), 100)
		if (err != nil && !os.IsNotExist(err)) || err == nil && strings.TrimSpace(string(b)) != "询问" {
			return fmt.Errorf("当前仅离线或设置异常，可用 9 → 2、5，联网设置见 8 → 1")
		}
	}
	var rows []*subRow
	var root string
	var files []subLocalFile
	if mode == "3" {
		if err := dedup.LoadRules(bin); err != nil {
			return err
		}
		s, e := answer(in, "输入番号或粘贴单个文件名，0 返回主菜单\n> ")
		if e != nil {
			return e
		}
		if s == "0" || s == "" {
			return session.Home
		}
		id := dedup.InputID(s)
		if !supported.MatchString(id) {
			return fmt.Errorf("请提供唯一可识别的番号，例如 ABC-123")
		}
		fmt.Println("识别番号", id)
		rows = []*subRow{{No: 1, ID: id, State: "缺失"}}
	} else {
		path, e := state.Directory(in, "选择影片文件夹（递归扫描）")
		if e != nil {
			return e
		}
		root, e = filepath.Abs(path)
		if e != nil {
			return e
		}
		rows, e = subScan(root, bin)
		if e != nil {
			return e
		}
		state.Last = root
		if mode == "6" {
			prev, e := subPrevious(logs, root)
			if e != nil {
				return e
			}
			list := []*subRow{}
			for _, x := range rows {
				if prev[strings.ToLower(x.Video)] {
					x.No = len(list) + 1
					list = append(list, x)
				}
			}
			rows = list
		}
		if len(rows) == 0 {
			fmt.Println("没有可处理的影片")
			return nil
		}
		if mode == "4" {
			for _, x := range rows {
				fmt.Printf("%d  %s  %s\n", x.No, x.label(), x.Video)
			}
			x, e := subChoose(in, rows)
			if e != nil {
				return e
			}
			if x == nil {
				return session.Home
			}
			rows = []*subRow{x}
		}
		if mode == "5" {
			p, e := answer(in, "输入本地字幕目录（含子目录，支持 SRT、ASS、SSA、ZIP），0 返回\n> ")
			if e != nil {
				return e
			}
			if p == "0" || p == "" {
				return session.Home
			}
			files, e = subIndex(p)
			if e != nil {
				return e
			}
			fmt.Println("已索引字幕条目", len(files))
		}
		for i, x := range rows {
			x.inspect(mode == "4")
			progressAt(i+1, len(rows), x.label()).show("检查", x.State, x.Reason, x.ExistingIssue, x.Old)
		}
	}
	pending := 0
	groups := map[string][]*subRow{}
	for _, x := range rows {
		if x.State == "缺失" {
			pending++
			groups[x.ID] = append(groups[x.ID], x)
		}
	}
	if online && pending > 0 {
		k, e := choice(in, fmt.Sprintf("待检索 %d 项。只向迅雷和 SubtitleCat 提交番号，不上传视频或路径。\n1 同意本轮联网检索    0 返回主菜单\n> ", pending), "10")
		if e != nil {
			return e
		}
		if k == "0" {
			return session.Home
		}
	}
	dir, e := newReport(logs)
	if e != nil {
		return e
	}
	if mode == "3" {
		rows[0].Target = filepath.Join(dir, rows[0].ID+subExtension())
	}
	providers := []*subProvider{{name: "迅雷"}, {name: "SubtitleCat"}}
	saved := map[string][]subResult{}
	has := false
	for i, x := range rows {
		if mode == "2" || x.State != "缺失" {
			continue
		}
		pr := progressAt(i+1, len(rows), x.label())
		pr.show("检索字幕")
		results, ok := saved[x.ID]
		if !ok {
			if online {
				results = subSearch(providers, x.ID, pr, groups[x.ID]...)
			} else {
				results = subLocal(files, x.ID)
			}
			saved[x.ID] = results
		}
		x.rank(results)
		if len(x.Options) > 0 {
			has = true
		}
		detail := x.Reason
		if o := x.picked(); o != nil {
			detail = fmt.Sprintf("%s · %d 条 · %s · %s", o.Source, o.Count, subDifference(x, o), x.Reason)
		}
		if ok {
			detail += " · 复用本轮同番号结果"
		}
		pr.show("字幕初选", x.State, detail)
	}
	subCheckBatch(rows)
	write := false
	fmt.Println("本次记录", dir)
	if has {
		if e = subPreview(dir, rows); e != nil {
			return e
		}
		openPreview(dir)
		write, e = subConfirm(in, rows, mode)
		if e != nil {
			return e
		}
	}
	retry := subRetry{Root: root}
	success, old, missing, got, onlineSaved, protected := 0, 0, 0, 0, 0, 0
	for i, x := range rows {
		if x.Downloaded {
			got++
		}
		if x.Old != "" {
			old++
		}
		if x.Pick != 0 {
			if write {
				if err := x.commit(dir); err != nil {
					x.State = "写入失败"
					x.Failed = true
					x.Reason = err.Error()
				} else {
					x.State = "已写入"
					success++
				}
				progressAt(i+1, len(rows), x.label()).show(x.State, x.Target, x.Reason)
			} else {
				x.State = "已取消"
				x.Reason = "未写入"
			}
		}
		if subOnlineSaved(x) {
			onlineSaved++
		}
		if x.State != "已写入" && x.ExistingIssue != "" {
			protected++
		}
		if x.State != "已写入" && x.Old == "" {
			missing++
			retry.Paths = append(retry.Paths, x.Video)
		}
	}
	if mode == "1" || mode == "6" {
		b, err := json.Marshal(retry)
		if err != nil {
			return err
		}
		if err = createOnly(filepath.Join(dir, "字幕待重试.json"), b); err != nil {
			fmt.Println("重试清单保存失败", err)
		}
	}
	if e = subExcel(dir, "字幕处理报告", rows); e != nil {
		return e
	}
	fmt.Printf("共 %d 项 · 原有字幕 %d · 写入 %d · 缺失或待处理 %d\n", len(rows), old, success, missing)
	if online {
		fmt.Printf("取得对应分段或整片的在线候选 %d 项 · 实际下载并保存 %d 项\n", got, onlineSaved)
	}
	if protected > 0 {
		fmt.Printf("已保护 %d 项异常原件，见报告中的异常与冲突。\n", protected)
	}
	fmt.Println("报告", filepath.Join(dir, "字幕处理报告.xlsx"))
	if !has {
		openPreview(dir)
	}
	return nil
}
