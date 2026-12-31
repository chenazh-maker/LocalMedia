//go:build windows

package folder

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

var kernel = syscall.NewLazyDLL("kernel32.dll")

func setupConsole() {
	kernel.NewProc("SetConsoleCP").Call(65001)
	kernel.NewProc("SetConsoleOutputCP").Call(65001)
}
func creationTime(i os.FileInfo) time.Time {
	if f, ok := i.Sys().(*syscall.Win32FileAttributeData); ok {
		if f.CreationTime.HighDateTime == 0 && f.CreationTime.LowDateTime == 0 {
			return time.Time{}
		}
		ticks := int64(uint64(f.CreationTime.HighDateTime)<<32 | uint64(f.CreationTime.LowDateTime))
		if ticks < 0 {
			return time.Unix(0, 0)
		}
		sinceUnix := ticks - 116444736000000000
		return time.Unix(sinceUnix/10000000, (sinceUnix%10000000)*100)
	}
	return time.Time{}
}
func windowsDesktop() (string, error) {
	// FOLDERID_Desktop; respects the actual Windows Desktop known-folder location.
	guid := syscall.GUID{Data1: 0xB4BFCC3A, Data2: 0xDB2C, Data3: 0x424C, Data4: [8]byte{0xB0, 0x29, 0x7F, 0xE9, 0x9A, 0x87, 0xC6, 0x41}}
	var ptr *uint16
	hr, _, _ := syscall.NewLazyDLL("shell32.dll").NewProc("SHGetKnownFolderPath").Call(uintptr(unsafe.Pointer(&guid)), 0, 0, uintptr(unsafe.Pointer(&ptr)))
	if uint32(hr) != 0 || ptr == nil {
		return "", fmt.Errorf("无法获取 Windows 桌面位置（0x%08X）", uint32(hr))
	}
	defer syscall.NewLazyDLL("ole32.dll").NewProc("CoTaskMemFree").Call(uintptr(unsafe.Pointer(ptr)))
	return syscall.UTF16ToString(unsafe.Slice(ptr, 32768)), nil
}
func checkLocalDesktop(p string) error {
	v := filepath.VolumeName(p)
	if len(v) != 2 || v[1] != ':' || strings.HasPrefix(p, `\\`) {
		return fmt.Errorf("桌面不是本地盘，拒绝写入")
	}
	ptr, e := syscall.UTF16PtrFromString(v + `\`)
	if e != nil {
		return e
	}
	typ, _, _ := kernel.NewProc("GetDriveTypeW").Call(uintptr(unsafe.Pointer(ptr)))
	if typ != 3 {
		return fmt.Errorf("桌面不是固定本机磁盘，拒绝写入")
	}
	if syncedDesktop(p, []string{os.Getenv("OneDrive"), os.Getenv("OneDriveConsumer"), os.Getenv("OneDriveCommercial")}) {
		return fmt.Errorf("桌面可能被云盘同步，为保护隐私拒绝输出；请使用未同步的本机桌面")
	}
	return nil
}
func localOutput(roots []string) (string, error) {
	p, e := windowsDesktop()
	if e != nil {
		return "", e
	}
	return reportDirectory(p, roots, time.Now(), checkLocalDesktop)
}
func isReparseInfo(info os.FileInfo) bool {
	a, ok := info.Sys().(*syscall.Win32FileAttributeData)
	return ok && a.FileAttributes&0x400 != 0
}
func isReparse(d fs.DirEntry) bool {
	info, e := d.Info()
	if e != nil {
		return false
	}
	a, ok := info.Sys().(*syscall.Win32FileAttributeData)
	return ok && a.FileAttributes&0x400 != 0
}

func openReport(dir string) {
	verb, _ := syscall.UTF16PtrFromString("open")
	target, e := syscall.UTF16PtrFromString(dir)
	if e != nil {
		return
	}
	syscall.NewLazyDLL("shell32.dll").NewProc("ShellExecuteW").Call(0, uintptr(unsafe.Pointer(verb)), uintptr(unsafe.Pointer(target)), 0, 0, 1)
}

func longPath(p string) string {
	if strings.HasPrefix(p, `\\?\`) {
		return p
	}
	if strings.HasPrefix(p, `\\`) {
		return `\\?\UNC\` + strings.TrimPrefix(p, `\\`)
	}
	return `\\?\` + p
}
func moveNoReplace(src, dst string) error {
	a, e := syscall.UTF16PtrFromString(longPath(src))
	if e != nil {
		return e
	}
	b, e := syscall.UTF16PtrFromString(longPath(dst))
	if e != nil {
		return e
	}
	v, _, err := kernel.NewProc("MoveFileExW").Call(uintptr(unsafe.Pointer(a)), uintptr(unsafe.Pointer(b)), 0)
	if v == 0 {
		return fmt.Errorf("MoveFileExW: %w", err)
	}
	return nil
}
