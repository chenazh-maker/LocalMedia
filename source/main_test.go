package main

import (
	"bufio"
	"io"
	"localmedia/internal/session"
	"strings"
	"testing"
)

func TestDispatch(t *testing.T) {
	for _, tc := range []struct{ input, want string }{{"1\nfirst\n", "dedup:first"}, {"2\r\nsecond\r\n", "folder:second"}, {"\n", ""}, {"1\nA\n\n2\nB\n0\n", "dedup:Afolder:B"}, {"2\nA\nR\nB\n1\nC\n0\n", "folder:Afolder:Bdedup:C"}, {"1", ""}, {"2", ""}} {
		result := ""
		run := func(mode string) task {
			return func(r *bufio.Reader, _ *session.State) error {
				s, _ := r.ReadString('\n')
				result += mode + ":" + strings.TrimSpace(s)
				return nil
			}
		}
		dispatch(bufio.NewReader(strings.NewReader(tc.input)), io.Discard, run("dedup"), run("folder"))
		if result != tc.want {
			t.Errorf("%q got %q want %q", tc.input, result, tc.want)
		}
	}
}
