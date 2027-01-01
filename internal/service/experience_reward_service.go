package service

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"go-web-gin-health/internal/config"
	"go-web-gin-health/internal/model"
	"go-web-gin-health/internal/utils"
)

type RewardError struct {
	Status  int
	Code    string
	Message string
}

func (e *RewardError) Error() string { return e.Code + ": " + e.Message }
func rewardErr(status int, code, msg string) error {
	return &RewardError{Status: status, Code: code, Message: msg}
}
func RewardUnavailable() error {
	return rewardErr(409, "reward_unavailable", "奖励暂不可用，请刷新后重试")
}

type ExperienceRewardService struct {
	db         *gorm.DB
	keys       map[int][]byte
	currentVer int
	keyErr     error
	now        func() time.Time
	warnMu     sync.Mutex
	warnedAt   map[int]time.Time
}

func NewExperienceRewardService(db *gorm.DB, cfg *config.Config) *ExperienceRewardService {
	s := &ExperienceRewardService{db: db, now: time.Now, warnedAt: map[int]time.Time{}}
	if cfg == nil || (strings.TrimSpace(cfg.ExperienceRewardTokenKeys) == "" && cfg.ExperienceRewardTokenKeyCurrentVer == 0) {
		if cfg != nil && cfg.DevPasswordResetEnabled {
			key := make([]byte, 32)
			if _, err := rand.Read(key); err == nil {
				s.keys = map[int][]byte{1: key}
				s.currentVer = 1
				log.Printf("experience reward: using ephemeral development token key; configure EXPERIENCE_REWARD_TOKEN_KEYS for persistent recovery")
				return s
			}
		}
		s.keyErr = errors.New("reward token keys not configured")
		return s
	}
	keys, err := utils.ParseRewardTokenKeys(cfg.ExperienceRewardTokenKeys, cfg.ExperienceRewardTokenKeyCurrentVer)
	if err != nil {
		s.keyErr = err
		return s
	}
	s.keys, s.currentVer = keys, cfg.ExperienceRewardTokenKeyCurrentVer
	return s
}

func NewExperienceRewardServiceWithKeys(db *gorm.DB, keys map[int][]byte, current int) *ExperienceRewardService {
	return &ExperienceRewardService{db: db, keys: keys, currentVer: current, now: time.Now, warnedAt: map[int]time.Time{}}
}
func (s *ExperienceRewardService) SetNowFunc(fn func() time.Time) { s.now = fn }
func (s *ExperienceRewardService) NowUTC() time.Time {
	return s.now().UTC().Truncate(time.Millisecond)
}
func utcString(t time.Time) string {
	return t.UTC().Truncate(time.Millisecond).Format("2006-01-02 15:04:05.000")
}
func (s *ExperienceRewardService) locking(tx *gorm.DB) *gorm.DB {
	if tx.Dialector != nil && tx.Dialector.Name() == "mysql" {
		return tx.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	return tx
}
func isDeadlock(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "1213") || strings.Contains(msg, "1205") ||
		strings.Contains(msg, "deadlock") || strings.Contains(msg, "lock wait timeout")
}
func isUniqueConflict(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "duplicate entry") || strings.Contains(msg, "unique constraint") || strings.Contains(msg, "1062")
}

// CheckHistoricalKeyVersions warns (version + row count only) when stored
// ciphertext references a key version absent from the mapping. It never
// blocks startup or hash-path business; only recovery for that version
// returns 503.
func (s *ExperienceRewardService) CheckHistoricalKeyVersions() {
	if s.db == nil || !s.db.Migrator().HasTable(&model.ExperienceRewardClaim{}) {
		return
	}
	var rows []struct {
		Version int
		Count   int64
	}
	if err := s.db.Model(&model.ExperienceRewardClaim{}).
		Select("claim_token_key_version AS version, COUNT(*) AS count").
		Group("claim_token_key_version").Scan(&rows).Error; err != nil {
		log.Printf("experience reward: historical key version check failed: %v", err)
		return
	}
	for _, row := range rows {
		if _, ok := s.keys[row.Version]; !ok {
			log.Printf("experience reward: WARNING claim_token_key_version %d referenced by %d claims is missing from key mapping; credential recovery for that version is unavailable", row.Version, row.Count)
		}
	}
}

