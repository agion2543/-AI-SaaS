package service

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"go-web-gin-health/internal/model"
)

// Platform matrix + content schedule (manual entry edition, 2026-12-09).
// Super-admin only: operators hand-enter each store's external platform
// numbers (account/followers/exposure/interactions/group-buy) with the
// source and data date labelled. Nothing is scraped, no real-time sync is
// promised, and no cross-platform reconciliation is claimed. Merchant side
// gets no new complex entry; this is paid-analysis / agency groundwork.

const MatrixSourceManual = "手工录入"

var matrixPlatforms = map[string]string{
	"douyin": "抖音", "meituan": "美团", "xiaohongshu": "小红书",
	"kuaishou": "快手", "wechat": "微信", "other": "其他",
}

var scheduleStatuses = map[string]bool{"todo": true, "doing": true, "done": true, "cancelled": true}

type MatrixStoreOption struct {
	MerchantID   uint   `json:"merchant_id"`
	MerchantName string `json:"merchant_name"`
	StoreID      uint   `json:"store_id"`
	StoreName    string `json:"store_name"`
}

type MatrixWarning struct {
	Level     string `json:"level"`
	StoreID   uint   `json:"store_id"`
	StoreName string `json:"store_name"`
	Title     string `json:"title"`
	Detail    string `json:"detail"`
}

type PlatformMatrixOverview struct {
	Month     string                      `json:"month"`
	Source    string                      `json:"source"`
	Note      string                      `json:"note"`
	Platforms map[string]string           `json:"platforms"`
	Stores    []MatrixStoreOption         `json:"stores"`
	Entries   []model.PlatformMatrixEntry `json:"entries"`
	Schedules []model.ContentScheduleItem `json:"schedules"`
	Warnings  []MatrixWarning             `json:"warnings"`
}

func (s *AdminService) matrixStore(storeID uint) (model.Store, error) {
	var store model.Store
	if err := s.db.First(&store, storeID).Error; err != nil {
		return store, errors.New("门店不存在")
	}
	return store, nil
}

func parseOpsDate(value string) (time.Time, error) {
	parsed, err := time.ParseInLocation("2006-01-02", strings.TrimSpace(value), beijingTimeZone)
	if err != nil {
		return time.Time{}, errors.New("日期格式应为 YYYY-MM-DD")
	}
	return parsed, nil
}

func (s *AdminService) PlatformMatrixOverview(month string) (*PlatformMatrixOverview, error) {
	if s == nil || s.db == nil {
		return nil, errors.New("经营数据暂不可用")
	}
	start, end, err := monthRange(month)
	if err != nil {
		return nil, err
	}
	var stores []model.Store
	if err := s.db.Order("merchant_id ASC, id ASC").Find(&stores).Error; err != nil {
		return nil, err
	}
	names := map[uint]string{}
	var merchants []model.Merchant
	s.db.Find(&merchants)
	for _, m := range merchants {
		names[m.ID] = m.Name
	}
	options := make([]MatrixStoreOption, 0, len(stores))
	for _, st := range stores {
		options = append(options, MatrixStoreOption{st.MerchantID, names[st.MerchantID], st.ID, st.Name})
	}
	entries := []model.PlatformMatrixEntry{}
	if err := s.db.Where("data_date >= ? AND data_date < ?", start, end).
		Order("store_id ASC, platform ASC, data_date DESC").Find(&entries).Error; err != nil {
		return nil, err
	}
	for i := range entries {
		entries[i].Source = MatrixSourceManual
	}
	schedules := []model.ContentScheduleItem{}
	if err := s.db.Where("planned_date >= ? AND planned_date < ?", start, end).
		Order("planned_date ASC, id ASC").Find(&schedules).Error; err != nil {
		return nil, err
	}
	return &PlatformMatrixOverview{
		Month: start.Format("2006-01"), Source: MatrixSourceManual,
		Note:      "全部为平台端手工录入，标注来源与数据日期；不抓取外部平台、不承诺实时，团购订单/金额为录入值，不等于平台核销或结算。",
		Platforms: matrixPlatforms, Stores: options, Entries: entries, Schedules: schedules,
		Warnings: matrixWarnings(stores, entries, schedules, start),
	}, nil
}

