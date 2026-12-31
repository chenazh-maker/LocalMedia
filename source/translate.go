package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"html"
	"localmedia/dedup"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"
)

type translatedTitle struct{ OriginalHash, Chinese string }

func goodChinese(t, original string) bool {
	if t == "" || t == original || len(t) > 1500 || !utf8.ValidString(t) || strings.ContainsAny(t, "<>\ufffd") || strings.Contains(strings.ToUpper(t), "MYMEMORY") {
		return false
	}
	found := false
	for _, c := range t {
		if unicode.IsControl(c) || unicode.In(c, unicode.Hiragana, unicode.Katakana) {
			return false
		}
		if unicode.Is(unicode.Han, c) {
			found = true
		}
	}
	return found
}

// Split at punctuation first, always on UTF-8 boundaries. The API accepts 500 bytes.
func chunks(t string) []string {
	var parts []string
	for len(t) > 500 {
		cut, last := 0, 0
		for i, c := range t {
			end := i + utf8.RuneLen(c)
			if end > 500 {
				break
			}
			cut = end
			if strings.ContainsRune("。！？、…；，　 ", c) {
				last = end
			}
		}
		if last > 100 {
			cut = last
		}
		parts = append(parts, t[:cut])
		t = t[cut:]
	}
	if t != "" {
		parts = append(parts, t)
	}
	return parts
}
func (l *Library) memoryChinese(m Metadata) (string, string) {
	original := strings.TrimSpace(m.Original)
	key := digest([]byte("ja|" + targetCode() + "\n" + original))
	file := filepath.Join(l.dir, metaLanguage()+"-"+m.ID+".json")
	var tc translatedTitle
	if d, e := readSmall(file, 16384); e == nil && json.Unmarshal(d, &tc) == nil && tc.OriginalHash == key && goodTranslation(tc.Chinese, original) {
		l.hits++
		return tc.Chinese, "本地译文缓存 · MyMemory"
	}
	if l.offline || !l.translate {
		return "", "无本地译名，使用日文原名"
	}
	if original == "" || !utf8.ValidString(original) || len(original) > 3000 {
		return "", "原题异常，使用原名"
	}
	const host = "api.mymemory.translated.net"
	var out strings.Builder
	for _, s := range chunks(original) {
		if strings.TrimSpace(s) == "" {
			continue
		}
		q := url.Values{"q": {s}, "langpair": {"ja|" + targetCode()}, "mt": {"1"}}
		d, e := l.fetch("https://"+host+"/get?"+q.Encode(), 1<<20)
		if e != nil {
			return "", "翻译未完成，使用原名 · " + e.Error()
		}
		var response struct {
			ResponseStatus json.RawMessage
			ResponseData   struct{ TranslatedText string }
			QuotaFinished  bool
		}
		if json.Unmarshal(d, &response) != nil {
			return "", "翻译响应异常，保留原名"
		}
		status := strings.Trim(string(response.ResponseStatus), "\"")
		if response.QuotaFinished || status == "429" {
			l.blocked[host] = true
			if l.reasons != nil {
				l.reasons[host] = "HTTP 429 翻译额度已用完"
			}
			return "", "翻译额度已用完，保留原名"
		}
		if status != "200" || strings.TrimSpace(response.ResponseData.TranslatedText) == "" {
			return "", "翻译无结果，保留原名"
		}
		text := html.UnescapeString(response.ResponseData.TranslatedText)
		if strings.Contains(strings.ToUpper(text), "MYMEMORY") {
			l.blocked[host] = true
			if l.reasons != nil {
				l.reasons[host] = "翻译服务暂不可用"
			}
			return "", "翻译服务暂不可用，保留原名"
		}
		if metaLanguage() == "en" && out.Len() > 0 {
			out.WriteByte(' ')
		}
		out.WriteString(text)
	}
	zh := strings.Join(strings.Fields(out.String()), " ")
	if !goodTranslation(zh, original) {
		return "", "未能确认目标语言译文，保留原名"
	}
	data, _ := json.MarshalIndent(translatedTitle{key, zh}, "", "  ")
	if saveCache(file, data) != nil {
		return zh, "自动翻译 · MyMemory · 缓存未保存"
	}
	return zh, "自动翻译 · MyMemory"
}

// Explicit user edits override the machine cache and are reused by future scans.
func setTitle(base, id, title string) error {
	if !supported.MatchString(id) || title == "" || !utf8.ValidString(title) || len(title) > 1500 || strings.IndexFunc(title, unicode.IsControl) >= 0 {
		return fmt.Errorf("编号或片名格式无效")
	}
	if _, e := titleMap(base); e != nil {
		return e
	}
	p := filepath.Join(base, titleFile())
	d, e := readSmall(p, 4<<20)
	if e != nil && !os.IsNotExist(e) {
		return e
	}
	lines := strings.Split(strings.ReplaceAll(strings.TrimPrefix(string(d), "\ufeff"), "\r\n", "\n"), "\n")
	changed := false
	for i, line := range lines {
		k, _, ok := strings.Cut(line, "=")
		if ok && dedup.InputID(k) == id {
			lines[i] = id + "=" + title
			changed = true
		}
	}
	if !changed {
		lines = append(lines, id+"="+title)
	}
	result := []byte(strings.Trim(strings.Join(lines, "\r\n"), "\r\n") + "\r\n")
	if len(result) > 4<<20 {
		return fmt.Errorf("本机片名文件过大")
	}
	return saveCache(p, result)
}
func enterTitles(r *bufio.Reader, base string, items []*Item) (bool, error) {
	updated := false
	fmt.Println("输入 番号=中文片名，例如 ABC-123=春日来信。每行回车保存，空行结束。只改本机片名表和待写入资料。")
	for {
		s, e := r.ReadString('\n')
		if e != nil {
			return updated, e
		}
		s = strings.TrimSpace(s)
		if s == "" {
			return updated, nil
		}
		k, v, ok := strings.Cut(strings.Replace(s, "＝", "=", 1), "=")
		id := dedup.InputID(k)
		title := strings.TrimSpace(v)
		if !ok || !supported.MatchString(id) || title == "" {
			fmt.Println("请按 番号=中文片名 输入。")
			continue
		}
		var targets []*Item
		if items != nil {
			for _, x := range items {
				if x.ID == id && !x.Blocked && len(x.NFOData) > 0 {
					targets = append(targets, x)
				}
			}
			if len(targets) == 0 {
				fmt.Println("该番号没有待新增的 NFO。")
				continue
			}
		}
		if e = setTitle(base, id, title); e != nil {
			return updated, e
		}
		for _, x := range targets {
			data, e := nfoBytes(x.Info, title)
			if e != nil {
				return updated, e
			}
			x.ZH = title
			x.NFOData = data
			x.TitleSource = "手填中文名"
		}
		updated = true
		fmt.Println(id, " 已保存本机片名  |  "+consoleText(title)+"  |  手动录入")
	}
}
