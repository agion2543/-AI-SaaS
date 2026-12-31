package bootstrap

import (
	"errors"
	"time"

	"gorm.io/gorm"

	"go-web-gin-health/internal/model"
)

// Demo experience-share (种草卡) dataset, layered on the demo cafe seed so a
// product demo can walk the full loop without hand-configuring anything:
// store address/hours for the welcome header, an enabled share config with
// placeholder platform links, and a 7-day sample of share events so the
// merchant overview/statistics are not empty.
//
// Safety: only ever reached through the demo seed entry points, which
// require APP_ENV=development (cmd/seed-demo refuses otherwise and the
// auto-seed path never runs in production). Every row here is demo data:
// the merchant name already carries 【演示数据】, platform links point at
// example.com placeholders, and the event sample must never be presented
// as real customer behaviour, publication or sales.
//
// Idempotency: the config is created only when absent (an existing config,
// demo or hand-edited in a dev database, is left untouched) and the event
// sample is written only when the demo store has no share events at all,
// so re-running the seed never doubles the statistics.

var demoExperiencePlatforms = []model.ExperiencePlatform{
	{Key: "douyin", URL: "https://example.com/demo-douyin-store", LinkType: "store"},
	{Key: "meituan", URL: "https://example.com/demo-meituan-store", LinkType: "store"},
}

// demoExperienceDay is one day of the 7-day sample. Counts follow a
// plausible funnel (entry > draft > platform click) and split across the
// three sources (table-manual plain type, order_ prefix, external_ prefix)
// so the source breakdown has data. They are invented demo numbers.
type demoExperienceDay struct {
	daysAgo int
	entry   int
	draft   int
	click   int
	finish  int
}

var demoExperienceWeek = []demoExperienceDay{
	{daysAgo: 6, entry: 9, draft: 5, click: 3, finish: 4},
	{daysAgo: 5, entry: 11, draft: 7, click: 4, finish: 5},
	{daysAgo: 4, entry: 8, draft: 4, click: 2, finish: 3},
	{daysAgo: 3, entry: 13, draft: 8, click: 5, finish: 6},
	{daysAgo: 2, entry: 15, draft: 9, click: 6, finish: 7},
	{daysAgo: 1, entry: 17, draft: 11, click: 7, finish: 8},
	{daysAgo: 0, entry: 12, draft: 7, click: 4, finish: 5},
}

func seedDemoExperienceShare(db *gorm.DB, merchant model.Merchant, store model.Store, now time.Time) error {
	if !db.Migrator().HasTable(&model.ExperienceShareConfig{}) ||
		!db.Migrator().HasTable(&model.ExperienceShareEvent{}) {
		return nil
	}
	// Welcome-header fields for the customer H5. Only fill blanks on the
	// demo store; never overwrite values someone set by hand in dev.
	updates := map[string]interface{}{}
	if store.Address == "" {
		updates["address"] = "演示地址 · 北街 88 号（演示数据）"
	}
	if store.BusinessHours == "" {
		updates["business_hours"] = "09:00-21:00"
	}
	if len(updates) > 0 {
		if err := db.Model(&model.Store{}).Where("id = ?", store.ID).Updates(updates).Error; err != nil {
			return err
		}
	}
	// Demo products intentionally keep an empty image_url: the customer
	// H5 renders its built-in placeholder, so the demo needs no external
	// image host and never hot-links a third-party picture.

	var config model.ExperienceShareConfig
	if err := db.Where("store_id = ?", store.ID).First(&config).Error; err != nil {
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		config = model.ExperienceShareConfig{
			StoreID: store.ID, MerchantID: merchant.ID, Enabled: true,
			Platforms: demoExperiencePlatforms, UpdatedAt: now,
		}
		if err := db.Create(&config).Error; err != nil {
			return err
		}
	}

	var existing int64
	if err := db.Model(&model.ExperienceShareEvent{}).
		Where("merchant_id = ? AND store_id = ?", merchant.ID, store.ID).
		Count(&existing).Error; err != nil {
		return err
	}
	if existing > 0 {
		return nil
	}
	sources := []string{"", "order_", "external_"}
	platforms := []string{"douyin", "meituan"}
	events := make([]model.ExperienceShareEvent, 0, 256)
	for _, day := range demoExperienceWeek {
		metrics := []struct {
			eventType string
			count     int
		}{
			{"entry_viewed", day.entry},
			{"draft_prepared", day.draft},
			{"platform_clicked", day.click},
			{"flow_finished", day.finish},
		}
		for _, metric := range metrics {
			for i := 0; i < metric.count; i++ {
				created := demoDayTime(now, day.daysAgo, 10+(i%10), (i*7)%60)
				platform := ""
				if metric.eventType == "platform_clicked" {
					platform = platforms[i%len(platforms)]
				}
				events = append(events, model.ExperienceShareEvent{
					MerchantID: merchant.ID, StoreID: store.ID,
					EventType: sources[i%len(sources)] + metric.eventType,
					Platform:  platform,
					BaseModel: model.BaseModel{CreatedAt: created, UpdatedAt: created},
				})
			}
		}
	}
	return db.CreateInBatches(events, 100).Error
}
