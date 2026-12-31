package main

import (
	"bufio"
	"bytes"
	"encoding/xml"
	"fmt"
	"image/jpeg"
	"localmedia/dedup"
	"localmedia/internal/session"
	"os"
	"path/filepath"
	"strings"
)

type changePlan struct {
	titleNotice string
	*Item
	oldArt                                    Cover
	artPlan, fields, newTitle, backup, result string
	replace                                   bool
}

func (p *changePlan) hasWork() bool { return p.replace || len(p.NFOData) > 0 }
func (p *changePlan) planArt(l *Library) {
	path := p.Old.Poster
	if path == "" {
		p.artPlan = "无旧图，菜单 3 → 3 可补"
		return
	}
	p.Poster = path
	ext := strings.ToLower(filepath.Ext(path))
	if p.Old.Posters != 1 || ext != ".jpg" && ext != ".jpeg" {
		p.artPlan = "多主图或非 JPEG，跳过"
		return
	}
	data, e := readSmall(path, 10<<20)
	if e != nil {
		p.artPlan = "旧图不可读或超过 10 MB"
		return
	}
	cfg, e := jpeg.DecodeConfig(bytes.NewReader(data))
	if e != nil || cfg.Width > 6000 || cfg.Height > 6000 {
		p.artPlan = "旧图格式或尺寸异常"
		return
	}
	p.oldArt = Cover{W: cfg.Width, H: cfg.Height, SHA: digest(data), path: path}
	if p.oldArt.wide() {
		p.oldArt.Source = "已有封套"
		p.oldArt.CID = p.ID
		p.oldJacket = &p.oldArt
	}
	p.RefreshArt = true
	p.artPlan = "未找到可用新图"
	l.findCovers(p.Item)
}
func (p *changePlan) selectArt(force bool) {
	if !p.RefreshArt {
		return
	}
	c := p.cover()
	if c == nil {
		return
	}
	old := p.oldArt
	if c.SHA == old.SHA {
		p.artPlan = "相同，保留"
		return
	}
	p.artPlan = "无明确提升，保留"
	if c.cropped() && c.ParentSHA == old.SHA {
		p.replace = true
		p.artPlan = "已有封套裁成右侧竖图"
		return
	}
	if force {
		p.replace = true
		p.artPlan = "覆盖（允许降级）"
		return
	}
	if c.cropped() && !old.wide() && (c.W < old.W || c.H < old.H) {
		p.artPlan = "裁后尺寸变小，保留原竖图"
		return
	}
	if old.wide() && !c.wide() && c.rank() >= old.rank() && c.H >= old.H && c.W*10 >= old.W*4 {
		p.replace = true
		p.artPlan = "横版更新为" + c.tier()
		return
	}
	if c.rank() < old.rank() {
		p.artPlan = "保留" + old.tier() + "，候选为" + c.tier()
		return
	}
	if c.clearSize() && !old.clearSize() {
		p.replace = true
		p.artPlan = old.tier() + "升级为" + c.tier()
		return
	}
	if c.W*c.H > old.W*old.H && min(c.W, c.H) >= min(old.W, old.H) && max(c.W, c.H) >= max(old.W, old.H) {
		p.replace = true
		p.artPlan = "升级分辨率"
		return
	}
	if c.W == old.W && c.H == old.H {
		a, e1 := measure(old)
		b, e2 := measure(*c)
		if e1 == nil && e2 == nil && b.Edge > a.Edge*1.1 && b.Edge-a.Edge >= 5 {
			p.replace = true
			p.artPlan = "同尺寸，边缘清晰度提升"
		}
	}
}
func (p *changePlan) planNFO(l *Library, retitle, translate bool) {
	p.planRefresh(l, retitle, translate, false)
}
func (p *changePlan) planRefresh(l *Library, retitle, translate, syncTitle bool) {
	if p.Old.NFO == "" {
		p.fields = "无旧 NFO，菜单 3 → 2 可补"
		return
	}
	p.NFO = p.Old.NFO
	raw, e := readSmall(p.NFO, nfoLimit)
	if e != nil || digest(raw) != p.OldNFOHash {
		p.fields = "旧 NFO 已变，跳过"
		return
	}
	m, e := l.itemMetadata(p.Item)
	if e != nil {
		p.note(e.Error())
		if !translate && !syncTitle {
			p.fields = "未找到可核实资料"
			return
		}
		// No fresh match. Do not re-apply the old cast/date/studio.
		var local struct {
			Original []string `xml:"originaltitle"`
		}
		if xml.Unmarshal(raw, &local) != nil || len(local.Original) > 1 {
			p.fields = "原名字段不明确，跳过"
			return
		}
		original := ""
		if len(local.Original) == 1 {
			original = strings.TrimSpace(local.Original[0])
		}
		if original == "" {
			_, name := splitNumber(p.ID, p.CurrentTitle)
			if hasKana(name) {
				original = name
			}
		}
		if !validName(original) {
			p.fields = "没有可翻译的日文原名，保留显示片名"
			return
		}
		m = Metadata{ID: p.ID, Original: original}
		p.note("使用已有 NFO 中的日文原名")
	}
	m = l.augmentLanguage(m)
	prior, parseErr := infoFrom(raw)
	if parseErr != nil {
		p.fields = "原件检查失败"
		return
	}
	if syncTitle && strings.TrimSpace(prior.Original) != "" && !sameWork(Metadata{ID: p.ID, Original: prior.Original}, m) {
		p.fields = "原名与来源不一致，跳过"
		p.titleNotice = p.fields
		return
	}
	if prior.Plot == "" && m.Page != "" {
		m.Plot = l.localizedPlot(m)
	}
	p.Info = m
	if syncTitle {
		_, current := splitNumber(p.ID, prior.Title)
		_, original := splitNumber(p.ID, m.Original)
		// Preserve titles already in the target language. An explicit retranslation is still available.
		if current != "" && current != original && goodTranslation(current, "") {
			p.ZH = ""
		} else {
			p.ZH = p.targetTitle(l, m)
			retitle = p.ZH != ""
			if !retitle && m.Page == "" {
				p.fields = "未找到可核实资料"
				return
			}
		}
	}
	if retitle && p.ZH == "" {
		p.ZH = catalogTitle(m)
	}
	if translate {
		_, original := splitNumber(p.ID, m.Original)
		if !validName(original) || anyCodeRE.MatchString(original) || (anyCodeRE.MatchString(m.Original) && !idPattern(p.ID).MatchString(m.Original)) {
			p.fields = "日文原名无效或番号冲突，跳过"
			return
		}
		localized := m
		localized.Original = original
		p.ZH, p.TitleSource = l.chinese(localized)
		retitle = p.ZH != ""
		if !retitle {
			p.missingTitle(l)
			p.TitleSource = cleanTranslationReason(p.TitleSource) + "，保留显示片名"

			if l.offline {
				p.TitleSource = "本地无可用译文，保留显示片名"
			}
			if m.Page == "" || strings.TrimSpace(p.CurrentTitle) == "" {
				p.fields = p.TitleSource
				return
			}
		}
		p.note(p.TitleSource)
	}
	p.NFOData, p.fields, e = updateXML(raw, m, retitle, p.ZH)
	if e != nil {
		p.fields = e.Error()
		p.NFOData = nil
		return
	}
	if len(p.NFOData) > 0 {
		var check Movie
		if xml.Unmarshal(p.NFOData, &check) != nil {
			p.fields = "内容校验异常"
			p.NFOData = nil
			return
		}
		p.newTitle = check.Title
	}
}
func changeReport(dir, file string, plans []*changePlan) error {
	head := []string{"番号", "封面计划", "旧尺寸", "候选尺寸", "图片来源", "NFO 变更", "原显示片名", "新显示片名", "资料来源", "结果", "备份状态或子目录", "影片目录", "原图文件", "原 NFO 文件", "详情", "翻译结果来源", "日文原名", "候选封面处理", "候选图缓存路径", "编号提示"}
	all, updates := [][]string{head}, [][]string{head}
	for _, p := range plans {
		src, path := "", ""
		if c := p.cover(); c != nil {
			path = c.path
			src = c.Source
		}
		old := ""
		if p.oldArt.SHA != "" {
			old = resolution(&p.oldArt)
		}
		row := []string{p.ID, p.artPlan, old, resolution(p.cover()), src, p.fields, p.CurrentTitle, p.newTitle, sourceName(p.Info), p.result, p.backup, filepath.Dir(p.Video), p.Old.Poster, p.Old.NFO, p.Note, p.TitleSource, p.Info.Original, p.processing(), path, p.MediaNotice}
		all = append(all, row)
		if p.hasWork() {
			updates = append(updates, row)
		}
	}
	return dedup.WriteWorkbook(filepath.Join(dir, file+".xlsx"), []string{"覆盖项目", "全部影片"}, [][][]string{updates, all}, []int{17, 30, 17, 17, 18, 40, 42, 42, 24, 38, 27, 65, 68, 68, 65, 36, 56, 54, 72, 52})
}
func (p *changePlan) preflight(dir string, withBackup bool) error {
	if e := validateBefore(p.Item); e != nil {
		return e
	}
	root := filepath.Join(dir, p.backup)
	if withBackup {
		if e := os.Mkdir(root, 0700); e != nil {
			return e
		}
	}
	save := func(path, hash string) error {
		raw, e := readSmall(path, 10<<20)
		if e != nil || digest(raw) != hash {
			return fmt.Errorf("原件变化，取消覆盖 %s", path)
		}
		if !withBackup {
			return nil
		}
		return createOnly(filepath.Join(root, filepath.Base(path)), raw)
	}
	if p.replace {
		c := p.cover()
		raw, e := readSmall(c.path, 10<<20)
		if e != nil || digest(raw) != c.SHA {
			return fmt.Errorf("候选图已改变")
		}
		if e = save(p.Poster, p.oldArt.SHA); e != nil {
			return e
		}
	}
	if len(p.NFOData) > 0 {
		return save(p.NFO, p.OldNFOHash)
	}
	return nil
}
func (p *changePlan) commit(dir string, withBackup bool) error {
	swap := func(path, hash string, data []byte) error {
		if len(data) == 0 {
			return fmt.Errorf("拒绝写入空内容")
		}
		if e := validateBefore(p.Item); e != nil {
			return e
		}
		if withBackup {
			original, e := readSmall(filepath.Join(dir, p.backup, filepath.Base(path)), 10<<20)
			if e != nil || digest(original) != hash {
				return fmt.Errorf("本机备份校验失败")
			}
		}
		f, e := os.CreateTemp(filepath.Dir(path), ".nas-update-*.tmp")
		if e != nil {
			return e
		}
		tmp := f.Name()
		defer func() {
			if tmp != "" {
				os.Remove(tmp)
			}
		}()
		_, e = f.Write(data)
		if e == nil {
			e = f.Sync()
		}
		cl := f.Close()
		if e != nil {
			return e
		}
		if cl != nil {
			return cl
		}
		temp, e := readSmall(tmp, 10<<20)
		if e != nil || !bytes.Equal(temp, data) {
			return fmt.Errorf("临时文件校验失败")
		}
		if e = validateBefore(p.Item); e != nil {
			return e
		}
		old, e := readSmall(path, 10<<20)
		if e != nil || digest(old) != hash {
			return fmt.Errorf("原件变化，未替换")
		}
		if e = os.Rename(tmp, path); e != nil {
			return e
		}
		tmp = ""
		after, e := readSmall(path, 10<<20)
		if e != nil || !bytes.Equal(after, data) {
			if !withBackup {
				return fmt.Errorf("写后核对失败，本次无备份，请检查 %s", path)
			}
			return fmt.Errorf("写后核对失败，请检查本机备份")
		}
		return nil
	}
	if p.replace {
		c := p.cover()
		data, e := readSmall(c.path, 10<<20)
		if e != nil || digest(data) != c.SHA {
			return fmt.Errorf("候选图校验失败")
		}
		if e = swap(p.Poster, p.oldArt.SHA, data); e != nil {
			return e
		}
		p.result = "封面已更新 "
	}
	if len(p.NFOData) > 0 {
		if e := swap(p.NFO, p.OldNFOHash, p.NFOData); e != nil {
			return e
		}
		p.result += "NFO 已更新"
	}
	return nil
}

