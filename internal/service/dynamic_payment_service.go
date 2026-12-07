package service

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"go-web-gin-health/internal/config"
	"go-web-gin-health/internal/model"
	"go-web-gin-health/internal/utils"
)

// ErrDynamicPaymentDisabled is returned whenever a dynamic-payment action is
// attempted without a real, authorized merchant account, certificates and an
// HTTPS callback domain. Callers must surface it as-is: the skeleton never
// fabricates a payment result, and the static-QR manual-confirm flow stays
// the fallback.
var ErrDynamicPaymentDisabled = errors.New("动态支付未启用：尚无真实商户号、证书与 HTTPS 回调域名，请继续使用静态收款码人工确认")

var ErrPaymentAmountMismatch = errors.New("支付金额与订单应付金额不一致")

type DynamicPaymentService struct {
	db  *gorm.DB
	cfg *config.Config
}

func NewDynamicPaymentService(cfg *config.Config, db *gorm.DB) *DynamicPaymentService {
	return &DynamicPaymentService{db: db, cfg: cfg}
}

type PaymentChannelInput struct {
	MchID        string `json:"mch_id"`
	AppID        string `json:"app_id"`
	CertSerialNo string `json:"cert_serial_no"`
	APIKey       string `json:"api_key"`
	PrivateKey   string `json:"private_key"`
	PlatformKey  string `json:"platform_key"`
	NotifyURL    string `json:"notify_url"`
	FeeRateBps   int    `json:"fee_rate_bps"`
	AuthStatus   string `json:"auth_status"`
	Enabled      bool   `json:"enabled"`
}

// PaymentChannelView is the only shape ever returned to clients: secrets are
// represented by presence flags and masked identifiers, never plaintext.
type PaymentChannelView struct {
	OwnerType      string `json:"owner_type"`
	MerchantID     *uint  `json:"merchant_id,omitempty"`
	Channel        string `json:"channel"`
	MchIDMasked    string `json:"mch_id_masked"`
	AppID          string `json:"app_id"`
	CertSerialNo   string `json:"cert_serial_no"`
	HasAPIKey      bool   `json:"has_api_key"`
	HasPrivateKey  bool   `json:"has_private_key"`
	HasPlatformKey bool   `json:"has_platform_key"`
	NotifyURL      string `json:"notify_url"`
	FeeRateBps     int    `json:"fee_rate_bps"`
	AuthStatus     string `json:"auth_status"`
	Enabled        bool   `json:"enabled"`
	Ready          bool   `json:"ready"`
	NotReadyReason string `json:"not_ready_reason,omitempty"`
}

func maskTail(value string) string {
	value = strings.TrimSpace(value)
	if len(value) <= 4 {
		if value == "" {
			return ""
		}
		return "****"
	}
	return "****" + value[len(value)-4:]
}

// channelReady reports whether a configuration could actually place dynamic
// payments. A skeleton configuration is never ready: readiness additionally
// requires an implemented channel adapter, which does not exist yet, so this
// intentionally stays false until the single-channel pilot lands.
func channelReady(cfg *model.MerchantPaymentChannel) (bool, string) {
	if cfg == nil {
		return false, "未配置商户号"
	}
	if !cfg.Enabled {
		return false, "渠道未启用"
	}
	if cfg.AuthStatus != model.PaymentAuthAuthorized {
		return false, "商户授权未完成"
	}
	if strings.TrimSpace(cfg.MchID) == "" || strings.TrimSpace(cfg.AppID) == "" {
		return false, "商户号或 AppID 未填写"
	}
	if cfg.APIKeyEncrypted == "" || cfg.PrivateKeyEncrypted == "" {
		return false, "证书或密钥未配置"
	}
	if !strings.HasPrefix(strings.ToLower(strings.TrimSpace(cfg.NotifyURL)), "https://") {
		return false, "回调地址必须是 HTTPS 域名"
	}
	return false, "渠道适配器未接入真实商户号试点，动态支付保持禁用"
}

func paymentChannelView(cfg *model.MerchantPaymentChannel) PaymentChannelView {
	ready, reason := channelReady(cfg)
	view := PaymentChannelView{Ready: ready, NotReadyReason: reason}
	if cfg == nil {
		return view
	}
	view.OwnerType = cfg.OwnerType
	view.MerchantID = cfg.MerchantID
	view.Channel = cfg.Channel
	view.MchIDMasked = maskTail(cfg.MchID)
	view.AppID = cfg.AppID
	view.CertSerialNo = cfg.CertSerialNo
	view.HasAPIKey = cfg.APIKeyEncrypted != ""
	view.HasPrivateKey = cfg.PrivateKeyEncrypted != ""
	view.HasPlatformKey = cfg.PlatformKeyEncrypted != ""
	view.NotifyURL = cfg.NotifyURL
	view.FeeRateBps = cfg.FeeRateBps
	view.AuthStatus = cfg.AuthStatus
	view.Enabled = cfg.Enabled
	return view
}

