package main

import (
	"localmedia/dedup"
	"testing"
)

func TestNameAndSubtitleUseSameRules(t *testing.T) {
	for _, tag := range []string{"jasna", "Jasna0.12.1", "JASNA0.12.1-LTX", "Jasna v2.13.2", "0.12.1-LTX"} {
		name := "【ABC-456】【" + tag + "】【8.18G】【有水印】"
		id := dedup.InputID(name + ".mp4")
		if id != "ABC-456" || !subMatcher(id)(name+".zh-CN.srt") || subSegment(name+".zh-CN.srt", 2) != 0 {
			t.Error(name, id)
		}
		if subSegment(name+".part2.zh-CN.srt", 2) != 2 {
			t.Error("part number", name)
		}
		if subMatcher(id)(name + "_DEF-789.srt") {
			t.Error("competing codes", name)
		}
	}
}
