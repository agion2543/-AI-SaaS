package service

import (
	"testing"
	"time"

	"go-web-gin-health/internal/model"
)

func TestAuditServiceListUsesIDAsStableTieBreakerAcrossPages(t *testing.T) {
	db := newOrderBoundaryTestDB(t)
	if err := db.AutoMigrate(&model.AuditLog{}); err != nil {
		t.Fatalf("migrate synthetic audit table: %v", err)
	}

	createdAt := time.Date(2026, time.November, 22, 10, 0, 0, 0, time.UTC)
	created := make([]model.AuditLog, 0, 5)
	for i := 0; i < cap(created); i++ {
		log := model.AuditLog{
			BaseModel: model.BaseModel{CreatedAt: createdAt, UpdatedAt: createdAt},
			Action:    "synthetic_audit_page_test",
			ActorName: "synthetic actor",
		}
		if err := db.Create(&log).Error; err != nil {
			t.Fatalf("create synthetic audit event %d: %v", i+1, err)
		}
		created = append(created, log)
	}

	wantIDs := make([]uint, len(created))
	for i := range created {
		wantIDs[i] = created[len(created)-1-i].ID
	}

	const pageSize = 2
	pageCount := (len(created) + pageSize - 1) / pageSize
	service := NewAuditService(db)
	gotIDs := make([]uint, 0, len(created))
	for page := 1; page <= pageCount; page++ {
		logs, total, err := service.List(AuditListFilter{}, page, pageSize)
		if err != nil {
			t.Fatalf("list synthetic audit page %d: %v", page, err)
		}
		if total != int64(len(created)) {
			t.Fatalf("page %d total = %d, want %d", page, total, len(created))
		}
		for _, log := range logs {
			gotIDs = append(gotIDs, log.ID)
		}
	}

	if len(gotIDs) != len(wantIDs) {
		t.Fatalf("listed %d audit events, want %d; IDs=%v", len(gotIDs), len(wantIDs), gotIDs)
	}
	for i, wantID := range wantIDs {
		if gotIDs[i] != wantID {
			t.Fatalf("audit ID order at position %d = %d, want %d; got IDs=%v", i, gotIDs[i], wantID, gotIDs)
		}
	}
}

func TestAuditServiceListTimeRangeFilter(t *testing.T) {
	db := newOrderBoundaryTestDB(t)
	if err := db.AutoMigrate(&model.AuditLog{}); err != nil {
		t.Fatalf("migrate synthetic audit table: %v", err)
	}
	base := time.Date(2026, time.December, 1, 12, 0, 0, 0, time.UTC)
	for i := 0; i < 5; i++ {
		at := base.AddDate(0, 0, i)
		log := model.AuditLog{
			BaseModel: model.BaseModel{CreatedAt: at, UpdatedAt: at},
			Action:    "synthetic_audit_range_test",
		}
		if err := db.Create(&log).Error; err != nil {
			t.Fatalf("create synthetic audit event %d: %v", i+1, err)
		}
	}
	service := NewAuditService(db)
	start := base.AddDate(0, 0, 1)
	endBefore := base.AddDate(0, 0, 4)
	logs, total, err := service.List(AuditListFilter{StartAt: &start, EndBefore: &endBefore}, 1, 100)
	if err != nil {
		t.Fatalf("list audit range: %v", err)
	}
	if total != 3 || len(logs) != 3 {
		t.Fatalf("range total=%d len=%d, want 3/3 ([start, end) inclusive-exclusive)", total, len(logs))
	}
	if !logs[0].CreatedAt.Equal(base.AddDate(0, 0, 3)) || !logs[2].CreatedAt.Equal(start) {
		t.Fatalf("range order/bounds wrong: first=%v last=%v", logs[0].CreatedAt, logs[2].CreatedAt)
	}
	// Open-ended sides.
	if _, total, err := service.List(AuditListFilter{StartAt: &endBefore}, 1, 100); err != nil || total != 1 {
		t.Fatalf("start-only total=%d err=%v, want 1", total, err)
	}
	if _, total, err := service.List(AuditListFilter{EndBefore: &start}, 1, 100); err != nil || total != 1 {
		t.Fatalf("end-only total=%d err=%v, want 1", total, err)
	}
}
