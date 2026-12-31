package dedup

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
)

var uploaderTag = regexp.MustCompile(`(?i)^[a-z0-9_]{1,32}$`)
var uploadDomain = regexp.MustCompile(`(?i)^(?:[a-z0-9-]+\.)+[a-z]{2,16}$`)

// V3 uses the existing recognizer without changing the V2 scanner's defaults.
func MediaScan(path, bin string) (*Report, error) {
	return MediaScanProgress(path, bin, nil)
}
func MediaScanProgress(path, bin string, visit func(int) bool) (*Report, error) {
	if err := LoadRules(bin); err != nil {
		return nil, err
	}
	roots, err := prepareRoots([]string{path})
	if err != nil {
		return nil, err
	}
	r := &Report{Roots: roots}
	known := standardRules
	if !scanProgress(roots[0], siteLabel(0), known, r, io.Discard, visit) {
		return nil, fmt.Errorf("已停止扫描")
	}
	r.All = joinMediaParts(r.All, roots[0], known)
	if len(r.Errors) > 0 {
		return nil, fmt.Errorf("扫描不完整，未生成写入方案。请先核对 %v", r.Errors[0])
	}
	return r, nil
}
func NormalFile(st os.FileInfo) bool { return st.Mode().IsRegular() && !isReparseInfo(st) }
func PlainDir(p string) bool {
	st, err := os.Lstat(p)
	return err == nil && st.IsDir() && !isReparseInfo(st)
}
func LocalDir(p string) error {
	real, e := filepath.EvalSymlinks(p)
	if e != nil || !samePath(p, real) || !PlainDir(p) {
		return fmt.Errorf("请从本机普通目录运行，不能使用目录链接")
	}
	return checkLocalDesktop(real)
}
func ShowDir(p string)         { openReport(p) }
func Overlap(a, b string) bool { return under(a, b) || under(b, a) }
func IsVideo(path string) bool {
	for ext := range extList {
		if samePath(filepath.Ext(path), ext) {
			return true
		}
	}
	return false
}
