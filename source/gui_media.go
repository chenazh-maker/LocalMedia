package main

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"image/jpeg"
	"localmedia/dedup"
	"localmedia/locales"
	"os"
	"path/filepath"
	"strings"
)

// Sources, paths, and all bytes to be written stay in Go. The UI can choose
// only among the post-crossCheck options for the exact row that owns them.
type mediaTask struct {
	base                                      string
	lib                                       *Library
	refresh, text, art, force, backup, manual bool
	languageMode                              string
	rows                                      []mediaTarget
	index                                     map[string]int
}

type mediaTarget struct {
	plan    *changePlan // immutable source for all subsequent revisions
	view    guiRow
	choices []Cover // option 1 maps to choices[0]. Zero always means no image write.
	best    int
}

func guiMedia(q guiRequest, entries []guiEntry, base string) (*guiPlan, error) {
	if q.Op != "fill" && q.Op != "refresh" || len(entries) == 0 {
		return nil, fmt.Errorf("请选择要补缺或更新的影片")
	}
	mode, ok := map[string]string{"both": "3", "nfo": "12", "art": "4"}[q.Mode]
	if !ok {
		return nil, fmt.Errorf("请选择资料、封面或两者")
	}
	localized := q.Text == "convert" || q.Text == "gaps"
	var fields fieldSelection
	if q.TargetLang != "" || q.NFOFields != nil {
		if q.Text != "convert" || q.Op != "refresh" || q.Mode != "nfo" || q.NoBackup || (q.TargetLang != "zh" && q.TargetLang != "en") || len(q.NFOFields) == 0 {
			return nil, fmt.Errorf("请选择目标语言和转换字段")
		}
		fields = fieldSelection{}
		for _, field := range q.NFOFields {
			switch field {
			case "title", "plot", "actor", "director", "studio", "genre", "tag":
			default:
				return nil, fmt.Errorf("无效的转换字段")
			}
			if fields[field] {
				return nil, fmt.Errorf("重复的转换字段")
			}
			fields[field] = true
		}
		// The desktop worker is serial. Freeze target-dependent values in the preview
		// and restore session preferences before returning to the queue.
		previous := languages.Meta
		languages.Meta = q.TargetLang
		defer func() { languages.Meta = previous }()
		if !fields["title"] && !fields["plot"] {
			q.Translate = false
		}
	}
	if localized && (q.Op != "refresh" || q.Mode != "nfo" || q.NoBackup || q.Text == "convert" && metaLanguage() == "original") {
		return nil, fmt.Errorf("资料语言操作仅处理已有 NFO，必须备份")
	}
	if metaLanguage() == "original" {
		q.Translate = false
		if q.Text == "translate" || q.Text == "sync" {
			q.Text = "keep"
		}
	}
	syncTitle := q.Op == "refresh" && q.Mode != "art" && q.Text == "sync"
	if syncTitle && q.NoBackup {
		return nil, fmt.Errorf("同步片名必须备份原件")
	}
	t := &mediaTask{base: base, refresh: q.Op == "refresh", text: q.Mode != "art", art: q.Mode != "nfo",
		force: q.Force, backup: !q.NoBackup, manual: q.Manual, index: map[string]int{}}
	if localized {
		t.languageMode = q.Text
	}
	if t.refresh {
		mode = "13"
		if t.text && !localized && !syncTitle && q.Text != "" && q.Text != "keep" && q.Text != "reset" && q.Text != "translate" {
			return nil, fmt.Errorf("未知的片名更新方式")
		}
	}
	if err := t.checkDirs(); err != nil {
		return nil, err
	}
	l := library(filepath.Join(base, "缓存"), !q.Online)
	t.lib = l
	l.mode = mode
	l.fresh = t.refresh && q.Online && !localized
	l.sessionDB = q.Online && sessionEnabled(base)
	l.translate = q.Online && t.text && (((!t.refresh || localized || syncTitle) && q.Translate) || (t.refresh && q.Text == "translate"))
	l.engine = q.Engine
	if l.engine == "" {
		l.engine = translationMode(base)
	}
	if l.engine != "1" && l.engine != "2" && l.engine != "3" {
		return nil, fmt.Errorf("翻译来源无效")
	}
	defer l.closeGoogle()
	var titles map[string]string
	if t.text && (!t.refresh || localized || syncTitle || q.Text == "reset") && fields.includes("title") {
		var err error
		titles, err = titleMap(base)
		if metaLanguage() == "original" {
			titles = nil
		}
		if err != nil {
			return nil, err
		}
	}
	var items []*Item
	seen := map[string]bool{}
	for i, en := range entries {
		if guiStopped() {
			return nil, fmt.Errorf("准备已停止，未修改影片目录")
		}
		v := en.V
		if _, exists := t.index[en.Key]; exists || en.Key == "" || v == nil || seen[strings.ToLower(v.Path)] {
			return nil, fmt.Errorf("目标无效或重复，请重新扫描")
		}
		t.index[en.Key] = i
		seen[strings.ToLower(v.Path)] = true
		guiProgress(i+1, len(entries), "核对资料与封面 · "+v.DisplayID())
		l.workingID = v.ID
		p := &changePlan{artPlan: "不处理", fields: "不处理", result: "未更改"}
		if err := t.checkEntry(v); err != nil {
			p.Item = &Item{ID: v.ID, Video: v.Path, Blocked: true, Note: err.Error()}
		} else {
			p.Item = prepare(l, v, mode, titles)
			if t.refresh && !p.Blocked {
				if t.text {
					if localized {
						p.planLanguage(l, q.Text == "gaps", fields)
					} else {
						p.planRefresh(l, q.Text == "reset", q.Text == "translate", syncTitle)
					}
				}
				if t.art {
					p.planArt(l)
				}
			}
		}
		p.retainCandidates = t.art
		items = append(items, p.Item)
		t.rows = append(t.rows, mediaTarget{plan: p, view: guiRow{Key: en.Key, ID: v.DisplayID(), Path: v.Path, Name: filepath.Base(v.Path)}})
	}
	if guiStopped() {
		return nil, fmt.Errorf("准备已停止，未修改影片目录")
	}
	if !t.refresh && t.text {
		l.retryText(items)
	}
	if t.art {
		crossCheck(items)
	}
	for i := range t.rows {
		if guiStopped() {
			return nil, fmt.Errorf("准备已停止，未修改影片目录")
		}
		t.initRow(&t.rows[i])
	}
	return t.preview(nil, nil)
}

