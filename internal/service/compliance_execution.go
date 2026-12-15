package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"go-web-gin-health/internal/model"
)

// DataExitExecutionConfirmText must be typed by the super-admin before a
// cancellation / data-deletion request is actually executed. Nothing is
// deleted automatically: filing a request, previewing, or the passage of
// time never triggers execution.
const DataExitExecutionConfirmText = "确认执行删除"

type DataExitExecutionPlan struct {
	TicketID         uint   `json:"ticket_id"`
	MerchantID       uint   `json:"merchant_id"`
	RequestType      string `json:"request_type"`
	Stores           int64  `json:"stores"`
	Users            int64  `json:"users"`
	CustomerProfiles int64  `json:"customer_profiles"`
	CouponsPII       int64  `json:"coupons_pii"`
	OrdersPII        int64  `json:"orders_pii"`
	GroupBuyLinks    int64  `json:"group_buy_links"`
	ConfirmText      string `json:"confirm_text"`
	RetainedNote     string `json:"retained_note"`
}

func dataExitRequestTypeOf(ticket model.SupportTicket) string {
	for requestType, spec := range dataExitRequestTypes {
		if ticket.Title == spec.Title {
			return requestType
		}
	}
	return ""
}

func countWhere(db *gorm.DB, modelValue interface{}, query string, args ...interface{}) (int64, error) {
	var n int64
	err := db.Model(modelValue).Where(query, args...).Count(&n).Error
	return n, err
}

func dataExitPlan(db *gorm.DB, ticket model.SupportTicket) (DataExitExecutionPlan, error) {
	requestType := dataExitRequestTypeOf(ticket)
	if requestType != "account_cancellation" && requestType != "data_deletion" {
		return DataExitExecutionPlan{}, errors.New("该申请类型不支持删除执行（导出申请请人工处理）")
	}
	if ticket.Status != "open" && ticket.Status != "in_progress" {
		return DataExitExecutionPlan{}, errors.New("该申请已处理，不能重复执行")
	}
	plan := DataExitExecutionPlan{
		TicketID: ticket.ID, MerchantID: ticket.MerchantID, RequestType: requestType,
		ConfirmText:  DataExitExecutionConfirmText,
		RetainedNote: "依法须保留的审计、同意、合同、发票与交易金额记录隔离保存并限制使用，不随本次执行删除；订单仅匿名化个人信息，金额与商品等财务字段保留。",
	}
	var err error
	if plan.Stores, err = countWhere(db, &model.Store{}, "merchant_id = ?", ticket.MerchantID); err != nil {
		return plan, err
	}
	if plan.Users, err = countWhere(db, &model.User{}, "merchant_id = ?", ticket.MerchantID); err != nil {
		return plan, err
	}
	if plan.CustomerProfiles, err = countWhere(db, &model.CustomerProfile{}, "merchant_id = ?", ticket.MerchantID); err != nil {
		return plan, err
	}
	if plan.CouponsPII, err = countWhere(db, &model.ReferralCoupon{}, "merchant_id = ? AND (owner_phone <> '' OR remark <> '')", ticket.MerchantID); err != nil {
		return plan, err
	}
	if plan.OrdersPII, err = countWhere(db, &model.Order{}, "merchant_id = ? AND (customer_phone <> '' OR customer_note <> '' OR customer_review <> '' OR share_code <> '' OR customer_access_token_hash <> '')", ticket.MerchantID); err != nil {
		return plan, err
	}
	if plan.GroupBuyLinks, err = countWhere(db, &model.MerchantGroupBuyLink{}, "merchant_id = ?", ticket.MerchantID); err != nil {
		return plan, err
	}
	return plan, nil
}

// PreviewDataExitExecution is read-only: it reports what an execution
// would touch and changes nothing.
func (s *MerchantService) PreviewDataExitExecution(ticketID uint) (DataExitExecutionPlan, error) {
	var ticket model.SupportTicket
	if err := s.db.First(&ticket, ticketID).Error; err != nil {
		return DataExitExecutionPlan{}, errors.New("申请工单不存在")
	}
	return dataExitPlan(s.db, ticket)
}

