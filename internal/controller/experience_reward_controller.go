package controller

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"go-web-gin-health/internal/model"
	"go-web-gin-health/internal/service"
	"go-web-gin-health/internal/utils"
)

type ExperienceRewardController struct {
	svc *service.ExperienceRewardService
	mu  sync.Mutex
	hit map[string][]time.Time
}

func NewExperienceRewardController(svc *service.ExperienceRewardService) *ExperienceRewardController {
	return &ExperienceRewardController{svc: svc, hit: map[string][]time.Time{}}
}

func rewardFail(c *gin.Context, err error) {
	var re *service.RewardError
	if errors.As(err, &re) {
		c.JSON(re.Status, gin.H{"code": re.Status, "message": re.Message, "data": gin.H{"error_code": re.Code}})
		return
	}
	utils.Error(c, http.StatusInternalServerError, "操作失败，请稍后重试")
}
func rewardCreated(c *gin.Context, data interface{}) {
	c.JSON(http.StatusCreated, gin.H{"code": 0, "message": "success", "data": data})
}
func maskPhone(phone *string) string {
	if phone == nil || *phone == "" {
		return ""
	}
	v := *phone
	if len(v) >= 4 {
		return "***" + v[len(v)-4:]
	}
	return "***"
}
func rewardView(r model.ExperienceReward) gin.H {
	return gin.H{
		"id": r.ID, "merchant_id": r.MerchantID, "store_id": r.StoreID, "name": r.Name,
		"image_url": stringOrEmpty(r.ImageURL), "description": r.Description,
		"conditions": r.Conditions, "fulfil_note": r.FulfilNote,
		"valid_from": r.ValidFrom, "valid_to": r.ValidTo,
		"claim_valid_days": r.ClaimValidDays, "enabled": r.Enabled,
		"created_at": r.CreatedAt, "updated_at": r.UpdatedAt,
	}
}
func customerClaimView(claim model.ExperienceRewardClaim, storeName string) gin.H {
	return gin.H{
		"id": claim.ID, "reward_id": claim.RewardID, "store_id": claim.StoreID, "store_name": storeName,
		"status": claim.Status, "reward_name": claim.RewardNameSnapshot,
		"description": claim.RewardDescriptionSnapshot, "image_url": claim.RewardImageURLSnapshot,
		"conditions": claim.RewardConditionsSnapshot, "fulfil_note": claim.RewardFulfilNoteSnapshot,
		"phone_tail": maskPhone(claim.Phone), "expires_at": claim.ExpiresAt,
		"created_at": claim.CreatedAt, "status_changed_at": claim.StatusChangedAt,
		"reject_reason": stringOrEmpty(claim.RejectReason),
		"caliber":       "商家线下交付后手动确认，不代表系统自动核销",
	}
}
func merchantClaimView(claim model.ExperienceRewardClaim, detail bool) gin.H {
	phone := maskPhone(claim.Phone)
	if detail && claim.Status == "pending" && claim.Phone != nil {
		phone = *claim.Phone
	}
	return gin.H{
		"id": claim.ID, "reward_id": claim.RewardID, "store_id": claim.StoreID,
		"status": claim.Status, "reward_name": claim.RewardNameSnapshot,
		"description": claim.RewardDescriptionSnapshot, "image_url": claim.RewardImageURLSnapshot,
		"conditions": claim.RewardConditionsSnapshot, "fulfil_note": claim.RewardFulfilNoteSnapshot,
		"phone": phone, "expires_at": claim.ExpiresAt, "created_at": claim.CreatedAt,
		"status_changed_at": claim.StatusChangedAt, "handled_at": claim.HandledAt,
		"handler_id": claim.HandlerID, "handler_role": stringOrEmpty(claim.HandlerRole),
		"reject_reason": stringOrEmpty(claim.RejectReason),
		"scope_note":    "店员当前为商家级范围（可处理本商家全部门店），尚无店员门店级隔离",
	}
}

