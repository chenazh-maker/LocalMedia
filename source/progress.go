package main

import (
	"fmt"
	"io"
	"os"
	"strings"
	"unicode"
)

// A batch stage has its own counter. Never persist console state in an Item.
type liveProgress struct {
	out          io.Writer
	index, total int
	id           string
}

func progressAt(i, n int, id string) liveProgress {
	return liveProgress{os.Stdout, i, n, id}
}

func consoleText(s string) string {
	return strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return ' '
		}
		return r
	}, s)), " ")
}

func (p liveProgress) show(stage string, fields ...string) {
	if p.out == nil {
		return
	}
	id := consoleText(p.id)
	if id == "" {
		id = "编号待核对"
	}
	parts := []string{stage}
	for _, v := range fields {
		if clean := consoleText(v); clean != "" {
			parts = append(parts, clean)
		}
	}
	if guiActive && p.out == os.Stdout {
		guiProgress(p.index, p.total, id+"  "+strings.Join(parts, " · "))
		return
	}
	fmt.Fprintf(p.out, "[%d/%d] %s  %s\n", p.index, p.total, id, strings.Join(parts, "  |  "))
}

func summaryReason(s string) string {
	s = consoleText(s)
	if len([]rune(s)) <= 116 {
		return s
	}
	// Keep actionable network and verification errors ahead of routine misses.
	var primary, other []string
	for _, part := range strings.Split(s, " · ") {
		important := false
		for _, term := range []string{"429", "限流", "登录", "验证", "403", "120", "超时", "失败", "暂停", "冲突"} {
			if strings.Contains(part, term) {
				important = true
				break
			}
		}
		if important {
			primary = append(primary, part)
		} else {
			other = append(other, part)
		}
	}
	out := []rune(strings.Join(append(primary, other...), " · "))
	if len(out) > 116 {
		return string(out[:116]) + "…（详见报告）"
	}
	return string(out)
}

func cleanTranslationReason(s string) string {
	return strings.NewReplacer("，使用原名", "", "，保留原名", "", "，保留显示片名", "").Replace(s)
}
func (l *Library) chinese(m Metadata) (string, string) {
	if metaLanguage() == "original" {
		return "", "保留原名"
	}
	if candidate := catalogTitle(m); candidate != "" {
		return candidate, "资料来源提供的译名"
	}
	zh, src := l.translateOriginal(m)
	if zh != "" {
		l.live.show(localTitleLabel(), zh, src)
	} else if l.translate && !l.offline {
		src = cleanTranslationReason(src)
		if !strings.Contains(src, "谷歌") && (l.engine == "1" || l.engine == "") {
			src = "谷歌网页版 · " + src
		}
		if l.engine == "2" && !strings.Contains(src, "MyMemory") {
			src = "MyMemory · " + src
		}
		if l.engine == "3" && !strings.Contains(src, "MyMemory") {
			src = "谷歌 / MyMemory · " + src
		}
		l.live.show("翻译失败", src)
	} else if l.offline {
		l.live.show("未翻译", "仅用缓存，未找到匹配译文")
	} else {
		l.live.show("未翻译", "本次未启用机翻，未找到匹配译文")
	}
	return zh, src
}

func (l *Library) textPreview(x *Item, err error) {
	if err != nil {
		l.live.show("资料未补齐", summaryReason(err.Error()))
		return
	}
	if len(x.NFOData) == 0 {
		return
	}
	status := "待新增 NFO"
	if gaps := incomplete(x.Info); gaps != "" {
		status += "（缺" + gaps + "）"
	}
	if x.ZH == "" {
		l.live.show(status, sourceName(x.Info), "采用原名 "+x.Info.Original)
	} else {
		l.live.show(status, sourceName(x.Info))
	}
}

func describeCover(c *Cover) string {
	if c == nil || c.SHA == "" {
		return ""
	}
	size := resolution(c)
	if c.cropped() {
		size = fmt.Sprintf("%d × %d → %s", c.ParentW, c.H, size)
	}
	return strings.TrimSpace(c.Source + " " + c.tier() + " " + size)
}
func (l *Library) coverCandidates(x *Item, offset int) {
	if len(x.candidates) == 0 {
		why := strings.TrimPrefix(x.Note[offset:], " · ")
		if l.offline {
			why = "仅用缓存，未找到可用图片"
		} else if why == "" {
			why = "各来源均未返回可用图片"
		}
		l.live.show("未找到封面", summaryReason(why))
		return
	}
	label := fmt.Sprintf("候选图 %d 张", len(x.candidates))
	a, b := describeCover(&x.A), describeCover(&x.B)
	if x.A.SHA == x.B.SHA {
		b = "双图一致"
	}
	l.live.show(label, a, b)
}
func (p liveProgress) finalCover(x *Item, decision string) {
	c := x.cover()
	if c == nil {
		if x.Conflict {
			p.show("未选图", "剔除跨番号重复图后无可用图片")
		} else if strings.Contains(x.Note, "缓存核验失败") {
			p.show("未选图", "候选图缓存核验失败")
		}
		return
	}
	why := ""
	switch {
	case x.Single:
		why = "单图"
	case x.A.SHA == x.B.SHA:
		why = "双图一致"
	default:
		why = "选 " + x.Selected + " · " + x.Why
	}
	if x.Conflict {
		why = "已剔除跨番号重复图 · " + why
	}
	p.show("选图", describeCover(c), why, decision)
}
func (p liveProgress) refreshText(x *changePlan, translate, retitle bool) {
	var status string
	if translate && x.TitleSource == "" {
		status = "未翻译"
	}
	if translate && x.TitleSource != "" && x.ZH == "" {
		status = "保留显示片名"
	}
	if !translate && len(x.NFOData) > 0 && x.newTitle != x.CurrentTitle {
		source := "日文原名"
		if retitle && x.ZH != "" {
			source = "本机中文片名表"
		}
		p.show("新显示片名", x.newTitle, source)
	}
	s := sourceName(x.Info)
	if x.Info.Page == "" {
		s = ""
	}
	if strings.Contains(x.Note, "使用已有 NFO 中的日文原名") {
		s = "原名取自已有 NFO"
	}
	if x.fields == "未找到可核实资料" || x.fields == "没有可翻译的日文原名，保留显示片名" {
		s = summaryReason(x.Note)
	}
	if len(x.NFOData) > 0 {
		p.show("NFO 待确认", x.fields, s, status)
	} else {
		p.show("NFO 未变更", x.fields, s, status)
	}
}
