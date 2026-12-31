package main

import (
	"fmt"
	"localmedia/dedup"
	"path/filepath"
	"strings"
)

func nfoReport(dir string, items []*Item, cancelled bool) error {
	headers := []string{"番号", "NFO 结果", "缺失项或原因", "文字来源", "显示片名", "原名", "发行日期或年份", "演员", "厂牌", "影片目录", "资料链接", "处理说明", "编号提示"}
	review, all, notices := [][]string{headers}, [][]string{headers}, [][]string{headers}
	written := 0
	for _, x := range items {
		m := x.Info
		title := x.CurrentTitle
		if title == "" {
			title = x.ZH
			if title == "" {
				title = m.Original
			}
		}
		state, reason := "未生成", ""
		switch {
		case x.Old.NFO != "":
			state = "已有，保留"
			if x.Blocked {
				reason = "归属不明，未改动"
			} else if !usableOriginal(x.ID, m.Original) {
				reason = "已有 NFO 缺原名，本次保留"
			}
		case x.Blocked:
			reason = "编号或目录异常"
		case x.NFOWritten:
			state = "已写入"
			written++
			reason = incomplete(m)
		case x.Failure != "":
			reason = "写入异常"
		case len(x.NFOData) > 0 && cancelled:
			state = "已取消"
		case len(x.NFOData) > 0:
			state = "未执行"
			reason = "未完成写入"
		case m.Original == "":
			reason = "未核实原名，保留待补（菜单 3 → 2）"
		default:
			reason = "生成失败"
		}
		row := []string{x.ID, state, reason, sourceName(m), title, m.Original, m.Date, strings.Join(m.Actors, "、"), m.Studio, filepath.Dir(x.Video), strings.TrimSpace(m.Page + " " + m.ExtraPage), strings.TrimSpace(x.Failure + " " + x.Note)}
		row = append(row, x.MediaNotice)
		if x.MediaNotice != "" {
			notices = append(notices, row)
		}
		all = append(all, row)
		if reason != "" {
			review = append(review, row)
		}
	}
	path := filepath.Join(dir, "NFO处理报告.xlsx")
	if e := dedup.WriteWorkbook(path, []string{"待处理", "全部影片", "编号提示"}, [][][]string{review, all, notices}, []int{18, 18, 24, 16, 48, 55, 23, 36, 24, 60, 50, 65, 52}); e != nil {
		return e
	}
	fmt.Printf("已新增 %d 份 NFO，待处理 %d 项。报告 %s\n", written, len(review)-1, path)
	return nil
}
