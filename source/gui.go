package main

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/jpeg"
	"io"
	"localmedia/dedup"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync/atomic"
	"time"
)

var guiActive bool
var guiOut io.Writer
var stopRequested atomic.Bool
var guiImages = map[string]string{}
var lastProgress time.Time

func guiStopped() bool { return stopRequested.Load() }
func guiSend(x any) {
	if guiOut != nil {
		json.NewEncoder(guiOut).Encode(x)
	}
}
func guiProgress(i, total int, s string) {
	if !guiActive {
		return
	}
	if i < total && time.Since(lastProgress) < 55*time.Millisecond {
		return
	}
	lastProgress = time.Now()
	guiSend(map[string]any{"Kind": "progress", "Index": i, "Total": total, "Message": s})
}
func guiImage(path string) string {
	if path == "" {
		return ""
	}
	k := digest([]byte(path))
	guiImages[k] = path
	return k
}
func guiThumbnail(key string, large bool) (guiResult, error) {
	r := guiResult{Kind: "image"}
	path := guiImages[key]
	if path == "" || !subPlain(filepath.Dir(path)) {
		return r, fmt.Errorf("图片不再可用")
	}
	data, e := readSmall(path, 10<<20)
	if e != nil {
		return r, e
	}
	cfg, _, e := image.DecodeConfig(bytes.NewReader(data))
	if e != nil || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 6000 || cfg.Height > 6000 {
		return r, fmt.Errorf("图片尺寸异常")
	}
	img, _, e := image.Decode(bytes.NewReader(data))
	if e != nil {
		return r, e
	}
	limit := 245
	if large {
		limit = 1500
	}
	w, h := cfg.Width, cfg.Height
	if max(w, h) > limit {
		s := max(w, h)
		w = max(1, w*limit/s)
		h = max(1, h*limit/s)
	}
	m := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			m.Set(x, y, img.At(x*cfg.Width/w, y*cfg.Height/h))
		}
	}
	var tmp bytes.Buffer
	if e = jpeg.Encode(&tmp, m, &jpeg.Options{Quality: 90}); e != nil {
		return r, e
	}
	r.Data = "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(tmp.Bytes())
	return r, nil
}

type guiSession struct {
	languageReady          bool
	allowSession           bool
	bin, base, root, token string
	entries                []guiEntry
	rows                   []guiRow
	plan                   *guiPlan
	rootInfo, planInfo     os.FileInfo
	planRoot               string
	version                int
}

