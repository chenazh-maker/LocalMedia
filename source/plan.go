package main

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"localmedia/dedup"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type UID struct {
	Type    string `xml:"type,attr"`
	Default string `xml:"default,attr,omitempty"`
	Value   string `xml:",chardata"`
}
type Actor struct {
	Name string `xml:"name"`
}
type Movie struct {
	Plot      string   `xml:"plot,omitempty"`
	XMLName   xml.Name `xml:"movie"`
	Title     string   `xml:"title"`
	Original  string   `xml:"originaltitle,omitempty"`
	Year      string   `xml:"year,omitempty"`
	Premiered string   `xml:"premiered,omitempty"`
	Studio    string   `xml:"studio,omitempty"`
	ID        UID      `xml:"uniqueid"`
	Tags      []string `xml:"tag"`
	Genres    []string `xml:"genre,omitempty"`
	Directors []string `xml:"director,omitempty"`
	Actors    []Actor  `xml:"actor"`
}

func usableOriginal(id, original string) bool {
	original = strings.TrimSpace(original)
	_, name := splitNumber(id, original)
	return validName(name) && !exactCode(id, original) && !anyCodeRE.MatchString(name) && (!anyCodeRE.MatchString(original) || idPattern(id).MatchString(original))
}
func nfoBytes(m Metadata, zh string) ([]byte, error) {
	if !supported.MatchString(m.ID) || !usableOriginal(m.ID, m.Original) {
		return nil, fmt.Errorf("未核实原名，不生成 NFO")
	}
	title := zh
	if title == "" {
		title = m.Original
	}
	m = localizedInfo(m)
	v := Movie{Plot: m.Plot, Title: strings.TrimSpace(m.ID + " " + title), Original: m.Original, Studio: m.Studio, ID: UID{"catalog", "true", m.ID}, Tags: appendUnique([]string{m.ID}, m.Tags...), Genres: m.Genres, Directors: m.Directors}
	if d := releaseDate(m.Date); len(d) >= 4 {
		v.Year = d[:4]
		if len(d) == 10 {
			v.Premiered = d
		}
	}
	for _, name := range m.Actors {
		v.Actors = append(v.Actors, Actor{name})
	}
	d, e := xml.MarshalIndent(v, "", "  ")
	if e != nil {
		return nil, e
	}
	d = append([]byte(xml.Header), d...)
	var check Movie
	if xml.Unmarshal(d, &check) != nil || check.ID.Value != m.ID || check.Title != v.Title || check.Original != m.Original {
		return nil, fmt.Errorf("NFO 内容核对失败")
	}
	return d, nil
}

func inspectFor(v *dedup.Entry) (existing, error) {
	if v.Solo {
		return inspect(v.Path, v.PartProof, "solo")
	}
	return inspect(v.Path, v.PartProof)
}

type existing struct {
	Solo           bool
	Layout         string
	PartProof      string
	NFO, Poster    string
	Count, Posters int
}

