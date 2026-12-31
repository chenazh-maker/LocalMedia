package dedup

import (
	"fmt"
	"io"
	"path/filepath"
	"sort"
	"strings"
)

// Keep the original collection root for identification. A plain target needs
// only its own entry and the names of its immediate neighbours. Folder-based
// identification depends on descendants, sibling sets on the adjacent level.
type scanWindow struct {
	dir    string
	depth  int
	wanted map[string]bool
	names  []string
}

func MediaTargets(root, bin string, targets []*Entry, neighbors bool, visit func(int) bool) (*Report, error) {
	if len(targets) == 0 {
		return nil, fmt.Errorf("未选择核对目标")
	}
	if err := LoadRules(bin); err != nil {
		return nil, err
	}
	roots, err := prepareRoots([]string{root})
	if err != nil {
		return nil, err
	}
	root = roots[0]
	r := &Report{Roots: roots}
	windows := map[string]*scanWindow{}
	for _, v := range targets {
		if v == nil || !filepath.IsAbs(v.Path) || !samePath(v.Root, root) {
			return nil, fmt.Errorf("清单与当前目录不一致")
		}
		d := filepath.Dir(v.Path)
		depth := 0
		all := neighbors || v.PartProof != "" || v.Segment != ""
		if v.SiblingKey != "" {
			d = filepath.Dir(d)
			depth = 1
			all = true
		}
		if v.FolderAnchor != "" {
			if depth == 0 || under(d, v.FolderAnchor) {
				d = v.FolderAnchor
				depth = -1
			} else {
				windows[v.FolderAnchor] = &scanWindow{dir: v.FolderAnchor, depth: -1}
			}
			all = true
		}
		rel, e := filepath.Rel(root, d)
		if e != nil || !filepath.IsLocal(rel) {
			return nil, fmt.Errorf("核对范围超出所选目录")
		}
		w := windows[d]
		if w == nil {
			w = &scanWindow{dir: d, wanted: map[string]bool{}}
			windows[d] = w
		}
		if depth == -1 || w.depth >= 0 && depth > w.depth {
			w.depth = depth
		}
		if all {
			w.wanted = nil
		} else if w.wanted != nil {
			w.wanted[v.Path] = true
		}
	}
	dirs := make([]string, 0, len(windows))
	for d := range windows {
		dirs = append(dirs, d)
	}
	sort.Strings(dirs)
	seen := map[string]bool{}
	for _, d := range dirs {
		skip := false
		for a := filepath.Dir(d); a != d; a = filepath.Dir(a) {
			if p := windows[a]; p != nil && (p.depth < 0 || p.depth == 1 && filepath.Dir(d) == a && windows[d].depth == 0) {
				skip = true
				break
			}
			if samePath(a, root) || a == filepath.Dir(a) {
				break
			}
		}
		if skip {
			continue
		}
		real, e := filepath.EvalSymlinks(d)
		if e != nil || !samePath(real, d) || !PlainDir(d) {
			return nil, fmt.Errorf("目标目录已改变或含链接")
		}
		w := windows[d]
		start := len(r.All)
		if !scanProgress(root, siteLabel(0), standardRules, r, io.Discard, visit, w) {
			return nil, fmt.Errorf("已停止目标核验")
		}
		if len(r.Errors) > 0 {
			return nil, fmt.Errorf("目标目录核验失败 · %v", r.Errors[0])
		}
		counts := map[string]int{}
		for _, name := range w.names {
			counts[strings.ToLower(strings.TrimSuffix(name, filepath.Ext(name)))]++
		}
		out := r.All[:start]
		for _, v := range r.All[start:] {
			if seen[v.Path] {
				continue
			}
			seen[v.Path] = true
			if w.wanted != nil {
				if v.FolderAnchor != "" {
					return nil, fmt.Errorf("目录识别规则已变化，请重扫")
				}
				n := filepath.Base(v.Path)
				if counts[strings.ToLower(strings.TrimSuffix(n, filepath.Ext(n)))] > 1 {
					return nil, fmt.Errorf("同名视频的资料路径冲突，请先核对")
				}
				v.Mixed = len(w.names) > 1
			}
			out = append(out, v)
		}
		r.All = out
	}
	r.All = joinMediaParts(r.All, root, standardRules)
	return r, nil
}