func (ctl *ExperienceRewardController) PublicReward(c *gin.Context) {
	storeID, err := strconv.ParseUint(c.Param("storeId"), 10, 32)
	if err != nil || storeID == 0 {
		utils.Error(c, http.StatusBadRequest, "门店编号无效")
		return
	}
	store, reward, err := ctl.svc.PublicReward(uint(storeID))
	if err != nil {
		rewardFail(c, err)
		return
	}
	var rewardData interface{}
	if reward != nil {
		rewardData = rewardView(*reward)
	}
	utils.Success(c, gin.H{"store_id": store.ID, "store_name": store.Name, "reward": rewardData})
}

func (ctl *ExperienceRewardController) CreateClaim(c *gin.Context) {
	storeID, err := strconv.ParseUint(c.Param("storeId"), 10, 32)
	if err != nil || storeID == 0 {
		utils.Error(c, http.StatusBadRequest, "门店编号无效")
		return
	}
	var req struct {
		RewardID       uint   `json:"reward_id"`
		IdempotencyKey string `json:"idempotency_key"`
		Phone          string `json:"phone"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Error(c, http.StatusBadRequest, "申请参数无效")
		return
	}
	claim, token, replayed, err := ctl.svc.CreateClaim(uint(storeID), req.RewardID, req.IdempotencyKey, req.Phone)
	if err != nil {
		rewardFail(c, err)
		return
	}
	_, store, _ := ctl.svc.ClaimStatus(token)
	data := gin.H{"claim": customerClaimView(claim, store.Name), "claim_token": token, "replayed": replayed}
	if replayed {
		utils.Success(c, data)
		return
	}
	rewardCreated(c, data)
}

// allowTokenLookup limits by IP + token hash (never logs either value raw
// beyond the hash bucket key kept in memory).
func (ctl *ExperienceRewardController) allowTokenLookup(c *gin.Context, token string) bool {
	sum := sha256.Sum256([]byte(token))
	key := c.ClientIP() + "|" + hex.EncodeToString(sum[:8])
	now := time.Now()
	ctl.mu.Lock()
	defer ctl.mu.Unlock()
	cutoff := now.Add(-time.Minute)
	kept := ctl.hit[key][:0]
	for _, t := range ctl.hit[key] {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}
	if len(kept) >= 30 {
		ctl.hit[key] = kept
		return false
	}
	ctl.hit[key] = append(kept, now)
	if len(ctl.hit) > 10000 {
		ctl.hit = map[string][]time.Time{key: ctl.hit[key]}
	}
	return true
}

func (ctl *ExperienceRewardController) ClaimStatus(c *gin.Context) {
	var req struct {
		ClaimToken string `json:"claim_token"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.ClaimToken) == "" {
		utils.Error(c, http.StatusBadRequest, "请提供申请凭证")
		return
	}
	if !ctl.allowTokenLookup(c, req.ClaimToken) {
		utils.Error(c, http.StatusTooManyRequests, "查询过于频繁，请稍后重试")
		return
	}
	claim, store, err := ctl.svc.ClaimStatus(req.ClaimToken)
	if err != nil {
		rewardFail(c, err)
		return
	}
	utils.Success(c, gin.H{"claim": customerClaimView(claim, store.Name)})
}