func validPaymentChannel(channel string) bool {
	return channel == model.PaymentChannelWechat || channel == model.PaymentChannelAlipay
}

func (s *DynamicPaymentService) findChannel(ownerType string, merchantID *uint, channel string) (*model.MerchantPaymentChannel, error) {
	var cfg model.MerchantPaymentChannel
	query := s.db.Where("owner_type = ? AND channel = ?", ownerType, channel)
	if merchantID == nil {
		query = query.Where("merchant_id IS NULL")
	} else {
		query = query.Where("merchant_id = ?", *merchantID)
	}
	if err := query.First(&cfg).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &cfg, nil
}

// GetChannel returns the masked view; an unconfigured channel returns an
// empty disabled view instead of an error so settings pages can render.
func (s *DynamicPaymentService) GetChannel(ownerType string, merchantID *uint, channel string) (PaymentChannelView, error) {
	if !validPaymentChannel(channel) {
		return PaymentChannelView{}, errors.New("不支持的支付渠道")
	}
	cfg, err := s.findChannel(ownerType, merchantID, channel)
	if err != nil {
		return PaymentChannelView{}, err
	}
	if cfg == nil {
		view := PaymentChannelView{OwnerType: ownerType, MerchantID: merchantID, Channel: channel, AuthStatus: model.PaymentAuthPending}
		_, view.NotReadyReason = channelReady(nil)
		return view, nil
	}
	return paymentChannelView(cfg), nil
}

// SaveChannel upserts one owner's channel configuration. Secret fields are
// write-only: empty means keep the stored ciphertext. Enabling a channel or
// marking it authorized is recorded, but readiness stays false (see
// channelReady), so saving can never silently activate real payments.
func (s *DynamicPaymentService) SaveChannel(ownerType string, merchantID *uint, channel string, input PaymentChannelInput) (PaymentChannelView, error) {
	if !validPaymentChannel(channel) {
		return PaymentChannelView{}, errors.New("不支持的支付渠道")
	}
	if input.AuthStatus != "" && input.AuthStatus != model.PaymentAuthPending &&
		input.AuthStatus != model.PaymentAuthAuthorized && input.AuthStatus != model.PaymentAuthRevoked {
		return PaymentChannelView{}, errors.New("授权状态不合法")
	}
	if input.FeeRateBps < 0 || input.FeeRateBps > 10000 {
		return PaymentChannelView{}, errors.New("费率不合法")
	}
	encrypt := func(plain string) (string, error) {
		if strings.TrimSpace(plain) == "" {
			return "", nil
		}
		return utils.EncryptString(s.cfg.AESSecret, plain)
	}
	apiKey, err := encrypt(input.APIKey)
	if err != nil {
		return PaymentChannelView{}, err
	}
	privateKey, err := encrypt(input.PrivateKey)
	if err != nil {
		return PaymentChannelView{}, err
	}
	platformKey, err := encrypt(input.PlatformKey)
	if err != nil {
		return PaymentChannelView{}, err
	}

	var saved model.MerchantPaymentChannel
	err = s.db.Transaction(func(tx *gorm.DB) error {
		existing, err := s.findChannelTx(tx, ownerType, merchantID, channel)
		if err != nil {
			return err
		}
		now := time.Now()
		if existing == nil {
			existing = &model.MerchantPaymentChannel{OwnerType: ownerType, MerchantID: merchantID, Channel: channel, AuthStatus: model.PaymentAuthPending}
		}
		existing.MchID = strings.TrimSpace(input.MchID)
		existing.AppID = strings.TrimSpace(input.AppID)
		existing.CertSerialNo = strings.TrimSpace(input.CertSerialNo)
		if apiKey != "" {
			existing.APIKeyEncrypted = apiKey
		}
		if privateKey != "" {
			existing.PrivateKeyEncrypted = privateKey
		}
		if platformKey != "" {
			existing.PlatformKeyEncrypted = platformKey
		}
		existing.NotifyURL = strings.TrimSpace(input.NotifyURL)
		existing.FeeRateBps = input.FeeRateBps
		if input.AuthStatus != "" {
			existing.AuthStatus = input.AuthStatus
			if input.AuthStatus == model.PaymentAuthAuthorized && existing.AuthorizedAt == nil {
				existing.AuthorizedAt = &now
			}
			if input.AuthStatus == model.PaymentAuthRevoked {
				existing.Enabled = false
			}
		}
		if existing.AuthStatus != model.PaymentAuthRevoked {
			existing.Enabled = input.Enabled
		}
		if err := tx.Save(existing).Error; err != nil {
			return err
		}
		saved = *existing
		return nil
	})
	if err != nil {
		return PaymentChannelView{}, err
	}
	return paymentChannelView(&saved), nil
}

