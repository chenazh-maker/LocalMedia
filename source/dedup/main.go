package dedup

import (
	"archive/zip"
	"bufio"
	"encoding/csv"
	"encoding/xml"
	"fmt"
	"html"
	"io"
	"io/fs"
	"localmedia/internal/session"
	"localmedia/locales"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

var (
	codePattern      = regexp.MustCompile(`(?i)([A-Z]{2,12})[-_. ]*([0-9]{2,7})([A-Z]{0,8})`)
	partsPattern     = regexp.MustCompile(`(?i)(^|[^A-Z0-9])(?:CD|DISC|DISK|PART|PT)[-_. ]*[0-9]+([^A-Z0-9]|$)|第[0-9一二三四五六七八九十]+[集段部]|[上下][部集](?:$|[^一-龥])`)
	unknownSeparated = regexp.MustCompile(`(?i)^[-_.]+([A-Z]{1,8})(?:$|[^A-Z0-9])`)
	separatedSuffix  = regexp.MustCompile(`(?i)^[-_. ]+([A-Z]{1,8})(?:$|[^A-Z0-9])`)
	numericPart      = regexp.MustCompile(`(?i)^[-_. ]+(?:[0-9]{1,2}|[AB])(?:$|[^A-Z0-9])`)
	extList          = map[string]bool{".mp4": true, ".mkv": true, ".avi": true, ".mov": true, ".wmv": true, ".m4v": true, ".ts": true, ".m2ts": true, ".webm": true, ".rmvb": true, ".mpg": true, ".mpeg": true, ".flv": true, ".vob": true, ".mts": true, ".asf": true}
)

type Code struct {
	ID, Suffix string
	Bad        bool
	Rank       int
	Evidence   string
	End        int
}

const partBlock = "文件名或路径疑似分段（数字尾号、CD、PART、上下部等）"

type Entry struct {
	Mixed                                                     bool
	Solo                                                      bool
	Pinned                                                    string
	SiblingKey, Segment                                       string
	PartProof                                                 string
	MediaNotice                                               string
	Site, Path, Rel, Root, ID, Source, Suffix, Reason, Status string
	Size                                                      int64
	M, C                                                      time.Time
	FolderFallback                                            bool
	FolderAnchor                                              string
	CandidateIDs                                              []string
	Decision                                                  string
	RuleEvidence                                              string
}
type Report struct {
	ScopeName                       string
	All, Duplicates, Unique, Review []*Entry
	Errors                          [][]string
	Roots                           []string
	Mode                            string
	GroupCount, BothCount           int
}

func asciiAlnum(v byte) bool {
	return v >= '0' && v <= '9' || v >= 'a' && v <= 'z' || v >= 'A' && v <= 'Z'
}
func codes(s string, known map[string]bool) []Code { return parseCatalog(s, "", known) }
func distinct(cs []Code) (Code, bool) {
	if len(cs) == 0 {
		return Code{}, false
	}
	a := cs[0]
	for _, v := range cs[1:] {
		if v.Rank > a.Rank {
			a = v
		}
	}
	for _, v := range cs {
		if v.ID != a.ID && v.Rank == a.Rank {
			return Code{}, true
		}
		if v.ID == a.ID && v.Bad {
			a.Bad = true
			a.Suffix = v.Suffix
		}
	}
	return a, false
}
func lowerConflict(cs []Code, a Code) bool {
	if a.ID == "" {
		return false
	}
	for _, v := range cs {
		if v.ID != a.ID {
			return true
		}
	}
	return false
}
func appendReason(e *Entry, s string) {
	if e.Reason != "" {
		e.Reason += "；"
	}
	e.Reason += s
}
func hasIDPart(name string) bool {
	n := RecognitionCopy(name)
	for _, c := range parseRaw(n, "", standardRules) {
		if c.End < len(n) && numericPart.MatchString(n[c.End:]) {
			return true
		}
	}
	return partsPattern.MatchString(n)
}
func identify(e *Entry, root string, known map[string]bool) {
	// An unknown edition label does not change the film ID. Keep this
	// separate from blocking reasons, and never relax V2 move/dedup rules.
	suffixNotice := func(c Code, where, legacy string) {
		switch c.Suffix {
		case "A", "B", "CD", "PART", "DISC", "DISK", "PT":
			appendReason(e, legacy+c.Suffix)
			return
		}
		if !known["#media"] || strings.HasPrefix(c.ID, "DATE-") {
			appendReason(e, legacy+c.Suffix)
			return
		}
		text := where + "后缀 " + c.Suffix + " 未参与番号匹配"
		if e.MediaNotice != "" {
			e.MediaNotice += "；"
		}
		e.MediaNotice += text
	}
	base := strings.TrimSuffix(filepath.Base(e.Path), filepath.Ext(e.Path))
	fc := parseCatalog(base, filepath.Dir(e.Path), known)
	file, multi := distinct(fc)
	candidates := map[string]bool{}
	for _, c := range fc {
		candidates[c.ID] = true
	}
	if multi {
		appendReason(e, "文件名有多个同优先级可能编号")
	} else if lowerConflict(fc, file) {
		appendReason(e, "已优先匹配较高等级番号，但另有候选，请核对")
	}

	var folder Code
	folderConflict, folderPart := false, false
	for dir := filepath.Dir(e.Path); ; dir = filepath.Dir(dir) {
		// The selected root is a collection label unless its entire name looks like a code.
		// If it does, treat conflicts conservatively even for recognized filenames.
		atRoot := samePath(dir, root)
		name := filepath.Base(dir)
		name = strings.Trim(recognitionText(name, known), " \t[]【】()（）@_-─.")
		cs := parseCatalog(name, filepath.Dir(dir), known)
		if atRoot && len(cs) <= 1 && (len(cs) != 1 || (!strings.EqualFold(strings.NewReplacer("-", "", "_", "", ".", "", " ", "").Replace(name), strings.ReplaceAll(cs[0].ID, "-", "")+cs[0].Suffix) && !hasIDPart(name))) {
			break
		}
		for _, c := range cs {
			candidates[c.ID] = true
		}
		c, m := distinct(cs)
		if m || lowerConflict(cs, c) {
			folderConflict = true
		}
		if c.ID != "" {
			if folder.ID == "" {
				folder = c
				e.FolderAnchor = dir
			} else if folder.ID != c.ID {
				folderConflict = true
			} else {
				e.FolderAnchor = dir
			}
			if c.Bad {
				if c.Suffix != "" {
					suffixNotice(c, "文件夹", "文件夹编号后缀未知：")
				} else {
					appendReason(e, "日期型文件夹编号缺少明确发行方")
				}
			}
		}
		if hasIDPart(name) {
			folderPart = true
		}
		if atRoot || filepath.Dir(dir) == dir {
			break
		}
	}
	for id := range candidates {
		e.CandidateIDs = append(e.CandidateIDs, id)
	}
	sort.Strings(e.CandidateIDs)
	if !multi && file.ID != "" {
		e.ID, e.Source, e.Suffix = file.ID, "文件名", file.Suffix
		e.RuleEvidence = file.Evidence
		if file.Bad {
			if file.Suffix != "" {
				suffixNotice(file, "文件名", "未知版本后缀：")
			} else {
				appendReason(e, "日期型番号缺少明确发行方，不能跨系列合并")
			}
		}
	} else if len(fc) == 0 && folder.ID != "" && !folderConflict {
		e.ID, e.Source, e.Suffix = folder.ID, "上级文件夹", folder.Suffix
		e.RuleEvidence = folder.Evidence
		e.FolderFallback = true
	}
	if file.ID != "" && folder.ID != "" && file.ID != folder.ID {
		appendReason(e, "文件名与文件夹编号不一致："+folder.ID)
	}
	if folderConflict {
		appendReason(e, "上级目录含冲突的候选编号")
	}
	if hasIDPart(base) || folderPart {
		appendReason(e, partBlock)
	}
	if e.ID == "" && e.Reason == "" {
		appendReason(e, "未识别可靠编号")
	}
	if e.MediaNotice != "" && len(e.CandidateIDs) == 1 && e.ID == e.CandidateIDs[0] {
		e.MediaNotice += "；主番号 " + e.ID
	}
	if e.Size == 0 {
		appendReason(e, "零字节文件")
	}
}
func samePath(a, b string) bool { return strings.EqualFold(filepath.Clean(a), filepath.Clean(b)) }
func under(a, b string) bool {
	rel, e := filepath.Rel(b, a)
	if e != nil {
		return false
	}
	return rel == "." || rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator)) && !filepath.IsAbs(rel)
}
func scan(root, site string, known map[string]bool, r *Report, w io.Writer) {
	scanProgress(root, site, known, r, w, nil)
}

