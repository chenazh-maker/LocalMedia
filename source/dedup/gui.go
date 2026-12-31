package dedup

import (
	"fmt"
	"io"
	"path/filepath"
)

// Retain every physical file and risk flag. Only exclude a complete,
// verified set of parts from the duplicate count when it is the sole
// occurrence of this identifier in the comparison scope.
func compareFilms(r *Report) {
	type family struct{ site, id string }
	groups := map[family][]*Entry{}
	pending := map[string]int{}
	for _, e := range r.All {
		if e.ID != "" {
			k := family{e.Site, e.ID}
			groups[k] = append(groups[k], e)
			pending[e.ID]++
		}
	}
	parts := map[*Entry]bool{}
	if len(r.Errors) == 0 {
		for k, g := range groups {
			if len(g) < 2 || len(g) > 99 || pending[k.id] != len(g) {
				continue
			}
			paths := []string{}
			for _, e := range g {
				if e.Size <= 0 || e.FolderFallback || len(e.CandidateIDs) != 1 || e.CandidateIDs[0] != k.id || e.Reason != "" && e.Reason != partBlock {
					break
				}
				paths = append(paths, e.Path)
			}
			if len(paths) != len(g) {
				continue
			}
			order, stem, ok := PartSet(paths)
			if !ok || stem == "" {
				continue
			}
			trial := &Entry{Path: filepath.Join(filepath.Dir(order[0]), stem+".mp4"), Size: 1}
			identify(trial, g[0].Root, standardRules)
			if trial.ID != k.id || trial.FolderFallback || trial.Reason != "" {
				continue
			}
			for _, e := range g {
				parts[e] = true
			}
		}
	}
	analyze(r)
	if len(parts) == 0 {
		return
	}
	kept := []*Entry{}
	counted := map[string]bool{}
	for _, e := range r.Duplicates {
		if !parts[e] {
			kept = append(kept, e)
			continue
		}
		if !counted[e.ID] {
			r.GroupCount--
			counted[e.ID] = true
		}
		e.Status = "同片连续分段 · 不计入重复组"
	}
	r.Duplicates = kept
}

func CompareScoped(roots []string, mode, suffix, scope string, pin func([]*Entry), visit func(int) bool) (*Report, error) {
	if mode != "修改时间" && mode != "创建时间" {
		return nil, fmt.Errorf("请选择时间类型")
	}
	if scope == "across" && len(roots) < 2 {
		return nil, fmt.Errorf("跨目录查重需要至少两个独立目录")
	}
	return compareRoots(io.Discard, roots, mode, suffix, visit, func(r *Report) {
		r.ScopeName = "全范围查重 · "
		if scope == "within" {
			r.ScopeName = "目录内部查重 · "
		} else if scope == "across" {
			r.ScopeName = "跨目录查重 · "
		}
		pin(r.All)
		if scope == "within" {
			parts := map[string][]*Entry{}
			for _, e := range r.All {
				parts[e.Site] = append(parts[e.Site], e)
			}
			for i, root := range r.Roots {
				sub := &Report{All: parts[siteLabel(i)], Roots: []string{root}, Mode: mode, Errors: r.Errors}
				compareFilms(sub)
				r.GroupCount += sub.GroupCount
				r.Duplicates = append(r.Duplicates, sub.Duplicates...)
				r.Unique = append(r.Unique, sub.Unique...)
				r.Review = append(r.Review, sub.Review...)
			}
		} else {
			compareFilms(r)
			sites := map[string]string{}
			cross := map[string]bool{}
			for _, e := range r.Duplicates {
				if last, ok := sites[e.ID]; ok && last != e.Site {
					cross[e.ID] = true
				}
				sites[e.ID] = e.Site
			}
			if scope == "across" {
				kept := []*Entry{}
				for _, e := range r.Duplicates {
					if cross[e.ID] {
						kept = append(kept, e)
					} else {
						e.Status = "仅在一个扫描目录发现，本次不比较新旧"
					}
				}
				r.Duplicates = kept
				r.GroupCount = r.BothCount
			} else {
				kept := []*Entry{}
				for _, e := range r.Unique {
					if _, ok := sites[e.ID]; !ok {
						kept = append(kept, e)
					}
				}
				r.Unique = kept
			}
		}
		first := map[string]string{}
		cross := map[string]bool{}
		for _, e := range r.Duplicates {
			if s, ok := first[e.ID]; ok && s != e.Site {
				cross[e.ID] = true
			}
			first[e.ID] = e.Site
		}
		for _, e := range r.Duplicates {
			label := "目录内重复"
			if scope != "within" && cross[e.ID] {
				label = "跨目录重复"
			}
			e.Status = label + " · " + e.Status
		}
	})
}

func Compare(roots []string, mode, suffix string, visit func(int) bool) (*Report, error) {
	if mode != "修改时间" && mode != "创建时间" {
		return nil, fmt.Errorf("查重只能按修改时间或创建时间比较")
	}
	return compareRoots(io.Discard, roots, mode, suffix, visit)
}

// ExportComparison writes only to an already-created private report directory.
func ExportComparison(dir string, r *Report) error {
	if !filepath.IsAbs(dir) || LocalDir(dir) != nil {
		return fmt.Errorf("查重报告须位于非同步的本机普通目录")
	}
	for _, root := range r.Roots {
		if Overlap(root, dir) {
			return fmt.Errorf("查重报告不能与扫描目录重叠")
		}
	}
	return output(dir, r)
}
