// Package locales translates application labels, never user-supplied media fields.
package locales

import (
	_ "embed"
	"encoding/json"
)

//go:embed en-US.json
var messages []byte
var dict map[string]string
var English = func() bool { return false }

func init() {
	if err := json.Unmarshal(messages, &dict); err != nil {
		panic(err)
	}
}
func Text(v string) string {
	if English() {
		if t := dict[v]; t != "" {
			return t
		}
	}
	return v
}
func Pick(zh, en string) string {
	if English() {
		return en
	}
	return zh
}
func Cell(header []string, row, col int, value string) string {
	if row == 0 {
		return Text(value)
	}
	if col < len(header) {
		switch header[col] {
		case "NFO", "状态", "分段", "封面", "字幕", "外挂字幕", "说明", "依据", "操作", "结果", "封面计划", "NFO 结果", "封面结果", "处理备注", "处理说明", "待处理原因", "待核对原因", "排序依据", "问题", "编号来源", "来源", "资料来源", "规则依据", "判定（仅按时间）", "风险判定", "原件检查", "选择", "原有字幕", "封面处理方式", "候选封面处理", "字幕时间对比", "翻译结果来源", "自动选择依据", "缺失项或原因", "备份状态或子目录":
			return Text(value)
		}
	}
	return value
}
