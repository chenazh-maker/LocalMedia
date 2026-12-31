package folder

import (
	"crypto/sha256"
	"fmt"
	"io"
	"localmedia/dedup"
	"os"
	"path/filepath"
	"sync/atomic"
)

// A move plan owns its paths and the exact filesystem snapshots that produced
// the preview. The GUI only receives copies, and can confirm by row number.
type MovePlan struct {
	root, dir                  string
	rootInfo, dirInfo, csvInfo os.FileInfo
	csvHash                    [sha256.Size]byte
	items                      []item
	consumed                   atomic.Bool
}

type MoveRow struct {
	Source, Destination, Reason string
}

func (p *MovePlan) Rows() []MoveRow {
	rows := make([]MoveRow, len(p.items))
	for i, x := range p.items {
		rows[i] = MoveRow{x.Source, x.Destination, x.Reason}
	}
	return rows
}

func (p *MovePlan) reportDir() (os.FileInfo, error) {
	if !filepath.IsAbs(p.dir) || !filepath.IsAbs(p.root) || dedup.Overlap(p.dir, p.root) || dedup.LocalDir(p.dir) != nil {
		return nil, fmt.Errorf("整理报告须保存在扫描范围外、未同步的本机普通目录")
	}
	return normalDir(p.dir)
}

func (p *MovePlan) receipt() (os.FileInfo, [sha256.Size]byte, error) {
	var sum [sha256.Size]byte
	path := filepath.Join(p.dir, "整理预览.csv")
	st, err := regular(path)
	if err != nil {
		return nil, sum, err
	}
	if p.csvInfo != nil && !unchanged(p.csvInfo, st) {
		return nil, sum, fmt.Errorf("整理预览文件已变化")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, sum, err
	}
	defer f.Close()
	got, err := f.Stat()
	if err != nil || !unchanged(st, got) {
		return nil, sum, fmt.Errorf("整理预览文件身份不明")
	}
	h := sha256.New()
	n, err := io.CopyN(h, f, st.Size())
	if err != nil || n != st.Size() {
		return nil, sum, fmt.Errorf("整理预览回读失败")
	}
	copy(sum[:], h.Sum(nil))
	return st, sum, nil
}

func PrepareMoves(root, dir string) (*MovePlan, error) {
	p := &MovePlan{root: filepath.Clean(root), dir: filepath.Clean(dir)}
	var err error
	p.dirInfo, err = p.reportDir()
	if err != nil {
		return nil, err
	}
	if !os.SameFile(p.dirInfo, p.dirInfo) {
		return nil, fmt.Errorf("无法核实整理记录目录身份")
	}
	p.items, p.rootInfo, err = plan(p.root)
	if err != nil {
		return nil, err
	}
	if err = previewTo(p.dir, p.items, io.Discard); err != nil {
		return nil, fmt.Errorf("无法写入整理预览，已停止：%w", err)
	}
	p.csvInfo, p.csvHash, err = p.receipt()
	if err != nil {
		return nil, err
	}
	return p, nil
}

type moveSelection struct {
	plan   *MovePlan
	keys   map[string]int
	before func(current, total int) error
	after  func(index int, status, detail string)
}

func (s *moveSelection) validate() error {
	p := s.plan
	st, err := p.reportDir()
	if err != nil || !os.SameFile(p.dirInfo, st) {
		return fmt.Errorf("整理记录目录已变动，请重新预览")
	}
	_, hash, err := p.receipt()
	if err != nil || p.csvHash != hash {
		return fmt.Errorf("整理预览缺失或已变动，请重新预览")
	}
	return nil
}
func (s *moveSelection) filter(batch []item) []item {
	var selected []item
	for _, x := range batch {
		if _, ok := s.keys[x.Source]; ok {
			selected = append(selected, x)
		}
	}
	return selected
}

// All candidates, including unselected rows, are checked again before any
// move. A completed, interrupted or rejected submission is never replayed.
func (p *MovePlan) Commit(indices []int, before func(int, int) error, after func(int, string, string)) error {
	if !p.consumed.CompareAndSwap(false, true) {
		return fmt.Errorf("本次整理计划已失效，请重新预览")
	}
	if len(indices) == 0 {
		return fmt.Errorf("请核对源和目标后勾选要移动的视频")
	}
	s := &moveSelection{plan: p, keys: map[string]int{}, before: before, after: after}
	for _, idx := range indices {
		if idx < 0 || idx >= len(p.items) || p.items[idx].Reason != "" {
			return fmt.Errorf("所选行含不可移动的目标，请重新核对")
		}
		x := p.items[idx]
		if _, ok := s.keys[x.Source]; ok {
			return fmt.Errorf("不能重复提交同一视频")
		}
		s.keys[x.Source] = idx
	}
	return executeSelection(p.root, p.rootInfo, p.items, p.dir, moveNoReplace, io.Discard, s)
}
