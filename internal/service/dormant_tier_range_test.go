package service

import (
	"testing"
	"time"
)

// The SQL dormant-tier windows must agree with the Go derivation
// (dormantTierForPaidAt) at every Beijing-calendar-day boundary.
func TestDormantTierPaidAtRangeMatchesGoDerivation(t *testing.T) {
	now := time.Date(2026, time.December, 6, 15, 30, 0, 0, beijingTimeZone)
	today := time.Date(2026, time.December, 6, 0, 0, 0, 0, beijingTimeZone)
	for days := -1; days <= 120; days++ {
		for _, hour := range []int{0, 12, 23} {
			paid := today.AddDate(0, 0, -days).Add(time.Duration(hour) * time.Hour)
			want := dormantTierForPaidAt(&paid, now)
			for _, tier := range []string{"light", "medium", "deep", "active"} {
				from, before, ok := dormantTierPaidAtRange(tier, now)
				if !ok {
					t.Fatalf("tier %s not ok", tier)
				}
				inRange := (from == nil || !paid.Before(*from)) && (before == nil || paid.Before(*before))
				matches := (tier == "active" && want == "") || tier == want
				if inRange != matches {
					t.Fatalf("days=%d hour=%d tier=%s inRange=%v, Go tier=%q", days, hour, tier, inRange, want)
				}
			}
		}
	}
	if _, _, ok := dormantTierPaidAtRange("bogus", now); ok {
		t.Fatal("bogus tier reported ok")
	}
}