func (s *DynamicPaymentService) findChannelTx(tx *gorm.DB, ownerType string, merchantID *uint, channel string) (*model.MerchantPaymentChannel, error) {
	var cfg model.MerchantPaymentChannel
	query := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("owner_type = ? AND channel = ?", ownerType, channel)
	if merchantID == nil {
		query = query.Where("merchant_id IS NULL")
	} else {
		query = query.Where("merchant_id = ?", *merchantID)
	}
	if err := query.First(&cfg).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &cfg, nil
}

func newPaymentNo() string {
	buf := make([]byte, 8)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Sprintf("PAY%d", time.Now().UnixNano())
	}
	return "PAY" + time.Now().Format("20060102150405") + strings.ToUpper(hex.EncodeToString(buf))
}

// CreateIntent creates (or idempotently returns) a payment attempt for an
// order. Customer store orders use the merchant's own channel; subscription
// orders use the platform channel, so both flows share this model while
// funds always settle to the account owner. Creation is refused while the
// channel is not ready, so no attempt can pretend to be payable.
func (s *DynamicPaymentService) CreateIntent(merchantID uint, orderNo, channel, idempotencyKey string) (*model.PaymentIntent, error) {
	if !validPaymentChannel(channel) {
		return nil, errors.New("不支持的支付渠道")
	}
	if strings.TrimSpace(idempotencyKey) == "" {
		return nil, errors.New("缺少幂等键")
	}
	var intent model.PaymentIntent
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var existing model.PaymentIntent
		if err := tx.Where("idempotency_key = ?", idempotencyKey).First(&existing).Error; err == nil {
			if existing.OrderNo != orderNo || existing.Channel != channel {
				return errors.New("幂等键已被其他支付请求使用")
			}
			intent = existing
			return nil
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}

		var order model.Order
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("order_no = ?", orderNo).First(&order).Error; err != nil {
			return errors.New("订单不存在")
		}
		if order.MerchantID == nil || *order.MerchantID != merchantID {
			return errors.New("订单不存在")
		}
		if order.PaidAt != nil {
			return errors.New("订单已付款")
		}
		if order.TotalAmount <= 0 {
			return errors.New("订单金额不合法")
		}
		ownerType := model.PaymentOwnerMerchant
		var ownerMerchantID *uint
		if order.OrderType == "merchant_subscription" {
			ownerType = model.PaymentOwnerPlatform
		} else if order.OrderType == "store_order" {
			ownerMerchantID = &merchantID
		} else {
			return errors.New("该订单类型不支持动态支付")
		}
		cfg, err := s.findChannelTx(tx, ownerType, ownerMerchantID, channel)
		if err != nil {
			return err
		}
		if ready, _ := channelReady(cfg); !ready {
			return ErrDynamicPaymentDisabled
		}
		var active int64
		if err := tx.Model(&model.PaymentIntent{}).
			Where("order_id = ? AND status IN ?", order.ID, []string{model.PaymentIntentCreated, model.PaymentIntentProcessing, model.PaymentIntentUnknown}).
			Count(&active).Error; err != nil {
			return err
		}
		if active > 0 {
			return errors.New("该订单已有进行中的支付尝试")
		}
		expires := time.Now().Add(10 * time.Minute)
		intent = model.PaymentIntent{
			PaymentNo: newPaymentNo(), OrderID: order.ID, OrderNo: order.OrderNo,
			OrderType: order.OrderType, OwnerType: ownerType, MerchantID: &merchantID,
			Channel: channel, AmountCents: order.TotalAmount,
			Status: model.PaymentIntentCreated, IdempotencyKey: idempotencyKey, ExpiresAt: &expires,
		}
		if cfg != nil {
			intent.ChannelConfigID = &cfg.ID
			intent.MchID = cfg.MchID
		}
		return tx.Create(&intent).Error
	})
	if err != nil {
		return nil, err
	}
	return &intent, nil
}

