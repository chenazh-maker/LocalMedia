package main

import (
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"time"
	"unsafe"
)

// Use the OS-configured connection for public HTTPS, including Windows' proxy
// selection. Automatic redirects, cookies and authentication stay off. Validate each hop in Go.
var win = syscall.NewLazyDLL(filepath.Join(os.Getenv("SystemRoot"), "System32", "winhttp.dll"))
var closeH = win.NewProc("WinHttpCloseHandle")

func wide(s string) *uint16 { p, _ := syscall.UTF16PtrFromString(s); return p }
func getHTTPS(raw string, limit int64, location *string) (int, []byte, error) {
	u, e := url.Parse(raw)
	if e != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.Port() != "" {
		return 0, nil, fmt.Errorf("不支持该地址")
	}
	agent, host, path, verb := wide("LocalMedia/"+desktopVersion), wide(u.Hostname()), wide(u.RequestURI()), wide("GET")
	defer runtime.KeepAlive([]*uint16{agent, host, path, verb})
	session, _, err := win.NewProc("WinHttpOpen").Call(uintptr(unsafe.Pointer(agent)), 4, 0, 0, 0)
	if session == 0 {
		return 0, nil, err
	}
	defer closeH.Call(session)
	if r, _, e := win.NewProc("WinHttpSetTimeouts").Call(session, 8000, 10000, 10000, 18000); r == 0 {
		return 0, nil, e
	}
	server, _, err := win.NewProc("WinHttpConnect").Call(session, uintptr(unsafe.Pointer(host)), 443, 0)
	if server == 0 {
		return 0, nil, err
	}
	defer closeH.Call(server)
	req, _, err := win.NewProc("WinHttpOpenRequest").Call(server, uintptr(unsafe.Pointer(verb)), uintptr(unsafe.Pointer(path)), 0, 0, 0, 0x00800000)
	if req == 0 {
		return 0, nil, err
	}
	defer closeH.Call(req)
	flags := uint32(1 | 2 | 4)
	if r, _, e := win.NewProc("WinHttpSetOption").Call(req, 63, uintptr(unsafe.Pointer(&flags)), 4); r == 0 {
		return 0, nil, e
	}
	if r, _, e := win.NewProc("WinHttpSendRequest").Call(req, 0, 0, 0, 0, 0, 0); r == 0 {
		return 0, nil, e
	}
	if r, _, e := win.NewProc("WinHttpReceiveResponse").Call(req, 0); r == 0 {
		return 0, nil, e
	}
	var status uint32
	size := uint32(4)
	if r, _, e := win.NewProc("WinHttpQueryHeaders").Call(req, 0x20000000|19, 0, uintptr(unsafe.Pointer(&status)), uintptr(unsafe.Pointer(&size)), 0); r == 0 {
		return 0, nil, e
	}
	if isRedirect(int(status)) {
		// WINHTTP_QUERY_LOCATION. The returned size counts bytes excluding the trailing NUL.
		buf := make([]uint16, 8193)
		n := uint32(len(buf) * 2)
		if ok, _, _ := win.NewProc("WinHttpQueryHeaders").Call(req, 33, 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n)), 0); ok != 0 && n%2 == 0 && n <= 16384 {
			*location = syscall.UTF16ToString(buf[:n/2])
		}
	}
	if status != 200 {
		return int(status), nil, nil
	}
	read := win.NewProc("WinHttpReadData")
	buf := make([]byte, 32768)
	var out []byte
	end := time.Now().Add(35 * time.Second)
	for time.Now().Before(end) {
		var n uint32
		if ok, _, e := read.Call(req, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), uintptr(unsafe.Pointer(&n))); ok == 0 {
			return 0, nil, e
		}
		if n == 0 {
			return 200, out, nil
		}
		if int64(len(out))+int64(n) > limit {
			return 0, nil, fmt.Errorf("响应超限")
		}
		out = append(out, buf[:n]...)
	}
	return 0, nil, io.ErrUnexpectedEOF
}