// ExecuteDataExit performs the actual deletion/anonymization for a
// reviewed cancellation or data-deletion request. Super-admin only (route
// mapping), explicit confirm text, and preview counts must still match.
func (s *MerchantService) ExecuteDataExit(ticketID uint, confirmText string, expected DataExitExecutionPlan, audit AuditEvent) (DataExitExecutionPlan, error) {
	if strings.TrimSpace(confirmText) != DataExitExecutionConfirmText {
		return DataExitExecutionPlan{}, fmt.Errorf("请完整输入“%s”确认执行", DataExitExecutionConfirmText)
	}
	var plan DataExitExecutionPlan
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var ticket model.SupportTicket
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&ticket, ticketID).Error; err != nil {
			return errors.New("申请工单不存在")
		}
		var merchant model.Merchant
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&merchant, ticket.MerchantID).Error; err != nil {
			return errors.New("商家信息不存在")
		}
		current, err := dataExitPlan(tx, ticket)
		if err != nil {
			return err
		}
		if current.Stores != expected.Stores || current.Users != expected.Users ||
			current.CustomerProfiles != expected.CustomerProfiles || current.CouponsPII != expected.CouponsPII ||
			current.OrdersPII != expected.OrdersPII || current.GroupBuyLinks != expected.GroupBuyLinks {
			return errors.New("数据已变化，请重新预览后再执行")
		}
		plan = current
		mid := ticket.MerchantID

		var users []model.User
		if err := tx.Where("merchant_id = ?", mid).Find(&users).Error; err != nil {
			return err
		}
		for _, u := range users {
			if err := tx.Model(&model.User{}).Where("id = ?", u.ID).Updates(map[string]interface{}{
				"status": "disabled", "phone": fmt.Sprintf("deleted-%d", u.ID),
				"email":        fmt.Sprintf("deleted-%d@deleted.invalid", u.ID),
				"display_name": "", "password_hash": "", "reset_token": "", "bound_devices": "",
			}).Error; err != nil {
				return err
			}
		}
		var stores []model.Store
		if err := tx.Where("merchant_id = ?", mid).Find(&stores).Error; err != nil {
			return err
		}
		for _, st := range stores {
			if err := tx.Model(&model.Store{}).Where("id = ?", st.ID).Updates(map[string]interface{}{
				"status": "inactive", "is_open": false, "name": fmt.Sprintf("已删除门店#%d", st.ID),
				"address": "", "contact_phone": "", "pause_reason": "",
			}).Error; err != nil {
				return err
			}
		}
		if err := tx.Where("merchant_id = ?", mid).Delete(&model.CustomerProfile{}).Error; err != nil {
			return err
		}
		if err := tx.Model(&model.ReferralCoupon{}).Where("merchant_id = ?", mid).
			Updates(map[string]interface{}{"owner_phone": "", "remark": ""}).Error; err != nil {
			return err
		}
		if err := tx.Model(&model.Order{}).Where("merchant_id = ?", mid).Updates(map[string]interface{}{
			"customer_phone": "", "customer_note": "", "merchant_note": "", "customer_review": "",
			"customer_rating": 0, "share_code": "", "customer_access_token_hash": "", "operation_logs": "",
		}).Error; err != nil {
			return err
		}
		if err := tx.Model(&model.MerchantGroupBuyLink{}).Where("merchant_id = ?", mid).
			Updates(map[string]interface{}{"enabled": false, "destination_url": ""}).Error; err != nil {
			return err
		}
		if err := tx.Model(&model.Merchant{}).Where("id = ?", mid).Updates(map[string]interface{}{
			"status": "cancelled", "name": fmt.Sprintf("已注销商家#%d", mid),
			"contact_phone": "", "contact_email": "", "subscription_status": "inactive",
			"subscription_note": "", "subscription_pause_reason": "",
		}).Error; err != nil {
			return err
		}
		now := time.Now()
		reply := fmt.Sprintf("已执行删除/匿名化：门店%d、账号%d、顾客档案%d、优惠券个人信息%d、订单个人信息%d、团购链接%d。依法保留的审计、同意与交易金额记录隔离保存。", plan.Stores, plan.Users, plan.CustomerProfiles, plan.CouponsPII, plan.OrdersPII, plan.GroupBuyLinks)
		if err := tx.Model(&model.SupportTicket{}).Where("id = ?", ticket.ID).Updates(map[string]interface{}{
			"status": "resolved", "reply": reply, "replied_at": &now,
		}).Error; err != nil {
			return err
		}
		event := audit
		event.Input.Action = "merchant_data_exit_executed"
		event.Input.TargetType = "support_ticket"
		event.Input.TargetID = ticket.ID
		event.Input.MerchantID = &mid
		event.Input.Detail = map[string]interface{}{
			"request_type": plan.RequestType, "stores": plan.Stores, "users": plan.Users,
			"customer_profiles": plan.CustomerProfiles, "coupons_pii": plan.CouponsPII,
			"orders_pii": plan.OrdersPII, "group_buy_links": plan.GroupBuyLinks,
		}
		return AppendAuditTx(tx, event)
	})
	return plan, err
}

