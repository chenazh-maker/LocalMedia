package main

import (
	"bufio"
	"fmt"
	"localmedia/internal/session"
	"path/filepath"
)

// Keep the existing operation IDs for old reports, plans and cache formats.
func runSection(r *bufio.Reader, mode string, state *session.State) error {
	sub := func(label, keys string, actions map[string]string) error {
		k, e := choice(r, label+"\n0  返回主菜单\n> ", keys+"0")
		if e != nil {
			return e
		}
		if k == "0" {
			return session.Home
		}
		return runMedia(r, actions[k], state)
	}
	switch mode {
	case "3":
		return sub("获取影片资料与封面 · 仅补缺失文件\n1  资料和封面（可翻译）\n2  只补 NFO（可翻译）\n3  只补封面（选定来源后自动写入）", "123", map[string]string{"1": "3", "2": "12", "3": "4"})
	case "4":
		return runMedia(r, "5", state)
	case "5":
		return runMedia(r, "13", state)
	case "6":
		return sub("中文片名管理与翻译\n1  手动选片改名（没有 NFO 时只存本机）\n2  批量录入本机中文片名表\n3  更新已有 NFO 片名（导出、导入、本机表、机翻或手填）", "123", map[string]string{"1": "11", "2": "9", "3": "10"})
	case "7":
		_, base, e := menuRoot()
		if e != nil {
			return e
		}
		logs := filepath.Join(base, "记录")
		fmt.Println("处理记录", logs)
		openPreview(logs)
		fmt.Println("资料补缺用主菜单 4，字幕重试用 9 → 6。")
		return nil
	case "8":
		_, base, e := menuRoot()
		if e != nil {
			return e
		}
		fmt.Println("JavDB 独立浏览器", loginStatus(base))
		return sub("系统设置与缓存管理\n1  联网或仅离线\n2  查看缓存和本机资料\n3  JavDB 本机登录与授权\n4  停用并清除工具内的 JavDB 登录数据\n5  翻译来源（当前 "+translationName(base)+"）", "12345", map[string]string{"1": "8", "2": "6", "3": "login", "4": "logout", "5": "engine"})
	}
	return session.Home
}