func (t *mediaTask) checkDirs() error {
	for _, sub := range []string{"", "缓存", "记录"} {
		if err := dedup.LocalDir(filepath.Join(t.base, sub)); err != nil {
			return fmt.Errorf("本机资料目录不可用，%w", err)
		}
	}
	return nil
}

func (t *mediaTask) checkEntry(v *dedup.Entry) error {
	if v.Reason != "" {
		return fmt.Errorf("%s", v.Reason)
	}
	if !supported.MatchString(v.ID) || len(v.CandidateIDs) > 1 || len(v.CandidateIDs) == 1 && v.CandidateIDs[0] != v.ID ||
		v.FolderFallback && !strings.EqualFold(v.FolderAnchor, filepath.Dir(v.Path)) {
		return fmt.Errorf("编号或所属目录待核对")
	}
	if !dedup.IsVideo(v.Path) || dedup.Overlap(v.Path, t.base) || !subPlain(filepath.Dir(v.Path)) {
		return fmt.Errorf("目标路径异常或含链接")
	}
	st, e := os.Lstat(v.Path)
	if e != nil || !dedup.NormalFile(st) || st.Size() <= 0 || st.Size() != v.Size || !st.ModTime().Equal(v.M) {
		return fmt.Errorf("影片属性已变化，请重新扫描")
	}
	old, e := inspectFor(v)
	if e != nil {
		return e
	}
	if old.NFO != "" {
		if _, e = checkMediaNFO(v, old.NFO); e != nil {
			return e
		}
	} else if v.Source == "NFO" {
		return fmt.Errorf("提供编号的 NFO 已变化")
	}
	if t.art && old.Poster != "" {
		if old.Posters != 1 {
			return fmt.Errorf("多份主图，请先核对归属")
		}
		if e = checkMediaPoster(old.Poster); e != nil {
			return e
		}
	}
	return nil
}

