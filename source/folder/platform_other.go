//go:build !windows

package folder

import (
	"fmt"
	"io/fs"
	"os"
	"time"
)

func setupConsole()                        {}
func creationTime(i os.FileInfo) time.Time { return time.Time{} }
func localOutput([]string) (string, error) {
	return "", fmt.Errorf("仅 Windows 发行版支持本机报告目录")
}

func isReparse(d fs.DirEntry) bool { return false }

func openReport(dir string) {}

func isReparseInfo(info os.FileInfo) bool { return false }

func moveNoReplace(src, dst string) error { return fmt.Errorf("此发行版仅支持 Windows 移动") }