func (s *ExperienceRewardService) warnMissingVersion(version int) {
	s.warnMu.Lock()
	defer s.warnMu.Unlock()
	if time.Since(s.warnedAt[version]) < time.Minute {
		return
	}
	s.warnedAt[version] = time.Now()
	log.Printf("experience reward: credential recovery unavailable for key version %d (missing from mapping)", version)
}

func rewardAAD(merchantID, storeID, rewardID uint, idempotencyKey string) []byte {
	return []byte(fmt.Sprintf("experience-reward-claim:v1:%d:%d:%d:%s", merchantID, storeID, rewardID, idempotencyKey))
}
func claimFingerprint(rewardID uint, phone string) string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("%d|%s", rewardID, phone)))
	return hex.EncodeToString(sum[:])
}
func claimTokenHash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

var (
	rewardIdempotencyPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{32,64}$`)
	rewardPhonePattern       = regexp.MustCompile(`^1[3-9][0-9]{9}$`)
)

func (s *ExperienceRewardService) storeByID(storeID uint) (model.Store, error) {
	var store model.Store
	if err := s.db.First(&store, storeID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return store, rewardErr(404, "store_not_found", "门店不存在")
		}
		return store, err
	}
	return store, nil
}

func rewardInWindow(r model.ExperienceReward, now time.Time) bool {
	if r.ValidFrom.Valid && now.Before(r.ValidFrom.Time) {
		return false
	}
	if r.ValidTo.Valid && !now.Before(r.ValidTo.Time) {
		return false
	}
	return true
}

// PublicReward returns the enabled in-window reward, or nil reward when
// the share config is closed / no reward is active.
func (s *ExperienceRewardService) PublicReward(storeID uint) (model.Store, *model.ExperienceReward, error) {
	store, err := s.storeByID(storeID)
	if err != nil {
		return store, nil, err
	}
	var cfg model.ExperienceShareConfig
	if err := s.db.Where("store_id = ? AND merchant_id = ? AND enabled = ?", storeID, store.MerchantID, true).First(&cfg).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return store, nil, nil
		}
		return store, nil, err
	}
	var reward model.ExperienceReward
	if err := s.db.Where("store_id = ? AND merchant_id = ? AND enabled = ?", storeID, store.MerchantID, true).First(&reward).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return store, nil, nil
		}
		return store, nil, err
	}
	if !rewardInWindow(reward, s.NowUTC()) {
		return store, nil, nil
	}
	return store, &reward, nil
}

func (s *ExperienceRewardService) recordEvent(merchantID, storeID uint, eventType string) {
	// Best effort: claims table is authoritative; event failure must not
	// roll back or fail the core claim flow.
	if err := s.db.Create(&model.ExperienceShareEvent{MerchantID: merchantID, StoreID: storeID, EventType: eventType}).Error; err != nil {
		log.Printf("experience reward: event %s write failed merchant=%d store=%d: %v", eventType, merchantID, storeID, err)
	}
}

// expireClaim lazily transitions one pending claim past expiry. Only the
// conditional-update winner writes the expired event.
func (s *ExperienceRewardService) expireClaim(claim *model.ExperienceRewardClaim) error {
	now := s.NowUTC()
	if claim.Status != "pending" || claim.ExpiresAt.UTC().After(now) {
		return nil
	}
	result := s.db.Model(&model.ExperienceRewardClaim{}).
		Where("id = ? AND status = ? AND expires_at <= ?", claim.ID, "pending", utcString(now)).
		Updates(map[string]interface{}{"status": "expired", "status_changed_at": utcString(now), "updated_at": utcString(now)})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 1 {
		claim.Status = "expired"
		claim.StatusChangedAt = model.NewUTCTime(now)
		claim.UpdatedAt = model.NewUTCTime(now)
		s.recordEvent(claim.MerchantID, claim.StoreID, "reward_expired")
	} else {
		var fresh model.ExperienceRewardClaim
		if err := s.db.First(&fresh, claim.ID).Error; err == nil {
			*claim = fresh
		}
	}
	return nil
}

func (s *ExperienceRewardService) expirePending(merchantID uint, storeID uint) error {
	for {
		now := s.NowUTC()
		query := s.db.Model(&model.ExperienceRewardClaim{}).
			Where("merchant_id = ? AND status = ? AND expires_at <= ?", merchantID, "pending", utcString(now))
		if storeID != 0 {
			query = query.Where("store_id = ?", storeID)
		}
		var claims []model.ExperienceRewardClaim
		if err := query.Order("id").Limit(500).Find(&claims).Error; err != nil {
			return err
		}
		if len(claims) == 0 {
			return nil
		}
		for i := range claims {
			if err := s.expireClaim(&claims[i]); err != nil {
				return err
			}
		}
		if len(claims) < 500 {
			return nil
		}
	}
}

func (s *ExperienceRewardService) replayClaim(claim model.ExperienceRewardClaim, fingerprint string) (model.ExperienceRewardClaim, string, error) {
	if subtle.ConstantTimeCompare([]byte(claim.RequestFingerprint), []byte(fingerprint)) != 1 {
		return claim, "", rewardErr(409, "idempotency_conflict", "重复请求内容不一致")
	}
	key, ok := s.keys[claim.ClaimTokenKeyVersion]
	if !ok || s.keyErr != nil {
		s.warnMissingVersion(claim.ClaimTokenKeyVersion)
		return claim, "", rewardErr(503, "credential_recovery_unavailable", "凭证恢复暂不可用")
	}
	token, err := utils.DecryptStringWithAAD(key, claim.ClaimTokenCiphertext,
		rewardAAD(claim.MerchantID, claim.StoreID, claim.RewardID, claim.IdempotencyKey))
	if err != nil {
		return claim, "", rewardErr(503, "credential_recovery_unavailable", "凭证恢复暂不可用")
	}
	if err := s.expireClaim(&claim); err != nil {
		return claim, "", err
	}
	return claim, token, nil
}

var errRewardReplayInTx = errors.New("reward replay in tx")
var errRewardUniqueConflict = errors.New("reward unique conflict")

// CreateClaim implements rev4.1 §2.3 ordering: store scope, idempotency
// format, replay pre-check (never blocked by config/reward state), then a
// single transaction locking config row then reward row.
func (s *ExperienceRewardService) CreateClaim(storeID, rewardID uint, idempotencyKey, phone string) (model.ExperienceRewardClaim, string, bool, error) {
	var empty model.ExperienceRewardClaim
	store, err := s.storeByID(storeID)
	if err != nil {
		return empty, "", false, err
	}
	idempotencyKey = strings.TrimSpace(idempotencyKey)
	phone = strings.TrimSpace(phone)
	if rewardID == 0 || !rewardIdempotencyPattern.MatchString(idempotencyKey) {
		return empty, "", false, rewardErr(400, "invalid_request", "申请参数无效")
	}
	if phone != "" && !rewardPhonePattern.MatchString(phone) {
		return empty, "", false, rewardErr(400, "invalid_phone", "手机号需要是 11 位数字")
	}
	fingerprint := claimFingerprint(rewardID, phone)
	var existing model.ExperienceRewardClaim
	err = s.db.Where("merchant_id = ? AND store_id = ? AND idempotency_key = ?", store.MerchantID, storeID, idempotencyKey).First(&existing).Error
	if err == nil {
		claim, token, rerr := s.replayClaim(existing, fingerprint)
		return claim, token, true, rerr
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return empty, "", false, err
	}
	if s.keyErr != nil || len(s.keys) == 0 {
		return empty, "", false, rewardErr(503, "credential_recovery_unavailable", "奖励申请暂不可用")
	}

	var created model.ExperienceRewardClaim
	var token string
	var replay *model.ExperienceRewardClaim
	for attempt := 0; attempt < 3; attempt++ {
		replay = nil
		err = s.db.Transaction(func(tx *gorm.DB) error {
			var cfg model.ExperienceShareConfig
			if err := s.locking(tx).Where("store_id = ?", storeID).First(&cfg).Error; err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					return RewardUnavailable()
				}
				return err
			}
			if cfg.MerchantID != store.MerchantID || !cfg.Enabled {
				return RewardUnavailable()
			}
			var reward model.ExperienceReward
			if err := s.locking(tx).Where("id = ?", rewardID).First(&reward).Error; err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					return RewardUnavailable()
				}
				return err
			}
			var dup model.ExperienceRewardClaim
			derr := tx.Where("merchant_id = ? AND store_id = ? AND idempotency_key = ?", store.MerchantID, storeID, idempotencyKey).First(&dup).Error
			if derr == nil {
				replay = &dup
				return errRewardReplayInTx
			}
			if !errors.Is(derr, gorm.ErrRecordNotFound) {
				return derr
			}
			now := s.NowUTC()
			if reward.MerchantID != store.MerchantID || reward.StoreID != storeID || !reward.Enabled || !rewardInWindow(reward, now) {
				return RewardUnavailable()
			}
			raw := make([]byte, 32)
			if _, err := rand.Read(raw); err != nil {
				return err
			}
			token = "sqr_" + base64.RawURLEncoding.EncodeToString(raw)
			ciphertext, err := utils.EncryptStringWithAAD(s.keys[s.currentVer], token,
				rewardAAD(store.MerchantID, storeID, rewardID, idempotencyKey))
			if err != nil {
				return err
			}
			var phonePtr *string
			if phone != "" {
				phonePtr = &phone
			}
			image := ""
			if reward.ImageURL != nil {
				image = *reward.ImageURL
			}
			created = model.ExperienceRewardClaim{
				RewardID: rewardID, MerchantID: store.MerchantID, StoreID: storeID,
				ClaimTokenHash: claimTokenHash(token), ClaimTokenCiphertext: ciphertext,
				ClaimTokenKeyVersion: s.currentVer, IdempotencyKey: idempotencyKey,
				RequestFingerprint: fingerprint, RewardNameSnapshot: reward.Name,
				RewardDescriptionSnapshot: reward.Description, RewardImageURLSnapshot: image,
				RewardConditionsSnapshot: reward.Conditions, RewardFulfilNoteSnapshot: reward.FulfilNote,
				ClaimValidDaysSnapshot: reward.ClaimValidDays, Phone: phonePtr, Status: "pending",
				ExpiresAt:       model.NewUTCTime(now.Add(time.Duration(reward.ClaimValidDays) * 24 * time.Hour)),
				StatusChangedAt: model.NewUTCTime(now), CreatedAt: model.NewUTCTime(now), UpdatedAt: model.NewUTCTime(now),
			}
			if err := tx.Create(&created).Error; err != nil {
				if isUniqueConflict(err) {
					return errRewardUniqueConflict
				}
				return err
			}
			return nil
		})
		if errors.Is(err, errRewardReplayInTx) && replay != nil {
			claim, tok, rerr := s.replayClaim(*replay, fingerprint)
			return claim, tok, true, rerr
		}
		if errors.Is(err, errRewardUniqueConflict) {
			var dup model.ExperienceRewardClaim
			if derr := s.db.Where("merchant_id = ? AND store_id = ? AND idempotency_key = ?", store.MerchantID, storeID, idempotencyKey).First(&dup).Error; derr == nil {
				claim, tok, rerr := s.replayClaim(dup, fingerprint)
				return claim, tok, true, rerr
			}
			return empty, "", false, RewardUnavailable()
		}
		if err == nil {
			s.recordEvent(created.MerchantID, created.StoreID, "reward_claimed")
			return created, token, false, nil
		}
		if isDeadlock(err) && attempt < 2 {
			time.Sleep(time.Duration(attempt+1) * 20 * time.Millisecond)
			continue
		}
		if isDeadlock(err) {
			return empty, "", false, RewardUnavailable()
		}
		return empty, "", false, err
	}
	return empty, "", false, RewardUnavailable()
}

func (s *ExperienceRewardService) claimByToken(token string) (model.ExperienceRewardClaim, error) {
	var claim model.ExperienceRewardClaim
	token = strings.TrimSpace(token)
	if !strings.HasPrefix(token, "sqr_") || len(token) != 47 {
		return claim, rewardErr(404, "claim_not_found", "申请不存在")
	}
	hash := claimTokenHash(token)
	if err := s.db.Where("claim_token_hash = ?", hash).First(&claim).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return claim, rewardErr(404, "claim_not_found", "申请不存在")
		}
		return claim, err
	}
	if subtle.ConstantTimeCompare([]byte(claim.ClaimTokenHash), []byte(hash)) != 1 {
		return claim, rewardErr(404, "claim_not_found", "申请不存在")
	}
	return claim, nil
}

func (s *ExperienceRewardService) ClaimStatus(token string) (model.ExperienceRewardClaim, model.Store, error) {
	claim, err := s.claimByToken(token)
	if err != nil {
		return claim, model.Store{}, err
	}
	if err := s.expireClaim(&claim); err != nil {
		return claim, model.Store{}, err
	}
	store, _ := s.storeByID(claim.StoreID)
	return claim, store, nil
}

func (s *ExperienceRewardService) CancelClaim(token string) (model.ExperienceRewardClaim, model.Store, error) {
	claim, err := s.claimByToken(token)
	if err != nil {
		return claim, model.Store{}, err
	}
	if err := s.expireClaim(&claim); err != nil {
		return claim, model.Store{}, err
	}
	if claim.Status == "pending" {
		now := s.NowUTC()
		result := s.db.Model(&model.ExperienceRewardClaim{}).
			Where("id = ? AND status = ? AND expires_at > ?", claim.ID, "pending", utcString(now)).
			Updates(map[string]interface{}{"status": "cancelled", "status_changed_at": utcString(now), "updated_at": utcString(now)})
		if result.Error != nil {
			return claim, model.Store{}, result.Error
		}
		if result.RowsAffected == 1 {
			claim.Status = "cancelled"
			claim.StatusChangedAt = model.NewUTCTime(now)
			claim.UpdatedAt = model.NewUTCTime(now)
			s.recordEvent(claim.MerchantID, claim.StoreID, "reward_cancelled")
		} else {
			_ = s.db.First(&claim, claim.ID).Error
			_ = s.expireClaim(&claim)
		}
	}
	store, _ := s.storeByID(claim.StoreID)
	return claim, store, nil
}

// --- Merchant reward configuration ---

type RewardInput struct {
	StoreID        uint
	Name           string
	ImageURL       *string
	Description    string
	Conditions     string
	FulfilNote     string
	ValidFrom      model.NullUTCTime
	ValidTo        model.NullUTCTime
	ClaimValidDays int
}

func validateRewardInput(in RewardInput) error {
	if in.StoreID == 0 || strings.TrimSpace(in.Name) == "" || len([]rune(strings.TrimSpace(in.Name))) > 60 {
		return rewardErr(400, "invalid_reward", "奖励名称需在 1–60 字之间")
	}
	for _, v := range []string{in.Description, in.Conditions, in.FulfilNote} {
		if len([]rune(v)) > 500 {
			return rewardErr(400, "invalid_reward", "奖励说明不能超过 500 字")
		}
	}
	if in.ImageURL != nil && len(*in.ImageURL) > 1000 {
		return rewardErr(400, "invalid_reward", "奖励图片地址过长")
	}
	if in.ClaimValidDays < 1 || in.ClaimValidDays > 90 {
		return rewardErr(400, "invalid_reward", "申请有效天数需在 1–90 天之间")
	}
	if in.ValidFrom.Valid && in.ValidTo.Valid && !in.ValidFrom.Time.Before(in.ValidTo.Time) {
		return rewardErr(400, "invalid_reward", "奖励有效期结束时间必须晚于开始时间")
	}
	return nil
}

func (s *ExperienceRewardService) ListRewards(merchantID, storeID uint) ([]model.ExperienceReward, error) {
	query := s.db.Where("merchant_id = ?", merchantID)
	if storeID != 0 {
		var count int64
		if err := s.db.Model(&model.Store{}).Where("id = ? AND merchant_id = ?", storeID, merchantID).Count(&count).Error; err != nil || count == 0 {
			return nil, rewardErr(404, "store_not_found", "门店不存在")
		}
		query = query.Where("store_id = ?", storeID)
	}
	var items []model.ExperienceReward
	err := query.Order("store_id, enabled desc, id desc").Limit(200).Find(&items).Error
	if items == nil {
		items = []model.ExperienceReward{}
	}
	return items, err
}

func (s *ExperienceRewardService) CreateReward(merchantID uint, in RewardInput) (model.ExperienceReward, error) {
	var reward model.ExperienceReward
	if err := validateRewardInput(in); err != nil {
		return reward, err
	}
	var count int64
	if err := s.db.Model(&model.Store{}).Where("id = ? AND merchant_id = ?", in.StoreID, merchantID).Count(&count).Error; err != nil || count == 0 {
		return reward, rewardErr(404, "store_not_found", "门店不存在")
	}
	now := s.NowUTC()
	reward = model.ExperienceReward{
		MerchantID: merchantID, StoreID: in.StoreID, Name: strings.TrimSpace(in.Name),
		ImageURL: in.ImageURL, Description: in.Description, Conditions: in.Conditions,
		FulfilNote: in.FulfilNote, ValidFrom: in.ValidFrom, ValidTo: in.ValidTo,
		ClaimValidDays: in.ClaimValidDays, Enabled: false,
		CreatedAt: model.NewUTCTime(now), UpdatedAt: model.NewUTCTime(now),
	}
	err := s.db.Create(&reward).Error
	return reward, err
}

func (s *ExperienceRewardService) UpdateReward(merchantID, id uint, in RewardInput) (model.ExperienceReward, error) {
	var out model.ExperienceReward
	if err := validateRewardInput(in); err != nil {
		return out, err
	}
	for attempt := 0; attempt < 3; attempt++ {
		err := s.db.Transaction(func(tx *gorm.DB) error {
			var reward model.ExperienceReward
			if err := s.locking(tx).Where("id = ? AND merchant_id = ?", id, merchantID).First(&reward).Error; err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					return rewardErr(404, "reward_not_found", "奖励不存在")
				}
				return err
			}
			if reward.StoreID != in.StoreID {
				return rewardErr(400, "invalid_reward", "奖励所属门店不可变更")
			}
			now := s.NowUTC()
			updates := map[string]interface{}{
				"name": strings.TrimSpace(in.Name), "image_url": in.ImageURL,
				"description": in.Description, "conditions": in.Conditions, "fulfil_note": in.FulfilNote,
				"valid_from": in.ValidFrom, "valid_to": in.ValidTo,
				"claim_valid_days": in.ClaimValidDays, "updated_at": utcString(now),
			}
			if err := tx.Model(&model.ExperienceReward{}).Where("id = ?", id).Updates(updates).Error; err != nil {
				return err
			}
			return tx.First(&out, id).Error
		})
		if err == nil {
			return out, nil
		}
		if isDeadlock(err) && attempt < 2 {
			continue
		}
		return out, err
	}
	return out, RewardUnavailable()
}

func (s *ExperienceRewardService) EnableReward(merchantID, id uint, switchEnabled bool) (model.ExperienceReward, error) {
	var out model.ExperienceReward
	for attempt := 0; attempt < 3; attempt++ {
		err := s.db.Transaction(func(tx *gorm.DB) error {
			var target model.ExperienceReward
			if err := tx.Where("id = ? AND merchant_id = ?", id, merchantID).First(&target).Error; err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					return rewardErr(404, "reward_not_found", "奖励不存在")
				}
				return err
			}
			ids := []uint{id}
			var current model.ExperienceReward
			cerr := tx.Where("merchant_id = ? AND store_id = ? AND enabled = ?", merchantID, target.StoreID, true).First(&current).Error
			if cerr == nil && current.ID != id {
				ids = append(ids, current.ID)
			} else if cerr != nil && !errors.Is(cerr, gorm.ErrRecordNotFound) {
				return cerr
			}
			sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
			locked := map[uint]model.ExperienceReward{}
			for _, lockID := range ids {
				var row model.ExperienceReward
				if err := s.locking(tx).Where("id = ? AND merchant_id = ?", lockID, merchantID).First(&row).Error; err != nil {
					return err
				}
				locked[lockID] = row
			}
			target = locked[id]
			var enabledRows []model.ExperienceReward
			if err := tx.Where("merchant_id = ? AND store_id = ? AND enabled = ?", merchantID, target.StoreID, true).Find(&enabledRows).Error; err != nil {
				return err
			}
			if len(enabledRows) > 1 {
				return rewardErr(409, "reward_switch_conflict", "门店存在多个启用奖励，请刷新后处理")
			}
			if len(enabledRows) == 1 && enabledRows[0].ID == id {
				out = target
				return nil
			}
			if len(enabledRows) == 1 {
				other := enabledRows[0]
				if _, ok := locked[other.ID]; !ok {
					return rewardErr(409, "reward_switch_conflict", "启用奖励已变化，请刷新后重试")
				}
				if !switchEnabled {
					return rewardErr(409, "reward_already_enabled", fmt.Sprintf("当前启用奖励为「%s」，确认切换后再启用", other.Name))
				}
				now := s.NowUTC()
				if err := tx.Model(&model.ExperienceReward{}).Where("id = ?", other.ID).
					Updates(map[string]interface{}{"enabled": false, "updated_at": utcString(now)}).Error; err != nil {
					return err
				}
			}
			now := s.NowUTC()
			if err := tx.Model(&model.ExperienceReward{}).Where("id = ?", id).
				Updates(map[string]interface{}{"enabled": true, "updated_at": utcString(now)}).Error; err != nil {
				if isUniqueConflict(err) {
					return rewardErr(409, "reward_switch_conflict", "启用奖励已变化，请刷新后重试")
				}
				return err
			}
			return tx.First(&out, id).Error
		})
		if err == nil {
			return out, nil
		}
		if isDeadlock(err) && attempt < 2 {
			time.Sleep(time.Duration(attempt+1) * 20 * time.Millisecond)
			continue
		}
		if isDeadlock(err) {
			return out, rewardErr(409, "reward_switch_conflict", "切换冲突，请刷新后重试")
		}
		return out, err
	}
	return out, rewardErr(409, "reward_switch_conflict", "切换冲突，请刷新后重试")
}

func (s *ExperienceRewardService) DisableReward(merchantID, id uint) (model.ExperienceReward, error) {
	var out model.ExperienceReward
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var reward model.ExperienceReward
		if err := s.locking(tx).Where("id = ? AND merchant_id = ?", id, merchantID).First(&reward).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return rewardErr(404, "reward_not_found", "奖励不存在")
			}
			return err
		}
		now := s.NowUTC()
		if err := tx.Model(&model.ExperienceReward{}).Where("id = ?", id).
			Updates(map[string]interface{}{"enabled": false, "updated_at": utcString(now)}).Error; err != nil {
			return err
		}
		return tx.First(&out, id).Error
	})
	return out, err
}

// --- Merchant claim handling (owner + staff, merchant-level scope) ---

func (s *ExperienceRewardService) ListClaims(merchantID, storeID uint, status string, limit, offset int) ([]model.ExperienceRewardClaim, int64, error) {
	if err := s.expirePending(merchantID, storeID); err != nil {
		return nil, 0, err
	}
	if limit < 1 || limit > 100 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}
	query := s.db.Model(&model.ExperienceRewardClaim{}).Where("merchant_id = ?", merchantID)
	if storeID != 0 {
		query = query.Where("store_id = ?", storeID)
	}
	if status != "" {
		query = query.Where("status = ?", status)
	}
	var items []model.ExperienceRewardClaim
	if err := query.Order("created_at desc, id desc").Limit(limit).Offset(offset).Find(&items).Error; err != nil {
		return nil, 0, err
	}
	var pending int64
	pq := s.db.Model(&model.ExperienceRewardClaim{}).Where("merchant_id = ? AND status = ?", merchantID, "pending")
	if storeID != 0 {
		pq = pq.Where("store_id = ?", storeID)
	}
	_ = pq.Count(&pending).Error
	if items == nil {
		items = []model.ExperienceRewardClaim{}
	}
	return items, pending, nil
}

func (s *ExperienceRewardService) ClaimDetail(merchantID, id uint) (model.ExperienceRewardClaim, error) {
	var claim model.ExperienceRewardClaim
	if err := s.db.Where("id = ? AND merchant_id = ?", id, merchantID).First(&claim).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return claim, rewardErr(404, "claim_not_found", "申请不存在")
		}
		return claim, err
	}
	if err := s.expireClaim(&claim); err != nil {
		return claim, err
	}
	return claim, nil
}

func (s *ExperienceRewardService) handleClaim(merchantID, id, handlerID uint, handlerRole, action, reason string) (model.ExperienceRewardClaim, error) {
	var claim model.ExperienceRewardClaim
	now := s.NowUTC()
	updates := map[string]interface{}{
		"status": action, "status_changed_at": utcString(now), "updated_at": utcString(now),
		"handled_at": utcString(now), "handler_id": handlerID, "handler_role": handlerRole,
	}
	if action == "rejected" {
		updates["reject_reason"] = reason
	}
	result := s.db.Model(&model.ExperienceRewardClaim{}).
		Where("id = ? AND merchant_id = ? AND status = ? AND expires_at > ?", id, merchantID, "pending", utcString(now)).
		Updates(updates)
	if result.Error != nil {
		return claim, result.Error
	}
	if result.RowsAffected == 1 {
		if err := s.db.First(&claim, id).Error; err != nil {
			return claim, err
		}
		eventType := "reward_completed"
		if action == "rejected" {
			eventType = "reward_rejected"
		}
		s.recordEvent(claim.MerchantID, claim.StoreID, eventType)
		return claim, nil
	}
	claim, err := s.ClaimDetail(merchantID, id)
	if err != nil {
		return claim, err
	}
	if claim.Status == "expired" {
		return claim, rewardErr(409, "claim_expired", "申请已过期")
	}
	return claim, rewardErr(409, "already_handled", "申请已处理")
}

func (s *ExperienceRewardService) ConfirmClaim(merchantID, id, handlerID uint, handlerRole string) (model.ExperienceRewardClaim, error) {
	return s.handleClaim(merchantID, id, handlerID, handlerRole, "completed", "")
}
func (s *ExperienceRewardService) RejectClaim(merchantID, id, handlerID uint, handlerRole, reason string) (model.ExperienceRewardClaim, error) {
	reason = strings.TrimSpace(reason)
	if reason == "" || len([]rune(reason)) > 200 {
		return model.ExperienceRewardClaim{}, rewardErr(400, "invalid_reason", "拒绝原因需在 1–200 字之间")
	}
	return s.handleClaim(merchantID, id, handlerID, handlerRole, "rejected", reason)
}