// Profile and full decode are verified again when the selected bytes are used.
func verifyMediaArt(c Cover) error {
	b, e := readSmall(c.path, 10<<20)
	if e != nil || c.SHA == "" || digest(b) != c.SHA {
		return fmt.Errorf("候选图已变化，请重新预览")
	}
	cfg, e := jpeg.DecodeConfig(bytes.NewReader(b))
	if e != nil || cfg.Width != c.W || cfg.Height != c.H || cfg.Width > 4800 || cfg.Height > 6000 {
		return fmt.Errorf("候选图尺寸或格式异常")
	}
	if _, e = jpeg.Decode(bytes.NewReader(b)); e != nil {
		return fmt.Errorf("候选图不能完整解码")
	}
	return nil
}

func (t *mediaTask) initRow(m *mediaTarget) {
	p, r := m.plan, &m.view
	r.Multi = p.Old.Solo
	if p.Blocked {
		r.Review = true
		r.Reason = p.Note
		return
	}
	r.Old = p.CurrentTitle
	if t.refresh && t.text {
		r.Title = p.CurrentTitle
		r.TitleNotice = p.titleNotice
	}
	r.Original = p.Info.Original
	r.Editable = !t.refresh && len(p.NFOData) > 0
	if len(p.NFOData) > 0 {
		var n Movie
		if xml.Unmarshal(p.NFOData, &n) != nil || (!t.refresh && !usableOriginal(p.ID, n.Original)) {
			p.NFOData = nil
			r.Editable = false
			p.note("原名或 XML 未通过检查")
		} else {
			r.Title = n.Title
			r.Plot = n.Plot
			if r.Editable {
				_, r.Title = splitNumber(p.ID, r.Title)
			}
		}
	}
	if t.art && p.Old.Poster != "" {
		r.Image = guiImage(p.Old.Poster)
	}
	if t.art && (!t.refresh && p.Old.Poster == "" || t.refresh && p.RefreshArt) {
		none := guiOption{Name: "不新增封面"}
		if t.refresh {
			none.Name = "保留原图"
			none.Image = r.Image
			none.Detail = resolution(&p.oldArt)
		}
		r.Options = []guiOption{none}
		seen := map[string]bool{}
		best := p.cover()
		for _, c := range p.candidates {
			if seen[c.SHA] || c.SHA == "" || c.SHA == p.oldArt.SHA {
				continue
			}
			if e := verifyMediaArt(c); e != nil {
				p.note(e.Error())
				continue
			}
			seen[c.SHA] = true
			m.choices = append(m.choices, c)
			i := len(m.choices)
			o := guiOption{Index: i, Name: c.Source, Image: guiImage(c.path), Detail: resolution(&c) + " · " + c.tier() + " · " + c.cropInfo()}
			if best != nil && c.SHA == best.SHA {
				m.best = i
				o.Name += " · 推荐"
			}
			if t.refresh {
				test := m.pick(i, t.force)
				o.Detail += " · " + test.artPlan
				if !test.replace {
					o.Disabled = true
				}
			}
			r.Options = append(r.Options, o)
		}
		if len(m.choices) == 0 {
			r.Options = nil
		}
		if m.best > 0 && !r.Options[m.best].Disabled && (!t.refresh || !t.manual) {
			r.Pick = m.best
		}
	}
	for _, o := range r.Options {
		if o.Index > 0 && !o.Disabled {
			r.Can = true
		}
	}
	r.Can = r.Can || len(p.NFOData) > 0
	r.Selected = r.Can
}

