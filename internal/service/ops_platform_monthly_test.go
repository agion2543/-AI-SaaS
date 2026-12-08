package service

import "testing"

func TestHealthScoreOwnHistoryOnly(t *testing.T) {
	score, label := healthScore(12000, 10000, 10, 0, 0, 1, true)
	if score < 80 || label != "健康" {
		t.Fatalf("expected healthy, got %d %s", score, label)
	}
	score, _ = healthScore(0, 10000, 10, 10, 5, 0, false)
	if score >= 60 {
		t.Fatalf("expected low score, got %d", score)
	}
}

func TestStoreActionsPrioritized(t *testing.T) {
	actions := storeActions(StoreOpsRow{PendingConfirmOrders: 2, DormantCustomers: 3, MonthOrders: 0, ActivePromotions: 0})
	if len(actions) != 3 || actions[0].Priority != "P0" {
		t.Fatalf("unexpected actions %+v", actions)
	}
}

func TestMonthRangeRejectsBadFormat(t *testing.T) {
	if _, _, err := monthRange("2026/12"); err == nil {
		t.Fatal("expected error")
	}
}
