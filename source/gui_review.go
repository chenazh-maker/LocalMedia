package main

import (
	"encoding/json"
	"fmt"
	"localmedia/dedup"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type idPin struct {
	ID, Stamp, Time string
	Solo            bool
}

func pinPath(base string) string { return filepath.Join(base, "确认番号.json") }
func readPins(base string) (map[string]idPin, error) {
	out := map[string]idPin{}
	path := pinPath(base)
	if _, err := os.Lstat(path); os.IsNotExist(err) {
		return out, nil
	}
	b, err := readSmall(path, 32<<20)
	if err != nil || json.Unmarshal(b, &out) != nil || out == nil {
		return nil, fmt.Errorf("本机确认记录不可用，未覆盖")
	}
	return out, nil
}
func pinKey(v *dedup.Entry) string { return digest([]byte(filepath.Clean(v.Path))) }
func pinStamp(v *dedup.Entry) string {
	d, _ := rootID(filepath.Dir(v.Path))
	if d == "" {
		return ""
	}
	return digest([]byte(fmt.Sprint(d, "/", v.C.UnixNano(), "/", dedup.PartStamp(v.Path, v.Size, v.M))))
}
func mayPin(v *dedup.Entry) bool {
	return v.Size > 0 && v.PartProof == "" && v.SiblingKey == "" && v.Segment == "" && !strings.Contains(v.Reason, "分段") && !strings.Contains(v.Reason, "日期型")
}
func mayBatch(v *dedup.Entry) bool {
	return mayPin(v) && supported.MatchString(v.ID) && len(v.CandidateIDs) == 1 && v.ID == v.CandidateIDs[0] && !v.FolderFallback && v.Reason == ""
}
func applyPins(base string, all []*dedup.Entry) {
	pins, e := readPins(base)
	if e != nil || len(pins) == 0 {
		return
	}
	counts := map[string]int{}
	for _, v := range all {
		counts[filepath.Dir(v.Path)]++
	}
	for _, v := range all {
		p, ok := pins[pinKey(v)]
		if !ok || !mayPin(v) || !supported.MatchString(p.ID) || p.Stamp == "" || p.Stamp != pinStamp(v) {
			continue
		}
		v.Pinned = p.Time
		v.Solo = p.Solo && (v.Mixed || counts[filepath.Dir(v.Path)] > 1)
		v.Source = "人工确认"
		v.ID = p.ID
		v.FolderFallback = false
		v.Reason = ""
		v.RuleEvidence = "本机记录 " + p.Time
		v.CandidateIDs = []string{v.ID}
	}
}
func reviewSubScan(root, bin, base string) ([]*subRow, error) {
	if !subPlain(root) || dedup.Overlap(root, bin) {
		return nil, fmt.Errorf("请选择独立的影片目录")
	}
	rep, e := dedup.MediaScan(root, bin)
	if e != nil {
		return nil, e
	}
	applyPins(base, rep.All)
	return subRowsForReport(rep)
}

func (s *guiSession) reviewIDs(q guiRequest) (guiResult, error) {
	var out guiResult
	if s.plan != nil || !q.Confirm {
		return out, fmt.Errorf("请先完成预览并确认所选番号")
	}
	sel, e := s.selectEntries(q.Keys)
	if e != nil {
		return out, e
	}
	pins, e := readPins(s.base)
	if e != nil {
		return out, e
	}
	rep, e := focusScan(s.root, s.bin, sel, true)
	if e != nil {
		return out, e
	}
	by := map[string]*dedup.Entry{}
	counts := map[string]int{}
	for _, v := range rep.All {
		by[v.Path] = v
		counts[filepath.Dir(v.Path)]++
	}
	previous := map[string][]string{}
	current := map[string][]string{}
	for _, en := range s.entries {
		d := filepath.Dir(en.V.Path)
		previous[d] = append(previous[d], en.V.Path)
	}
	for _, v := range rep.All {
		d := filepath.Dir(v.Path)
		current[d] = append(current[d], v.Path)
	}
	checked := map[string]bool{}
	for _, en := range sel {
		dir := filepath.Dir(en.V.Path)
		if !checked[dir] && strings.Join(previous[dir], "\x00") != strings.Join(current[dir], "\x00") {
			return out, fmt.Errorf("目录内视频已变化，请重新扫描后再核对")
		}
		checked[dir] = true
		old := en.V
		v := by[old.Path]
		if v == nil || !mayPin(v) || old.Size != v.Size || !old.M.Equal(v.M) || !old.C.Equal(v.C) || !subPlain(filepath.Dir(v.Path)) {
			return out, fmt.Errorf("文件已变或存在分段风险，请重新扫描")
		}
		k := pinKey(v)
		if q.Mode == "undo" {
			delete(pins, k)
			continue
		}
		id := strings.ToUpper(strings.TrimSpace(q.Edits[en.Key]))
		if !supported.MatchString(id) || len(sel) > 1 && (!mayBatch(old) || old.ID != id || old.Pinned == "" && (!mayBatch(v) || v.ID != id)) {
			return out, fmt.Errorf("请逐项核对番号 · %s", v.Rel)
		}
		solo := q.Solo && counts[filepath.Dir(v.Path)] > 1
		if solo {
			v.Solo = true
			if _, err := inspectFor(v); err != nil {
				return out, err
			}
			v.Solo = false
		}
		stamp := pinStamp(v)
		if stamp == "" {
			return out, fmt.Errorf("无法验证目录身份")
		}
		pins[k] = idPin{id, stamp, time.Now().Format("2006-01-02 15:04:05"), solo}
	}
	b, e := json.Marshal(pins)
	if e != nil || len(b) > 32<<20 {
		return out, fmt.Errorf("确认记录过大")
	}
	if e = s.guard(s.root, s.rootInfo); e != nil {
		return out, e
	}
	if guiStopped() {
		return out, fmt.Errorf("已取消核对")
	}
	if e = saveCache(pinPath(s.base), b); e != nil {
		return out, e
	}
	applyPins(s.base, rep.All)
	for _, en := range sel {
		*en.V = *by[en.V.Path]
	}
	return s.refreshRows(q.Keys)
}