// Always derive a new plan from the immutable candidate set. selectArt changes
// replace in place. Reusing a previous selection would keep stale write intent.
func (m *mediaTarget) pick(n int, force bool) *changePlan {
	p := *m.plan
	x := *p.Item
	p.Item = &x
	p.replace = false
	p.Selected = ""
	if n == 0 {
		if p.RefreshArt {
			p.artPlan = "保留原图"
		}
		return &p
	}
	c := m.choices[n-1]
	switch c.SHA {
	case p.A.SHA:
		p.Selected = "A"
	case p.B.SHA:
		p.Selected = "B"
	default:
		p.A = c
		p.B = Cover{}
		p.Selected = "A"
		p.DetailA, p.DetailB, p.Recommend, p.Why = "", "", "", "手动选择其他候选"
	}
	p.SmallSource = c.Source == "DMM 小图"
	if p.RefreshArt {
		p.selectArt(force)
	}
	return &p
}

// Keys are not catalog IDs. Two independent copies of the same movie may
// receive different edits. Neither a pathname nor a URL is accepted here.
func (t *mediaTask) selection(q guiRequest) (map[string]bool, error) {
	checked := map[string]bool{}
	for _, key := range q.Keys {
		i, ok := t.index[key]
		if !ok || checked[key] || !t.rows[i].view.Can {
			return nil, fmt.Errorf("勾选的目标已失效，请重新预览")
		}
		checked[key] = true
	}
	for key, n := range q.Picks {
		i, ok := t.index[key]
		if !ok || n < 0 {
			return nil, fmt.Errorf("封面选择无效")
		}
		opts := t.rows[i].view.Options
		if n > 0 && (n >= len(opts) || opts[n].Disabled) {
			return nil, fmt.Errorf("候选图不可用，或未授权降级")
		}
	}
	for key := range q.Edits {
		i, ok := t.index[key]
		if !ok || !t.rows[i].view.Editable {
			return nil, fmt.Errorf("只能编辑本次有可靠原名的新增 NFO")
		}
	}
	return checked, nil
}

