package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strings"

	"localmedia/dedup"
	"localmedia/folder"
	"localmedia/internal/session"
)

const desktopVersion = "0.1.5"
const desktopBrand = "本地影音 LocalMedia " + desktopVersion

func home(w io.Writer, state *session.State) {
	fmt.Fprintln(w, "\n========== "+desktopBrand+"  |  Windows x64 ==========")
	fmt.Fprintln(w, "1  影片查重                  2  影片分文件夹")
	fmt.Fprintln(w, "3  获取影片资料与封面        4  检查并补全缺失资料")
	fmt.Fprintln(w, "5  覆盖更新已有资料与封面    6  中文片名管理与翻译")
	fmt.Fprintln(w, "7  查看处理记录              8  系统设置与缓存管理")
	fmt.Fprintln(w, "9  中文字幕管理与下载        0  退出本地影音")
	if state.Last != "" {
		fmt.Fprintln(w, "\n上次目录", state.Last)
	}
}

type task func(*bufio.Reader, *session.State) error

func dispatch(r *bufio.Reader, w io.Writer, runDedup, runFolder task) {
	var state session.State
	mode := ""
	for {
		if mode == "" {
			home(w, &state)
			fmt.Fprint(w, "请选择功能\n> ")
			line, e := r.ReadString('\n')
			if e != nil {
				return
			}
			mode = strings.TrimSpace(line)
		}
		var err error
		switch mode {
		case "0":
			fmt.Fprintln(w, "已退出本地影音。")
			return
		case "1":
			err = runDedup(r, &state)
		case "2":
			err = runFolder(r, &state)
		case "9":
			err = runSubtitles(r, &state)
		case "3", "4", "5", "6", "7", "8":
			err = runSection(r, mode, &state)
		default:
			if mode != "" {
				fmt.Fprintln(w, "请输入菜单编号 1–9，或输入 0 退出。")
			}
			mode = ""
			continue
		}
		if err == session.Home {
			mode = ""
			continue
		}
		if err == io.EOF {
			return
		}
		if err != nil {
			fmt.Fprintln(w, "处理停止：", err)
		}
		fmt.Fprint(w, "\n回车 = 返回主菜单    R = 重开当前功能    0 = 退出本地影音\n也可直接输入下一个功能编号（1–9）\n> ")
		next, e := r.ReadString('\n')
		if e != nil {
			return
		}
		next = strings.TrimSpace(next)
		if !strings.EqualFold(next, "R") {
			mode = next
		}
	}
}

var guiOnly string

func main() {
	if len(os.Args) == 2 && os.Args[1] == "--desktop" {
		guiWorker()
		return
	}
	if guiOnly == "1" {
		return
	}
	dedup.SetupConsole()
	defer stopBrowser()
	dispatch(bufio.NewReader(os.Stdin), os.Stdout, dedup.Run, folder.Run)
}
