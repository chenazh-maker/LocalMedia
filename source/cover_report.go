package main

import (
	"fmt"
	"localmedia/dedup"
	"path/filepath"
	"strings"
)

func resolution(c *Cover) string {
	if c == nil || c.SHA == "" {
		return ""
	}
	return fmt.Sprintf("%d × %d", c.W, c.H)
}
func (x *Item) reasons() string {
	var reasons []string
	if x.Failure != "" {
		reasons = append(reasons, "执行异常")
	}
	if x.Blocked {
		reasons = append(reasons, "编号或目录异常")
	} else if x.Old.Poster == "" {
		if x.Conflict {
			reasons = append(reasons, "跨番号重复")
		}
		if x.cover() == nil {
			reasons = append(reasons, "未找到可用图")
		}
		if x.Single {
			reasons = append(reasons, "仅单图")
		}
		if x.choices() {
			if x.Near {
				reasons = append(reasons, "双图细微差异")
			} else {
				reasons = append(reasons, "双图有差异")
			}
		}
		if c := x.cover(); c != nil && !c.clearSize() {
			reasons = append(reasons, "低分辨率")
		}
		if c := x.cover(); c != nil && c.wide() {
			reasons = append(reasons, "横版封面")
		}
		if x.SmallSource {
			reasons = append(reasons, "备用图源")
		}
	}
	return strings.Join(reasons, "、")
}
func coverReport(dir string, items []*Item, cancelled bool) error {
	header := []string{"番号", "封面结果", "待处理原因", "选中尺寸", "采用来源", "片名", "影片目录", "封面路径", "A 尺寸", "B 尺寸", "自动选择依据", "详情", "视频文件名", "处理备注", "封面处理方式", "编号提示"}
	review, all, notices := [][]string{header}, [][]string{header}, [][]string{header}
	count := 0
	for _, x := range items {
		c := x.cover()
		state, target, source := "未获取", "", ""
		switch {
		case x.Written:
			state = "已写入"
			target = x.Poster
			count++
		case x.Failure != "":
			state = "执行异常"
		case x.Blocked:
			state = "未处理"
		case x.Old.Poster != "":
			state = "已有，保留"
			target = x.Old.Poster
		case cancelled && c != nil:
			state = "已取消"
		case c != nil:
			state = "未执行"
		}
		title := x.CurrentTitle
		if title == "" {
			title = x.ZH
		}
		if title == "" {
			title = x.Info.Original
		}
		if c != nil {
			source = c.Source + " " + x.Selected + " · " + c.CID
		}
		why := x.Why
		if why == "" && c != nil {
			why = "双图一致"
			if x.Single {
				why = "唯一可用图"
			}
		}
		reason := x.reasons()
		info := strings.TrimSpace(x.Failure + " " + x.Note)
		row := []string{x.ID, state, reason, resolution(c), source, title, filepath.Dir(x.Video), target, resolution(&x.A), resolution(&x.B), why, info, filepath.Base(x.Video), "", x.processing()}
		row = append(row, x.MediaNotice)
		if x.MediaNotice != "" {
			notices = append(notices, row)
		}
		all = append(all, row)
		if reason != "" {
			review = append(review, row)
		}
	}
	path := filepath.Join(dir, "封面处理报告.xlsx")
	if e := dedup.WriteWorkbook(path, []string{"待处理", "全部影片", "编号提示"}, [][][]string{review, all, notices}, []int{18, 17, 37, 18, 23, 42, 62, 68, 18, 18, 32, 62, 40, 30, 54, 52}); e != nil {
		return e
	}
	fmt.Printf("封面新增 %d 张，待处理 %d 项。表格已保存到 %s\n", count, len(review)-1, path)
	return nil
}