func inspect(path string, expect ...string) (existing, error) {
	dir := filepath.Dir(path)
	var result existing
	if !dedup.PlainDir(dir) {
		return result, fmt.Errorf("目录已变或为链接")
	}
	files, e := os.ReadDir(dir)
	if e != nil {
		return result, e
	}
	var videos []string
	stems := map[string]bool{}
	for _, f := range files {
		if dedup.IsVideo(f.Name()) && !f.IsDir() {
			videos = append(videos, filepath.Join(dir, f.Name()))
			n := strings.ToLower(f.Name())
			stems[strings.TrimSuffix(n, filepath.Ext(n))] = true
		}
	}
	result.Count = len(videos)
	stem := strings.ToLower(filepath.Base(subStem(path)))
	if len(expect) > 1 && expect[1] == "solo" {
		if expect[0] != "" || len(videos) < 2 || len(stems) != len(videos) || !stems[stem] || strings.Trim(stem, " .") == "" || strings.Contains("|movie|poster|folder|cover|default|", "|"+stem+"|") {
			return result, fmt.Errorf("视频同名或资料路径冲突，建议分文件夹")
		}
		for _, f := range files {
			if dedup.IsVideo(f.Name()) && !f.IsDir() && !f.Type().IsRegular() {
				return result, fmt.Errorf("视频异常或链接，无法确认归属")
			}
		}
		for _, suffix := range []string{"-poster", "-folder", "-cover", "-movie", "-default"} {
			if stems[stem+suffix] || strings.HasSuffix(stem, suffix) && stems[strings.TrimSuffix(stem, suffix)] {
				return result, fmt.Errorf("封面名称冲突，建议分文件夹")
			}
		}
		result.Solo = true
		result.Layout = digest([]byte(strings.Join(videos, "\x00")))
		stems = map[string]bool{stem: true}
	} else if len(expect) > 0 && expect[0] != "" {
		order, base, ok := dedup.PartSet(videos)
		if !ok || order[0] != path {
			return result, fmt.Errorf("分段目录已变化，请重新扫描")
		}
		for _, p := range order {
			info, err := os.Lstat(p)
			if err != nil || !dedup.NormalFile(info) || info.Size() == 0 {
				return result, fmt.Errorf("分段文件不可用")
			}
			result.PartProof += dedup.PartStamp(p, info.Size(), info.ModTime())
		}
		if result.PartProof != expect[0] {
			return result, fmt.Errorf("分段文件已变化，请重新扫描")
		}
		if base != "" {
			stems[strings.ToLower(base)] = true
		}
	} else if result.Count != 1 {
		return result, fmt.Errorf("同目录多片（%d 个视频），资料归属待确认，建议分文件夹", result.Count)
	}

	for _, f := range files {
		n := strings.ToLower(f.Name())
		ext := filepath.Ext(n)
		base := strings.TrimSuffix(n, ext)

		if result.Solo && base != stem && (ext == ".nfo" || !(base == stem+"-poster" || base == stem+"-cover" || base == stem+"-folder" || base == stem+"-movie" || base == stem+"-default")) {
			continue
		}
		if ext == ".nfo" {
			if result.NFO != "" {
				return result, fmt.Errorf("同目录有多份 NFO")
			}
			result.NFO = filepath.Join(dir, f.Name())
		}
		switch ext {
		case ".jpg", ".jpeg", ".png", ".webp", ".bmp", ".gif", ".avif", ".tbn":
			match := stems[base] || base == "poster" || base == "cover" || base == "folder" || base == "movie" || base == "default"
			for _, suffix := range []string{"-poster", "-folder", "-cover", "-movie", "-default"} {
				if strings.HasSuffix(base, suffix) && stems[strings.TrimSuffix(base, suffix)] {
					match = true
				}
			}
			if match {
				result.Posters++
				result.Poster = filepath.Join(dir, f.Name())
			}
		}
	}

	return result, nil
}

func (x *Item) displayID() string { return strings.TrimSpace(x.ID + " " + x.segment) }

type Item struct {
	siblingKey, segment                      string
	MediaNotice                              string
	oldJacket                                *Cover
	candidates                               []Cover
	retainCandidates                         bool // Only the GUI needs the verified set for manual choice.
	RefreshArt                               bool
	NFOWritten                               bool
	TitleSource                              string
	Recommend, Why, DetailA, DetailB         string
	Near                                     bool
	Single, Conflict, SmallSource, Written   bool
	Failure, CurrentTitle                    string
	ID, Video, NFO, Poster, ZH, Note, Result string
	Info                                     Metadata
	A, B                                     Cover
	Selected                                 string
	Size                                     int64
	Time                                     time.Time
	Old                                      existing
	OldNFOHash                               string
	NFOData                                  []byte `json:"-"`
	Blocked                                  bool
}

func (x *Item) note(s string) {
	if x.Note != "" {
		x.Note += " · "
	}
	x.Note += s
}
func (x *Item) cover() *Cover {
	if x.Selected == "A" {
		return &x.A
	}
	if x.Selected == "B" {
		return &x.B
	}
	return nil
}
func (x *Item) choices() bool {
	return !x.Blocked && x.A.SHA != "" && x.B.SHA != "" && x.A.SHA != x.B.SHA
}
func (x *Item) ready() bool { return !x.Blocked && (len(x.NFOData) > 0 || x.cover() != nil) }
func (x *Item) actions() string {
	var plan []string
	if len(x.NFOData) > 0 {
		plan = append(plan, filepath.Base(x.NFO))
	}
	if x.cover() != nil {
		plan = append(plan, filepath.Base(x.Poster)+" ("+x.Selected+")")
	}
	if len(plan) == 0 {
		return "无新增"
	}
	return strings.Join(plan, "、")
}

