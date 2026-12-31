package main

import (
	"fmt"
	"html/template"
	"localmedia/dedup"
	"path/filepath"
)

func subExcel(dir, name string, rows []*subRow) error {
	onlineTab := "成功下载"
	preview := name == "字幕预览"
	if preview {
		onlineTab = "在线预选"
	}
	tabs := []string{"全部影片", onlineTab, "已有字幕", "未找到字幕", "时间轴待核对", "下载失败及原因", "分段影片", "异常与冲突", "候选明细"}
	grid := make([][][]string, len(tabs))
	head := []string{"番号", "结果", "说明", "选用来源", "分段", "候选数", "字幕起止", "条数", "视频路径", "写入目标", "原有字幕", "来源记录", "候选文件名", "字幕时间对比", "本地来源路径", "原件检查", "重复内容", "序号"}
	for i := range grid {
		grid[i] = [][]string{head}
	}
	grid[8][0] = []string{"番号", "选择", "候选说明", "来源", "分段", "候选数", "字幕起止", "条数", "视频路径", "写入目标", "原有字幕", "字幕格式", "候选文件名", "字幕时间对比", "本地来源路径", "原件检查", "重复内容", "序号"}
	clean := func(row []string) []string {
		for j, s := range row {
			s = consoleText(s)
			if len(s) > 12000 {
				r := []rune(s)
				s = string(r[:min(4000, len(r))]) + "…"
			}
			row[j] = s
		}
		return row
	}
	for _, r := range rows {
		src, span, n, ref, delta, origin := "", "", "", "", "", ""
		if o := r.picked(); o != nil {
			src = o.Source
			span = o.Span
			n = fmt.Sprint(o.Count)
			ref = o.Name
			delta = subDifference(r, o)
			origin = o.Origin
		}
		no := fmt.Sprint(r.No)
		row := clean([]string{r.ID, r.State, r.Reason, src, r.Segment, fmt.Sprint(len(r.Options)), span, n, r.Video, r.Target, r.Old, r.Info, ref, delta, origin, r.ExistingIssue, r.Conflict, no})
		on := subOnlineSaved(r)
		if preview {
			on = src != "" && src != "本地"
		}
		for j, ok := range []bool{true, on, r.Old != "", r.State == "未找到字幕" || r.State == "缺失", r.Review, r.Failed || r.Block != "", r.Segment != "", r.Conflict != "" || r.ExistingIssue != "" || r.Block != "" || r.Failed} {
			if ok {
				grid[j] = append(grid[j], row)
			}
		}
		for i, o := range r.Options {
			state := fmt.Sprintf("候选 %d", i+1)
			if i+1 == r.Pick {
				state += " · " + r.State
			}
			grid[8] = append(grid[8], clean([]string{r.ID, state, subRiskDisplay(r, o), o.Source, r.Segment, fmt.Sprint(len(r.Options)), o.Span, fmt.Sprint(o.Count), r.Video, r.Target, r.Old, o.Format, o.Name, subDifference(r, o), o.Origin, r.ExistingIssue, o.Collision, no}))
		}
	}
	return dedup.WriteWorkbook(filepath.Join(dir, name+".xlsx"), tabs, grid, []int{19, 20, 48, 17, 12, 14, 34, 10, 63, 63, 58, 85, 48, 25, 68, 48, 50, 10})
}

var subTmpl = template.Must(template.New("sub").Funcs(template.FuncMap{
	"idx": func(i int) int { return i + 1 }, "risk": subRiskDisplay, "gap": subDifference,
	"stats": func(rows []*subRow) string {
		n, hold, protected := 0, 0, 0
		for _, x := range rows {
			if x.Pick != 0 {
				n++
			} else if x.Review {
				hold++
			}
			if x.ExistingIssue != "" || x.Block != "" {
				protected++
			}
		}
		return fmt.Sprintf("共 %d 项　·　预选 %d　·　待核对 %d　·　原件或编号异常 %d", len(rows), n, hold, protected)
	},
}).Parse(`<!doctype html><html lang="zh-CN"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'"><title>中文字幕核对 · ` + desktopBrand + `</title>
<style>
*{box-sizing:border-box}body{background:#f0f4f6;color:#183747;font:15px/1.6 "Microsoft YaHei",sans-serif;margin:32px auto;padding:0 18px;max-width:1230px}
h1,h2,p{margin:5px 0}h1{font-size:26px}h2{font-size:19px}section,header{background:white;border-radius:12px;padding:19px;margin:16px 0;overflow-wrap:anywhere}
header{background:#103e48;color:white}header span{color:#b9f6e9}article{display:grid;grid-template-columns:repeat(auto-fit,minmax(min(345px,100%),1fr));gap:12px;margin:12px 0}
div{border:1px solid #d1dfe2;border-radius:9px;padding:13px}.yes{border:2px solid #087865;background:#f2fcf9}b{color:#057763}small{color:#4c6371;display:block}strong{color:#a24b0a;display:block}p{white-space:pre-line}span{font-weight:400;color:#526975;font-size:15px}
summary{cursor:pointer}section.hold{border-left:5px solid #d49032}section.ok{border-left:5px solid #07806a}label{cursor:pointer}label input{accent-color:#087865}body:has(#pending:checked) section:not(.hold){display:none}
</style></head><body>
<header><h1>中文字幕核对　<span>` + desktopBrand + `</span></h1><p>{{stats .}}</p>
绿色边框是初选。比较候选数与字幕时间，无法确定对白是否同步。回到软件按 1 确认、2 取消、3 调整。此页保留初选，最终结果见字幕处理报告。</header>
<label><input type="checkbox" id="pending"> 只看待核对、未找到和异常项目</label>
{{range $r:=.}}<section class="{{if or .Review .ExistingIssue .Conflict .Block .Failed (eq .State "未找到字幕")}}hold{{else if .Pick}}ok{{end}}">
<h2>#{{.No}}　{{.ID}} {{.Segment}}　<span>{{.State}} · {{.Reason}}</span></h2>
<small>{{if .Video}}{{.Video}}<br>{{end}}目标　{{.Target}}{{if .Old}}<br>已有　{{.Old}}{{end}}</small>
{{if .ExistingIssue}}<strong>{{.ExistingIssue}}</strong>{{end}}
{{if .Conflict}}<strong>{{.Conflict}}</strong>{{end}}
{{if .Options}}<article>{{range $i,$o:=.Options}}<div {{if eq (idx $i) $r.Pick}}class="yes"{{end}}>
<b>{{idx $i}}　{{.Source}} · {{.Count}} 条{{if eq (idx $i) $r.Pick}}　已预选{{end}}</b>
<p>{{gap $r $o}}</p><small>{{.Span}}<br>{{.Format}}<br>{{if .Origin}}{{.Origin}}{{else}}{{.Name}}{{end}}</small>
<strong>{{risk $r $o}}</strong><p>{{.First}}</p><p>{{.Middle}}</p><p>{{.Last}}</p></div>{{end}}</article>{{end}}
{{if .Info}}<details><summary>来源记录</summary><small>{{.Info}}</small></details>{{end}}</section>{{end}}</body></html>`))
