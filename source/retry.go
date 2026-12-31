package main

import (
	"fmt"
	"io"
	"net/url"
	"strings"
	"syscall"
	"time"
)

func makerSite(id string) string {
	u, e := url.Parse(makerURL(id))
	if e != nil {
		return ""
	}
	return siteKey(u.Hostname())
}
func catalogHost(source string) string {
	if h := extraHosts[source]; h != "" {
		return h
	}
	switch source {
	case "R18.dev":
		return "r18.dev"
	case "JavLibrary":
		return "javlibrary.com"
	case "JavDB":
		return "javdb.com"
	case "JavBus":
		return "javbus.com"
	}
	return ""
}
func transient(e error) bool {
	switch e {
	case syscall.Errno(12002), syscall.Errno(12007), syscall.Errno(12029), syscall.Errno(12030), io.ErrUnexpectedEOF:
		return true
	}
	return false
}
func (l *Library) markDeferred(host string) {
	if !l.inMetadata || l.retryOnly != nil || l.workingID == "" || l.mode == "13" {
		return
	}
	if l.deferred[l.workingID] == nil {
		l.deferred[l.workingID] = map[string]bool{}
	}
	l.deferred[l.workingID][host] = true
}

// Retry only transport failures, never HTTP responses or access challenges.
func (l *Library) requestHop(raw, host string, limit int64, pause time.Duration) (int, []byte, string, error) {
	for attempt := 0; ; attempt++ {
		if wait := time.Until(l.visited[host].Add(pause)); wait > 0 {
			time.Sleep(wait)
		}
		l.requests++
		l.visited[host] = time.Now()
		location := ""
		status, data, e := getHTTPS(raw, limit, &location)
		if e == nil {
			if attempt > 0 {
				l.logStep(host, "重试收到 HTTP 响应")
			}
			return status, data, location, nil
		}
		msg := connectError(e)
		l.logStep(host, msg)
		if !transient(e) {
			if _, ok := e.(syscall.Errno); ok {
				return 0, nil, "", l.stopSite(host, msg)
			}
			return 0, nil, "", fmt.Errorf("%s %s", host, msg)
		}
		if attempt == 0 && l.retryOnly == nil && host != "api.mymemory.translated.net" {
			l.logStep(host, "网络故障，4 秒后重试一次")
			fmt.Println(host, "网络暂时异常，4 秒后重试。")
			time.Sleep(4 * time.Second)
			continue
		}
		l.cooling[host] = time.Now().Add(30 * time.Second)
		l.markDeferred(host)
		l.logStep(host, "暂停 30 秒，其他来源继续")
		return 0, nil, "", fmt.Errorf("%s %s，暂缓 30 秒", host, msg)
	}
}
func (l *Library) fillText(x *Item) error {
	m, e := l.itemMetadata(x)
	if e != nil {
		if m.ID == x.ID && partialScore(m) > partialScore(x.Info) {
			x.Info = m
		}
		return e
	}
	m = l.augmentLanguage(m)
	m.Plot = l.localizedPlot(m)
	x.Info = m
	x.note("文字来源 " + sourceName(m))
	if missing := incomplete(m); missing != "" {
		x.note("部分资料，缺" + missing)
	}
	if x.ZH == "" {
		x.ZH, x.TitleSource = l.chinese(m)
	} else {
		x.TitleSource = map[string]string{"zh": "本地中文片名表", "en": "本地英文片名表", "original": "本机片名表"}[metaLanguage()]
		l.live.show(localTitleLabel(), x.ZH, x.TitleSource)
	}
	x.NFOData, e = nfoBytes(m, x.ZH)
	return e
}
func (l *Library) retryText(items []*Item) {
	if len(l.deferred) == 0 || l.offline {
		return
	}
	var todo []*Item
	var ready time.Time
	for _, x := range items {
		if x.Blocked || x.Old.NFO != "" || len(x.NFOData) > 0 || x.Info.Original != "" {
			continue
		}
		pending := false
		for host := range l.deferred[x.ID] {
			if l.blocked[host] {
				continue
			}
			pending = true
			if until := l.cooling[host]; until.After(ready) {
				ready = until
			}
		}
		if pending {
			todo = append(todo, x)
		}
	}
	if len(todo) == 0 {
		return
	}
	if wait := time.Until(ready); wait > 0 {
		fmt.Printf("有 %d 部因网络中断未取得文字，约 %d 秒后补查一次。\n", len(todo), int(wait.Seconds())+1)
		time.Sleep(wait)
	}
	defer func() { l.retryOnly = nil }()
	found := 0
	for i, x := range todo {
		l.live = progressAt(i+1, len(todo), x.displayID())
		l.live.show("补查资料")
		allowed := map[string]bool{}
		for host := range l.deferred[x.ID] {
			if !l.blocked[host] && !time.Now().Before(l.cooling[host]) {
				allowed[host] = true
			}
		}
		if len(allowed) == 0 {
			x.note("补查时来源仍暂停")
			l.live.show("补查跳过", "来源仍暂停")
			continue
		}
		l.retryOnly = allowed
		l.workingID = x.ID
		l.pages = nil
		l.logStep("补查", "只尝试本片曾因网络异常中断的来源")
		if err := l.fillText(x); err != nil {
			x.note("补查未取得文字")
			l.live.show("补查失败", summaryReason(err.Error()))
			l.logStep("补查", "未取得资料")
			continue
		}
		found++
		x.Note = strings.Replace(x.Note, "文字待补 ", "首次查询失败 ", 1)
		x.note("补查成功，已有候选 NFO")
		l.textPreview(x, nil)
		l.logStep("补查", "成功 "+sourceName(x.Info))
	}
	fmt.Printf("网络补查完成，新增 %d 份待确认 NFO。\n", found)
}

// Keep partial fields for the diagnostic report only.
func partialScore(m Metadata) int {
	score := 0
	if len(m.Actors) > 0 {
		score += 4
	}
	if releaseDate(m.Date) != "" {
		score += 2
	}
	if validName(m.Studio) {
		score++
	}
	return score
}
