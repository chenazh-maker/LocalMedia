package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"html/template"
	"localmedia/dedup"
	"localmedia/internal/session"
	"localmedia/locales"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func answer(r *bufio.Reader, prompt string) (string, error) {
	fmt.Print(prompt)
	v, e := r.ReadString('\n')
	if e != nil {
		return "", e
	}
	return strings.Trim(strings.TrimSpace(v), "\""), nil
}
func choice(r *bufio.Reader, prompt, allowed string) (string, error) {
	for {
		v, e := answer(r, prompt)
		if e != nil {
			return "", e
		}
		if len(v) == 1 && strings.Contains(allowed, v) {
			return v, nil
		}
		fmt.Println("请按提示输入数字并回车。空回车不执行。")
	}
}
func menuRoot() (string, string, error) {
	exe, e := os.Executable()
	if e != nil {
		return "", "", e
	}
	bin := filepath.Dir(exe)
	if e := dedup.LocalDir(bin); e != nil {
		return "", "", e
	}
	base := filepath.Join(bin, "本机资料")
	for _, p := range []string{base, filepath.Join(base, "缓存"), filepath.Join(base, "记录")} {
		if e = os.Mkdir(p, 0700); e != nil && !os.IsExist(e) {
			return "", "", e
		}
		if !dedup.PlainDir(p) {
			return "", "", fmt.Errorf("本机资料目录异常，停止")
		}
	}
	return bin, base, nil
}
func openPreview(dir string) {
	if st, e := os.Stdin.Stat(); e == nil && st.Mode()&os.ModeCharDevice != 0 {
		dedup.ShowDir(dir)
	}
}
func titleMap(base string) (map[string]string, error) {
	return readTitles(filepath.Join(base, titleFile()))
}
func readTitles(path string) (map[string]string, error) {
	m := map[string]string{}
	d, e := readSmall(path, 4<<20)
	if os.IsNotExist(e) {
		return m, nil
	}
	if e != nil {
		return nil, e
	}
	for i, line := range strings.Split(strings.TrimPrefix(string(d), "\ufeff"), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		k = dedup.InputID(k)
		v = strings.TrimSpace(v)
		if !ok || !supported.MatchString(k) || v == "" || m[k] != "" || len(v) > 1500 {
			return nil, fmt.Errorf("%s 第 %d 行格式错误或重复", filepath.Base(path), i+1)
		}
		m[k] = v
	}
	return m, nil
}
func runMedia(r *bufio.Reader, mode string, state *session.State) error {
	bin, base, e := menuRoot()
	if e != nil {
		return e
	}
	cache, logs := filepath.Join(base, "缓存"), filepath.Join(base, "记录")
	setting := filepath.Join(base, "联网设置.txt")
	current := "询问"
	if v, err := readSmall(setting, 100); err == nil {
		current = strings.TrimSpace(string(v))
	}
	switch mode {
	case "9":
		if e := dedup.LoadRules(bin); e != nil {
			return e
		}
		_, e := enterTitles(r, base, nil)
		return e
	case "6":
		list, e := os.ReadDir(cache)
		if e != nil {
			return e
		}
		count, size := 0, int64(0)
		for _, f := range list {
			if filepath.Ext(f.Name()) == ".jpg" {
				count++
			}
			if st, e := f.Info(); e == nil {
				size += st.Size()
			}
		}
		fmt.Printf("本机缓存共 %d 张候选图，缓存目录 %.2f MB。\n%s\n", count, float64(size)/1048576, base)
		fmt.Println("在「中文片名.txt」每行填写 番号=中文简译。修改已有 NFO 片名请选主菜单 6。")
		openPreview(base)
		return nil
	case "engine":
		return translationSettings(r, base)
	case "login", "logout":
		return browserSettings(r, base, mode, current)
	case "8":
		fmt.Println("当前联网设置：", current)
		v, e := choice(r, "1 = 每次询问，2 = 只读本地缓存，0 = 不修改\n> ", "120")
		if e != nil || v == "0" {
			return e
		}
		s := "询问"
		if v == "2" {
			s = "仅离线"
		}
		if e = saveCache(setting, []byte(s)); e == nil {
			if s == "仅离线" {
				stopBrowser()
			}
			fmt.Println("已保存：", s)
		}
		return e
	}
	path, e := state.Directory(r, "选择单片文件夹或媒体库根目录（递归扫描）")
	if e != nil || path == "" {
		return e
	}
	root, e := filepath.Abs(path)
	if e != nil {
		return e
	}
	root, e = filepath.EvalSymlinks(root)
	if e != nil {
		return e
	}
	if dedup.Overlap(root, bin) {
		return fmt.Errorf("扫描目录与软件目录重叠")
	}
	rep, e := dedup.MediaScan(root, bin)
	if e != nil {
		return e
	}
	state.Last = root
	if len(rep.All) == 0 {
		fmt.Println("没有找到视频。")
		return nil
	}
	for _, v := range rep.All {
		recoverID(v)
	}
	nTitles := len(rep.All)
	seenGroups := map[string]bool{}
	for _, e := range rep.All {
		if e.SiblingKey != "" {
			if seenGroups[e.SiblingKey] {
				nTitles--
			}
			seenGroups[e.SiblingKey] = true
		}
	}
	fmt.Printf("影片 %d 部，处理目标 %d 项。目标目录 %s\n", nTitles, len(rep.All), root)
	if mode == "13" {
		return refreshExisting(r, base, rep.All, current == "询问")
	}
	if mode == "10" || mode == "11" {
		return updateTitles(r, base, rep.All, current == "询问", mode == "11")
	}
	if mode == "5" {
		all, needN, needP, skip, needOriginal := 0, 0, 0, 0, 0
		var lines strings.Builder
		var eligible []*dedup.Entry
		for i, v := range rep.All {
			check := checkMedia(v)
			msg := check.message()
			if check.needNFO {
				needN++
			}
			if check.needPoster {
				needP++
			}
			if check.needOriginal {
				needOriginal++
			}
			if len(check.issues) > 0 {
				skip++
			} else if check.canFill() {
				eligible = append(eligible, v)
			} else if !check.needOriginal {
				all++
			}
			if v.MediaNotice != "" {
				msg += " · " + v.MediaNotice
			}
			progressAt(i+1, len(rep.All), v.ID).show("缺失检查", msg)
			fmt.Fprintf(&lines, "%s\t%s\t%s\r\n", v.ID, msg, v.Path)
		}
		dir, e := newReport(logs)
		if e != nil {
			return e
		}
		if e = createOnly(filepath.Join(dir, "缺失检查.txt"), []byte("\ufeff"+lines.String())); e != nil {
			return e
		}
		fmt.Printf("齐全 %d，缺 NFO %d，缺主图 %d，待核对 %d。报告 %s\n", all, needN, needP, skip, dir)
		if needOriginal > 0 {
			fmt.Printf("另有 %d 份已有 NFO 缺原名。仅列入检查报告，继续补缺不会改写已有 NFO。\n", needOriginal)
		}
		if skip > 0 {
			fmt.Printf("待核对项本轮不写入。可安全补缺 %d 项。\n", len(eligible))
		}
		if len(eligible) == 0 {
			return nil
		}
		v, e := choice(r, "1 = 继续补缺失的文件（已有文件保留），2 = 仅检查\n> ", "12")
		if e != nil || v == "2" {
			return e
		}
		rep.All = eligible
		mode = "3"
	}
	offline := true
	translate := false
	if mode != "12" {
		fmt.Println("自动选图并裁剪封套右侧", coverOrder)
	}
	if mode == "4" {
		fmt.Println("仅新增缺失的 poster.jpg。单图也会采用。选定后自动写入，不再逐片确认。")
		prompt, keys := "2 = 仅用本机缓存并自动补图，0 = 返回主菜单\n> ", "20"
		if current == "询问" {
			prompt = "1 = 联网并自动补图（按番号查询 DMM、JavDB、R18.dev、JavLibrary、JavBus、NJAV、JavLand、JavTrailers、JavDatabase、MGStage）\n" + prompt
			keys += "1"
		}
		opt, e := choice(r, prompt, keys)
		if e != nil {
			return e
		}
		if opt == "0" {
			return session.Home
		}
		offline = opt == "2"
	} else if current == "询问" {
		if mode == "12" {
			fmt.Println("只补缺失的 NFO，按番号查厂牌、R18.dev、JavDB、JavLibrary、JavBus、NJAV、JavLand、JavTrailers、JavDatabase 和 MGStage，不查图、不修改已有文件。")
		} else {
			fmt.Println("按番号查厂牌、DMM、R18.dev、JavDB、JavLibrary、JavBus、NJAV、JavLand、JavTrailers、JavDatabase、MGStage，不上传视频、NFO 或路径。自动选图，无需逐片确认。")
		}
		prompt, keys := "1 = 联网查资料并自动翻译（只将缺译的日文原名发送给 "+translationName(base)+"）\n2 = 仅本机缓存，3 = 联网查资料但不发送片名，0 = 返回主菜单\n> ", "1230"
		opt, e := choice(r, prompt, keys)
		translate = mode != "4" && opt == "1"
		if e == nil && opt == "0" {
			return session.Home
		}
		if e != nil {
			return e
		}
		offline = opt == "2"
	} else {
		fmt.Println("当前仅用本机缓存。可在菜单 8 更改。")
	}
	var titles map[string]string
	if mode != "4" {
		titles, e = titleMap(base)
		if e != nil {
			return e
		}
	}
	l := library(cache, offline)
	defer l.closeGoogle()
	l.sessionDB = !offline && sessionEnabled(base)
	if l.sessionDB {
		fmt.Println("JavDB 检索将使用工具专用浏览器，登录失效时请到 8 → 3。")
	}
	l.translate = translate
	l.mode = mode
	var items []*Item
	for index, v := range rep.All {
		l.live = progressAt(index+1, len(rep.All), v.DisplayID())
		l.live.show("检查文件与资料")
		l.workingID = v.ID
		x := prepare(l, v, mode, titles)
		items = append(items, x)
		if x.Blocked {
			l.live.show("跳过", summaryReason(x.Note))
		}
	}
	if mode == "3" || mode == "12" {
		l.retryText(items)

	}
	if mode != "12" {
		fmt.Println("封面核对中，剔除跨番号重复图后确定选图。")
		crossCheck(items)
		for i, x := range items {
			if !x.Blocked && x.Old.Poster == "" {
				progressAt(i+1, len(items), x.displayID()).finalCover(x, "拟新增")
			}
		}
	}

	dir, e := newReport(logs)
	if e != nil {
		return e
	}
	if err := l.saveTrace(dir); err != nil {
		fmt.Println("网络诊断保存失败", err)
	}
	fmt.Printf("缓存命中 %d 个文件，实际联网 %d 次。预览目录：%s\n", l.hits, l.requests, dir)
	if e = report(dir, items, "写入预览", l); e != nil {
		return e
	}
	if mode == "12" {
		fmt.Println("可在「写入预览.html」查看原名、演员及日期。仅新增缺失的 NFO。")
	} else if mode != "4" {
		fmt.Println("封面将自动选择。可在「写入预览.html」查看片名和图片。")
	}
	return importAuto(r, dir, items, l, mode == "4")
}