// Only a single, matching movie-sidecar may supply an otherwise missing code.
func recoverID(v *dedup.Entry) {
	if v.ID != "" || v.Reason != "未识别可靠编号" || len(v.CandidateIDs) != 0 {
		return
	}
	st, e := inspect(v.Path)
	if e != nil || st.NFO == "" {
		return
	}
	target := strings.TrimSuffix(v.Path, filepath.Ext(v.Path)) + ".nfo"
	if !strings.EqualFold(target, st.NFO) && !strings.EqualFold(filepath.Base(st.NFO), "movie.nfo") {
		return
	}
	b, e := readSmall(st.NFO, 2<<20)
	if e != nil {
		return
	}
	var n struct {
		XMLName xml.Name `xml:"movie"`
		IDs     []UID    `xml:"uniqueid"`
		Codes   []string `xml:"dvdid"`
	}
	if xml.Unmarshal(b, &n) != nil {
		return
	}
	for _, u := range n.IDs {
		if strings.EqualFold(u.Type, "catalog") || strings.EqualFold(u.Type, "dvdid") {
			n.Codes = append(n.Codes, u.Value)
		}
	}
	id := ""
	for _, raw := range n.Codes {
		key := strings.ToUpper(strings.TrimSpace(raw))
		if !supported.MatchString(key) || id != "" && id != key {
			return
		}
		id = key
	}
	if id != "" {
		v.ID = id
		v.Source = "NFO"
		v.Reason = ""
	}
}
func prepare(l *Library, v *dedup.Entry, kind string, titles map[string]string) *Item {
	id, path := v.ID, v.Path
	x := &Item{siblingKey: v.SiblingKey, segment: v.Segment, ID: id, MediaNotice: v.MediaNotice, Video: path, Size: v.Size, Time: v.M, ZH: titles[id], NFO: strings.TrimSuffix(path, filepath.Ext(path)) + ".nfo", Poster: filepath.Join(filepath.Dir(path), "poster.jpg")}
	if x.MediaNotice != "" {
		x.note(x.MediaNotice)
	}
	if v.Reason != "" || !supported.MatchString(id) || v.FolderFallback && !strings.EqualFold(v.FolderAnchor, filepath.Dir(path)) {
		x.note("识别待核对 " + v.Reason + " " + strings.Join(v.CandidateIDs, " / "))
		x.Blocked = true
		return x
	}
	old, e := inspectFor(v)
	if e != nil {
		x.note(e.Error())
		x.Blocked = true
		return x
	}
	x.Old = old
	if old.Solo {
		x.Poster = subStem(path) + "-poster.jpg"
	}
	if old.PartProof != "" && old.NFO == "" {
		x.NFO = filepath.Join(filepath.Dir(path), "movie.nfo")
	}
	if v.Source == "NFO" {
		x.note("按已有 NFO 中的番号匹配")
	}
	if old.NFO != "" {
		if kind != "13" {
			x.note("已有 NFO，保留")
		}
		d, e := readSmall(old.NFO, 2<<20)
		var m Movie
		if e != nil || xml.Unmarshal(d, &m) != nil || (!strings.EqualFold(old.NFO, x.NFO) && !strings.EqualFold(filepath.Base(old.NFO), "movie.nfo")) {
			x.note("已有 NFO 无法确认归属")
			x.Blocked = true
			return x
		}
		var check struct {
			IDs []UID    `xml:"uniqueid"`
			DVD []string `xml:"dvdid"`
		}
		if xml.Unmarshal(d, &check) != nil {
			x.Blocked = true
			return x
		}
		for _, id := range check.DVD {
			check.IDs = append(check.IDs, UID{Type: "dvdid", Value: id})
		}
		for _, u := range check.IDs {
			if (strings.EqualFold(u.Type, "catalog") || strings.EqualFold(u.Type, "dvdid")) && !strings.EqualFold(strings.TrimSpace(u.Value), id) {
				x.note("NFO 编号冲突")
				x.Blocked = true
				return x
			}
		}
		x.CurrentTitle = m.Title
		x.OldNFOHash = digest(d)
		x.Info = Metadata{ID: id, Original: m.Original, Studio: m.Studio, Date: m.Year}
		for _, a := range m.Actors {
			x.Info.Actors = append(x.Info.Actors, a.Name)
		}
	} else if kind != "4" && kind != "13" {
		err := l.fillText(x)
		l.textPreview(x, err)
		if e := err; e != nil {
			x.note("文字待补 " + e.Error())
		}
	}
	if kind == "13" {
		return x
	}
	if old.NFO != "" && kind != "4" {
		l.live.show("已有 NFO，保留", x.CurrentTitle)
	}
	if old.Poster != "" {
		if kind != "12" {
			l.live.show("已有封面，保留", filepath.Base(old.Poster))
		}
		x.note("已有主图，保留")
		return x
	}
	if kind != "12" {
		l.findCovers(x)
	}
	return x
}

