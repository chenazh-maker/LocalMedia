package main

import (
	"archive/zip"
	"encoding/xml"
	"fmt"
	"io"
	"localmedia/dedup"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
)

type sideSnapshot struct {
	entries []os.DirEntry
	raw     map[string][]byte
	bytes   int
}
type subRow struct {
	lang                                                                        string
	snapshot                                                                    *sideSnapshot
	multi                                                                       bool
	No, Part, Parts, Pick                                                       int
	ID, Video, Stamp, Target, Old, OldHash, Block, State, Reason, Info, Segment string
	ExistingIssue, Conflict                                                     string
	fromNFO                                                                     bool
	group                                                                       string
	Options                                                                     []*subOption
	Manual, Failed, Review, Downloaded                                          bool
}

func (r *subRow) label() string { return strings.TrimSpace(r.ID + " " + r.Segment) }
func (r *subRow) picked() *subOption {
	if r.Pick <= 0 || r.Pick > len(r.Options) {
		return nil
	}
	return r.Options[r.Pick-1]
}
func subStem(p string) string { return strings.TrimSuffix(p, filepath.Ext(p)) }
func subVideoStamp(p string) string {
	st, e := os.Lstat(p)
	if e != nil || !dedup.NormalFile(st) || st.Size() == 0 {
		return ""
	}
	return dedup.PartStamp(p, st.Size(), st.ModTime())
}
func subPlain(p string) bool {
	if !filepath.IsAbs(p) {
		return false
	}
	for {
		if !dedup.PlainDir(p) {
			return false
		}
		next := filepath.Dir(p)
		// A UNC share is the volume boundary, not a folder inside the share.
		if next == p || strings.HasPrefix(next, `\\`) && strings.TrimRight(next, `\`) == filepath.VolumeName(next) {
			return true
		}
		p = next
	}
}
func subScan(root, bin string) ([]*subRow, error) {
	if !subPlain(root) || dedup.Overlap(root, bin) {
		return nil, fmt.Errorf("请选择独立的影片目录，不能含链接或与软件目录重叠")
	}
	rep, e := dedup.MediaScan(root, bin)
	if e != nil {
		return nil, e
	}
	return subRowsForReport(rep)
}
func subRowsForReport(rep *dedup.Report) ([]*subRow, error) {
	var rows []*subRow
	targets := map[string]*subRow{}
	counts := map[string]int{}
	for _, v := range rep.All {
		counts[filepath.Dir(v.Path)]++
	}
	for _, v := range rep.All {
		recoverID(v)
		paths := []string{v.Path}
		if v.PartProof != "" {
			dir := filepath.Dir(v.Path)
			ls, e := os.ReadDir(dir)
			if e != nil {
				return nil, e
			}
			paths = nil
			for _, f := range ls {
				if dedup.IsVideo(f.Name()) {
					paths = append(paths, filepath.Join(dir, f.Name()))
				}
			}
			order, _, ok := dedup.PartSet(paths)
			var stamp string
			for _, p := range order {
				stamp += subVideoStamp(p)
			}
			if !ok || stamp != v.PartProof {
				return nil, fmt.Errorf("分段文件发生变化，请重新扫描")
			}
			paths = order
		}
		group := ""
		if len(paths) > 1 {
			_, group, _ = dedup.PartSet(paths)
		}
		for i, p := range paths {
			r := &subRow{No: len(rows) + 1, Video: p, ID: v.ID, Stamp: subVideoStamp(p), Block: v.Reason, Target: subStem(p) + subExtension(), Segment: v.Segment, Info: v.MediaNotice}
			r.multi = v.Mixed || counts[filepath.Dir(v.Path)] > 1
			r.fromNFO = v.Source == "NFO"
			if v.FolderFallback && !strings.EqualFold(v.FolderAnchor, filepath.Dir(p)) {
				r.Block = "只在更上级目录识别到番号，未采用"
			}
			if len(paths) > 1 {
				r.group = group
				r.Segment = fmt.Sprintf("第%d/%d段", i+1, len(paths))
			}
			if r.Segment != "" {
				fmt.Sscanf(r.Segment, "第%d/%d段", &r.Part, &r.Parts)
			}
			if r.Stamp == "" || p == v.Path && r.Stamp != dedup.PartStamp(p, v.Size, v.M) || !subPlain(filepath.Dir(p)) {
				r.Block = "视频或目录状态异常"
			}
			if r.Block == "" && !supported.MatchString(r.ID) {
				r.Block = "未识别可靠番号"
			}
			key := strings.ToLower(r.Target)
			if prev := targets[key]; prev != nil {
				r.Block = "不同视频共享同名字幕路径"
				prev.Block = r.Block
			}
			targets[key] = r
			rows = append(rows, r)
		}
	}
	return rows, nil
}

// New text is simplified Chinese for ordinary playback. Never replace a
// subtitle explicitly tagged traditional, forced, CC, SDH, or bilingual.
var subReplaceTag = regexp.MustCompile(`(?i)^(?:\.(?:zh(?:[-_\.]?(?:cn|hans))?|chi|chn|zho|chs|cn|cmn|简中|简体|中文|default))+$`)
var subLabel = regexp.MustCompile(`(?i)(^|[._ -])(zh|zhcn|zhtw|zhhans|zhhant|chi|chn|zho|chs|cht|cn|cmn)([._ -]|$)|简中|繁中|简体|繁体|中文|简繁|雙語|双语`)

func subSide(p string) bool {
	switch strings.ToLower(filepath.Ext(p)) {
	case ".srt", ".ass", ".ssa", ".vtt":
		return true
	}
	return false
}

func subCheckNFO(path, id string) (bool, error) {
	raw, e := readSmall(path, nfoLimit)
	var m struct {
		XMLName  xml.Name `xml:"movie"`
		IDs      []UID    `xml:"uniqueid"`
		Title    string   `xml:"title"`
		Original string   `xml:"originaltitle"`
		DVD      []string `xml:"dvdid"`
	}
	if e != nil || xml.Unmarshal(raw, &m) != nil {
		return false, fmt.Errorf("关联 NFO 无法核对 %s", filepath.Base(path))
	}
	for _, u := range m.IDs {
		if strings.EqualFold(u.Type, "catalog") || strings.EqualFold(u.Type, "dvdid") {
			m.DVD = append(m.DVD, u.Value)
		}
	}
	for _, code := range m.DVD {
		if !strings.EqualFold(strings.TrimSpace(code), id) {
			return false, fmt.Errorf("NFO 编号冲突，文件 %s 与 NFO %s 不一致", id, consoleText(code))
		}
	}
	for _, name := range []string{m.Title, m.Original} {
		name = strings.TrimSpace(name)
		if anyCodeRE.MatchString(name) && !idPattern(id).MatchString(name) {
			return false, fmt.Errorf("NFO 片名中的番号与视频不符")
		}
	}
	return len(m.DVD) > 0, nil
}
func subExisting(video string) (string, string, error) {
	r := subRow{Video: video}
	return r.existing()
}
func (r *subRow) existing() (string, string, error) {
	video := r.Video
	dir, stem := filepath.Dir(video), strings.ToLower(subStem(filepath.Base(video)))
	lang := r.lang
	if lang == "" {
		lang = subLanguage()
	}
	en := lang == "en"
	snap := r.snapshot
	var files []os.DirEntry
	if snap != nil {
		files = snap.entries
	}
	if files == nil {
		var e error
		files, e = os.ReadDir(dir)
		if e != nil {
			return "", "", e
		}
		if snap != nil {
			snap.entries = files
		}
	}
	var siblings []string
	count := 0
	for _, item := range files {
		name := strings.ToLower(item.Name())
		if !dedup.IsVideo(name) || item.IsDir() {
			continue
		}
		count++
		other := subStem(name)
		if strings.EqualFold(item.Name(), filepath.Base(video)) {
			continue
		}
		if other == stem || other == stem+".zh-cn" || other+".zh-cn" == stem || other == stem+".en" || other+".en" == stem {
			return "", "", fmt.Errorf("多个视频的字幕命名冲突，已保护 %s", item.Name())
		}
		if strings.HasPrefix(other, stem+".") {
			siblings = append(siblings, other)
		}
	}
	var names []string
	hash := ""
	confirmed := false
	for _, f := range files {
		n := strings.ToLower(f.Name())
		base := subStem(n)
		if r.ID != "" && strings.HasSuffix(n, ".nfo") {
			same := base == stem || r.group != "" && strings.EqualFold(base, r.group)
			shared := n == "movie.nfo" && (count == 1 || r.Parts > 1)
			if same || shared {
				ok, err := subCheckNFO(filepath.Join(dir, f.Name()), r.ID)
				if err != nil {
					return "", "", err
				}
				confirmed = confirmed || ok
			}
			continue
		}
		if base != stem && !strings.HasPrefix(base, stem+".") {
			continue
		}
		otherVideo := false
		for _, other := range siblings {
			if base == other || strings.HasPrefix(base, other+".") {
				otherVideo = true
				break
			}
		}
		if otherVideo {
			continue
		}
		tag := strings.TrimPrefix(base, stem)
		zhTag, enTag := subLabel.MatchString(tag), englishTag.MatchString(tag)
		labeled, otherLabel, safeTag := zhTag, enTag, subReplaceTag.MatchString(tag)
		if en {
			labeled, otherLabel, safeTag = enTag, zhTag, englishReplace.MatchString(tag)
		}
		if foreignTag.MatchString(tag) && !labeled {
			continue
		}
		if !subSide(n) && (!labeled || !strings.HasSuffix(n, ".sup") && !strings.HasSuffix(n, ".sub") && !strings.HasSuffix(n, ".idx")) {
			continue
		}
		p := filepath.Join(dir, f.Name())
		var b []byte
		var err error
		if snap != nil {
			b = snap.raw[p]
		}
		if b == nil {
			b, err = readSmall(p, subCap)
			if snap != nil && err == nil && snap.bytes+len(b) <= 8<<20 {
				snap.raw[p] = b
				snap.bytes += len(b)
			}
		}
		if err != nil {
			if labeled || tag == "" {
				return "", "", fmt.Errorf("已有字幕无法安全检查，已保护 %s", f.Name())
			}
			continue
		}
		if len(b) == 0 {
			if !labeled && tag != "" {
				continue
			}
			r.ExistingIssue = "已有字幕为空，已保留原件，请核对"
		} else if subSide(n) {
			if _, err = readSubtitle(b, "", "", true, lang); err != nil {
				if !labeled {
					if otherLabel {
						continue
					}
					other := "en"
					if en {
						other = "zh"
					}
					if _, ok := readSubtitle(b, "", "", true, other); ok == nil {
						continue
					}
					r.ExistingIssue = "字幕语言不明，已保留原件，请核对"
				} else {
					r.ExistingIssue = "标注语言与字幕内容不符，已保留原件，请核对"
				}
			}
		}
		names = append(names, p)
		// A read-only scan never prepares a replacement. Only live operations need the extra hash.
		if snap == nil && strings.HasSuffix(n, ".srt") && ((tag == "" && r.ExistingIssue == "" || labeled && safeTag) && !otherLabel) {
			other := "en"
			if en {
				other = "zh"
			}
			// Never replace a bilingual track or a valid track of the other language.
			if _, second := readSubtitle(b, "", "", true, other); second != nil {
				hash = digest(b)
			}
		}
	}
	if r.fromNFO && !confirmed {
		return "", "", fmt.Errorf("原先提供番号的 NFO 已变化")
	}
	if len(names) != 1 {
		hash = ""
	}
	return strings.Join(names, " | "), hash, nil
}
func (r *subRow) inspect(replace bool) {

	if r.Block != "" && (r.Stamp == "" || !subPlain(filepath.Dir(r.Video))) {
		r.State = "跳过"
		r.Reason = r.Block
		return
	}
	var e error
	r.Old, r.OldHash, e = r.existing()
	if e != nil {
		r.State = "检查失败"
		r.Failed = true
		r.Reason = e.Error()
		return
	}
	if r.Block != "" {
		if r.Old != "" {
			r.State = "已有字幕"
		} else {
			r.State = "跳过"
		}
		r.Reason = r.Block
		return
	}
	if r.Old != "" {
		if !replace || r.OldHash == "" {
			r.State = "已有字幕"
			r.Reason = subtitleLabel("保留已有中文字幕")
			if r.ExistingIssue != "" {
				r.Reason = r.ExistingIssue
			}
			if replace {
				r.Reason = "多份字幕、特殊命名或非 SRT，保留原件，未替换"
			}
			return
		}
		r.Target = r.Old
		if r.ExistingIssue != "" {
			r.Info += " " + r.ExistingIssue
		}
	}
	r.State = "缺失"
}
func (r *subRow) verify() error {
	if r.Video == "" {
		return nil
	}
	if !subPlain(filepath.Dir(r.Video)) || r.Stamp == "" || r.Stamp != subVideoStamp(r.Video) {
		return fmt.Errorf("影片或目录已变化")
	}
	old, h, e := r.existing()
	if e != nil {
		return e
	}
	if old != r.Old || h != r.OldHash {
		return fmt.Errorf("已有字幕发生变化，停止写入")
	}
	return nil
}
func (r *subRow) commit(dir string) error {
	o := r.picked()
	if o == nil || len(o.data) == 0 || digest(o.data) != o.Hash {
		return fmt.Errorf("候选数据无效")
	}
	if e := r.verify(); e != nil {
		return e
	}
	if r.Video == "" {
		return createOnly(r.Target, o.data)
	}
	if r.Old != "" {
		if r.OldHash == "" || r.Old != r.Target || !r.Manual {
			return fmt.Errorf("没有授权更换该字幕")
		}
		b, e := readSmall(r.Old, subCap)
		if e != nil || digest(b) != r.OldHash {
			return fmt.Errorf("原件变化")
		}
		folder := filepath.Join(dir, "原件备份")
		if e = os.Mkdir(folder, 0700); e != nil {
			return e
		}
		backup := filepath.Join(folder, filepath.Base(r.Old))
		if len(b) == 0 {
			f, err := os.OpenFile(backup, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
			if err != nil {
				return err
			}
			if err = f.Close(); err != nil {
				return err
			}
			old, err := readSmall(backup, subCap)
			if err != nil || digest(old) != r.OldHash {
				return fmt.Errorf("空字幕备份核验失败")
			}
		} else if e = createOnly(backup, b); e != nil {
			return e
		}
	}
	f, e := os.CreateTemp(filepath.Dir(r.Target), ".nas-sub-*.tmp")
	if e != nil {
		return e
	}
	tmp := f.Name()
	defer func() {
		if tmp != "" {
			os.Remove(tmp)
		}
	}()
	_, e = f.Write(o.data)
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
	b, e := readSmall(tmp, subCap)
	if e != nil || digest(b) != o.Hash {
		return fmt.Errorf("临时文件校验失败")
	}
	if e = r.verify(); e != nil {
		return e
	}
	if r.Old == "" {
		e = syscall.MoveFile(wide(tmp), wide(r.Target))
	} else {
		e = os.Rename(tmp, r.Target)
	}
	if e != nil {
		return e
	}
	tmp = ""
	b, e = readSmall(r.Target, subCap)
	if e != nil || digest(b) != o.Hash {
		return fmt.Errorf("写后校验异常，请检查目标文件")
	}
	return nil
}

// Archive directories are indexed once per task. Readers reopen only the
// selected entry, with no extracted files and no open handles between calls.
// Local matching is serial, with the same limits as individual subtitle reads.
type subArchive struct {
	path string
	info os.FileInfo
	file *os.File
}

func (z *subArchive) ReadAt(b []byte, at int64) (int, error) { return z.file.ReadAt(b, at) }

type subLocalFile struct {
	path, name, key string
	archive         *subArchive
	member          *zip.File
	broken          error
}

func (x subLocalFile) origin() string {
	if x.member == nil {
		return x.path
	}
	return x.path + " → " + x.member.Name
}
func (x subLocalFile) read() ([]byte, error) {
	if x.broken != nil {
		return nil, x.broken
	}
	if !subPlain(filepath.Dir(x.path)) {
		return nil, fmt.Errorf("字幕目录已变化")
	}
	if x.member == nil {
		return readSmall(x.path, subCap)
	}
	z := x.archive
	st, e := os.Lstat(x.path)
	if e != nil || !dedup.NormalFile(st) || st.Size() != z.info.Size() || !st.ModTime().Equal(z.info.ModTime()) || !os.SameFile(st, z.info) {
		return nil, fmt.Errorf("字幕压缩包已变化")
	}
	f, e := os.Open(x.path)
	if e != nil {
		return nil, e
	}
	z.file = f
	defer func() { f.Close(); z.file = nil }()
	sub, e := x.member.Open()
	if e != nil {
		return nil, e
	}
	defer sub.Close()
	b, e := io.ReadAll(io.LimitReader(sub, subCap+1))
	if e != nil || len(b) > subCap {
		return nil, fmt.Errorf("压缩包内字幕校验失败")
	}
	return b, nil
}
func subSkipDir(name string) bool {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "#recycle", "$recycle.bin", "@eadir", ".snapshot", "#snapshot", "@snapshot", ".trash", ".trash-1000", "__macosx", "原件备份", "原始nfo", "备份", "backup", "backups", "回收站", "字幕备份", "备份文件":
		return true
	}
	return false
}
func subIndexZIP(p string) ([]subLocalFile, error) {
	st, e := os.Lstat(p)
	if e != nil || !dedup.NormalFile(st) || st.Size() > 16<<20 {
		return nil, fmt.Errorf("压缩包异常或超过 16 MB")
	}
	f, e := os.Open(p)
	if e != nil {
		return nil, e
	}
	z := &subArchive{p, st, f}
	defer func() { f.Close(); z.file = nil }()
	zr, e := zip.NewReader(z, st.Size())
	if e != nil {
		return nil, fmt.Errorf("无法读取 ZIP")
	}
	if len(zr.File) > 1000 {
		return nil, fmt.Errorf("压缩包条目过多")
	}
	var list []subLocalFile
	for _, item := range zr.File {
		if !item.Mode().IsRegular() || !subSide(item.Name) {
			continue
		}
		skip := false
		for _, part := range strings.FieldsFunc(item.Name, func(c rune) bool { return c == '\\' || c == '/' }) {
			if subSkipDir(part) || part == ".." {
				skip = true
				break
			}
		}
		if skip {
			continue
		}
		name := filepath.Base(item.Name)
		key := subNameKey(name)
		if key == "" {
			continue
		}
		x := subLocalFile{path: p, key: key, name: name, archive: z, member: item}
		if item.UncompressedSize64 > subCap {
			x.broken = fmt.Errorf("压缩包内字幕过大")
		}
		list = append(list, x)
	}
	return list, nil
}
func subIndex(root string) ([]subLocalFile, error) {
	if root == "" {
		return nil, fmt.Errorf("请输入字幕文件夹")
	}
	root, e := filepath.Abs(root)
	if e != nil || !subPlain(root) {
		return nil, fmt.Errorf("请选择普通字幕目录")
	}
	for dir := root; ; dir = filepath.Dir(dir) {
		if subSkipDir(filepath.Base(dir)) {
			return nil, fmt.Errorf("请避开回收站、备份或系统目录")
		}
		if filepath.Dir(dir) == dir {
			break
		}
	}
	var list []subLocalFile
	e = filepath.WalkDir(root, func(p string, d os.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if d.IsDir() {
			if subSkipDir(d.Name()) || !dedup.PlainDir(p) {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		if subSide(p) {
			if key := subNameKey(d.Name()); key != "" {
				list = append(list, subLocalFile{path: p, name: d.Name(), key: key})
			}
		} else if strings.EqualFold(filepath.Ext(p), ".zip") {
			items, err := subIndexZIP(p)
			if err != nil {
				fmt.Println("跳过压缩包", consoleText(p), err)
				if key := subNameKey(d.Name()); key != "" {
					list = append(list, subLocalFile{path: p, name: d.Name(), key: key, broken: err})
				}
			} else {
				list = append(list, items...)
			}
		}
		return nil
	})
	return list, e
}
func subLocal(list []subLocalFile, id string) []subResult {
	key := dedup.MatchKey(id)
	seen := map[string]bool{}
	var out []subResult
	var last error
	total := 0
	for _, x := range list {
		if x.key != key {
			continue
		}
		if len(out) >= 24 || total >= 16<<20 {
			break
		}
		b, e := x.read()
		if e != nil {
			last = fmt.Errorf("%s · %w", x.origin(), e)
			continue
		}
		total += len(b)
		if subLanguage() == "en" && subLabel.MatchString(x.name) && !englishTag.MatchString(x.name) || subLanguage() == "zh" && englishTag.MatchString(x.name) && !subLabel.MatchString(x.name) {
			continue
		}
		o, e := subRead(b, "本地", x.name, false)
		if e != nil {
			last = fmt.Errorf("%s · %w", x.origin(), e)
			continue
		}
		o.Origin = x.origin()
		fingerprint := fmt.Sprintf("%d-%s", subSegment(o.Name, 3), o.Hash)
		if !seen[fingerprint] {
			seen[fingerprint] = true
			out = append(out, subResult{o, "本地 " + o.Origin, false})
		}
	}
	if len(out) == 0 && last != nil {
		return []subResult{{nil, last.Error(), true}}
	}
	return out
}