// matrixWarnings derives key alerts from manual data only: stores with no
// entry this month, stale latest entry (>14 days before month end/today),
// overdue open schedule items, and stores with no content plan this month.
func matrixWarnings(stores []model.Store, entries []model.PlatformMatrixEntry, schedules []model.ContentScheduleItem, monthStart time.Time) []MatrixWarning {
	now := time.Now().In(beijingTimeZone)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, beijingTimeZone)
	latest := map[uint]time.Time{}
	for _, e := range entries {
		if e.DataDate.After(latest[e.StoreID]) {
			latest[e.StoreID] = e.DataDate
		}
	}
	planned := map[uint]int{}
	warnings := []MatrixWarning{}
	storeName := map[uint]string{}
	for _, st := range stores {
		storeName[st.ID] = st.Name
	}
	for _, item := range schedules {
		planned[item.StoreID]++
		if (item.Status == "todo" || item.Status == "doing") && item.PlannedDate.Before(today) {
			warnings = append(warnings, MatrixWarning{"P0", item.StoreID, storeName[item.StoreID],
				"内容排期逾期未完成", fmt.Sprintf("「%s」计划 %s，状态 %s", item.Title, item.PlannedDate.Format("2006-01-02"), item.Status)})
		}
	}
	isCurrentMonth := monthStart.Year() == today.Year() && monthStart.Month() == today.Month()
	for _, st := range stores {
		last, ok := latest[st.ID]
		if !ok {
			warnings = append(warnings, MatrixWarning{"P1", st.ID, st.Name, "本月暂无平台矩阵录入", "尚未手工录入该店各平台账号/粉丝/曝光等数据"})
		} else if isCurrentMonth && today.Sub(last) > 14*24*time.Hour {
			warnings = append(warnings, MatrixWarning{"P1", st.ID, st.Name, "平台数据已过期", fmt.Sprintf("最近录入数据日期 %s，超过 14 天未更新", last.Format("2006-01-02"))})
		}
		if planned[st.ID] == 0 {
			warnings = append(warnings, MatrixWarning{"P2", st.ID, st.Name, "本月暂无内容排期", "未排本月内容计划，代运营跟进前先补排期"})
		}
	}
	sort.SliceStable(warnings, func(i, j int) bool { return warnings[i].Level < warnings[j].Level })
	return warnings
}

type MatrixEntryInput struct {
	StoreID             uint   `json:"store_id"`
	Platform            string `json:"platform"`
	AccountName         string `json:"account_name"`
	Followers           int64  `json:"followers"`
	Exposure            int64  `json:"exposure"`
	Interactions        int64  `json:"interactions"`
	GroupBuyOrders      int64  `json:"groupbuy_orders"`
	GroupBuyAmountCents int64  `json:"groupbuy_amount_cents"`
	DataDate            string `json:"data_date"`
	SourceNote          string `json:"source_note"`
}

// SavePlatformMatrixEntry upserts one snapshot per store+platform+date so
// re-entering the same day corrects instead of duplicating.
func (s *AdminService) SavePlatformMatrixEntry(input MatrixEntryInput, actor AuditActor) (*model.PlatformMatrixEntry, error) {
	if _, ok := matrixPlatforms[input.Platform]; !ok {
		return nil, errors.New("平台不支持")
	}
	if input.Followers < 0 || input.Exposure < 0 || input.Interactions < 0 || input.GroupBuyOrders < 0 || input.GroupBuyAmountCents < 0 {
		return nil, errors.New("录入数值不能为负")
	}
	date, err := parseOpsDate(input.DataDate)
	if err != nil {
		return nil, err
	}
	store, err := s.matrixStore(input.StoreID)
	if err != nil {
		return nil, err
	}
	entry := model.PlatformMatrixEntry{
		MerchantID: store.MerchantID, StoreID: store.ID, Platform: input.Platform,
		AccountName: strings.TrimSpace(input.AccountName), Followers: input.Followers,
		Exposure: input.Exposure, Interactions: input.Interactions,
		GroupBuyOrders: input.GroupBuyOrders, GroupBuyAmountCents: input.GroupBuyAmountCents,
		DataDate: date, SourceNote: strings.TrimSpace(input.SourceNote), EnteredBy: actor.ID,
	}
	err = s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "store_id"}, {Name: "platform"}, {Name: "data_date"}},
			DoUpdates: clause.AssignmentColumns([]string{"merchant_id", "account_name", "followers", "exposure", "interactions", "groupbuy_orders", "groupbuy_amount_cents", "source_note", "entered_by", "updated_at"}),
		}).Create(&entry).Error; err != nil {
			return err
		}
		// Reload to get the persisted id on the update path.
		if err := tx.Where("store_id = ? AND platform = ? AND data_date = ?", entry.StoreID, entry.Platform, entry.DataDate).First(&entry).Error; err != nil {
			return err
		}
		merchantID := entry.MerchantID
		return AppendAuditTx(tx, AuditEvent{Actor: actor, Input: AuditRecordInput{
			Action: "platform_matrix_entry_save", TargetType: "platform_matrix_entry", TargetID: entry.ID,
			TargetName: store.Name + "/" + matrixPlatforms[entry.Platform], MerchantID: &merchantID,
			Detail: map[string]interface{}{"data_date": date.Format("2006-01-02"), "source": MatrixSourceManual},
		}})
	})
	if err != nil {
		return nil, err
	}
	entry.Source = MatrixSourceManual
	return &entry, nil
}