// Reject duplicate image data across IDs, but retain an independent candidate.
func crossCheck(items []*Item) {
	owners := map[string]string{}
	for _, x := range items {
		pics := x.candidates
		if len(pics) == 0 {
			pics = []Cover{x.A, x.B}
		}
		for _, c := range pics {
			if c.SHA == "" {
				continue
			}
			for _, key := range []string{c.SHA, c.ParentSHA} {
				if key == "" {
					continue
				}
				if id, ok := owners[key]; ok && id != x.ID {
					owners[key] = ""
				} else {
					owners[key] = x.ID
				}
			}
		}
	}
	for _, x := range items {
		if x.Blocked || x.Old.Poster != "" && !x.RefreshArt {
			continue
		}
		if len(x.candidates) > 0 {
			remaining := x.candidates[:0]
			for _, c := range x.candidates {
				if owners[c.SHA] == "" || c.ParentSHA != "" && owners[c.ParentSHA] == "" {
					x.Conflict = true
					continue
				}
				remaining = append(remaining, c)
			}
			x.A, x.B = bestPair(remaining)
			if x.retainCandidates {
				x.candidates = remaining
			} else {
				x.candidates = nil
			}
		}
		for _, c := range []*Cover{&x.A, &x.B} {
			if c.SHA != "" && owners[c.SHA] == "" {
				x.Conflict = true
				*c = Cover{}
			}
		}
		if x.Conflict {
			x.note("已剔除跨番号重复图")
		}
		chooseCover(x)
		if c := x.cover(); c != nil {
			x.SmallSource = c.Source == "DMM 小图"
		}
	}
}
func validateBefore(x *Item) error {
	st, e := os.Lstat(x.Video)
	if e != nil || !dedup.NormalFile(st) || st.Size() != x.Size || !st.ModTime().Equal(x.Time) {
		return fmt.Errorf("视频属性变化，停止写入")
	}
	d := filepath.Dir(x.Video)
	real, e := filepath.EvalSymlinks(d)
	if e != nil || !strings.EqualFold(filepath.Clean(real), d) {
		return fmt.Errorf("目录重定向，停止写入")
	}
	cur, e := inspectFor(&dedup.Entry{Path: x.Video, PartProof: x.Old.PartProof, Solo: x.Old.Solo})
	if e != nil || cur != x.Old {
		return fmt.Errorf("目录内容变化，请重新预览")
	}
	if cur.NFO != "" {
		d, e := readSmall(cur.NFO, 2<<20)
		if e != nil || digest(d) != x.OldNFOHash {
			return fmt.Errorf("已有 NFO 变化")
		}
	}
	return nil
}
func createOnly(path string, d []byte) error {
	if len(d) == 0 {
		return fmt.Errorf("拒绝空文件")
	}
	f, e := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if e != nil {
		return e
	}
	_, e = f.Write(d)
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
	raw, e := readSmall(path, 10<<20)
	if e != nil {
		return e
	}
	if !bytes.Equal(d, raw) {
		return errors.New("回读不一致")
	}
	return nil
}
func applyItem(x *Item) error {
	if !x.ready() {
		return nil
	}
	if e := validateBefore(x); e != nil {
		return e
	}
	if pic := x.cover(); pic != nil {
		data, err := readSmall(pic.path, 10<<20)
		if err != nil || pic.SHA == "" || digest(data) != pic.SHA {
			return fmt.Errorf("图片校验未通过")
		}
		if e := createOnly(x.Poster, data); e != nil {
			return fmt.Errorf("主图写入或回读异常 %w", e)
		}
		x.Written = true
		x.Result = "主图已写入并回读 "
	}
	if len(x.NFOData) > 0 {
		if e := createOnly(x.NFO, x.NFOData); e != nil {
			return fmt.Errorf("NFO 写入或回读异常 %w", e)
		}
		x.Result += "NFO 已核验"
		x.NFOWritten = true
	}
	return nil
}

func missingOriginal(path, id string) (bool, error) {
	raw, err := readSmall(path, nfoLimit)
	if err != nil {
		return false, err
	}
	var n struct {
		XMLName   xml.Name `xml:"movie"`
		Originals []string `xml:"originaltitle"`
	}
	if xml.Unmarshal(raw, &n) != nil || len(n.Originals) > 1 {
		return false, fmt.Errorf("原名字段不明确")
	}
	if len(n.Originals) == 0 {
		return true, nil
	}
	return !usableOriginal(id, n.Originals[0]), nil
}
