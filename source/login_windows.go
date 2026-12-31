package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"localmedia/dedup"
	"localmedia/internal/session"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const loginFlag = "JavDB本机授权.txt"

type localViewer struct {
	cmd    *exec.Cmd
	writer io.WriteCloser
	out    *bufio.Scanner
}

var viewer *localViewer

func stopBrowser() {
	v := viewer
	viewer = nil
	v.stop()
}
func (v *localViewer) stop() {
	if v == nil {
		return
	}
	v.writer.Close()
	done := make(chan struct{})
	go func() { _ = v.cmd.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		_ = v.cmd.Process.Kill()
		<-done
	}
}
func sessionEnabled(base string) bool {
	data, e := readSmall(filepath.Join(base, loginFlag), 32)
	return e == nil && strings.TrimSpace(string(data)) == "enabled"
}
func loginStatus(base string) string {
	if sessionEnabled(base) {
		return "已启用（登录是否有效以站点响应为准）"
	}
	return "未启用，仅按公开页面查询"
}
func startViewer(base string) error {
	return startWindow(base, "JavDBWindow.exe", "JavDB浏览器", &viewer)
}
func startWindow(base, exe, profileName string, dest **localViewer) error {
	if *dest != nil {
		return nil
	}
	dir := filepath.Join(filepath.Dir(base), "JavDB")
	if !dedup.PlainDir(dir) || !dedup.PlainDir(base) {
		return fmt.Errorf("请完整解压软件和 JavDB 组件")
	}
	profile := filepath.Join(base, profileName)
	if st, e := os.Lstat(profile); e == nil && (!st.IsDir() || !dedup.PlainDir(profile)) || e != nil && !os.IsNotExist(e) {
		return fmt.Errorf("浏览器目录异常")
	}
	for _, f := range []string{exe, "Microsoft.Web.WebView2.Core.dll", "Microsoft.Web.WebView2.WinForms.dll", "WebView2Loader.dll"} {
		st, e := os.Lstat(filepath.Join(dir, f))
		if e != nil || !dedup.NormalFile(st) {
			return fmt.Errorf("浏览器组件缺失，请完整解压")
		}
	}
	cmd := exec.Command(filepath.Join(dir, exe))
	cmd.Dir = dir
	var env []string
	for _, v := range os.Environ() {
		if !strings.HasPrefix(strings.ToUpper(v), "WEBVIEW2_") {
			env = append(env, v)
		}
	}
	cmd.Env = append(env, "LM_UI="+uiLanguage(), "LM_TRANSLATE="+targetCode())
	writer, e := cmd.StdinPipe()
	if e != nil {
		return e
	}
	reader, e := cmd.StdoutPipe()
	if e != nil {
		writer.Close()
		return e
	}
	if e = cmd.Start(); e != nil {
		writer.Close()
		reader.Close()
		return fmt.Errorf("不能启动本机浏览器窗口，请检查解压目录")
	}
	scan := bufio.NewScanner(reader)
	scan.Buffer(make([]byte, 8192), 10<<20)
	*dest = &localViewer{cmd: cmd, writer: writer, out: scan}
	return nil
}
func viewerCall(base, request string, timeout time.Duration) (string, error) {
	if strings.ContainsAny(request, "\n\r\x00") {
		return "", fmt.Errorf("无效请求")
	}
	if e := startViewer(base); e != nil {
		return "", e
	}
	v := viewer
	if _, e := fmt.Fprintln(v.writer, request); e != nil {
		stopBrowser()
		return "", fmt.Errorf("本机登录组件已退出")
	}
	ch := make(chan string, 1)
	go func() {
		if v.out.Scan() {
			ch <- v.out.Text()
		} else {
			ch <- ""
		}
	}()
	select {
	case line := <-ch:
		if line != "" && line != "unavailable" {
			return line, nil
		}
		stopBrowser()
		return "", fmt.Errorf("本机浏览器无法启动或读取页面，请检查 Microsoft Edge WebView2 Runtime 或在 8 → 4 停用")
	case <-time.After(timeout):
		stopBrowser()
		return "", fmt.Errorf("本机浏览器响应超时")
	}
}
func browserSettings(r *bufio.Reader, base, mode, setting string) error {
	flag := filepath.Join(base, loginFlag)
	if mode == "logout" {
		a, e := choice(r, "1 = 停用并清除工具专用浏览器内的登录及浏览数据（不影响日常浏览器）   0 = 返回主菜单\n> ", "10")
		if e != nil {
			return e
		}
		if a == "0" {
			return session.Home
		}
		if e = saveCache(flag, []byte("off")); e != nil {
			return e
		}
		defer stopBrowser()
		if _, e = os.Lstat(filepath.Join(base, "JavDB浏览器")); os.IsNotExist(e) {
			fmt.Println("已停用，未发现专用浏览器数据。")
			return nil
		}
		line, e := viewerCall(base, "clear", 45*time.Second)
		if e != nil || line != "cleared" {
			return fmt.Errorf("已停用，清除未确认，请关闭其他工具窗口后重试")
		}
		fmt.Println("已停用并清除工具内的 JavDB 浏览数据。")
		return nil
	}
	if setting != "询问" {
		fmt.Println("当前仅离线，未打开网站。需先到 8 → 1 选择每次询问。")
		return nil
	}
	fmt.Println("请在独立窗口内自行登录 JavDB。登录后点击右上方启用按钮，关闭窗口取消。")
	fmt.Println("启用后联网查询时，JavDB 搜索和详情页使用此浏览器。登录状态保存在本机资料，勿分享该目录。")
	answer, e := viewerCall(base, "login", 20*time.Minute)
	if e != nil {
		return e
	}
	if answer != "enabled" {
		stopBrowser()
		fmt.Println("已取消，授权开关保持原设置。")
		return nil
	}
	if e = saveCache(flag, []byte("enabled")); e != nil {
		stopBrowser()
		return e
	}
	fmt.Println("已启用本机浏览器。登录状态由网站决定。若失效，请回到 8 → 3 重新登录。")
	return nil
}