func (t *mediaTask) render(m *mediaTarget, r *guiRow) (*changePlan, error) {
	p := m.pick(r.Pick, t.force)
	if p.Blocked {
		r.State = "待核对"
		r.Action = "跳过"
		return p, nil
	}
	if r.Editable && r.Title != m.view.Title {
		edited := titleEdit{Item: Item{ID: p.ID}}
		if err := edited.plan(r.Title); err != nil {
			return nil, fmt.Errorf("%s %w", p.ID, err)
		}
		if anyCodeRE.MatchString(edited.proposed) {
			return nil, fmt.Errorf("%s 片名中另有编号，请核对", p.ID)
		}
		var err error
		p.ZH = edited.proposed
		p.TitleSource = "表格手填"
		p.NFOData, err = nfoBytes(p.Info, p.ZH)
		if err != nil {
			return nil, err
		}
	}
	if len(p.NFOData) > 0 {
		var original Movie
		if t.refresh {
			raw, err := readSmall(p.Old.NFO, nfoLimit)
			if err != nil || digest(raw) != p.OldNFOHash {
				return nil, fmt.Errorf("旧 NFO 已变，跳过")
			}
			original, err = infoFrom(raw)
			if err != nil {
				return nil, err
			}
		}
		next, err := infoFrom(p.NFOData)
		if err != nil {
			return nil, err
		}
		r.NFOChanges = changesBetween(original, next)
	}
	var actions, targets, notes, why []string
	if t.text {
		switch {
		case len(p.NFOData) > 0 && t.refresh:
			actions = append(actions, "更新 NFO")
			targets = append(targets, p.NFO)
			notes = append(notes, p.fields)
		case len(p.NFOData) > 0:
			actions = append(actions, "新增 NFO")
			targets = append(targets, p.NFO)
		case t.refresh:
			if p.Old.NFO == "" {
				p.fields = "没有已有 NFO，请改用补缺"
			}
			why = append(why, p.fields)
		case p.Old.NFO != "":
			why = append(why, "保留已有 NFO")
		default:
			why = append(why, "未核实原名，不新建 NFO")
		}
		if src := sourceName(p.Info); src != "" {
			notes = append(notes, "资料来源 "+src)
		}
		if p.TitleSource != "" {
			notes = append(notes, p.TitleSource)
		}
		if p.Info.Studio != "" {
			notes = append(notes, p.Info.Studio)
		}
		if p.Info.Date != "" {
			notes = append(notes, p.Info.Date)
		}
		if len(p.Info.Actors) > 0 {
			notes = append(notes, strings.Join(p.Info.Actors, "、"))
		}
	}
	if t.art {
		if r.Pick != m.best && len(m.choices) > 0 {
			if r.Pick == 0 {
				p.note("手选或默认保留，不写入封面")
			} else {
				p.note("最终手选 " + p.cover().Source + " " + resolution(p.cover()))
			}
		}
		switch {
		case p.replace:
			actions = append(actions, "替换封面")
			targets = append(targets, p.Poster)
			r.Art = resolution(&p.oldArt) + " → " + resolution(p.cover())
			notes = append(notes, p.artPlan, r.Art)
		case t.refresh:
			if p.Old.Poster == "" {
				p.artPlan = "没有已有封面，请改用补缺"
			}
			if p.RefreshArt && len(m.choices) == 0 {
				p.artPlan = "无不同的合格候选，保留原图"
			}
			r.Art = p.artPlan
			why = append(why, p.artPlan)
		case p.cover() != nil:
			actions = append(actions, "新增封面")
			targets = append(targets, p.Poster)
			r.Art = resolution(p.cover())
			notes = append(notes, p.cover().Source+" "+r.Art)
		case p.Old.Poster != "":
			why = append(why, "已有封面，保留")
		case len(m.choices) > 0:
			why = append(why, "本次不新增封面")
		default:
			why = append(why, "未获得可用封面")
		}
		if p.Conflict {
			why = append(why, "已剔除跨番号重复图")
		}
		if p.Why != "" {
			notes = append(notes, "推荐依据 "+p.Why)
		}
	}
	if p.MediaNotice != "" {
		notes = append(notes, p.MediaNotice)
	}
	if len(actions) == 0 && p.Note != "" && !r.Can {
		why = append(why, summaryReason(p.Note))
	}
	if r.TitleNotice != "" {
		why = append([]string{r.TitleNotice}, why...)
	}
	r.Reason = strings.Join(why, " · ")
	r.Target = strings.Join(targets, "\n")
	r.Detail = strings.Join(notes, " · ")
	r.Action = strings.Join(actions, " + ")
	if len(actions) > 0 {
		r.State = "待确认"
		p.result = "待确认"
	} else {
		r.State = "保留"
		r.Action = "不写入"
	}
	return p, nil
}