// visit reports the cumulative file count and can stop a GUI walk.
func scanProgress(root, site string, known map[string]bool, r *Report, w io.Writer, visit func(int) bool, focus ...*scanWindow) bool {
	fmt.Fprintf(w, "扫描 %s：%s\n", site, root)
	anchorFiles := map[string][]*Entry{}
	fallbackAnchors := map[string]bool{}
	n := 0
	stopped := false
	start := root
	var window *scanWindow
	if len(focus) > 0 {
		window = focus[0]
		start = window.dir
	}
	err := filepath.WalkDir(start, func(path string, d fs.DirEntry, err error) error {
		if window != nil && path != start && d != nil && d.IsDir() && (window.depth == 0 || window.depth == 1 && filepath.Dir(path) != start) {
			return filepath.SkipDir
		}
		if visit != nil && !visit(len(r.All)) {
			stopped = true
			return filepath.SkipAll
		}
		if err != nil {
			r.Errors = append(r.Errors, []string{site, path, err.Error()})
			if d != nil && d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if path != root && (d.Type()&os.ModeSymlink != 0 || isReparse(d)) {
			r.Errors = append(r.Errors, []string{site, path, "跳过符号链接或重解析点"})
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			if path != root && (strings.EqualFold(d.Name(), "@eaDir") || strings.EqualFold(d.Name(), "#recycle") || strings.EqualFold(d.Name(), "$RECYCLE.BIN")) {
				return filepath.SkipDir
			}
			return nil
		}
		if !extList[strings.ToLower(filepath.Ext(d.Name()))] {
			return nil
		}
		if window != nil && window.wanted != nil {
			window.names = append(window.names, d.Name())
			if !window.wanted[path] {
				return nil
			}
		}
		info, er := d.Info()
		if er != nil {
			r.Errors = append(r.Errors, []string{site, path, er.Error()})
			return nil
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		rel, _ := filepath.Rel(root, path)
		e := &Entry{Site: site, Path: path, Rel: rel, Root: root, Size: info.Size(), M: info.ModTime(), C: creationTime(info)}
		identify(e, root, known)
		r.All = append(r.All, e)
		if e.FolderAnchor != "" {
			anchorFiles[e.FolderAnchor] = append(anchorFiles[e.FolderAnchor], e)
			if e.FolderFallback {
				fallbackAnchors[e.FolderAnchor] = true
			}
		}
		n++
		if w != io.Discard {
			id := e.ID
			if id == "" {
				id = "编号待核对"
			}
			fmt.Fprintf(w, "[%s / %d] %s  识别  |  %s  %s\n", site, n, id, filepath.Base(path), e.Reason)
		}
		return nil
	})
	if err != nil {
		r.Errors = append(r.Errors, []string{site, root, err.Error()})
	}
	for d, es := range anchorFiles {
		if fallbackAnchors[d] && len(es) > 1 {
			for _, e := range es {
				appendReason(e, "同一编号文件夹及下级有多个视频，包含依赖目录编号的记录")
			}
		}
	}
	fmt.Fprintf(w, "  %s：%d 个影片\n", site, n)
	return !stopped
}
func selected(e *Entry, mode string) time.Time {
	if mode == "创建时间" {
		return e.C
	}
	return e.M
}
func top(es []*Entry, mode string) (time.Time, []*Entry) {
	var best time.Time
	var out []*Entry
	for _, e := range es {
		t := selected(e, mode)
		if t.After(best) {
			best = t
			out = []*Entry{e}
		} else if t.Equal(best) {
			out = append(out, e)
		}
	}
	return best, out
}
func invalidDate(t time.Time) bool {
	return !t.IsZero() && (t.Year() < 1980 || t.After(time.Now().Add(10*time.Minute)))
}
func addGroupReason(reasons *[]string, v string) {
	for _, s := range *reasons {
		if s == v {
			return
		}
	}
	*reasons = append(*reasons, v)
}
func analyze(r *Report) {
	groups := map[string][]*Entry{}
	uncertain := map[string][]string{}
	incomplete := len(r.Errors) > 0
	for _, e := range r.All {
		if invalidDate(e.M) {
			appendReason(e, "修改时间异常（过早或未来）")
		}
		if invalidDate(e.C) {
			appendReason(e, "创建时间异常（过早或未来）")
		}
		if selected(e, r.Mode).IsZero() {
			appendReason(e, "缺少所选时间")
		}
		if e.Reason != "" {
			for _, id := range e.CandidateIDs {
				tmp := uncertain[id]
				addGroupReason(&tmp, "编号关联的文件存在疑点，整组暂停判断")
				uncertain[id] = tmp
			}
			if e.ID != "" {
				tmp := uncertain[e.ID]
				addGroupReason(&tmp, "编号关联的文件存在疑点，整组暂停判断")
				uncertain[e.ID] = tmp
			}
		}
		if e.ID != "" {
			groups[e.ID] = append(groups[e.ID], e)
		} else {
			e.Decision = "必须人工核对"
			e.Status = "不判断新旧或单目录"
			r.Review = append(r.Review, e)
		}
	}
	ids := make([]string, 0, len(groups))
	for id := range groups {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		es := groups[id]
		sites := map[string][]*Entry{}
		for _, e := range es {
			sites[e.Site] = append(sites[e.Site], e)
		}
		if len(es) > 1 {
			r.GroupCount++
		}
		if len(sites) >= 2 {
			r.BothCount++
		}
		best, tops := top(es, r.Mode)
		_, mtop := top(es, "修改时间")
		_, ctop := top(es, "创建时间")
		reasons := append([]string{}, uncertain[id]...)
		if incomplete {
			addGroupReason(&reasons, "扫描有异常或跳过链接，不能保证完整")
		}
		if best.IsZero() {
			addGroupReason(&reasons, "所选时间不可用")
		}
		if len(tops) > 1 {
			addGroupReason(&reasons, "最新时间并列，不能确定先后")
		}
		// Creation order and modification order disagree, including ties and missing peers.
		if len(es) > 1 && len(mtop) > 0 && len(ctop) > 0 && !ctop[0].C.IsZero() {
			same := len(mtop) == len(ctop)
			if same {
				for _, a := range mtop {
					found := false
					for _, b := range ctop {
						if a == b {
							found = true
							break
						}
					}
					if !found {
						same = false
						break
					}
				}
			}
			if !same {
				addGroupReason(&reasons, "创建与修改时间的最新候选不同")
			}
		}
		if len(sites) > 1 && r.Mode == "创建时间" {
			addGroupReason(&reasons, "复制到不同目录可能改变创建时间，请确认")
		}
		sort.SliceStable(es, func(i, j int) bool {
			a, b := selected(es[i], r.Mode), selected(es[j], r.Mode)
			if a.Equal(b) {
				return es[i].Path < es[j].Path
			}
			return a.After(b)
		})
		for _, e := range es {
			if len(reasons) > 0 {
				e.Decision = "必须人工核对"
				e.Status = "不判断新旧或单目录"
				for _, m := range reasons {
					appendReason(e, m)
				}
				r.Review = append(r.Review, e)
			} else {
				e.Decision = "可参考（仅按所选时间）"
				if len(es) == 1 {
					e.Status = "仅发现一个文件"
				} else if best.Equal(selected(e, r.Mode)) {
					e.Status = "全组最新时间候选"
				} else {
					e.Status = "全组时间较早"
				}
				if len(es) > 1 {
					siteBest, _ := top(sites[e.Site], r.Mode)
					if siteBest.Equal(selected(e, r.Mode)) {
						e.Status += " / 本扫描目录最新候选"
					}
				}
				if len(r.Roots) > 1 && len(sites) == 1 {
					e.Status += " / 仅一个扫描目录"
					r.Unique = append(r.Unique, e)
				} else if len(es) == 1 {
					r.Unique = append(r.Unique, e)
				}
			}
			if len(es) > 1 {
				r.Duplicates = append(r.Duplicates, e)
			}
		}
	}
}
func date(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Local().Format("2006-01-02 15:04:05.000")
}

var header = []string{"番号", "所属文件夹", "下级文件夹", "文件名", "完整路径", "全部候选编号", "风险判定", "判定（仅按时间）", "所在位置", "编号来源", "规则依据", "版本后缀", "所选时间", "修改时间", "创建时间", "字节数", "待核对原因"}

// The parent directory is derived from the path already obtained during the
// scan, not from any extra filesystem access or the catalog fallback anchor.
func directoryLabel(dir string) string {
	name := filepath.Base(dir)
	if name != "." && name != string(filepath.Separator) {
		return name
	}
	// On Windows, filepath.Base of a bare UNC share or volume root can be
	// a separator. Show the share name or the drive root in that case.
	volume := filepath.VolumeName(dir)
	if strings.HasPrefix(volume, `\\`) {
		volume = strings.TrimRight(volume, `\/`)
		return volume[strings.LastIndexAny(volume, `\/`)+1:]
	}
	if volume != "" {
		return dir
	}
	if name == "." {
		return ""
	}
	return name
}

// The first directory beneath the selected scan root is the report category.
// Deeper relative directories are shown separately. This is a display rule,
// not a claim that a nested directory contains only one film.
func categoryFolders(e *Entry) (category, subfolder string) {
	if e.Root == "" {
		return directoryLabel(filepath.Dir(e.Path)), ""
	}
	base := directoryLabel(e.Root)
	relDir := filepath.Dir(e.Rel)
	if relDir == "." {
		return base, ""
	}
	first, rest, _ := strings.Cut(relDir, string(filepath.Separator))
	return filepath.Join(base, first), rest
}

func row(e *Entry, mode string) []string {
	category, subfolder := categoryFolders(e)
	return []string{e.ID, category, subfolder, filepath.Base(e.Path), e.Path, strings.Join(e.CandidateIDs, " / "), e.Decision, e.Status, e.Site, e.Source, e.RuleEvidence, e.Suffix, date(selected(e, mode)), date(e.M), date(e.C), fmt.Sprint(e.Size), e.Reason}
}
func sheet(es []*Entry, mode string) [][]string {
	d := [][]string{header}
	for _, e := range es {
		d = append(d, row(e, mode))
	}
	return d
}
func csvProtect(s string) string {
	q := strings.TrimLeft(s, " \t\r\n")
	if len(q) > 0 && strings.ContainsRune("=+-@", rune(q[0])) {
		return "'" + s
	}
	return s
}
func writeCSV(dir, name string, data [][]string) error {
	f, e := os.OpenFile(filepath.Join(dir, name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return e
	}
	defer f.Close()
	if _, e = f.Write([]byte{0xef, 0xbb, 0xbf}); e != nil {
		return e
	}
	w := csv.NewWriter(f)
	for j, r := range data {
		a := make([]string, len(r))
		for i, v := range r {
			a[i] = csvProtect(locales.Cell(data[0], j, i, v))
		}
		if e = w.Write(a); e != nil {
			return e
		}
	}
	w.Flush()
	return w.Error()
}
func xmlText(s string) string {
	var b strings.Builder
	xml.EscapeText(&b, []byte(s))
	return b.String()
}
func writeXLSX(dir string, names []string, sheets [][][]string) error {
	return WriteWorkbook(filepath.Join(dir, "影片查重报告.xlsx"), names, sheets, nil)
}
func WriteWorkbook(path string, names []string, sheets [][][]string, widths []int) error {
	f, e := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return e
	}
	defer f.Close()
	z := zip.NewWriter(f)
	add := func(n, s string) error {
		w, e := z.Create(n)
		if e != nil {
			return e
		}
		_, e = io.WriteString(w, s)
		return e
	}
	var types, rels, book strings.Builder
	types.WriteString(`<?xml version="1.0" encoding="UTF-8"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>`)
	rels.WriteString(`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`)
	book.WriteString(`<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets>`)
	if widths != nil {
		types.WriteString(`<Override PartName="/xl/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/>`)
		rels.WriteString(`<Relationship Id="rStyle" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>`)
		if e = add("xl/styles.xml", `<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><fonts count="2"><font><sz val="10"/><name val="Microsoft YaHei"/></font><font><b/><sz val="10"/><color rgb="FFFFFFFF"/><name val="Microsoft YaHei"/></font></fonts><fills count="4"><fill><patternFill patternType="none"/></fill><fill><patternFill patternType="gray125"/></fill><fill><patternFill patternType="solid"><fgColor rgb="FF135454"/><bgColor indexed="64"/></patternFill></fill><fill><patternFill patternType="solid"><fgColor rgb="FFF0F7F6"/><bgColor indexed="64"/></patternFill></fill></fills><borders count="1"><border/></borders><cellStyleXfs count="1"><xf numFmtId="0" fontId="0" fillId="0" borderId="0"/></cellStyleXfs><cellXfs count="3"><xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="0" applyAlignment="1"><alignment vertical="center"/></xf><xf numFmtId="0" fontId="1" fillId="2" borderId="0" xfId="0" applyFill="1" applyFont="1" applyAlignment="1"><alignment vertical="center"/></xf><xf numFmtId="0" fontId="0" fillId="3" borderId="0" xfId="0" applyFill="1" applyAlignment="1"><alignment vertical="center"/></xf></cellXfs><cellStyles count="1"><cellStyle name="Normal" xfId="0" builtinId="0"/></cellStyles></styleSheet>`); e != nil {
			return e
		}
	}
	for i, name := range names {
		name = locales.Text(name)
		n := i + 1
		fmt.Fprintf(&types, `<Override PartName="/xl/worksheets/sheet%d.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>`, n)
		fmt.Fprintf(&rels, `<Relationship Id="rId%d" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet%d.xml"/>`, n, n)
		fmt.Fprintf(&book, `<sheet name="%s" sheetId="%d" r:id="rId%d"/>`, xmlText(name), n, n)
		var b strings.Builder
		b.WriteString(`<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetViews><sheetView workbookViewId="0"><pane ySplit="1" topLeftCell="A2" activePane="bottomLeft" state="frozen"/></sheetView></sheetViews><cols>`)
		if widths == nil {
			b.WriteString(`<col min="1" max="1" width="21" customWidth="1"/><col min="2" max="2" width="32" customWidth="1"/><col min="3" max="3" width="55" customWidth="1"/><col min="4" max="4" width="45" customWidth="1"/><col min="5" max="5" width="70" customWidth="1"/><col min="6" max="6" width="32" customWidth="1"/><col min="7" max="8" width="30" customWidth="1"/><col min="9" max="9" width="14" customWidth="1"/><col min="10" max="12" width="22" customWidth="1"/><col min="13" max="16" width="25" customWidth="1"/><col min="17" max="17" width="65" customWidth="1"/>`)
		} else {
			for col, width := range widths {
				fmt.Fprintf(&b, `<col min="%d" max="%d" width="%d" customWidth="1"/>`, col+1, col+1, width)
			}
		}
		b.WriteString(`</cols><sheetData>`)
		for j, r := range sheets[i] {
			style := ""
			if widths != nil {
				style = ` s="0"`
				if j == 0 {
					style = ` s="1"`
				} else if j%2 == 0 {
					style = ` s="2"`
				}
				fmt.Fprintf(&b, `<row r="%d" ht="24" customHeight="1">`, j+1)
			} else {
				fmt.Fprintf(&b, `<row r="%d">`, j+1)
			}
			for k, v := range r {
				fmt.Fprintf(&b, `<c r="%c%d"%s t="inlineStr"><is><t xml:space="preserve">%s</t></is></c>`, 'A'+k, j+1, style, xmlText(locales.Cell(sheets[i][0], j, k, v)))
			}
			b.WriteString("</row>")
		}
		fmt.Fprintf(&b, `</sheetData><autoFilter ref="A1:%c%d"/></worksheet>`, 'A'+len(sheets[i][0])-1, len(sheets[i]))
		if e = add(fmt.Sprintf("xl/worksheets/sheet%d.xml", n), b.String()); e != nil {
			return e
		}
	}
	types.WriteString("</Types>")
	rels.WriteString("</Relationships>")
	book.WriteString("</sheets></workbook>")
	for n, s := range map[string]string{"[Content_Types].xml": types.String(), "_rels/.rels": `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/></Relationships>`, "xl/workbook.xml": book.String(), "xl/_rels/workbook.xml.rels": rels.String()} {
		if e = add(n, s); e != nil {
			return e
		}
	}
	if e = z.Close(); e != nil {
		return e
	}
	return f.Sync()
}
func siteLabel(i int) string { return fmt.Sprintf("目录 %d", i+1) }
func output(dir string, r *Report) error {
	names := []string{"重复影片", "单独存在", "待核对", "全部影片", "扫描异常", "扫描范围"}
	scope := [][]string{{"目录标签", "扫描根目录", "影片数", "扫描异常数", "排序依据", "说明"}}
	for i, root := range r.Roots {
		label := siteLabel(i)
		n, bad := 0, 0
		for _, e := range r.All {
			if e.Site == label {
				n++
			}
		}
		for _, e := range r.Errors {
			if len(e) > 0 && e[0] == label {
				bad++
			}
		}
		scope = append(scope, []string{label, root, fmt.Sprint(n), fmt.Sprint(bad), r.Mode, r.ScopeName + "递归扫描，标签表示扫描目录，不代表物理磁盘"})
	}

	errors := [][]string{{"所在位置", "路径", "问题"}}
	errors = append(errors, r.Errors...)
	sheets := [][][]string{sheet(r.Duplicates, r.Mode), sheet(r.Unique, r.Mode), sheet(r.Review, r.Mode), sheet(r.All, r.Mode), errors, scope}
	for i, name := range names {
		if e := writeCSV(dir, name+".csv", sheets[i]); e != nil {
			return e
		}
	}
	if e := writeXLSX(dir, names, sheets); e != nil {
		return e
	}
	f, e := os.OpenFile(filepath.Join(dir, "打开报告.html"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return e
	}
	defer f.Close()
	fmt.Fprint(f, strings.NewReplacer("本地影音 LocalMedia · 影片查重 · 只读报告", locales.Pick("本地影音 LocalMedia · 影片查重 · 只读报告", "LocalMedia · Duplicate movies · Read-only report"), "影片查重报告 · 本地影音 LocalMedia", locales.Pick("影片查重报告 · 本地影音 LocalMedia", "Duplicate report · LocalMedia")).Replace(`<!doctype html><meta charset="utf-8"><meta name="viewport" content="width=device-width"><title>影片查重报告 · 本地影音 LocalMedia</title><style>body{font:16px system-ui;background:#f2f5f8;color:#202f42;margin:32px}article{max-width:1200px;margin:auto}h1{color:#164d66}section{background:white;border-radius:12px;padding:20px;margin:16px 0}a{color:#116288}table{border-collapse:collapse;width:100%;font-size:13px;table-layout:auto}th,td{text-align:left;padding:8px;border-bottom:1px solid #d6e0e7;overflow-wrap:anywhere}th{background:#eaf4f8}summary{cursor:pointer;font-weight:700}input{padding:10px;min-width:240px}</style><article><h1>本地影音 LocalMedia · 影片查重 · 只读报告</h1>`))
	fmt.Fprintf(f, locales.Pick("<p>扫描 %d 个目录、%d 个影片 · 重复编号 %d 组 · 跨目录编号 %d 组 · 待核对 %d 条 · 扫描异常 %d 条</p><p>排序依据：%s。仅是时间候选，不证明影片内容一致或实际下载先后。<strong>任何标为“必须人工核对”的整组记录不判断新旧；扫描异常时不得根据报告删除旧片。</strong></p>", "<p>%d folders, %d movies · %d duplicate groups · %d cross-folder groups · %d to review · %d scan issues</p><p>Sort order: %s. Dates do not prove identical content or download order. <strong>Review flagged groups manually. Never delete files based on an incomplete scan.</strong></p>"), len(r.Roots), len(r.All), r.GroupCount, r.BothCount, len(r.Review), len(r.Errors), html.EscapeString(r.ScopeName+r.Mode))
	fmt.Fprint(f, locales.Pick("<p>扫描范围（标签不是物理盘）：<br>", "<p>Scan roots (labels refer to folders, not physical disks)<br>"))
	for i, root := range r.Roots {
		fmt.Fprintf(f, "%s：%s<br>", siteLabel(i), html.EscapeString(root))
	}
	fmt.Fprint(f, locales.Pick("</p><p><a href='影片查重报告.xlsx'>下载 Excel 工作簿</a>　输入编号或名称筛选下方各表。</p><input id='q' placeholder='搜索编号、路径等' oninput='filter()'>", "</p><p><a href='影片查重报告.xlsx'>Download Excel workbook</a> · Filter by ID or name.</p><input id='q' placeholder='Search ID or path' oninput='filter()'>"))

	for i, n := range names {
		fmt.Fprintf(f, "<section><details %s><summary>%s（%d） · <a href='%s.csv'>CSV</a></summary><table><thead><tr>", map[bool]string{true: "open"}[i == 0], locales.Text(n), len(sheets[i])-1, n)
		for _, x := range sheets[i][0] {
			fmt.Fprintf(f, "<th>%s</th>", html.EscapeString(locales.Text(x)))
		}
		fmt.Fprint(f, "</tr></thead><tbody>")
		for _, row := range sheets[i][1:] {
			fmt.Fprint(f, "<tr>")
			for k, x := range row {
				fmt.Fprintf(f, "<td>%s</td>", html.EscapeString(locales.Cell(sheets[i][0], 1, k, x)))
			}
			fmt.Fprint(f, "</tr>")
		}
		fmt.Fprint(f, "</tbody></table></details></section>")
	}
	fmt.Fprint(f, `</article><script>function filter(){let q=document.getElementById('q').value.toLowerCase();document.querySelectorAll('tbody tr').forEach(el=>el.hidden=!el.textContent.toLowerCase().includes(q));}</script>`)
	return nil
}
func cleanInput(s string) string { return strings.Trim(strings.TrimSpace(s), "\"") }
func readLine(r *bufio.Reader, p string) string {
	fmt.Print(p)
	s, _ := r.ReadString('\n')
	return cleanInput(s)
}
func prepareRoots(input []string) ([]string, error) {
	if len(input) == 0 {
		return nil, fmt.Errorf("至少添加一个扫描目录")
	}
	roots := make([]string, 0, len(input))
	infos := make([]os.FileInfo, 0, len(input))
	for _, p := range input {
		if p == "" {
			return nil, fmt.Errorf("目录不能为空")
		}
		a, e := filepath.Abs(p)
		if e != nil {
			return nil, e
		}
		a, e = filepath.EvalSymlinks(a)
		if e != nil {
			return nil, fmt.Errorf("无法访问目录 %s：%w", p, e)
		}
		st, e := os.Stat(a)
		if e != nil || !st.IsDir() {
			return nil, fmt.Errorf("不是可访问目录：%s", p)
		}
		for i, old := range roots {
			if os.SameFile(st, infos[i]) || samePath(a, old) || under(a, old) || under(old, a) {
				return nil, fmt.Errorf("目录相同或相互包含：%s 和 %s。只保留上级目录即可递归扫描。", a, old)
			}
		}
		roots = append(roots, a)
		infos = append(infos, st)
	}
	return roots, nil
}
func compareRoots(w io.Writer, input []string, mode, suffix string, visit func(int) bool, hook ...func(*Report)) (*Report, error) {
	roots, e := prepareRoots(input)
	if e != nil {
		return nil, e
	}
	known := knownSuffixes(false)
	for _, v := range strings.FieldsFunc(strings.ToUpper(suffix), func(r rune) bool { return r == ',' || r == '，' || r == ' ' || r == ';' || r == '；' }) {
		if !regexp.MustCompile(`^[A-Z]{1,8}$`).MatchString(v) {
			return nil, fmt.Errorf("未知后缀配置格式：%s", v)
		}
		known[v] = true
	}
	rep := &Report{Roots: roots, Mode: mode}
	for i, root := range roots {
		if !scanProgress(root, siteLabel(i), known, rep, w, visit) {
			return nil, fmt.Errorf("查重已停止，未生成不完整报告")
		}
	}
	if len(hook) > 0 {
		hook[0](rep)
	} else {
		analyze(rep)
	}
	return rep, nil
}
func run(w io.Writer, input []string, mode, suffix string) (string, error) {
	rep, e := compareRoots(w, input, mode, suffix, nil)
	if e != nil {
		return "", e
	}
	roots := rep.Roots
	for i, x := range rep.All {
		if x.Reason != "" || x.Status != "仅发现一个文件" {
			fmt.Fprintf(w, "[%d/%d] %s  查重  |  %s  |  %s  %s\n", i+1, len(rep.All), x.ID, filepath.Base(x.Path), x.Status, x.Reason)
		}
	}
	dir, e := localOutput(roots)
	if e != nil {
		return "", e
	}
	if e = output(dir, rep); e != nil {
		return dir, e
	}
	fmt.Fprintf(w, "\n扫描完成：%d 个文件，%d 个重复编号组，%d 条待核对，%d 条扫描异常。\n报告目录：%s\n", len(rep.All), rep.GroupCount, len(rep.Review), len(rep.Errors), dir)
	return dir, nil
}
func SetupConsole() { setupConsole() }

func Run(r *bufio.Reader, state *session.State) error {
	setupConsole()
	fmt.Println("本地影音 LocalMedia · 影片查重 | Windows 离线只读版\n仅读取文件名、目录名、大小、时间，不打开视频、不修改源文件。\n输出到桌面「影片查重报告」的日期子文件夹；不连接任何互联网服务。")
	if exe, e := os.Executable(); e == nil {
		if e = LoadRules(filepath.Dir(exe)); e != nil {
			fmt.Println("本地规则文件读取失败，未扫描：", e)
			return nil
		}
	}
	fmt.Println("添加一个总目录即可递归扫描全部子文件夹；也可逐个添加多个互不包含的共享文件夹。")
	var roots []string
	if len(state.DedupRoots) > 1 {
		fmt.Println("上次查重使用的目录：")
		for _, p := range state.DedupRoots {
			fmt.Println("  ", p)
		}
		fmt.Println("输入 R 沿用整组，也可另选目录。")
	}
	first, e := state.Directory(r, "选择第一个查重目录")
	if e != nil {
		return e
	}
	if len(state.DedupRoots) > 1 && strings.EqualFold(first, "R") {
		roots = append(roots, state.DedupRoots...)
	} else {
		roots = append(roots, first)
		for {
			fmt.Printf("目录 %d（回车完成添加，0 取消本次查重）\n> ", len(roots)+1)
			line, err := r.ReadString('\n')
			if err != nil {
				return nil
			}
			line = cleanInput(line)
			if line == "0" {
				return session.Home
			}
			if line == "" {
				break
			}
			roots = append(roots, line)
		}
	}
	fmt.Printf("已添加 %d 个扫描目录。\n", len(roots))
	fmt.Println("建议默认修改时间（复制常保留）；已知创建时间代表下载时间时可选 2。")
	choice := readLine(r, "按哪种时间排序？1=修改时间 [默认]，2=创建时间：")
	mode := "修改时间"
	if choice == "2" {
		mode = "创建时间"
	} else if choice != "" && choice != "1" {
		fmt.Println("选项无效，未扫描。")
		return nil
	}
	s := readLine(r, "可忽略的额外版本后缀（已识别 C、UC 等常用标记，其他如 M 请明确输入；回车跳过）：")
	if dir, e := run(os.Stdout, roots, mode, s); e != nil {
		fmt.Println("无法完成：", e)
	} else {
		state.DedupRoots = append([]string(nil), roots...)
		for i, p := range state.DedupRoots {
			if abs, err := filepath.Abs(p); err == nil {
				state.DedupRoots[i] = abs
			}
		}
		if len(roots) == 1 {
			state.Last = state.DedupRoots[0]
		}
		openReport(dir)
	}
	return nil
}