func viewerURL(raw string) bool {
	u, e := url.Parse(raw)
	if e != nil || u.Host != "javdb.com" || u.Scheme != "https" || u.User != nil || u.Fragment != "" || u.RawPath != "" {
		return false
	}
	if u.Path == "/search" {
		id := u.Query().Get("q")
		return supported.MatchString(id) && productURL(id, "JavDB") == raw
	}
	return detailRE.MatchString(u.Path) && u.RawQuery == ""
}
func (l *Library) sessionPage(raw string, limit int64) ([]byte, error) {
	const host = "javdb.com"
	if wait := time.Until(l.visited[host].Add(4 * time.Second)); wait > 0 {
		time.Sleep(wait)
	}
	l.requests++
	l.visited[host] = time.Now()
	reply, e := viewerCall(filepath.Dir(l.dir), raw, 48*time.Second)
	if e != nil {
		return nil, l.stopSite(host, e.Error())
	}
	parts := strings.SplitN(reply, "\t", 3)
	state := parts[0]
	if state == "http" && len(parts) > 1 {
		status, _ := strconv.Atoi(parts[1])
		if status == 404 {
			l.logStep(host, "本机浏览器 HTTP 404")
			return nil, fmt.Errorf("本机浏览器未找到页面")
		}
		if status == 401 {
			state = "login"
		} else {
			return nil, l.stopSite(host, fmt.Sprintf("本机浏览器 HTTP %d，未取得资料", status))
		}
	}
	if state == "ok" && len(parts) == 3 {
		var page string
		if e := json.Unmarshal([]byte(parts[2]), &page); e == nil && int64(len(page)) <= limit {
			if strings.HasPrefix(page, "<html") && (parts[1] == "/search" || detailRE.MatchString(parts[1])) {
				if reason := htmlGate([]byte(page)); reason != "" {
					return nil, l.stopSite(host, "本机浏览器 "+reason)
				}
				if parts[1] != "/search" {
					l.landed[raw] = "https://javdb.com" + parts[1]
				}
				l.logStep(host, "本机浏览器 HTTP 200 · 已读取资料页")
				return []byte(page), nil
			}
			state = page
		}
	}
	why := "本机浏览器未取得有效资料页"
	switch state {
	case "login":
		why = "站点要求登录，请到 8 → 3 重新登录"
	case "verify":
		why = "站点要求验证，请在 8 → 3 手动处理"
	case "redirect":
		why = "资料页跳转到其他页面，已停止"
	case "timeout":
		why = "资料页加载超时"
	}
	return nil, l.stopSite(host, why)
}
