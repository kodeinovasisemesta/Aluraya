package care

import (
	"testing"
	"time"
)

func TestFluidVolumeAndShifts(t *testing.T) {
	for v, want := range map[string]int64{"250": 2500, "12.5": 125, "0.1": 1, "10000": 100000, "10": 100} {
		if got, ok := tenths(v); !ok || got != want {
			t.Errorf("tenths(%q)=%d,%v want %d", v, got, ok, want)
		}
	}
	for _, v := range []string{"0", "0.0", "10000.1", "1.25", "-5", "abc", "", "1e3"} {
		if _, ok := tenths(v); ok {
			t.Errorf("tenths(%q) accepted", v)
		}
	}
	wib := func(h, m int) time.Time { return time.Date(2026, 12, 21, h, m, 0, 0, fluidZone) }
	for at, want := range map[time.Time]string{wib(7, 0): "pagi", wib(13, 59): "pagi", wib(14, 0): "sore", wib(20, 59): "sore", wib(21, 0): "malam", wib(6, 59): "malam"} {
		if got := fluidShiftOf(at); got != want {
			t.Errorf("shift at %s = %s, want %s", at.Format("15:04"), got, want)
		}
	}
	if got := fluidDayStart(wib(6, 30)); !got.Equal(time.Date(2026, 12, 20, 7, 0, 0, 0, fluidZone)) {
		t.Fatalf("06:30 belongs to the previous fluid day: %s", got)
	}
	if got := fluidDayStart(wib(7, 0)); !got.Equal(wib(7, 0)) {
		t.Fatalf("07:00 starts a fluid day: %s", got)
	}
}

func TestSummarizeFluids(t *testing.T) {
	day := time.Date(2026, 12, 21, 7, 0, 0, 0, fluidZone)
	at := func(h int) time.Time { return day.Add(time.Duration(h) * time.Hour) }
	entries := []FluidEntry{
		{Direction: "intake", VolumeML: "500.0", OccurredAt: at(1), Status: "recorded"},   // 08:00 pagi
		{Direction: "output", VolumeML: "200.5", OccurredAt: at(2), Status: "recorded"},   // 09:00 pagi
		{Direction: "intake", VolumeML: "1000.0", OccurredAt: at(3), Status: "cancelled"}, // ignored
		{Direction: "output", VolumeML: "300", OccurredAt: at(8), Status: "recorded"},     // 15:00 sore
		{Direction: "intake", VolumeML: "100", OccurredAt: at(20), Status: "recorded"},    // 03:00 malam
		{Direction: "intake", VolumeML: "999", OccurredAt: at(24), Status: "recorded"},    // next day
	}
	s := summarizeFluids(entries, day)
	if s.Day.Intake != "600" || s.Day.Output != "500.5" || s.Day.Balance != "99.5" || s.Day.Entries != 4 {
		t.Fatalf("day totals %+v", s.Day)
	}
	if p := s.Shifts["pagi"]; p.Intake != "500" || p.Output != "200.5" || p.Balance != "299.5" {
		t.Fatalf("pagi %+v", p)
	}
	if v := s.Shifts["sore"]; v.Balance != "-300" {
		t.Fatalf("sore %+v", v)
	}
	if m := s.Shifts["malam"]; m.Intake != "100" || m.Entries != 1 {
		t.Fatalf("malam %+v", m)
	}
}