func importAuto(r *bufio.Reader, dir string, items []*Item, l *Library, auto bool) (err error) {
	cancelled := false
	defer func() {
		if l.mode != "4" {
			if e := nfoReport(dir, items, cancelled); e != nil {
				fmt.Println("NFO 报告生成失败", e)
				if err == nil {
					err = e
				}
			}
		}
		if l.mode != "12" {
			if e := coverReport(dir, items, cancelled); e != nil {
				fmt.Println("封面表格生成失败", e)
				if err == nil {
					err = e
				}
			}
		}
		if e := report(dir, items, "执行记录", l); e != nil {
			fmt.Println("记录生成失败", e)
			if err == nil {
				err = e
			}
		}
		openPreview(dir)
	}()
	var batch []*Item
	n, p := 0, 0
	for _, x := range items {
		if !x.ready() {
			continue
		}
		batch = append(batch, x)
		if len(x.NFOData) > 0 {
			n++
		}
		if x.cover() != nil {
			p++
		}
	}
	if len(batch) == 0 {
		fmt.Println("没有可新增的文件。")
		return nil
	}
	fmt.Printf("将新增 %d 份 NFO、%d 张封面，已有文件保留。\n", n, p)
	if !auto {
		openPreview(dir)
		prompt, keys := "1 = 整批写入，自动选图（含单图、低清图及横图）   2 = 取消全部", "12"
		if l.mode == "12" {
			prompt = "1 = 整批新增缺失的 NFO（含部分资料）   2 = 取消全部"
		}
		if n > 0 {
			keys += "4"
			prompt += "\n4 = 键入或修改待新增的中文片名"
		}
		for revision := 1; ; revision++ {
			opt, e := choice(r, prompt+"\n> ", keys)
			if e != nil {
				return e
			}
			if opt == "2" {
				cancelled = true
				fmt.Println("已取消，未写入。")
				return nil
			}
			if opt == "1" {
				break
			}
			changed, e := enterTitles(r, filepath.Dir(l.dir), items)
			if e != nil {
				return e
			}
			if changed {
				label := fmt.Sprintf("改名后预览-%02d", revision)
				if e = report(dir, items, label, l); e != nil {
					return e
				}
				fmt.Println("新版预览", filepath.Join(dir, label+".html"))
			}
		}
	}
	failures := 0
	for i, x := range batch {
		if e := applyItem(x); e != nil {
			failures++
			x.Failure = e.Error()
			x.Result += " 处理异常：" + x.Failure
			progressAt(i+1, len(batch), x.displayID()).show("写入异常", x.Result)
		} else {
			progressAt(i+1, len(batch), x.displayID()).show("写入完成", x.Result)
		}
	}
	fmt.Printf("处理完成，成功 %d 项，异常 %d 项。\n", len(batch)-failures, failures)
	return nil
}
func newReport(dir string) (string, error) {
	return os.MkdirTemp(dir, time.Now().Format("2006-01-02_15-04-05_"))
}
func report(dir string, items []*Item, label string, l *Library) error {
	ordered := make([]*Item, 0, len(items))
	for _, x := range items {
		if x.choices() {
			ordered = append(ordered, x)
		}
	}
	for _, x := range items {
		if !x.choices() {
			ordered = append(ordered, x)
		}
	}
	items = ordered
	rec := struct {
		Label          string
		Mode           string
		Items          []*Item
		Requests, Hits int
	}{label, l.mode, items, l.requests, l.hits}
	j, e := json.MarshalIndent(rec, "", "  ")
	if e != nil {
		return e
	}
	if e = createOnly(filepath.Join(dir, label+".json"), j); e != nil {
		return e
	}
	var b strings.Builder
	t, e := template.New("report").Funcs(template.FuncMap{
		"tr": locales.Text,
		"actions": func(i *Item) string {
			return locales.Text(i.actions())
		},
		"javdb": func(id string) string {
			if !supported.MatchString(id) {
				return ""
			}
			return productURL(id, "JavDB")
		},
		"actors": func(m Metadata) string { return strings.Join(m.Actors, "、") },
	}).Parse(reportTemplate())
	if e != nil {
		return e
	}
	if e = t.Execute(&b, rec); e != nil {
		return e
	}
	return createOnly(filepath.Join(dir, label+".html"), []byte(b.String()))
}

