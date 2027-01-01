package model

import (
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// UTCTime stores a UTC wall-clock value in DATETIME(3). Value returns a
// formatted string so the MySQL driver cannot reinterpret it through
// loc=Local; Scan discards any driver-supplied zone and rebuilds the
// wall-clock components as UTC. This type is only for DATETIME columns.
type UTCTime struct{ Time time.Time }

func NewUTCTime(t time.Time) UTCTime {
	return UTCTime{Time: t.UTC().Truncate(time.Millisecond)}
}
func (u UTCTime) IsZero() bool { return u.Time.IsZero() }
func (u UTCTime) UTC() time.Time {
	return u.Time.UTC().Truncate(time.Millisecond)
}
func (UTCTime) GormDataType() string { return "datetime(3)" }
func (u UTCTime) Value() (driver.Value, error) {
	if u.Time.IsZero() {
		return nil, errors.New("UTCTime zero value must not be stored")
	}
	return u.UTC().Format("2006-01-02 15:04:05.000"), nil
}
func (u *UTCTime) Scan(value any) error {
	t, valid, err := scanUTCWallClock(value)
	if err != nil {
		return err
	}
	if !valid {
		return errors.New("NULL scanned into non-null UTCTime")
	}
	u.Time = t
	return nil
}
func (u UTCTime) MarshalJSON() ([]byte, error) {
	if u.Time.IsZero() {
		return []byte("null"), nil
	}
	loc, _ := time.LoadLocation("Asia/Shanghai")
	return json.Marshal(u.UTC().In(loc).Format(time.RFC3339Nano))
}

type NullUTCTime struct {
	Time  time.Time
	Valid bool
}

func NewNullUTCTime(t *time.Time) NullUTCTime {
	if t == nil {
		return NullUTCTime{}
	}
	return NullUTCTime{Time: t.UTC().Truncate(time.Millisecond), Valid: true}
}
func (NullUTCTime) GormDataType() string { return "datetime(3)" }
func (u NullUTCTime) Value() (driver.Value, error) {
	if !u.Valid {
		return nil, nil
	}
	return u.Time.UTC().Truncate(time.Millisecond).Format("2006-01-02 15:04:05.000"), nil
}
func (u *NullUTCTime) Scan(value any) error {
	t, valid, err := scanUTCWallClock(value)
	if err != nil {
		return err
	}
	u.Time, u.Valid = t, valid
	return nil
}
func (u NullUTCTime) MarshalJSON() ([]byte, error) {
	if !u.Valid {
		return []byte("null"), nil
	}
	return UTCTime{Time: u.Time}.MarshalJSON()
}
func (u NullUTCTime) Pointer() *time.Time {
	if !u.Valid {
		return nil
	}
	t := u.Time.UTC()
	return &t
}

func scanUTCWallClock(value any) (time.Time, bool, error) {
	switch v := value.(type) {
	case nil:
		return time.Time{}, false, nil
	case time.Time:
		return time.Date(v.Year(), v.Month(), v.Day(), v.Hour(), v.Minute(), v.Second(), v.Nanosecond(), time.UTC).Truncate(time.Millisecond), true, nil
	case []byte:
		return parseUTCWallClock(string(v))
	case string:
		return parseUTCWallClock(v)
	default:
		return time.Time{}, false, fmt.Errorf("unsupported UTCTime scan type %T", value)
	}
}
func parseUTCWallClock(s string) (time.Time, bool, error) {
	for _, layout := range []string{"2006-01-02 15:04:05.999", "2006-01-02 15:04:05"} {
		if t, err := time.ParseInLocation(layout, s, time.UTC); err == nil {
			return t.Truncate(time.Millisecond), true, nil
		}
	}
	return time.Time{}, false, errors.New("invalid DATETIME value for UTCTime")
}

// ExperienceReward is a merchant-defined physical/service reward for the
// standalone 种草卡 product. At most one enabled row per store is enforced
// by the generated-column unique index in schema v38.
type ExperienceReward struct {
	ID             uint        `gorm:"primaryKey" json:"id"`
	MerchantID     uint        `gorm:"not null;index:idx_reward_scope,priority:1" json:"merchant_id"`
	StoreID        uint        `gorm:"not null;index:idx_reward_scope,priority:2" json:"store_id"`
	Name           string      `gorm:"size:60;not null" json:"name"`
	ImageURL       *string     `gorm:"size:1000" json:"image_url"`
	Description    string      `gorm:"size:500;not null;default:''" json:"description"`
	Conditions     string      `gorm:"size:500;not null;default:''" json:"conditions"`
	FulfilNote     string      `gorm:"size:500;not null;default:''" json:"fulfil_note"`
	ValidFrom      NullUTCTime `gorm:"type:datetime(3)" json:"valid_from"`
	ValidTo        NullUTCTime `gorm:"type:datetime(3)" json:"valid_to"`
	ClaimValidDays int         `gorm:"not null;default:7" json:"claim_valid_days"`
	Enabled        bool        `gorm:"not null;default:false;index:idx_reward_scope,priority:3" json:"enabled"`
	ActiveStoreID  *uint       `gorm:"->;type:bigint unsigned GENERATED ALWAYS AS (CASE WHEN enabled = 1 THEN store_id ELSE NULL END) STORED;uniqueIndex:uk_reward_active_store" json:"-"`
	CreatedAt      UTCTime     `gorm:"type:datetime(3);not null;autoCreateTime:false" json:"created_at"`
	UpdatedAt      UTCTime     `gorm:"type:datetime(3);not null;autoUpdateTime:false" json:"updated_at"`
}

func (ExperienceReward) TableName() string { return "experience_rewards" }

// ExperienceRewardClaim is the authoritative claim/redemption record.
// Phone is optional, only for necessary delivery contact, never marketing
// or export; terminal claims have it cleared after 90 days by the later
// cleanup batch (not implemented in batch 1).
type ExperienceRewardClaim struct {
	ID                        uint        `gorm:"primaryKey" json:"id"`
	RewardID                  uint        `gorm:"not null;index" json:"reward_id"`
	MerchantID                uint        `gorm:"not null;uniqueIndex:uk_claim_idempotency,priority:1;index:idx_claim_merchant_list,priority:1" json:"merchant_id"`
	StoreID                   uint        `gorm:"not null;uniqueIndex:uk_claim_idempotency,priority:2;index:idx_claim_merchant_list,priority:2" json:"store_id"`
	ClaimTokenHash            string      `gorm:"size:64;not null;uniqueIndex:uk_claim_token_hash" json:"-"`
	ClaimTokenCiphertext      string      `gorm:"size:255;not null" json:"-"`
	ClaimTokenKeyVersion      int         `gorm:"type:smallint;not null" json:"-"`
	IdempotencyKey            string      `gorm:"size:64;not null;uniqueIndex:uk_claim_idempotency,priority:3" json:"-"`
	RequestFingerprint        string      `gorm:"size:64;not null" json:"-"`
	RewardNameSnapshot        string      `gorm:"size:60;not null" json:"reward_name_snapshot"`
	RewardDescriptionSnapshot string      `gorm:"size:500;not null;default:''" json:"reward_description_snapshot"`
	RewardImageURLSnapshot    string      `gorm:"size:1000;not null;default:''" json:"reward_image_url_snapshot"`
	RewardConditionsSnapshot  string      `gorm:"size:500;not null;default:''" json:"reward_conditions_snapshot"`
	RewardFulfilNoteSnapshot  string      `gorm:"size:500;not null;default:''" json:"reward_fulfil_note_snapshot"`
	ClaimValidDaysSnapshot    int         `gorm:"not null" json:"claim_valid_days_snapshot"`
	Phone                     *string     `gorm:"size:20" json:"-"`
	Status                    string      `gorm:"size:16;not null;default:pending;index:idx_claim_merchant_list,priority:3;index:idx_claim_expiry,priority:1" json:"status"`
	ExpiresAt                 UTCTime     `gorm:"type:datetime(3);not null;index:idx_claim_expiry,priority:2" json:"expires_at"`
	StatusChangedAt           UTCTime     `gorm:"type:datetime(3);not null" json:"status_changed_at"`
	HandledAt                 NullUTCTime `gorm:"type:datetime(3)" json:"handled_at"`
	HandlerID                 *uint       `json:"handler_id"`
	HandlerRole               *string     `gorm:"size:32" json:"handler_role"`
	RejectReason              *string     `gorm:"size:200" json:"reject_reason"`
	CreatedAt                 UTCTime     `gorm:"type:datetime(3);not null;autoCreateTime:false;index:idx_claim_merchant_list,priority:4" json:"created_at"`
	UpdatedAt                 UTCTime     `gorm:"type:datetime(3);not null;autoUpdateTime:false" json:"updated_at"`
}

func (ExperienceRewardClaim) TableName() string { return "experience_reward_claims" }