// TransitionIntent moves an attempt through the state machine with amount
// verification. It is the single entry future verified callbacks and active
// queries must use; unverified callers cannot reach succeeded.
func (s *DynamicPaymentService) TransitionIntent(paymentNo, to string, amountCents int64, channelTradeNo string) (*model.PaymentIntent, error) {
	var intent model.PaymentIntent
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("payment_no = ?", paymentNo).First(&intent).Error; err != nil {
			return errors.New("支付单不存在")
		}
		if amountCents != intent.AmountCents {
			return ErrPaymentAmountMismatch
		}
		if !model.ValidPaymentIntentTransition(intent.Status, to) {
			return fmt.Errorf("支付状态不允许从 %s 变更为 %s", intent.Status, to)
		}
		if intent.Status == to {
			return nil // idempotent re-delivery
		}
		intent.Status = to
		if channelTradeNo != "" {
			intent.ChannelTradeNo = channelTradeNo
		}
		if to == model.PaymentIntentSucceeded {
			now := time.Now()
			intent.PaidAt = &now
		}
		return tx.Save(&intent).Error
	})
	if err != nil {
		return nil, err
	}
	return &intent, nil
}

// HandleCallback is the callback-verification entry skeleton. No channel
// adapter is implemented, so every callback is rejected as disabled and no
// order is ever marked paid from here.
func (s *DynamicPaymentService) HandleCallback(channel string, _ []byte) error {
	if !validPaymentChannel(channel) {
		return errors.New("不支持的支付渠道")
	}
	return ErrDynamicPaymentDisabled
}

// QueryIntent is the active-query skeleton: disabled until a real channel
// adapter exists.
func (s *DynamicPaymentService) QueryIntent(merchantID uint, paymentNo string) (*model.PaymentIntent, error) {
	intent, err := s.getIntent(merchantID, paymentNo)
	if err != nil {
		return nil, err
	}
	if model.PaymentIntentTerminal(intent.Status) {
		return intent, nil
	}
	return nil, ErrDynamicPaymentDisabled
}

// RefundIntent is the dynamic-refund skeleton. Existing manual-record and
// Alipay refund paths are untouched; this never fabricates a refund result.
func (s *DynamicPaymentService) RefundIntent(merchantID uint, paymentNo string, amountCents int64) error {
	intent, err := s.getIntent(merchantID, paymentNo)
	if err != nil {
		return err
	}
	if amountCents <= 0 || amountCents > intent.AmountCents {
		return ErrPaymentAmountMismatch
	}
	return ErrDynamicPaymentDisabled
}

func (s *DynamicPaymentService) getIntent(merchantID uint, paymentNo string) (*model.PaymentIntent, error) {
	var intent model.PaymentIntent
	if err := s.db.Where("payment_no = ? AND merchant_id = ?", paymentNo, merchantID).First(&intent).Error; err != nil {
		return nil, errors.New("支付单不存在")
	}
	return &intent, nil
}

type PaymentReconciliationSummary struct {
	OwnerType       string `json:"owner_type"`
	Channel         string `json:"channel"`
	IntentCount     int64  `json:"intent_count"`
	SucceededCount  int64  `json:"succeeded_count"`
	SucceededCents  int64  `json:"succeeded_cents"`
	UnknownCount    int64  `json:"unknown_count"`
	Source          string `json:"source"`
	ChannelBillNote string `json:"channel_bill_note"`
}

// ReconciliationSummary aggregates local payment attempts only. It is not a
// channel bill: fees, settlement amounts and arrival dates require the real
// channel bill import, which stays disabled with the adapter.
func (s *DynamicPaymentService) ReconciliationSummary(ownerType string, merchantID *uint, channel string) (PaymentReconciliationSummary, error) {
	if !validPaymentChannel(channel) {
		return PaymentReconciliationSummary{}, errors.New("不支持的支付渠道")
	}
	summary := PaymentReconciliationSummary{
		OwnerType: ownerType, Channel: channel, Source: "系统记录",
		ChannelBillNote: "仅本地支付单汇总，未接入渠道账单，不含手续费与结算到账信息",
	}
	base := s.db.Model(&model.PaymentIntent{}).Where("owner_type = ? AND channel = ?", ownerType, channel)
	if merchantID != nil {
		base = base.Where("merchant_id = ?", *merchantID)
	}
	if err := base.Count(&summary.IntentCount).Error; err != nil {
		return summary, err
	}
	if err := base.Session(&gorm.Session{}).Where("status = ?", model.PaymentIntentSucceeded).Count(&summary.SucceededCount).Error; err != nil {
		return summary, err
	}
	var cents *int64
	if err := base.Session(&gorm.Session{}).Where("status = ?", model.PaymentIntentSucceeded).
		Select("COALESCE(SUM(amount_cents),0)").Scan(&cents).Error; err != nil {
		return summary, err
	}
	if cents != nil {
		summary.SucceededCents = *cents
	}
	if err := base.Session(&gorm.Session{}).Where("status = ?", model.PaymentIntentUnknown).Count(&summary.UnknownCount).Error; err != nil {
		return summary, err
	}
	return summary, nil
}