// --- Authorization revocation ---

const AuthorizationRevokeConfirmText = "撤销授权"

type MerchantAuthorization struct {
	Channel      string     `json:"channel"`
	Label        string     `json:"label"`
	Connected    bool       `json:"connected"`
	SyncStatus   string     `json:"sync_status"` // not_connected | link_enabled | stopped | not_opened
	EnabledLinks int64      `json:"enabled_links"`
	RevokedAt    *time.Time `json:"revoked_at,omitempty"`
	Note         string     `json:"note"`
}

var authorizationChannels = []struct {
	Channel, Label, GroupBuyChannel, Note string
}{
	{"douyin_group_buy", "抖音团购", GroupBuyChannelDouyin, "仅商家自填链接跳转与点击统计；抖音订单/核销数据未接入，无数据同步。撤销后停用本店抖音团购链接。"},
	{"meituan_group_buy", "美团团购", GroupBuyChannelMeituan, "仅商家自填链接跳转与点击统计；美团订单/核销数据未接入，无数据同步。撤销后停用本店美团团购链接。"},
	{"marketing_messages", "营销消息", "", "短信/微信营销未开通，不会发送营销消息。撤销记录将作为后续开通时的默认拒绝依据。"},
}

var (
	// ErrAuthorizationForbidden: actor is not the merchant admin of a
	// verifiable merchant. Subscription state never blocks revocation.
	ErrAuthorizationForbidden = errors.New("无权操作该商家的授权")
	// ErrAuthorizationInvalid: bad channel / confirm text / missing merchant.
	ErrAuthorizationInvalid = errors.New("授权撤销请求无效")
)

func authorizationSpec(channel string) *struct{ Channel, Label, GroupBuyChannel, Note string } {
	for i := range authorizationChannels {
		if authorizationChannels[i].Channel == strings.TrimSpace(channel) {
			return &authorizationChannels[i]
		}
	}
	return nil
}

// latestAuthorizationRevoke returns the newest revoke audit whose detail
// JSON channel matches exactly (no LIKE substring matching).
func latestAuthorizationRevoke(db *gorm.DB, merchantID uint, channel string) (*model.AuditLog, error) {
	var logs []model.AuditLog
	if err := db.Where("merchant_id = ? AND action = ?", merchantID, "merchant_authorization_revoked").
		Order("created_at desc, id desc").Find(&logs).Error; err != nil {
		return nil, err
	}
	for i := range logs {
		var detail struct {
			Channel string `json:"channel"`
		}
		if json.Unmarshal([]byte(logs[i].Detail), &detail) == nil && detail.Channel == channel {
			return &logs[i], nil
		}
	}
	return nil, nil
}

func listAuthorizations(db *gorm.DB, merchantID uint) ([]MerchantAuthorization, error) {
	if merchantID == 0 {
		return nil, ErrAuthorizationForbidden
	}
	var merchant model.Merchant
	if err := db.First(&merchant, merchantID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrAuthorizationInvalid
		}
		return nil, err
	}
	out := make([]MerchantAuthorization, 0, len(authorizationChannels))
	for _, ch := range authorizationChannels {
		item := MerchantAuthorization{Channel: ch.Channel, Label: ch.Label, Connected: false, Note: ch.Note, SyncStatus: "not_connected"}
		if ch.GroupBuyChannel != "" {
			n, err := countWhere(db, &model.MerchantGroupBuyLink{}, "merchant_id = ? AND channel = ? AND enabled = ?", merchantID, ch.GroupBuyChannel, true)
			if err != nil {
				return nil, err
			}
			item.EnabledLinks = n
			if n > 0 {
				item.SyncStatus = "link_enabled"
			}
		} else {
			item.SyncStatus = "not_opened"
		}
		log, err := latestAuthorizationRevoke(db, merchantID, ch.Channel)
		if err != nil {
			return nil, err
		}
		if log != nil {
			at := log.CreatedAt
			item.RevokedAt = &at
			if item.EnabledLinks == 0 {
				item.SyncStatus = "stopped"
			}
		}
		out = append(out, item)
	}
	return out, nil
}