func (ctl *ExperienceRewardController) CancelClaim(c *gin.Context) {
	var req struct {
		ClaimToken string `json:"claim_token"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.ClaimToken) == "" {
		utils.Error(c, http.StatusBadRequest, "请提供申请凭证")
		return
	}
	if !ctl.allowTokenLookup(c, req.ClaimToken) {
		utils.Error(c, http.StatusTooManyRequests, "操作过于频繁，请稍后重试")
		return
	}
	claim, store, err := ctl.svc.CancelClaim(req.ClaimToken)
	if err != nil {
		rewardFail(c, err)
		return
	}
	utils.Success(c, gin.H{"claim": customerClaimView(claim, store.Name)})
}

// --- Merchant ---

type rewardRequest struct {
	StoreID        uint   `json:"store_id"`
	Name           string `json:"name"`
	ImageURL       string `json:"image_url"`
	Description    string `json:"description"`
	Conditions     string `json:"conditions"`
	FulfilNote     string `json:"fulfil_note"`
	ValidFrom      string `json:"valid_from"`
	ValidTo        string `json:"valid_to"`
	ClaimValidDays int    `json:"claim_valid_days"`
}

func parseRewardTime(raw string) (model.NullUTCTime, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return model.NullUTCTime{}, nil
	}
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return model.NullUTCTime{}, err
	}
	return model.NullUTCTime{Time: t.UTC().Truncate(time.Millisecond), Valid: true}, nil
}
func (req rewardRequest) input() (service.RewardInput, error) {
	from, err := parseRewardTime(req.ValidFrom)
	if err != nil {
		return service.RewardInput{}, err
	}
	to, err := parseRewardTime(req.ValidTo)
	if err != nil {
		return service.RewardInput{}, err
	}
	image := strings.TrimSpace(req.ImageURL)
	var imagePtr *string
	if image != "" {
		u, err := url.Parse(image)
		if err != nil || u.User != nil || !((u.Scheme == "http" || u.Scheme == "https") && u.Host != "" || strings.HasPrefix(image, "/uploads/")) {
			return service.RewardInput{}, errors.New("invalid image")
		}
		imagePtr = &image
	}
	days := req.ClaimValidDays
	if days == 0 {
		days = 7
	}
	return service.RewardInput{
		StoreID: req.StoreID, Name: req.Name, ImageURL: imagePtr,
		Description: strings.TrimSpace(req.Description), Conditions: strings.TrimSpace(req.Conditions),
		FulfilNote: strings.TrimSpace(req.FulfilNote), ValidFrom: from, ValidTo: to, ClaimValidDays: days,
	}, nil
}

func (ctl *ExperienceRewardController) ListRewards(c *gin.Context) {
	if !requireExperienceOwner(c) {
		return
	}
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}
	var storeID uint
	if raw := c.Query("store_id"); raw != "" {
		id, err := strconv.ParseUint(raw, 10, 32)
		if err != nil || id == 0 {
			utils.Error(c, http.StatusBadRequest, "门店编号无效")
			return
		}
		storeID = uint(id)
	}
	items, err := ctl.svc.ListRewards(merchantID, storeID)
	if err != nil {
		rewardFail(c, err)
		return
	}
	views := make([]gin.H, 0, len(items))
	for _, item := range items {
		views = append(views, rewardView(item))
	}
	utils.Success(c, gin.H{"items": views})
}

func (ctl *ExperienceRewardController) CreateReward(c *gin.Context) {
	if !requireExperienceOwner(c) {
		return
	}
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}
	var req rewardRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Error(c, http.StatusBadRequest, "奖励配置无效")
		return
	}
	in, err := req.input()
	if err != nil {
		utils.Error(c, http.StatusBadRequest, "奖励时间或图片地址无效（时间须带时区偏移）")
		return
	}
	reward, err := ctl.svc.CreateReward(merchantID, in)
	if err != nil {
		rewardFail(c, err)
		return
	}
	rewardCreated(c, gin.H{"reward": rewardView(reward)})
}

func (ctl *ExperienceRewardController) UpdateReward(c *gin.Context) {
	if !requireExperienceOwner(c) {
		return
	}
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil || id == 0 {
		utils.Error(c, http.StatusBadRequest, "奖励编号无效")
		return
	}
	var req rewardRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Error(c, http.StatusBadRequest, "奖励配置无效")
		return
	}
	in, err := req.input()
	if err != nil {
		utils.Error(c, http.StatusBadRequest, "奖励时间或图片地址无效（时间须带时区偏移）")
		return
	}
	reward, err := ctl.svc.UpdateReward(merchantID, uint(id), in)
	if err != nil {
		rewardFail(c, err)
		return
	}
	utils.Success(c, gin.H{"reward": rewardView(reward)})
}

func (ctl *ExperienceRewardController) EnableReward(c *gin.Context) {
	if !requireExperienceOwner(c) {
		return
	}
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil || id == 0 {
		utils.Error(c, http.StatusBadRequest, "奖励编号无效")
		return
	}
	var req struct {
		Switch bool `json:"switch"`
	}
	_ = c.ShouldBindJSON(&req)
	reward, err := ctl.svc.EnableReward(merchantID, uint(id), req.Switch)
	if err != nil {
		rewardFail(c, err)
		return
	}
	utils.Success(c, gin.H{"reward": rewardView(reward)})
}

func (ctl *ExperienceRewardController) DisableReward(c *gin.Context) {
	if !requireExperienceOwner(c) {
		return
	}
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil || id == 0 {
		utils.Error(c, http.StatusBadRequest, "奖励编号无效")
		return
	}
	reward, err := ctl.svc.DisableReward(merchantID, uint(id))
	if err != nil {
		rewardFail(c, err)
		return
	}
	utils.Success(c, gin.H{"reward": rewardView(reward)})
}

func (ctl *ExperienceRewardController) ListClaims(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}
	var storeID uint
	if raw := c.Query("store_id"); raw != "" {
		id, err := strconv.ParseUint(raw, 10, 32)
		if err != nil || id == 0 {
			utils.Error(c, http.StatusBadRequest, "门店编号无效")
			return
		}
		storeID = uint(id)
	}
	status := c.Query("status")
	if status != "" && status != "pending" && status != "completed" && status != "rejected" && status != "cancelled" && status != "expired" {
		utils.Error(c, http.StatusBadRequest, "状态无效")
		return
	}
	limit, _ := strconv.Atoi(c.Query("limit"))
	offset, _ := strconv.Atoi(c.Query("offset"))
	items, pending, err := ctl.svc.ListClaims(merchantID, storeID, status, limit, offset)
	if err != nil {
		rewardFail(c, err)
		return
	}
	views := make([]gin.H, 0, len(items))
	for _, item := range items {
		views = append(views, merchantClaimView(item, false))
	}
	utils.Success(c, gin.H{"items": views, "pending_count": pending,
		"scope_note": "店员当前为商家级范围（可处理本商家全部门店），尚无店员门店级隔离"})
}

func (ctl *ExperienceRewardController) ClaimDetail(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil || id == 0 {
		utils.Error(c, http.StatusBadRequest, "申请编号无效")
		return
	}
	claim, err := ctl.svc.ClaimDetail(merchantID, uint(id))
	if err != nil {
		rewardFail(c, err)
		return
	}
	utils.Success(c, gin.H{"claim": merchantClaimView(claim, true)})
}

func (ctl *ExperienceRewardController) ConfirmClaim(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil || id == 0 {
		utils.Error(c, http.StatusBadRequest, "申请编号无效")
		return
	}
	claim, err := ctl.svc.ConfirmClaim(merchantID, uint(id), c.GetUint("user_id"), c.GetString("role"))
	if err != nil {
		rewardFail(c, err)
		return
	}
	utils.Success(c, gin.H{"claim": merchantClaimView(claim, true)})
}

func (ctl *ExperienceRewardController) RejectClaim(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil || id == 0 {
		utils.Error(c, http.StatusBadRequest, "申请编号无效")
		return
	}
	var req struct {
		Reason string `json:"reason"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Error(c, http.StatusBadRequest, "请填写拒绝原因")
		return
	}
	claim, err := ctl.svc.RejectClaim(merchantID, uint(id), c.GetUint("user_id"), c.GetString("role"), req.Reason)
	if err != nil {
		rewardFail(c, err)
		return
	}
	utils.Success(c, gin.H{"claim": merchantClaimView(claim, true)})
}
