package service

import (
	"testing"
	"time"

	"go-web-gin-health/internal/model"
)

func TestMatrixWarningsManualDataOnly(t *testing.T) {
	now := time.Now().In(beijingTimeZone)
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, beijingTimeZone)
	stores := []model.Store{{BaseModel: model.BaseModel{ID: 1}, MerchantID: 1, Name: "甲店"}, {BaseModel: model.BaseModel{ID: 2}, MerchantID: 2, Name: "乙店"}}
	entries := []model.PlatformMatrixEntry{{StoreID: 1, Platform: "douyin", DataDate: monthStart}}
	schedules := []model.ContentScheduleItem{{StoreID: 1, Title: "旧排期", Status: "todo", PlannedDate: now.AddDate(0, 0, -1)}}
	warnings := matrixWarnings(stores, entries, schedules, monthStart)
	var overdue, missingEntry, missingPlan bool
	for _, w := range warnings {
		switch w.Title {
		case "内容排期逾期未完成":
			overdue = w.Level == "P0" && w.StoreID == 1
		case "本月暂无平台矩阵录入":
			missingEntry = w.StoreID == 2
		case "本月暂无内容排期":
			missingPlan = w.StoreID == 2
		}
	}
	if !overdue || !missingEntry || !missingPlan {
		t.Fatalf("unexpected warnings %+v", warnings)
	}
}

func TestParseOpsDate(t *testing.T) {
	if _, err := parseOpsDate("2026-12-09"); err != nil {
		t.Fatal(err)
	}
	if _, err := parseOpsDate("2026/12/09"); err == nil {
		t.Fatal("expected error")
	}
}