func guiWorker() {
	guiOut = os.Stdout
	sink, e := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if e != nil {
		return
	}
	defer sink.Close()
	os.Stdout = sink
	guiActive = true
	defer stopBrowser()
	s := &guiSession{}
	in := make(chan guiRequest, 32)
	go func() {
		defer close(in)
		sc := bufio.NewScanner(os.Stdin)
		sc.Buffer(make([]byte, 65536), 32<<20)
		for sc.Scan() {
			var q guiRequest
			if json.Unmarshal(sc.Bytes(), &q) != nil {
				q = guiRequest{}
			}
			if q.Op == "stop" {
				stopRequested.Store(true)
				continue
			}
			stopRequested.Store(false)
			in <- q
		}
		stopRequested.Store(true)
	}()
	for q := range in {
		func() {
			defer func() {
				if x := recover(); x != nil {
					s.plan = nil
					guiSend(guiResult{Error: fmt.Sprint("任务中断，请重新扫描核对结果 · ", x)})
				}
			}()
			r, e := s.dispatch(q)
			if e != nil {
				r.Error = e.Error()
			}
			guiSend(r)
		}()
	}
}
func (s *guiSession) validRoot(p string) (string, os.FileInfo, error) {
	p = strings.Trim(strings.TrimSpace(p), "\"")
	if !filepath.IsAbs(p) || strings.HasPrefix(p, `\\.\`) || strings.HasPrefix(p, `\\?\`) {
		return "", nil, fmt.Errorf("请选择完整目录路径")
	}
	p = filepath.Clean(p)
	real, e := filepath.EvalSymlinks(p)
	if e != nil || !strings.EqualFold(p, real) || !subPlain(p) {
		return "", nil, fmt.Errorf("目录不可用、含链接或已被重定向，请重新选择")
	}
	if dedup.Overlap(s.bin, real) || dedup.Overlap(s.base, real) {
		return "", nil, fmt.Errorf("所选目录不能与软件或本机资料目录重叠")
	}
	st, e := os.Stat(real)
	if e == nil && !os.SameFile(st, st) {
		return "", nil, fmt.Errorf("无法核验根目录身份")
	}
	return real, st, e
}
func (s *guiSession) guard(root string, st os.FileInfo) error {
	if root == "" {
		return nil
	}
	_, now, e := s.validRoot(root)
	if e != nil || st == nil || !os.SameFile(st, now) {
		return fmt.Errorf("目录已变化或不可用，请重新选择并扫描")
	}
	return nil
}
func (s *guiSession) flag(name string) bool {
	b, e := readSmall(filepath.Join(s.base, name), 8)
	return e == nil && string(b) == "1"
}
func (s *guiSession) setFlag(name string, v bool) error {
	val := "0"
	if v {
		val = "1"
	}
	return saveCache(filepath.Join(s.base, name), []byte(val))
}
func validLook(name string) bool {
	for _, v := range []string{"mint", "aurora", "pop", "cute", "film"} {
		if name == v || name == v+"-compact" {
			return true
		}
	}
	return false
}
func (s *guiSession) look() string {
	d, e := readSmall(filepath.Join(s.base, "外观.txt"), 80)
	if e == nil && validLook(string(d)) {
		return string(d)
	}
	switch string(d) {
	case "jade-compact", "blue-compact", "amber-compact", "night-compact":
		return "mint-compact"
	}
	return "mint"
}
func (s *guiSession) settings() (guiResult, error) {
	network := "询问"
	p := filepath.Join(s.base, "联网设置.txt")
	d, e := readSmall(p, 100)
	if e == nil {
		network = strings.TrimSpace(string(d))
	} else if !os.IsNotExist(e) {
		network = "仅离线"
	}
	if network != "询问" && network != "始终允许" {
		network = "仅离线"
	}
	if network == "询问" && s.allowSession {
		network = "本次允许"
	}
	cache := filepath.Join(s.base, "缓存")
	var size int64
	var count, pics int
	files, _ := os.ReadDir(cache)
	for _, f := range files {
		if st, er := f.Info(); er == nil && dedup.NormalFile(st) {
			size += st.Size()
			count++
			if strings.EqualFold(filepath.Ext(f.Name()), ".jpg") {
				pics++
			}
		}
	}
	demo := ""
	if st, er := os.Lstat(filepath.Join(s.bin, "体验模式.txt")); er == nil && dedup.NormalFile(st) {
		demo = filepath.Join(filepath.Dir(s.bin), "体验影片")
	}
	return guiResult{Kind: "settings", Data: map[string]any{"NFO": nfoPrefs, "Terms": termRows, "Languages": languages, "SystemUI": systemLanguage(), "UI": uiLanguage(), "Meta": metaLanguage(), "Subs": subLanguage(), "Look": s.look(), "Network": network, "Duration": s.flag("读取时长.txt"), "SessionOnly": s.flag("仅会话.txt"), "Engine": translationMode(s.base), "Login": loginStatus(s.base), "Cache": fmt.Sprintf("%d 个文件 · %d 张 JPEG · %.1f MB", count, pics, float64(size)/(1<<20)), "Base": s.base, "Demo": demo}}, nil
}
func (s *guiSession) records() (guiResult, error) {
	r := guiResult{Kind: "records"}
	dir := filepath.Join(s.base, "记录")
	fs, e := os.ReadDir(dir)
	if e != nil {
		return r, e
	}
	for i := len(fs) - 1; i >= 0; i-- {
		p := filepath.Join(dir, fs[i].Name())
		if !dedup.PlainDir(p) {
			continue
		}
		ls, _ := os.ReadDir(p)
		var labels []string
		for _, it := range ls {
			labels = append(labels, it.Name())
		}
		r.Rows = append(r.Rows, guiRow{Key: fs[i].Name(), Name: fs[i].Name(), Path: p, Detail: strings.Join(labels, "  ·  ")})
	}
	return r, nil
}
func (s *guiSession) open(k string) (guiResult, error) {
	var p string
	switch k {
	case "cache":
		p = filepath.Join(s.base, "缓存")
	case "logs":
		p = filepath.Join(s.base, "记录")
	case "base":
		p = s.base
	default:
		if !filepath.IsLocal(k) || filepath.Base(k) != k || strings.ContainsAny(k, ":/\\") || k == "." {
			return guiResult{}, fmt.Errorf("记录不可用")
		}
		p = filepath.Join(s.base, "记录", k)
	}
	if !subPlain(p) {
		return guiResult{}, fmt.Errorf("目录失效")
	}
	e := exec.Command(filepath.Join(os.Getenv("SystemRoot"), "explorer.exe"), p).Start()
	return guiResult{Kind: "opened"}, e
}
func (s *guiSession) selectEntries(keys []string) ([]guiEntry, error) {
	if e := s.guard(s.root, s.rootInfo); e != nil {
		return nil, e
	}
	set := map[string]bool{}
	for _, k := range keys {
		set[k] = true
	}
	var out []guiEntry
	for _, a := range s.entries {
		if set[a.Key] {
			out = append(out, a)
		}
	}
	if len(out) == 0 || len(out) != len(keys) {
		return nil, fmt.Errorf("请在当前扫描清单中选择目标")
	}
	return out, nil
}
func (s *guiSession) dispatch(q guiRequest) (guiResult, error) {
	var r guiResult
	var e error
	if s.bin == "" {
		s.bin, s.base, e = menuRoot()
		if e != nil {
			return r, e
		}
	}
	if !subPlain(s.base) || !dedup.PlainDir(filepath.Join(s.base, "记录")) || !dedup.PlainDir(filepath.Join(s.base, "缓存")) {
		return r, fmt.Errorf("本机资料目录异常")
	}
	if !s.languageReady {
		loadLanguages(s.base)
		s.languageReady = true
	}
	switch q.Op {
	case "languages":
		return s.changeLanguages(q.Languages, q.NFO)
	case "look":
		if !validLook(q.Value) {
			return r, fmt.Errorf("未知外观选项")
		}
		return guiResult{Kind: "look", Data: q.Value}, saveCache(filepath.Join(s.base, "外观.txt"), []byte(q.Value))
	case "settings":
		return s.settings()
	case "records":
		return s.records()
	case "open":
		return s.open(q.Key)
	case "image":
		return guiThumbnail(q.Key, q.Manual)
	case "review":
		return s.reviewIDs(q)
	case "history":
		return s.historical(q.Key)
	case "updateRows":
		return s.refreshRows(q.Keys)
	case "sampleSub":
		if s.plan == nil || q.Token == "" || q.Token != s.token || s.plan.ReadSub == nil {
			return r, fmt.Errorf("字幕预览已失效")
		}
		return s.plan.ReadSub(q)
	case "cancel":
		s.plan = nil
		return guiResult{Kind: "cancelled", Message: "已取消，未执行计划"}, nil
	case "commit", "revise":
		p := s.plan
		if p == nil || s.token != q.Token || q.Token == "" {
			return r, fmt.Errorf("计划已失效，请重新预览")
		}
		if e = s.guard(s.planRoot, s.planInfo); e != nil {
			s.plan = nil
			return r, e
		}
		if q.Op == "revise" {
			if p.Revise == nil {
				return r, fmt.Errorf("请重新预览")
			}
			next, er := p.Revise(q)
			if er != nil {
				return r, er
			}
			return s.stage(next, s.planRoot, s.planInfo)
		}
		if p.Commit == nil || !q.Confirm || len(q.Keys) == 0 {
			return r, fmt.Errorf("请勾选并明确确认后执行")
		}
		allowed := map[string]bool{}
		for _, row := range p.View.Rows {
			if row.Can {
				if row.Multi && !q.Ack {
					return r, fmt.Errorf("同目录多片，请先核对独立文件提示")
				}
				allowed[row.Key] = true
			}
		}
		for _, k := range q.Keys {
			if !allowed[k] {
				return r, fmt.Errorf("选择已变化，请重新预览")
			}
			delete(allowed, k)
		}
		s.plan = nil
		if p.View.Kind == "titles" || p.View.Kind == "media" {
			if err := s.refreshTargets(q.Keys); err != nil {
				return r, err
			}
		}
		return p.Commit(q)
	}
	if s.plan != nil {
		switch q.Op {
		case "scan", "fill", "refresh", "titles", "sub", "folder", "dedup":
			s.plan = nil
		case "export", "dict", "resolve":
		default:
			return r, fmt.Errorf("请先处理待确认任务")
		}
	}
	if q.Online || q.Op == "login" {
		conf, _ := s.settings()
		net := conf.Data.(map[string]any)["Network"]
		if net == "询问" && !q.Authorized {
			return r, fmt.Errorf("请先确认本次联网")
		}
		if net == "仅离线" {
			return r, fmt.Errorf("当前仅离线，点击左下角切换联网权限后再试")
		}
	}
	q.Engine = translationMode(s.base)
	switch q.Op {
	case "set":
		if q.Mode != "询问" && q.Mode != "仅离线" && q.Mode != "本次允许" && q.Mode != "始终允许" || q.Value != "1" && q.Value != "2" && q.Value != "3" {
			return r, fmt.Errorf("设置值错误")
		}
		persist := q.Mode
		if persist == "本次允许" {
			persist = "询问"
		}
		if e = s.setFlag("读取时长.txt", q.Duration); e != nil {
			return r, e
		}
		if e = s.setFlag("仅会话.txt", q.SessionOnly); e != nil {
			return r, e
		}
		if e = saveCache(filepath.Join(s.base, "联网设置.txt"), []byte(persist)); e != nil {
			return r, e
		}
		s.allowSession = q.Mode == "本次允许"
		if q.Mode == "仅离线" {
			stopBrowser()
		}
		if e = saveCache(filepath.Join(s.base, engineFile), []byte(q.Value)); e != nil {
			return r, e
		}
		return s.settings()
	case "login", "logout":
		if !q.Confirm {
			return r, fmt.Errorf("需确认")
		}
		flag := filepath.Join(s.base, loginFlag)
		if q.Op == "logout" {
			if e = saveCache(flag, []byte("off")); e != nil {
				return r, e
			}
			defer stopBrowser()
			if _, er := os.Lstat(filepath.Join(s.base, "JavDB浏览器")); !os.IsNotExist(er) {
				status, er := viewerCall(s.base, "clear", 45*time.Second)
				if er != nil || status != "cleared" {
					return r, fmt.Errorf("已停用，清除未确认，请关闭其他窗口后重试")
				}
			}
		} else {
			status, er := viewerCall(s.base, "login", 20*time.Minute)
			if er != nil || status != "enabled" {
				stopBrowser()
				return r, fmt.Errorf("授权未完成或已取消")
			}
			if e = saveCache(flag, []byte("enabled")); e != nil {
				stopBrowser()
				return r, e
			}
		}
		return s.settings()
	case "resolve":
		if e = dedup.LoadRules(s.bin); e != nil {
			return r, e
		}
		return guiResult{Kind: "resolved", Message: dedup.InputID(q.Query), Data: dedup.RecognitionCopy(q.Query)}, nil
	case "dict", "saveDict":
		return s.dictionary(q)
	case "export":
		return s.export(q)
	}
	var root string
	var info os.FileInfo
	if q.Op == "scan" || q.Op == "folder" || q.Op == "sub" && q.Mode != "3" {
		root, info, e = s.validRoot(q.Root)
		if e != nil {
			return r, e
		}
		q.Root = root
	}
	var p *guiPlan
	switch q.Op {
	case "scan":
		oldImages := guiImages
		guiImages = map[string]string{}
		out, er := s.scan(root, info, q.Force)
		if er != nil {
			guiImages = oldImages
		}
		return out, er
	case "dedup", "folder":
		if q.Op == "dedup" {
			for i, v := range q.Roots {
				q.Roots[i], _, e = s.validRoot(v)
				if e != nil {
					return r, e
				}
			}
		}
		p, e = guiOrganize(q, s.bin, s.base)
	case "sub":
		if q.Mode == "5" {
			q.Source, _, e = s.validRoot(q.Source)
			if e != nil {
				return r, e
			}
		}
		q.Duration = s.flag("读取时长.txt")
		if len(q.Keys) > 0 && q.Mode != "3" && q.Mode != "4" {
			if !strings.EqualFold(s.root, root) {
				return r, fmt.Errorf("请先扫描该目录")
			}
			entries, er := s.selectEntries(q.Keys)
			if er != nil {
				return r, er
			}
			if er = s.refreshTargets(q.Keys, &q); er != nil {
				return r, er
			}
			q.scope = map[string]bool{}
			for _, a := range entries {
				q.scope[a.V.Path] = true
				if a.V.PartProof != "" {
					q.scope[filepath.Dir(a.V.Path)] = true
				}
			}
		}
		p, e = guiSub(q, s.bin, s.base)
	case "fill", "refresh", "titles":
		if s.root == "" || !strings.EqualFold(s.root, q.Root) {
			return r, fmt.Errorf("请先扫描当前目录")
		}
		root, info = s.root, s.rootInfo
		entries, er := s.selectEntries(q.Keys)
		if er != nil {
			return r, er
		}
		if q.Op == "titles" {
			p, e = guiTitles(q, entries, s.base)
		} else {
			p, e = guiMedia(q, entries, s.base)
		}
	default:
		return r, fmt.Errorf("无效操作")
	}
	if e != nil {
		return r, e
	}
	if guiStopped() {
		return r, fmt.Errorf("任务已停止，请查看记录")
	}
	return s.stage(p, root, info)
}
func (s *guiSession) stage(p *guiPlan, root string, info os.FileInfo) (guiResult, error) {
	if p == nil {
		return guiResult{}, fmt.Errorf("没有可处理的目标")
	}
	if p.Commit != nil || p.Revise != nil {
		s.version++
		s.token = fmt.Sprint(s.version)
		p.View.Token = s.token
		s.plan = p
		s.planRoot = root
		s.planInfo = info
	}
	return p.View, nil
}
func (s *guiSession) dictionary(q guiRequest) (guiResult, error) {
	if e := dedup.LoadRules(s.bin); e != nil {
		return guiResult{}, e
	}
	m, e := titleMap(s.base)
	if e != nil {
		return guiResult{}, e
	}
	if q.Op == "saveDict" {
		if !q.Confirm {
			return guiResult{}, fmt.Errorf("请确认保存")
		}
		changes := map[string]string{}
		for k, v := range q.Edits {
			id := dedup.InputID(k)
			v = strings.TrimSpace(v)
			if id == "" || changes[id] != "" {
				return guiResult{}, fmt.Errorf("无法唯一识别或重复的番号 %s", k)
			}
			t := titleEdit{Item: Item{ID: id}}
			if er := t.plan(v); er != nil {
				return guiResult{}, er
			}
			changes[id] = t.proposed
		}
		for id, v := range changes {
			m[id] = v
		}
	}
	var ids []string
	for id := range m {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	var rows []guiRow
	var buf strings.Builder
	for _, id := range ids {
		fmt.Fprintf(&buf, "%s=%s\r\n", id, m[id])
		rows = append(rows, guiRow{Key: id, ID: id, Title: m[id]})
	}
	if q.Op == "saveDict" {
		if buf.Len() > 4<<20 || len(q.Edits) == 0 {
			return guiResult{}, fmt.Errorf("无有效修改或超出本机表上限")
		}
		p := filepath.Join(s.base, titleFile())
		if raw, er := readSmall(p, 4<<20); er == nil {
			d, err := newReport(filepath.Join(s.base, "记录"))
			if err != nil {
				return guiResult{}, err
			}
			if len(raw) > 0 {
				if err = createOnly(filepath.Join(d, "原始片名表.txt"), raw); err != nil {
					return guiResult{}, err
				}
			}
		} else if !os.IsNotExist(er) {
			return guiResult{}, er
		}
		if er := saveCache(p, []byte(buf.String())); er != nil {
			return guiResult{}, er
		}
	}
	return guiResult{Kind: "dict", Rows: rows}, nil
}
