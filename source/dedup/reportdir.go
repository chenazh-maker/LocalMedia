package dedup

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const reportFolderName = "影片查重报告"

// Avoid obvious synced desktop folders which could expose private report paths.
func syncedDesktop(p string, locations []string) bool {
	for _, cloud := range locations {
		if cloud == "" {
			continue
		}
		a, e := filepath.Abs(cloud)
		if e != nil {
			continue
		}
		if real, e := filepath.EvalSymlinks(a); e == nil {
			a = real
		}
		if under(p, a) || samePath(p, a) {
			return true
		}
	}
	n := strings.ToLower(strings.ReplaceAll(p, `\`, "/"))
	for _, v := range strings.Split(n, "/") {
		if strings.HasPrefix(v, "onedrive") || strings.HasPrefix(v, "dropbox") || v == "icloud drive" || v == "iclouddrive" || v == "google drive" || v == "googledrive" {
			return true
		}
	}
	return false
}
func reportDirectory(desktop string, roots []string, now time.Time, checkLocal func(string) error) (string, error) {
	d, e := filepath.EvalSymlinks(desktop)
	if e != nil {
		return "", fmt.Errorf("桌面目录无法访问：%w", e)
	}
	d, e = filepath.Abs(d)
	if e != nil {
		return "", e
	}
	if e = checkLocal(d); e != nil {
		return "", e
	}
	base := filepath.Join(d, reportFolderName)
	for _, root := range roots {
		if under(base, root) || under(root, base) || samePath(base, root) {
			return "", fmt.Errorf("报告文件夹和扫描源目录有重叠，为保持只读已拒绝写入")
		}
	}
	// Never follow pre-existing symlinks/junctions to an external disk or NAS.
	e = os.Mkdir(base, 0700)
	if e != nil && !os.IsExist(e) {
		return "", e
	}
	st, e := os.Lstat(base)
	if e != nil {
		return "", e
	}
	if !st.IsDir() || st.Mode()&os.ModeSymlink != 0 || isReparseInfo(st) {
		return "", fmt.Errorf("桌面报告文件夹不是普通本机文件夹，拒绝写入")
	}
	real, e := filepath.EvalSymlinks(base)
	if e != nil {
		return "", e
	}
	if !samePath(real, base) {
		return "", fmt.Errorf("桌面报告文件夹被重定向，拒绝写入")
	}
	if e = checkLocal(real); e != nil {
		return "", e
	}
	stem := now.Local().Format("2006-01-02_15-04-05")
	for i := 0; i < 10000; i++ {
		name := stem
		if i > 0 {
			name = fmt.Sprintf("%s_%02d", stem, i+1)
		}
		dst := filepath.Join(real, name)
		if e = os.Mkdir(dst, 0700); e == nil {
			return dst, nil
		}
		if !os.IsExist(e) {
			return "", e
		}
	}
	return "", fmt.Errorf("同一时间的报告目录过多，未覆盖已有报告")
}