func (s *MerchantService) ListAuthorizations(merchantID uint) ([]MerchantAuthorization, error) {
	return listAuthorizations(s.db, merchantID)
}

// RevokeAuthorization records the merchant admin's revocation of their own
// authorization and stops what can be stopped today (group-buy link
// display). It is an account data-control right, not a paid feature: every
// subscription/account state may revoke; only merchant_admin may, and only
// for the merchant in the trusted auth context. Repeat submission is
// idempotent: with no enabled link left and a prior revoke audit for the
// channel, it returns the existing state without new side effects or audit.
// Re-enabling a link after revocation is a new authorization, so revoking
// again disables it and writes a new audit. Channels were never
// data-connected; no external platform is called or claimed notified.
func (s *MerchantService) RevokeAuthorization(merchantID uint, channel, confirmText string, audit AuditEvent) (MerchantAuthorization, error) {
	if merchantID == 0 || audit.Actor.ID == 0 || audit.Actor.Type != "merchant_admin" {
		return MerchantAuthorization{}, ErrAuthorizationForbidden
	}
	if strings.TrimSpace(confirmText) != AuthorizationRevokeConfirmText {
		return MerchantAuthorization{}, fmt.Errorf("%w：请完整输入“%s”确认", ErrAuthorizationInvalid, AuthorizationRevokeConfirmText)
	}
	spec := authorizationSpec(channel)
	if spec == nil {
		return MerchantAuthorization{}, fmt.Errorf("%w：授权渠道无效", ErrAuthorizationInvalid)
	}
	var result MerchantAuthorization
	err := s.db.Transaction(func(tx *gorm.DB) error {
		// Merchant row lock serializes concurrent revokes for this merchant
		// (MySQL FOR UPDATE); the idempotency check below runs inside it.
		var merchant model.Merchant
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&merchant, merchantID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrAuthorizationInvalid
			}
			return err
		}
		enabled := int64(0)
		if spec.GroupBuyChannel != "" {
			n, err := countWhere(tx, &model.MerchantGroupBuyLink{}, "merchant_id = ? AND channel = ? AND enabled = ?", merchantID, spec.GroupBuyChannel, true)
			if err != nil {
				return err
			}
			enabled = n
		}
		prior, err := latestAuthorizationRevoke(tx, merchantID, spec.Channel)
		if err != nil {
			return err
		}
		if prior == nil || enabled > 0 {
			disabled := int64(0)
			if spec.GroupBuyChannel != "" && enabled > 0 {
				res := tx.Model(&model.MerchantGroupBuyLink{}).
					Where("merchant_id = ? AND channel = ? AND enabled = ?", merchantID, spec.GroupBuyChannel, true).
					Update("enabled", false)
				if res.Error != nil {
					return res.Error
				}
				disabled = res.RowsAffected
			}
			event := audit
			event.Input.Action = "merchant_authorization_revoked"
			event.Input.TargetType = "merchant"
			event.Input.TargetID = merchantID
			event.Input.MerchantID = &merchantID
			event.Input.Detail = map[string]interface{}{
				"channel": spec.Channel, "connected": false, "sync_stopped": false, "disabled_links": disabled,
			}
			if err := AppendAuditTx(tx, event); err != nil {
				return err
			}
		}
		rows, err := listAuthorizations(tx, merchantID)
		if err != nil {
			return err
		}
		for _, row := range rows {
			if row.Channel == spec.Channel {
				result = row
				return nil
			}
		}
		return ErrAuthorizationInvalid
	})
	if err != nil {
		return MerchantAuthorization{}, err
	}
	return result, nil
}
