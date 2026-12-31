package main

import (
	"bufio"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"
)

const engineFile = "翻译来源.txt"
const googleHost = "translate.google.com"

func translationMode(base string) string {
	b, err := readSmall(filepath.Join(base, engineFile), 64)
	if err == nil {
		switch strings.TrimSpace(string(b)) {
		case "2":
			return "2"
		case "3":
			return "3"
		}
	}
	return "1"
}
func translationName(base string) string {
	return map[string]string{"1": "谷歌翻译网页版", "2": "MyMemory", "3": "谷歌网页版（失败时转发至 MyMemory）"}[translationMode(base)]
}
func translationSettings(r *bufio.Reader, base string) error {
	fmt.Println("当前翻译来源：", translationName(base))
	opt, err := choice(r, "1 = 仅谷歌翻译网页版（默认，无需密钥，使用 WebView2）\n2 = 仅 MyMemory\n3 = 优先谷歌，失败时允许向 MyMemory 发送相同原名\n0 = 不更改\n仅影响选择联网机翻的任务。不同来源各自缓存，不自动重写已有中文名。\n> ", "1230")
	if err != nil || opt == "0" {
		return err
	}
	if err = saveCache(filepath.Join(base, engineFile), []byte(opt)); err == nil {
		fmt.Println("已保存：", translationName(base))
	}
	return err
}
func (l *Library) closeGoogle() {
	v := l.google
	l.google = nil
	v.stop()
}
func (l *Library) googlePage(original string) (string, error) {
	if l.google == nil {
		if e := startWindow(filepath.Dir(l.dir), "GoogleWindow.exe", "谷歌翻译浏览器", &l.google); e != nil {
			return "", e
		}
	}
	v := l.google
	text := base64.StdEncoding.EncodeToString([]byte(original))
	if _, err := fmt.Fprintln(v.writer, text); err != nil {
		return "", fmt.Errorf("翻译组件退出")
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
	case s := <-ch:
		switch s {
		case "limited":
			return "", fmt.Errorf("网页限流或要求验证")
		case "redirect":
			return "", fmt.Errorf("网页跳转到其他页面，未继续")
		case "network":
			return "", fmt.Errorf("无法连接翻译网页")
		case "timeout":
			return "", fmt.Errorf("网页超时或未识别到译文")
		case "unavailable", "":
			return "", fmt.Errorf("请检查 Edge WebView2 Runtime 和组件目录")
		}
		var value string
		if json.Unmarshal([]byte(s), &value) != nil {
			return "", fmt.Errorf("网页返回格式异常")
		}
		return strings.Join(strings.Fields(value), " "), nil
	case <-time.After(38 * time.Second):
		return "", fmt.Errorf("浏览器响应超时")
	}
}

func cachedTranslation(file, key, original string) string {
	var tc translatedTitle
	if d, e := readSmall(file, 16384); e == nil && json.Unmarshal(d, &tc) == nil && tc.OriginalHash == key && goodTranslation(tc.Chinese, original) {
		return tc.Chinese
	}
	return ""
}
func (l *Library) translateOriginal(m Metadata) (string, string) {
	if metaLanguage() == "original" {
		return "", "保留原名"
	}
	original := strings.TrimSpace(m.Original)
	if original == "" || !utf8.ValidString(original) || len(original) > 3000 {
		return "", "原题异常，保留原名"
	}
	mode := l.engine
	if mode == "" {
		mode = translationMode(filepath.Dir(l.dir))
		l.engine = mode
	}
	online := !l.offline && l.translate
	gFile := filepath.Join(l.dir, metaLanguage()+"-google-"+m.ID+".json")
	gKey := digest([]byte("google|ja|" + targetCode() + "\n" + original))
	if mode != "2" {
		if val := cachedTranslation(gFile, gKey, original); val != "" {
			l.hits++
			return val, "本地译文缓存 · 谷歌网页版"
		}
	}
	if mode == "2" || !online {
		val, src := l.memoryChinese(m)
		if val == "" && mode == "2" && !online {
			if val = cachedTranslation(gFile, gKey, original); val != "" {
				l.hits++
				return val, "本地译文缓存 · 谷歌网页版"
			}
		}
		return val, src
	}
	reason := l.googlePause
	if reason == "" {
		reason = "谷歌翻译本轮已暂停"
	}
	if !l.blocked[googleHost] {
		l.requests++
		value, err := l.googlePage(original)
		if err != nil {
			l.closeGoogle()
			reason = "谷歌翻译 · " + err.Error() + "，本轮暂停该来源"
			l.blocked[googleHost] = true
			l.googlePause = reason
		} else if goodTranslation(value, original) {
			d, _ := json.MarshalIndent(translatedTitle{gKey, value}, "", "  ")
			reason = "自动翻译 · 谷歌网页版"
			if saveCache(gFile, d) != nil {
				reason += " · 缓存未保存"
			}
			l.logStep(googleHost, reason)
			return value, reason
		} else {
			reason = "谷歌译文未通过目标语言检查"
		}
		l.logStep(googleHost, reason)
	}
	if mode == "3" {
		value, src := l.memoryChinese(m)
		if value == "" {
			src = "MyMemory · " + src
		}
		return value, reason + " · " + src
	}
	return "", reason
}
