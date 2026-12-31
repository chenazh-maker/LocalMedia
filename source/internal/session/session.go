// Package session holds only directory choices, never plans or approvals.
package session

import (
	"bufio"
	"errors"
	"fmt"
	"strings"
)

var Home = errors.New("返回主菜单")

type State struct {
	Last       string
	DedupRoots []string
}

func (s *State) Directory(r *bufio.Reader, label string) (string, error) {
	fmt.Println(label)
	if s.Last != "" {
		fmt.Println("上次目录", s.Last)
		fmt.Print("回车沿用，或输入新路径。0 返回主菜单\n> ")
	} else {
		fmt.Print("输入或拖入文件夹，空回车或 0 返回主菜单\n> ")
	}
	line, e := r.ReadString('\n')
	if e != nil {
		return "", e
	}
	path := strings.Trim(strings.TrimSpace(line), "\"")
	if path == "0" {
		return "", Home
	}
	if path == "" {
		path = s.Last
	}
	if path == "" {
		return "", Home
	}
	return path, nil
}
