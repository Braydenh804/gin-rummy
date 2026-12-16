package server

import "testing"

func TestFormatWhenUsesCentral(t *testing.T) {
	winter := formatWhen("2026-01-15T18:30:00Z")
	if winter != "15 Jan 2026, 12:30 PM CST" {
		t.Fatalf("winter %q", winter)
	}
	summer := formatWhen("2026-07-15T17:30:00Z")
	if summer != "15 Jul 2026, 12:30 PM CDT" {
		t.Fatalf("summer %q", summer)
	}
	day := formatDay("2026-01-15T18:00:00Z")
	if day != "15 Jan 2026" {
		t.Fatalf("day %q", day)
	}
}
