package main

import (
	"fmt"
	"net/url"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

func isRedirect(n int) bool {
	switch n {
	case 301, 302, 303, 307, 308:
		return true
	}
	return false
}
func siteKey(host string) string {
	host = strings.ToLower(host)
	if h := strings.TrimPrefix(host, "www."); extraHost(h) {
		return h
	}
	switch host {
	case "www.javlibrary.com", "javlibrary.com":
		return "javlibrary.com"
	case "www.r18.dev", "r18.dev":
		return "r18.dev"
	case "www.javdb.com", "javdb.com":
		return "javdb.com"
	case "www.javbus.com", "javbus.com":
		return "javbus.com"
	}
	return host
}
func allowedHop(from, to *url.URL) bool {
	if to.Scheme != "https" || to.Host == "" || to.User != nil || to.Port() != "" || to.Opaque != "" || !strings.EqualFold(to.Host, to.Hostname()) || strings.ContainsAny(to.Path, "\x00\r\n\\") {
		return false
	}
	a, b := siteKey(from.Hostname()), siteKey(to.Hostname())
	if a == b {
		return true
	}
	if (a == "pics.dmm.co.jp" || a == "awsimgsrc.dmm.co.jp") && (b == "pics.dmm.co.jp" || b == "awsimgsrc.dmm.co.jp") {
		return true
	}
	return false
}
func gate(path string) string {
	path = "/" + strings.Trim(strings.ToLower(path), "/") + "/"
	for _, s := range []string{"/login/", "/log_in/", "/sign_in/", "/signin/", "/sign-in/", "/session/new/", "/auth/", "/user/login/"} {
		if strings.Contains(path, s) {
			return "要求登录"
		}
	}
	for _, s := range []string{"/captcha", "/verify", "/verification", "/challenge", "/age_check", "/age-check", "/agecheck", "/check_age", "/ageverify", "/cdn-cgi/challenge", "/security_check", "/human_verification", "/over18", "/validations/"} {
		if strings.Contains(path, s) {
			return "要求访问验证"
		}
	}
	for _, s := range []string{"/rate_limit", "/too_many_requests", "/rate-limit", "/429/"} {
		if strings.Contains(path, s) {
			return "访问频率受限"
		}
	}
	return ""
}
func htmlGate(data []byte) string {
	if len(data) == 0 || data[0] == 0xff {
		return ""
	}
	h := strings.ToLower(string(data[:min(len(data), 32768)]))
	title := part(h, `<title\b[^>]*>(.*?)</title>`)
	for _, s := range []string{"just a moment", "verify you are human", "人機驗證", "人机验证", "安全验证", "安全驗證", "attention required!", "captcha", "robot check", "age verification", "年齢認証"} {
		if strings.Contains(title, s) {
			return "要求访问验证"
		}
	}
	if strings.Contains(h, "/cdn-cgi/challenge-platform/") && strings.Contains(h, "_cf_chl_opt") {
		return "要求访问验证"
	}
	if strings.Contains(h, `type="password"`) || strings.Contains(h, `type='password'`) {
		for _, s := range []string{"登入", "登录", "login", "sign in", "ログイン"} {
			if strings.Contains(title, s) {
				return "要求登录"
			}
		}
	}
	return ""
}
func connectError(e error) string {
	switch e {
	case syscall.Errno(12002):
		return "连接超时（12002）"
	case syscall.Errno(12007):
		return "域名解析失败（12007）"
	case syscall.Errno(12029):
		return "无法连接服务器（12029），请检查网络或系统代理"
	case syscall.Errno(12030):
		return "连接中断（12030）"
	case syscall.Errno(12175):
		return "HTTPS 证书验证失败（12175）"
	}
	return e.Error()
}
func (l *Library) logStep(host, msg string) {
	l.trace = append(l.trace, strings.Join([]string{l.workingID, host, msg}, "\t"))
}
func (l *Library) stopSite(host, msg string) error {
	l.blocked[host] = true
	l.reasons[host] = msg
	fmt.Println(host, msg, "本轮暂停该站，其他来源继续。")
	return fmt.Errorf("%s %s", host, msg)
}
func (l *Library) follow(raw string, limit int64) ([]byte, error) {
	start, err := url.Parse(raw)
	if err != nil || !allowedHop(start, start) {
		return nil, fmt.Errorf("无效的 HTTPS 请求")
	}
	if l.visited == nil {
		l.visited = map[string]time.Time{}
		l.cooling = map[string]time.Time{}
		l.deferred = map[string]map[string]bool{}
		l.reasons = map[string]string{}
		l.landed = map[string]string{}
	}
	delete(l.landed, raw)
	current := start
	seen := map[string]bool{}
	for step := 0; step <= 4; step++ {
		host := siteKey(current.Hostname())
		if l.blocked[host] {
			cause := l.reasons[host]
			if cause == "" {
				cause = "站点暂不可用"
			}
			return nil, fmt.Errorf("%s %s，本轮已暂停", host, cause)
		}
		if l.live.out != nil && !time.Now().Before(l.nextNotice) {
			l.live.show("联网查询", host)
			l.nextNotice = time.Now().Add(8 * time.Second)
		}
		if step == 0 && l.sessionDB && !l.offline && viewerURL(raw) {
			return l.sessionPage(raw, limit)
		}
		if until, ok := l.cooling[host]; ok {
			if time.Now().Before(until) {
				l.markDeferred(host)
				return nil, fmt.Errorf("%s 网络暂缓，未发出请求", host)
			}
			delete(l.cooling, host)
			l.logStep(host, "等待结束，恢复查询")
		}
		if seen[current.String()] {
			l.logStep(host, "跳转循环")
			return nil, fmt.Errorf("%s 跳转循环", host)
		}
		seen[current.String()] = true
		pause := 1100 * time.Millisecond
		if host == "javdb.com" || host == "javbus.com" || host == "javlibrary.com" || host == "r18.dev" || extraHost(host) {
			pause = 4 * time.Second
		}
		status, d, location, e := l.requestHop(current.String(), host, limit, pause)
		if e != nil {
			return nil, e
		}
		if isRedirect(status) {
			msg := fmt.Sprintf("HTTP %d", status)
			next, e := current.Parse(strings.TrimSpace(location))
			if strings.TrimSpace(location) == "" || e != nil {
				l.logStep(host, msg+" 无有效跳转地址")
				return nil, fmt.Errorf("%s %s 无有效跳转地址", host, msg)
			}
			next.Fragment = ""
			if !allowedHop(start, next) || len(next.String()) > 8192 {
				l.logStep(host, msg+" 非同站或非安全跳转，已停止")
				return nil, fmt.Errorf("%s %s 非同站或非安全跳转", host, msg)
			}
			if reason := gate(next.Path); reason != "" {
				l.logStep(host, msg+" "+reason)
				return nil, l.stopSite(host, msg+" "+reason)
			}
			kind := "站内页面"
			switch {
			case detailRE.MatchString(next.Path):
				kind = "详情页"
			case next.Path == "/" || next.Path == "":
				kind = "首页"
			case strings.Contains(next.Path, "/search"):
				kind = "搜索页"
			case strings.Contains(next.Path, "/404"):
				kind = "未找到页面"
			case strings.Contains(next.Path, "/error"):
				kind = "错误页"
			}
			l.logStep(host, msg+" → "+next.Hostname()+" "+kind)
			if kind == "首页" || kind == "未找到页面" || kind == "错误页" {
				return nil, fmt.Errorf("%s %s 转到%s，未取得资料", host, msg, kind)
			}
			current = next
			continue
		}
		if status != 200 {
			msg := fmt.Sprintf("HTTP %d", status)
			switch status {
			case 401:
				msg += " 需登录"
			case 403:
				msg += " 拒绝访问"
			case 404:
				msg += " 未找到"
			case 429:
				msg += " 访问频率受限"
			}
			l.logStep(host, msg)
			if status == 401 || status == 403 || status == 429 || status >= 500 {
				return nil, l.stopSite(host, msg)
			}
			return nil, fmt.Errorf("%s %s", host, msg)
		}
		if host == "javdb.com" || host == "javbus.com" || host == "javlibrary.com" || host == "r18.dev" || extraHost(host) {
			if reason := htmlGate(d); reason != "" {
				l.logStep(host, "HTTP 200 "+reason)
				return nil, l.stopSite(host, reason)
			}
			if host == "javdb.com" && detailRE.MatchString(strings.TrimSuffix(current.Path, "/")) {
				l.landed[raw] = "https://javdb.com" + strings.TrimSuffix(current.Path, "/")
			}
		}
		l.logStep(host, fmt.Sprintf("HTTP 200 · 跳转 %d 次", step))
		return d, nil
	}
	l.logStep(start.Hostname(), "跳转过多，已停止")
	return nil, fmt.Errorf("%s 跳转超过 4 次", start.Hostname())
}
func (l *Library) saveTrace(dir string) error {
	if len(l.trace) == 0 {
		return nil
	}
	return createOnly(filepath.Join(dir, "网络诊断.txt"), []byte("\ufeff番号\t站点\t结果（不记录查询参数、原名或影片路径）\r\n"+strings.Join(l.trace, "\r\n")+"\r\n"))
}
