//go:build windows && embed_web

package main

import (
	"strings"
	"testing"
	"unsafe"
)

func TestWindowsTrayStructSizes(t *testing.T) {
	if unsafe.Sizeof(uintptr(0)) != 8 {
		t.Skip("64-bit Windows struct size check")
	}
	if got := unsafe.Sizeof(winMsg{}); got != 48 {
		t.Fatalf("sizeof(winMsg) = %d, want 48", got)
	}
	if got := unsafe.Sizeof(wndClassExW{}); got != 80 {
		t.Fatalf("sizeof(wndClassExW) = %d, want 80", got)
	}
	if got := unsafe.Sizeof(notifyIconDataW{}); got != 976 {
		t.Fatalf("sizeof(notifyIconDataW) = %d, want 976", got)
	}
}

func TestTrayStringsLocalization(t *testing.T) {
	cases := []struct {
		lang       string
		wantSubstr string
	}{
		{"zh", "停止所有交易员"},
		{"en", "manage any open exchange positions manually"},
		{"ja", "保有ポジションはご自身で管理"},
		{"ko", "기존 보유 포지션을 직접 관리"},
	}

	for _, tc := range cases {
		t.Run(tc.lang, func(t *testing.T) {
			s := localizedTrayStrings(tc.lang, "http://127.0.0.1:3000")
			warn := s.exitWarnBodyFn(2, formatRunningTradersSummary([]string{"Alpha", "Beta"}))
			if !strings.Contains(warn, "Alpha, Beta") {
				t.Fatalf("warning missing trader names: %q", warn)
			}
			if !strings.Contains(warn, tc.wantSubstr) {
				t.Fatalf("warning missing %q: %q", tc.wantSubstr, warn)
			}
		})
	}
}

func TestFormatRunningTradersSummary(t *testing.T) {
	got := formatRunningTradersSummary([]string{"A", "B", "C", "D", "E", "F", "G"})
	if got != "A, B, C, D, E ... (+2)" {
		t.Fatalf("unexpected summary: %q", got)
	}
}