const reportPage = `<!doctype html><html lang="zh-CN"><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><meta name="referrer" content="no-referrer"><title>{{.Label}} · ` + desktopBrand + `</title>
<style>body{max-width:1050px;background:#f3f6f6;margin:30px auto;font:15px/1.65 "Microsoft Yahei",sans-serif;color:#18333c;padding:0 16px}header,article{padding:20px 26px;margin:15px 0;background:white;border-radius:14px;overflow-wrap:anywhere}header{background:#124948;color:white}h1,h2,p{margin:4px 0}h2{font:700 21px monospace}a{color:#19716a}a:visited{color:#6b4c93}header a{color:#d0ffeb!important}small{font-size:14px;color:#61727a}strong{color:#15564a}aside{color:#905614}b{color:#145d6a}details{margin:7px 0}summary{cursor:pointer}</style>
<header>` + desktopBrand + `<h1>{{.Label}}</h1>{{len .Items}} 个处理目标 · 缓存命中 {{.Hits}} 项 · 网络请求 {{.Requests}} 次
{{if ne .Mode "12"}}<p>高清原生竖图 → 高清横图裁右侧 → 低清原生竖图 → 低清横图裁右侧。原图短边至少 480 且长边至少 640 像素归入清晰档。标准比例横图没有可辨书脊时裁右半幅，非典型比例整图仅作备用。同档按总像素、边缘清晰度和文件大小选择。已有封面保留。单图、低清图、横图、差异图和缺图等项目列入「封面处理报告.xlsx」的「待处理」页。</p>{{if eq .Label "执行记录"}}<p><a href="封面处理报告.xlsx">打开封面处理报告</a></p>{{end}}{{end}}{{if ne .Mode "4"}}<p>只新建缺失的 NFO。未核实原名时不生成 NFO，仍可补封面。已有 NFO 缺原名时会在报告中标注。按 4 可修订待写入片名。</p>{{if eq .Label "执行记录"}}<p><a href="NFO处理报告.xlsx">打开 NFO 处理报告</a></p>{{end}}{{end}}</header>
{{range .Items}}<article><h2>{{.ID}}　{{.ZH}}</h2>{{with javdb .ID}}<a href="{{.}}" target="_blank" rel="noopener noreferrer">去 JavDB 手动查 ↗</a>{{end}}{{if .TitleSource}}<p><b>{{.TitleSource}}</b></p>{{end}}<small>{{.Video}}</small><p><strong>计划　{{actions .}}</strong></p>
{{if .Result}}<p><b>执行结果　{{.Result}}</b></p>{{end}}<aside>{{.Note}}</aside>
{{if .Info.Original}}<details {{if eq $.Mode "12"}}open{{end}}><summary>文字资料与来源</summary>{{.Info.Original}}<p>{{actors .Info}}　·　{{.Info.Studio}}　{{.Info.Date}}</p>{{if .Info.Page}}<a href="{{.Info.Page}}" target="_blank" rel="noopener noreferrer">资料来源</a>{{end}}{{if .Info.ExtraPage}} · <a href="{{.Info.ExtraPage}}" target="_blank" rel="noopener noreferrer">补充资料</a>{{end}}</details>{{end}}
{{if .Recommend}}<p><b>自动选择 {{.Recommend}}　{{.Why}}</b>　{{if .Near}}画面近似{{else}}画面有差异{{end}}</p>
<div style="display:grid;grid-template-columns:1fr 1fr;gap:12px;text-align:center">
<a href="../../缓存/{{.A.File}}" target="_blank">A　{{.DetailA}}<br><img style="width:100%;height:58vh;object-fit:contain" loading="lazy" src="../../缓存/{{.A.File}}" alt="A"></a>
<a href="../../缓存/{{.B.File}}" target="_blank">B　{{.DetailB}}<br><img style="width:100%;height:58vh;object-fit:contain" loading="lazy" src="../../缓存/{{.B.File}}" alt="B"></a></div>
{{else}}{{with .CropFile}}<p><a href="../../缓存/{{.}}" target="_blank"><img src="../../缓存/{{.}}" alt="裁剪后预览" loading="lazy" style="max-width:100%;max-height:360px"></a></p>{{end}}{{if .A.SHA}}<a href="../../缓存/{{.A.File}}" target="_blank">A　{{.A.CID}}　{{.A.W}} × {{.A.H}}</a>　{{end}}
{{if .B.SHA}}<a href="../../缓存/{{.B.File}}" target="_blank">B　{{.B.CID}}　{{.B.W}} × {{.B.H}}</a>{{end}}
{{end}}</article>{{end}}</html>`