func (t *mediaTask) preview(prev []guiRow, changes *guiRequest) (*guiPlan, error) {
	var checked map[string]bool
	var err error
	if changes != nil {
		checked, err = t.selection(*changes)
		if err != nil {
			return nil, err
		}
	}
	v := guiResult{Kind: "media", Confirm: "确认新增"}
	plans := make([]*changePlan, len(t.rows))
	var nfo, art int
	for i := range t.rows {
		m := &t.rows[i]
		r := m.view
		if changes != nil {
			r.Selected = checked[r.Key]
			r.Pick, r.Title = prev[i].Pick, prev[i].Title
			if n, ok := changes.Picks[r.Key]; ok {
				r.Pick = n
			}
			if title, ok := changes.Edits[r.Key]; ok {
				r.Title = title
			}
		}
		p, e := t.render(m, &r)
		if e != nil {
			return nil, e
		}
		plans[i] = p
		if r.Selected && len(p.NFOData) > 0 {
			nfo++
		}
		if r.Selected && t.writesArt(p) {
			art++
		}
		v.Rows = append(v.Rows, r)
	}
	action := "仅新增缺项，已有文件保留"
	if t.refresh {
		v.Confirm = "备份并更新"
		action = "只更新已有项，先备份原件"
		if !t.backup {
			v.Confirm = "确认不备份并覆盖"
			action = "不备份覆盖，本次无法通过工具恢复原件"
		}
		if t.art && t.force {
			action += "，已允许封面降级"
		}
	}
	if t.languageMode == "convert" {
		v.Confirm = "备份并转换资料语言"
		action = "仅转换 NFO 资料语言，原名和日期不变"
	}
	if t.languageMode == "gaps" {
		v.Confirm = "备份并补充缺失字段"
		action = "仅补充缺失字段，不替换已有内容"
	}
	v.Message = fmt.Sprintf("%s。预览时勾选的变更为 %d 份 NFO、%d 张封面。缓存命中 %d 次，联网 %d 次。", action, nfo, art, t.lib.hits, t.lib.requests)
	if locales.English() && t.languageMode != "" {
		label := "Convert metadata language"
		if t.languageMode == "gaps" {
			label = "Fill missing NFO fields only"
		}
		v.Message = fmt.Sprintf("%s · %d NFO · Cache hits %d · Online requests %d. Originals will be backed up.", label, nfo, t.lib.hits, t.lib.requests)
	}
	rows := append([]guiRow(nil), v.Rows...)
	out := &guiPlan{View: v}
	out.Revise = func(q guiRequest) (*guiPlan, error) { return t.preview(rows, &q) }
	out.Commit = func(q guiRequest) (guiResult, error) {
		if !q.Confirm {
			return guiResult{}, fmt.Errorf("未确认，未修改任何文件")
		}
		keys, e := t.selection(q)
		if e != nil {
			return guiResult{}, e
		}
		for _, r := range rows {
			if n, ok := q.Picks[r.Key]; ok && n != r.Pick {
				return guiResult{}, fmt.Errorf("选图已变，请重新预览")
			}
			if edit, ok := q.Edits[r.Key]; ok && edit != r.Title {
				return guiResult{}, fmt.Errorf("片名已变，请重新预览")
			}
		}
		return t.submit(rows, plans, keys)
	}
	return out, nil
}

func (t *mediaTask) writesArt(p *changePlan) bool {
	return p.replace || !t.refresh && p.cover() != nil
}