func refreshExisting(r *bufio.Reader, base string, entries []*dedup.Entry, online bool) error {
	opt, e := choice(r, "只覆盖已有文件，不补缺。1 = 仅封面，2 = 仅 NFO，3 = 两者，0 = 返回主菜单\n> ", "1230")
	if e != nil {
		return e
	}
	if opt == "0" {
		return session.Home
	}
	art, text := opt != "2", opt != "1"
	force, retitle, translate := false, false, false
	if art {
		fmt.Println("自动选图并裁剪封套右侧", coverOrder)
		v, e := choice(r, "1 = 只升级并裁剪已识别的横版封套（推荐）\n2 = 允许用不同的新图覆盖，即使分辨率降低   0 = 返回主菜单\n> ", "120")
		if e != nil {
			return e
		}
		if v == "0" {
			return session.Home
		}
		force = v == "2"
	}
	var titles map[string]string
	if text {
		v, e := choice(r, "NFO 更新原名、发行资料、厂牌，补入演员。新资料缺失的字段保留。\n1 = 保留原显示片名（推荐）\n2 = 重写显示片名（本机中文表优先，否则使用新原名）\n3 = 日文原名翻译成中文（联网时向 "+translationName(base)+" 发送原名，失败保留显示片名）\n0 = 返回主菜单\n> ", "1230")
		if e != nil {
			return e
		}
		if v == "0" {
			return session.Home
		}
		retitle = v == "2"
		translate = v == "3"
		if retitle {
			titles, e = titleMap(base)
			if e != nil {
				return e
			}
		}
	}
	offline := true
	if online {
		v, e := choice(r, "1 = 重新联网查资料并预览（按番号查询厂牌、DMM、JavDB、JavBus、JavLibrary、R18.dev、NJAV、JavLand、JavTrailers、JavDatabase、MGStage）\n2 = 仅用缓存预览   0 = 返回主菜单\n> ", "120")
		if e != nil {
			return e
		}
		if v == "0" {
			return session.Home
		}
		offline = v == "2"
	} else {
		fmt.Println("当前仅用本地缓存，可在菜单 8 更改。")
	}
	l := library(filepath.Join(base, "缓存"), offline)
	defer l.closeGoogle()
	l.fresh = !offline
	l.sessionDB = !offline && sessionEnabled(base)
	if l.sessionDB {
		fmt.Println("JavDB 检索将使用工具专用浏览器，登录失效时请到 8 → 3。")
	}
	l.translate = translate && !offline
	if translate {
		if offline {
			fmt.Println("离线模式只用本机译文缓存，无译文保留现有片名。")
		} else {
			fmt.Println("优先用匹配原名的译文缓存，缺少译文时向 " + translationName(base) + " 发送日文原名。")
		}
	}
	l.mode = "13"
	var items []*Item
	var plans []*changePlan
	for i, v := range entries {
		l.live = progressAt(i+1, len(entries), v.DisplayID())
		l.live.show("检查已有文件")
		l.workingID = v.ID
		x := prepare(l, v, "13", titles)
		p := &changePlan{Item: x, artPlan: "不处理", fields: "不处理", result: "未更改"}
		plans = append(plans, p)
		if x.Blocked {
			p.result = "跳过，见详情"
			l.live.show("跳过", summaryReason(x.Note))
			continue
		}
		if rawTitle := strings.TrimSpace(x.CurrentTitle); anyCodeRE.MatchString(rawTitle) && !idPattern(x.ID).MatchString(rawTitle) {
			p.result = "跳过，原片名中的番号与文件名冲突"
			l.live.show(p.result)
			continue
		}
		if text {
			p.planNFO(l, retitle, translate)
			l.live.refreshText(p, translate, retitle)
		}
		if art {
			p.planArt(l)
			if !p.RefreshArt {
				l.live.show("封面", p.artPlan)
			}
			if p.RefreshArt {
				items = append(items, x)
			}
		}
	}
	if len(items) > 0 {
		fmt.Println("封面核对中，剔除跨番号重复图后确定选图。")
	}
	crossCheck(items)
	var batch []*changePlan
	n, c := 0, 0
	for i, p := range plans {
		p.selectArt(force)
		if p.RefreshArt {
			progressAt(i+1, len(plans), p.displayID()).finalCover(p.Item, p.artPlan+"（预览）")
		}
		if !p.hasWork() {
			continue
		}
		p.backup = "待选择"
		p.result = "待确认"
		batch = append(batch, p)
		if p.replace {
			c++
		}
		if len(p.NFOData) > 0 {
			n++
		}

	}
	dir, e := newReport(filepath.Join(base, "记录"))
	if e != nil {
		return e
	}
	if e = l.saveTrace(dir); e != nil {
		return e
	}
	if e = changeReport(dir, "覆盖预览", plans); e != nil {
		return e
	}
	fmt.Println("覆盖预览目录", dir)
	openPreview(dir)
	if len(batch) == 0 {
		fmt.Println("没有需要覆盖的文件。")
		return nil
	}
	fmt.Printf("共 %d 张封面，%d 份 NFO。请查看「覆盖预览.xlsx」。\n", c, n)
	if force {
		fmt.Println("注意：本次允许封面降级。")
	}
	if (retitle || translate) && n > 0 {
		fmt.Println("注意：本次允许重写手动片名。")
	}
	v, e := choice(r, "1 = 备份后整批覆盖（推荐）   2 = 取消\n3 = 不备份直接覆盖（本批原件无法通过工具恢复）   0 = 返回主菜单\n> ", "1230")
	if e != nil || v == "2" {
		return e
	}
	if v == "0" {
		return session.Home
	}
	withBackup := v == "1"
	if withBackup {
		if e = os.Mkdir(filepath.Join(dir, "原件备份"), 0700); e != nil {
			return e
		}
	}
	for i, p := range batch {
		p.backup = "未备份（直接覆盖）"
		if withBackup {
			p.backup = filepath.Join("原件备份", fmt.Sprintf("%04d-%s", i+1, p.ID))
		}
		check := progressAt(i+1, len(batch), p.displayID())
		if withBackup {
			check.show("写前检查与备份")
		} else {
			check.show("写前检查")
		}
		if e = p.preflight(dir, withBackup); e != nil {
			return fmt.Errorf("写前检查未通过，未覆盖任何文件 %s %w", p.ID, e)
		}
		p.result = "未执行"
		if withBackup {
			p.result = "已备份，未执行"
		}
	}
	for i, p := range batch {
		live := progressAt(i+1, len(batch), p.displayID())
		p.result = ""
		if e = p.commit(dir, withBackup); e != nil {
			p.result += "处理停止 " + e.Error()
			live.show("覆盖异常", p.result)
			break
		}
		live.show("覆盖完成", p.result)
	}
	if err := changeReport(dir, "覆盖执行记录", plans); err != nil {
		return fmt.Errorf("执行表保存失败，请核对已处理的文件 %w", err)
	}
	if withBackup {
		fmt.Println("执行记录与本机原件备份", dir)
	} else {
		fmt.Println("本次直接覆盖，未保存原件备份。执行记录", dir)
	}
	if e != nil {
		return fmt.Errorf("已完成的更新保留，请检查执行记录 %w", e)
	}
	return nil
}
