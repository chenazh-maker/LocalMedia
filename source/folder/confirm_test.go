package folder

import (
	"bufio"
	"io"
	"strings"
	"testing"
)

func TestConfirmMove(t *testing.T) {
	for _, tc := range []struct {
		input             string
		want, interrupted bool
	}{
		{"1\n", true, false}, {"1\r\n", true, false}, {" 1 \n", true, false},
		{"2\n", false, false}, {"\n1\n", true, false}, {"\n\n2\n", false, false},
		{"3\n1\n", true, false}, {"MOVE 2\n2\n", false, false},
		{"1", false, true}, {"", false, true}, {"\n", false, true},
	} {
		got, err := confirmMove(bufio.NewReader(strings.NewReader(tc.input)), io.Discard)
		if got != tc.want || (err != nil) != tc.interrupted {
			t.Errorf("%q got %v err %v want %v interrupted=%v", tc.input, got, err, tc.want, tc.interrupted)
		}
	}
}