func reportTemplate() string {
	if !locales.English() {
		return reportPage
	}
	return strings.NewReplacer(
		"lang=\"zh-CN\"", "lang=\"en\"",
		"本地影音 LocalMedia", "LocalMedia",
		" 个处理目标 · 缓存命中 ", " items · Cache hits ",
		" 项 · 网络请求 ", " · Requests ",
		"}} 次", "}}",
		"打开封面处理报告", "Open cover report",
		"打开 NFO 处理报告", "Open NFO report",
		"去 JavDB 手动查", "Look up on JavDB",
		"计划　", "Plan · ",
		"执行结果　", "Result · ",
		"文字资料与来源", "Metadata and sources",
		"资料来源", "Source",
		"补充资料", "Additional data",
		"自动选择 ", "Auto-selected ",
		"画面近似", "Similar images",
		"画面有差异", "Different images",
		"裁剪后预览", "Crop preview",
		"高清原生竖图 → 高清横图裁右侧 → 低清原生竖图 → 低清横图裁右侧。原图短边至少 480 且长边至少 640 像素归入清晰档。标准比例横图没有可辨书脊时裁右半幅，非典型比例整图仅作备用。同档按总像素、边缘清晰度和文件大小选择。已有封面保留。单图、低清图、横图、差异图和缺图等项目列入「封面处理报告.xlsx」的「待处理」页。", "High-resolution portraits are preferred, followed by high-resolution crops and lower-resolution images. The threshold is 480 × 640. Existing covers are preserved. Review uncertain choices in the cover report.",
		"只新建缺失的 NFO。未核实原名时不生成 NFO，仍可补封面。已有 NFO 缺原名时会在报告中标注。按 4 可修订待写入片名。", "Only missing NFOs with a verified original title can be created. Covers can be added independently.",
		"{{.Label}}", "{{tr .Label}}",
		"{{.TitleSource}}", "{{tr .TitleSource}}",
		"{{.Note}}", "{{tr .Note}}",
		"{{.Result}}", "{{tr .Result}}",
		"{{.Why}}", "{{tr .Why}}",
	).Replace(reportPage)
}