func (s *AdminService) DeletePlatformMatrixEntry(id uint, actor AuditActor) error {
	var entry model.PlatformMatrixEntry
	if err := s.db.First(&entry, id).Error; err != nil {
		return errors.New("录入记录不存在")
	}
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Delete(&entry).Error; err != nil {
			return err
		}
		return AppendAuditTx(tx, AuditEvent{Actor: actor, Input: AuditRecordInput{
			Action: "platform_matrix_entry_delete", TargetType: "platform_matrix_entry", TargetID: entry.ID,
			MerchantID: &entry.MerchantID, Detail: map[string]interface{}{"platform": entry.Platform},
		}})
	})
}

type ScheduleInput struct {
	StoreID     uint   `json:"store_id"`
	Title       string `json:"title"`
	Platform    string `json:"platform"`
	ContentType string `json:"content_type"`
	PlannedDate string `json:"planned_date"`
	Note        string `json:"note"`
}

func (s *AdminService) CreateContentSchedule(input ScheduleInput, actor AuditActor) (*model.ContentScheduleItem, error) {
	if _, ok := matrixPlatforms[input.Platform]; !ok {
		return nil, errors.New("平台不支持")
	}
	title := strings.TrimSpace(input.Title)
	if title == "" {
		return nil, errors.New("排期标题不能为空")
	}
	date, err := parseOpsDate(input.PlannedDate)
	if err != nil {
		return nil, err
	}
	store, err := s.matrixStore(input.StoreID)
	if err != nil {
		return nil, err
	}
	item := model.ContentScheduleItem{
		MerchantID: store.MerchantID, StoreID: store.ID, Title: title, Platform: input.Platform,
		ContentType: strings.TrimSpace(input.ContentType), PlannedDate: date, Status: "todo",
		Note: strings.TrimSpace(input.Note), EnteredBy: actor.ID,
	}
	err = s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&item).Error; err != nil {
			return err
		}
		return AppendAuditTx(tx, AuditEvent{Actor: actor, Input: AuditRecordInput{
			Action: "content_schedule_create", TargetType: "content_schedule_item", TargetID: item.ID,
			TargetName: title, MerchantID: &item.MerchantID,
			Detail: map[string]interface{}{"planned_date": date.Format("2006-01-02"), "platform": item.Platform},
		}})
	})
	return &item, err
}

func (s *AdminService) UpdateContentScheduleStatus(id uint, status string, actor AuditActor) (*model.ContentScheduleItem, error) {
	if !scheduleStatuses[status] {
		return nil, errors.New("状态不支持")
	}
	var item model.ContentScheduleItem
	if err := s.db.First(&item, id).Error; err != nil {
		return nil, errors.New("排期不存在")
	}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&item).Update("status", status).Error; err != nil {
			return err
		}
		item.Status = status
		return AppendAuditTx(tx, AuditEvent{Actor: actor, Input: AuditRecordInput{
			Action: "content_schedule_status", TargetType: "content_schedule_item", TargetID: item.ID,
			MerchantID: &item.MerchantID, Detail: map[string]interface{}{"status": status},
		}})
	})
	return &item, err
}

func (s *AdminService) DeleteContentSchedule(id uint, actor AuditActor) error {
	var item model.ContentScheduleItem
	if err := s.db.First(&item, id).Error; err != nil {
		return errors.New("排期不存在")
	}
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Delete(&item).Error; err != nil {
			return err
		}
		return AppendAuditTx(tx, AuditEvent{Actor: actor, Input: AuditRecordInput{
			Action: "content_schedule_delete", TargetType: "content_schedule_item", TargetID: item.ID,
			MerchantID: &item.MerchantID, Detail: map[string]interface{}{"title": item.Title},
		}})
	})
}
