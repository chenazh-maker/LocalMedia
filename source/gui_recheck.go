package main

import (
	"fmt"
	"localmedia/dedup"
	"path/filepath"
	"strings"
)

func focusScan(root, bin string, entries []guiEntry, neighbors bool) (*dedup.Report, error) {
	targets := make([]*dedup.Entry, 0, len(entries))
	for _, e := range entries {
		targets = append(targets, e.V)
	}
	guiProgress(0, 0, fmt.Sprintf("核验所选 %d 项的文件、归属和分段…", len(targets)))
	return dedup.MediaTargets(root, bin, targets, neighbors, func(int) bool { return !guiStopped() })
}
func (s *guiSession) refreshTargets(keys []string, sub ...*guiRequest) error {
	selected, err := s.selectEntries(keys)
	if err != nil {
		return err
	}
	report, err := focusScan(s.root, s.bin, selected, false)
	if err != nil {
		return err
	}
	applyPins(s.base, report.All)
	byPath := map[string]*dedup.Entry{}
	groups := map[string][]string{}
	for _, v := range report.All {
		byPath[v.Path] = v
		if v.SiblingKey != "" {
			groups[v.SiblingKey] = append(groups[v.SiblingKey], dedup.PartStamp(v.Path, v.Size, v.M))
		}
	}
	original := map[string][]string{}
	for _, item := range s.entries {
		v := item.V
		if v.SiblingKey != "" {
			original[v.SiblingKey] = append(original[v.SiblingKey], dedup.PartStamp(v.Path, v.Size, v.M))
		}
	}
	for _, en := range selected {
		was := en.V
		now := byPath[was.Path]
		if now == nil || !subPlain(filepath.Dir(was.Path)) {
			return fmt.Errorf("目标已改变，请重新扫描")
		}
		recoverID(now)
		if !was.C.Equal(now.C) || was.FolderAnchor != now.FolderAnchor || was.Solo != now.Solo || was.ID != now.ID || was.Source != now.Source || was.Size != now.Size || !was.M.Equal(now.M) || now.Reason != "" || was.PartProof != now.PartProof || was.Segment != now.Segment || was.SiblingKey != now.SiblingKey || strings.Join(original[was.SiblingKey], "") != strings.Join(groups[now.SiblingKey], "") {
			return fmt.Errorf("文件、编号或分段已改变，请重扫后再预览 · %s", was.Rel)
		}
	}
	if len(sub) > 0 {
		sub[0].checked = report
		for _, en := range selected {
			sub[0].targets = append(sub[0].targets, en.V)
		}
	}
	return s.guard(s.root, s.rootInfo)
}
