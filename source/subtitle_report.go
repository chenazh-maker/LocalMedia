package main

import (
	"encoding/json"
	"fmt"
	"localmedia/dedup"
	"os"
	"path/filepath"
	"strings"
)

type subRetry struct {
	Root  string
	Paths []string
}

func subPrevious(logs, root string) (map[string]bool, error) {
	files, e := os.ReadDir(logs)
	if e != nil {
		return nil, e
	}
	var latest int64
	var chosen subRetry
	for _, f := range files {
		d := filepath.Join(logs, f.Name())
		if !f.IsDir() || !dedup.PlainDir(d) {
			continue
		}
		p := filepath.Join(d, "字幕待重试.json")
		st, e := os.Lstat(p)
		if e != nil || !dedup.NormalFile(st) || st.ModTime().UnixNano() <= latest {
			continue
		}
		b, e := readSmall(p, 16<<20)
		var data subRetry
		if e == nil && json.Unmarshal(b, &data) == nil && strings.EqualFold(data.Root, root) {
			chosen = data
			latest = st.ModTime().UnixNano()
		}
	}
	out := map[string]bool{}
	for _, p := range chosen.Paths {
		out[strings.ToLower(p)] = true
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("该目录上次批量任务没有待重试项")
	}
	return out, nil
}
func subPreview(dir string, rows []*subRow) error {
	f, e := os.OpenFile(filepath.Join(dir, "字幕对比.html"), os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
	if e != nil {
		return e
	}
	e = subTmpl.Execute(f, rows)
	cl := f.Close()
	if e != nil {
		return e
	}
	if cl != nil {
		return cl
	}
	return subExcel(dir, "字幕预览", rows)
}
