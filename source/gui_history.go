package main

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"localmedia/dedup"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"
)

// Local listing cache only. Never deserialize a write plan or media entry.
type historyHead struct {
	TitleLang               string
	Key, Root, Volume, Time string
	Count, Files            int
}
type historyRow struct {
	Stamp string
	Row   guiRow
}
type historySet struct {
	historyHead
	Items map[string]historyRow
}

func historyDir(base string) string {
	d := filepath.Join(base, "影片索引")
	if e := os.Mkdir(d, 0700); e != nil && !os.IsExist(e) {
		return ""
	}
	if !subPlain(d) || dedup.LocalDir(d) != nil {
		return ""
	}
	return d
}
func rootID(root string) (key, volume string) {
	d, e := os.Open(root)
	if e != nil {
		return
	}
	defer d.Close()
	var a syscall.ByHandleFileInformation
	if syscall.GetFileInformationByHandle(syscall.Handle(d.Fd()), &a) != nil {
		return
	}
	volume = fmt.Sprintf("%08X", a.VolumeSerialNumber)
	id := fmt.Sprintf("%s-%08X%08X", volume, a.FileIndexHigh, a.FileIndexLow)
	if strings.HasPrefix(root, "\\") || a.VolumeSerialNumber == 0 || a.FileIndexHigh|a.FileIndexLow == 0 {
		id += ":" + strings.ToLower(root)
	}
	return digest([]byte(id))[:32], volume
}
func historyName(k string) bool { return len(k) == 32 && strings.Trim(k, "0123456789abcdef") == "" }
func loadHistory(dir, k string, full bool) *historySet {
	if dir == "" || !historyName(k) {
		return nil
	}
	p := filepath.Join(dir, k+".lmi")
	st, e := os.Lstat(p)
	if e != nil || !dedup.NormalFile(st) || st.Size() > 128<<20 {
		return nil
	}
	f, e := os.Open(p)
	if e != nil {
		return nil
	}
	defer f.Close()
	rd := bufio.NewReaderSize(f, 8192)
	raw, e := rd.ReadSlice('\n')
	var h historySet
	if e != nil || json.Unmarshal(raw, &h.historyHead) != nil || h.Key != k || !filepath.IsAbs(h.Root) {
		return nil
	}
	if !full {
		return &h
	}
	gz, e := gzip.NewReader(rd)
	if e != nil {
		return nil
	}
	defer gz.Close()
	b, e := io.ReadAll(io.LimitReader(gz, 300<<20))
	if e != nil || json.Unmarshal(b, &h.Items) != nil || len(h.Items) != h.Count {
		return nil
	}
	return &h
}
func (h *historySet) save(dir string) error {
	if dir == "" || !historyName(h.Key) {
		return fmt.Errorf("本机索引不可用")
	}
	var buf bytes.Buffer
	if err := json.NewEncoder(&buf).Encode(h.historyHead); err != nil {
		return err
	}
	gz, _ := gzip.NewWriterLevel(&buf, gzip.BestSpeed)
	if err := json.NewEncoder(gz).Encode(h.Items); err != nil {
		return err
	}
	if err := gz.Close(); err != nil {
		return err
	}
	return saveCache(filepath.Join(dir, h.Key+".lmi"), buf.Bytes())
}
func (s *guiSession) historical(k string) (guiResult, error) {
	if s.flag("仅会话.txt") {
		return guiResult{Kind: "history"}, nil
	}
	d := historyDir(s.base)
	if k == "" {
		var a []historyHead
		if d != "" {
			ls, _ := os.ReadDir(d)
			for _, f := range ls {
				if strings.HasSuffix(f.Name(), ".lmi") {
					if x := loadHistory(d, strings.TrimSuffix(f.Name(), ".lmi"), false); x != nil {
						a = append(a, x.historyHead)
					}
				}
			}
		}
		sort.Slice(a, func(i, j int) bool { return a[i].Time > a[j].Time })
		return guiResult{Kind: "history", Data: a}, nil
	}
	h := loadHistory(d, k, true)
	if h == nil {
		return guiResult{}, fmt.Errorf("未找到可用的历史快照")
	}
	r := guiResult{Kind: "scan", Message: fmt.Sprintf("历史快照 · %s · %d 个目标", h.Time, h.Count), Data: h.historyHead}
	var keys []string
	for rel := range h.Items {
		keys = append(keys, rel)
	}
	sort.Strings(keys)
	for i, rel := range keys {
		row := h.Items[rel].Row
		projectSub(&row)
		if h.TitleLang != metaLanguage() {
			row.Old = ""
			if row.Action == "缺 NFO" {
				row.Title = ""
			}
		}
		row.Key = fmt.Sprintf("h%d", i)
		row.Image = ""
		row.Can = false
		row.Editable = false
		row.Options = nil
		r.Rows = append(r.Rows, row)
	}
	return r, nil
}
func folderStamp(dir string) string {
	ls, e := os.ReadDir(dir)
	if e != nil {
		return ""
	}
	var b strings.Builder
	for _, f := range ls {
		if f.IsDir() {
			continue
		}
		st, er := f.Info()
		if er != nil || !dedup.NormalFile(st) {
			return ""
		}
		fmt.Fprintf(&b, "%q:%d:%d\n", f.Name(), st.Size(), st.ModTime().UnixNano())
	}
	return digest([]byte(b.String()))
}
func prepareHistory(root, bin, base string, rep *dedup.Report, names map[string]string, force, enabled bool) (*historySet, map[string]guiRow, map[string]bool) {
	key, vol := rootID(root)
	h := &historySet{historyHead: historyHead{TitleLang: metaLanguage(), Key: key, Volume: vol, Root: root, Time: time.Now().Format("2006-01-02 15:04:05")}, Items: map[string]historyRow{}}
	cache := map[string]guiRow{}
	fresh := map[string]bool{}
	if !enabled || key == "" {
		h.Key = ""
		return h, cache, fresh
	}
	prev := loadHistory(historyDir(base), key, true)
	var rules string
	for _, name := range []string{"prefixes.txt", "catalog.txt"} {
		b, _ := readSmall(filepath.Join(bin, name), 8<<20)
		rules += digest(b)
	}
	stamps := map[string]string{}
	for _, v := range rep.All {
		if guiStopped() {
			break
		}
		recoverID(v)
		rel, _ := filepath.Rel(root, v.Path)
		dir := filepath.Dir(v.Path)
		stamp, ok := stamps[dir]
		if !ok {
			stamp = folderStamp(dir)
			stamps[dir] = stamp
		}
		fingerprint := digest([]byte(fmt.Sprint("016-nfo", v.Solo, v.Pinned, stamp, rules, v.ID, v.Source, v.Reason, v.RuleEvidence, v.Segment, v.PartProof)))
		h.Items[rel] = historyRow{Stamp: fingerprint}
		if prev == nil {
			continue
		}
		old, ok := prev.Items[rel]
		if !ok {
			fresh[v.Path] = true
			continue
		}
		if force || stamp == "" || old.Stamp != fingerprint || old.Row.Path != v.Path || old.Row.ID != v.ID || old.Row.Review || old.Row.SubZH == "待核对" || old.Row.SubEN == "待核对" {
			continue
		}
		row := old.Row
		projectSub(&row)
		row.Old = names[v.ID]
		if row.Action == "缺 NFO" {
			row.Title = row.Old
		}
		row.Options = nil
		row.Image = ""
		row.New = false
		// Reconstruct only a verified poster path relative to the active row.
		if old.Row.Image != "" {
			a, er := inspectFor(v)
			if er != nil || a.Posters != 1 {
				continue
			}
			row.Image = guiImage(a.Poster)
		}
		cache[v.Path] = row
	}
	return h, cache, fresh
}
func (s *guiSession) refreshRows(keys []string) (guiResult, error) {
	entries, e := s.selectEntries(keys)
	if e != nil {
		return guiResult{}, e
	}
	rep := &dedup.Report{}
	ids := map[string]string{}
	for _, en := range entries {
		rep.All = append(rep.All, en.V)
		ids[en.V.Path] = en.Key
	}
	tmp := *s
	r, e := tmp.inspectRows(s.root, s.rootInfo, rep, true, false)
	if e != nil {
		return guiResult{}, e
	}
	for i := range r.Rows {
		row := &r.Rows[i]
		row.Key = ids[row.Path]
		var n int
		if _, er := fmt.Sscanf(row.Key, "v%d", &n); er != nil || n < 0 || n >= len(s.rows) || s.rows[n].Path != row.Path {
			return guiResult{}, fmt.Errorf("扫描清单已变化")
		}
		row.New = s.rows[n].New
		s.rows[n] = *row
	}
	if !s.flag("仅会话.txt") {
		key, _ := rootID(s.root)
		dir := historyDir(s.base)
		if h := loadHistory(dir, key, true); h != nil && h.Root == s.root {
			for _, row := range r.Rows {
				rel, _ := filepath.Rel(s.root, row.Path)
				if _, ok := h.Items[rel]; ok {
					h.Items[rel] = historyRow{Row: row}
				}
			}
			if err := h.save(dir); err != nil {
				return guiResult{}, err
			}
		}
	}
	r.Kind = "updated"
	return r, nil
}