func (t *mediaTask) submit(rows []guiRow, plans []*changePlan, keys map[string]bool) (guiResult, error) {
	out := guiResult{Kind: "result", Rows: append([]guiRow(nil), rows...)}
	if len(keys) == 0 {
		return out, fmt.Errorf("未勾选任何目标")
	}
	if err := t.checkDirs(); err != nil {
		return out, err
	}
	var batch []int
	var changes []*changePlan
	var additions []*Item
	for i, p := range plans {
		r := &out.Rows[i]
		r.Options = nil
		r.Selected, r.Can, r.Editable = false, false, false
		switch {
		case !keys[r.Key]:
			if !r.Review {
				r.State = "未选择"
			}
		case !t.writesArt(p) && len(p.NFOData) == 0:
			r.State = "保留"
		default:
			r.State = "未执行"
			batch = append(batch, i)
			p.result = "未执行"
			if t.refresh {
				p.backup = "未备份（直接覆盖）"
				if t.backup {
					p.backup = filepath.Join("原件备份", fmt.Sprintf("%04d-%s", len(batch), p.ID))
				}
				changes = append(changes, p)
			} else {
				additions = append(additions, p.Item)
			}
		}
	}
	if len(batch) == 0 {
		out.Message = "已保留原件，没有需要写入的变更。"
		return out, nil
	}
	dir, e := newReport(filepath.Join(t.base, "记录"))
	if e != nil {
		return out, e
	}
	out.Dir = dir
	if e = t.lib.saveTrace(dir); e != nil {
		return out, e
	}
	if t.refresh {
		if e = changeReport(dir, "覆盖预览", changes); e != nil {
			return out, e
		}
		if t.backup {
			if e = os.Mkdir(filepath.Join(dir, "原件备份"), 0700); e != nil {
				return out, e
			}
		}
	} else if e = report(dir, additions, "写入预览", t.lib); e != nil {
		return out, e
	}
	// Verify every confirmed row and finish all mandatory backups first. A
	// failed preflight cannot leave other movies in the batch partly updated.
	for n, i := range batch {
		if guiStopped() {
			return out, fmt.Errorf("写前核验已停止，未写入影片目录")
		}
		p := plans[i]
		guiProgress(n+1, len(batch), "写前核验 · "+p.displayID())
		if t.writesArt(p) {
			if e = verifyMediaArt(*p.cover()); e != nil {
				return out, fmt.Errorf("%s · %w", p.ID, e)
			}
		}
		if t.refresh {
			e = p.preflight(dir, t.backup)
		} else {
			e = validateBefore(p.Item)
		}
		if e != nil {
			return out, fmt.Errorf("%s 核验未通过，未写入影片目录 · %w", p.ID, e)
		}
		if t.refresh && t.backup {
			p.result = "已备份，未执行"
		}
	}
	var done, failed, arts, nfos int
	for n, i := range batch {
		if guiStopped() {
			break
		}
		p, r := plans[i], &out.Rows[i]
		guiProgress(n+1, len(batch), "写入并回读 · "+p.displayID())
		if t.refresh {
			p.result = ""
			e = p.commit(dir, t.backup)
			if p.replace && p.result != "" {
				arts++
			}
			if e == nil && len(p.NFOData) > 0 {
				nfos++
			}
			if t.backup {
				r.Detail += " · 备份 " + p.backup
			}
		} else {
			e = applyItem(p.Item)
			p.result = p.Result
			if p.Written {
				arts++
			}
			if p.NFOWritten {
				nfos++
			}
		}
		if e != nil {
			failed++
			p.Failure = e.Error()
			r.State = "失败"
			if p.result != "" {
				r.State = "部分完成"
			}
			p.result += " 处理异常 " + p.Failure
			p.Result = p.result
			r.Review = true
			r.Reason = p.result
			if t.refresh {
				break
			}
			continue
		}
		done++
		r.State = "已写入并回读"
		r.Reason = strings.TrimSpace(p.result)
		if r.TitleNotice != "" {
			r.Reason = strings.TrimSpace(r.TitleNotice + " · " + r.Reason)
		}
	}
	out.Message = fmt.Sprintf("完成 %d 项，异常 %d 项，未执行 %d 项。已核验 %d 份 NFO、%d 张封面。", done, failed, len(batch)-done-failed, nfos, arts)
	if locales.English() && t.languageMode != "" {
		out.Message = fmt.Sprintf("Completed %d · Issues %d · Not processed %d · Verified NFO files %d", done, failed, len(batch)-done-failed, nfos)
	}
	if len(batch) > done+failed {
		out.Message += "已停止后续写入，请先核对本轮记录。"
	}
	var warnings []string
	record := func(e error) {
		if e != nil {
			warnings = append(warnings, e.Error())
		}
	}
	if t.refresh {
		record(changeReport(dir, "覆盖执行记录", changes))
	} else {
		if t.text {
			record(nfoReport(dir, additions, false))
		}
		if t.art {
			record(coverReport(dir, additions, false))
		}
		record(report(dir, additions, "执行记录", t.lib))
	}
	if len(warnings) > 0 {
		out.Message += "执行记录不完整，已提交的修改保留。请检查 " + strings.Join(warnings, " · ")
	}
	return out, nil
}
