package service

import (
	"encoding/json"
	"errors"
	"math"
	"net"
	"regexp"
	"strings"
	"time"
	"unicode"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"go-web-gin-health/internal/model"
)

type AuditService struct {
	db *gorm.DB
}

type AuditListFilter struct {
	Action       string
	ActorType    string
	TargetType   string
	ReviewStatus string
	Keyword      string
	MerchantID   uint
	// StartAt/EndBefore bound created_at as [StartAt, EndBefore); either
	// may be nil for an open-ended range.
	StartAt   *time.Time
	EndBefore *time.Time
}

type AuditRecordInput struct {
	Action     string
	TargetType string
	TargetID   uint
	TargetName string
	MerchantID *uint
	Detail     map[string]interface{}
}

type AuditActor struct {
	ID        uint
	Type      string
	IP        string
	UserAgent string
}

type AuditEvent struct {
	Actor AuditActor
	Input AuditRecordInput
}

func NewAuditService(db *gorm.DB) *AuditService {
	return &AuditService{db: db}
}

func AuditActorFromContext(c *gin.Context) AuditActor {
	if c == nil {
		return AuditActor{}
	}
	role, _ := c.Get("role")
	roleText, _ := role.(string)
	return AuditActor{
		ID:        c.GetUint("user_id"),
		Type:      roleText,
		IP:        c.ClientIP(),
		UserAgent: c.GetHeader("User-Agent"),
	}
}

// Record persists an audit row on its own DB handle and returns storage errors.
// It cannot make a previously committed business mutation atomic with the audit.
func (s *AuditService) Record(c *gin.Context, input AuditRecordInput) error {
	if s == nil || s.db == nil {
		return errors.New("audit database is unavailable")
	}
	if c == nil {
		return errors.New("audit request context is unavailable")
	}
	return AppendAuditTx(s.db, AuditEvent{Actor: AuditActorFromContext(c), Input: input})
}

// RecordSensitiveRead stores actor, object, action, timestamp, purpose and
// sanitized IP/user-agent; it never copies phone numbers, names or notes.
func (s *AuditService) RecordSensitiveRead(c *gin.Context, action, targetType string, targetID, merchantID uint, purpose string) error {
	if s == nil || s.db == nil {
		return errors.New("audit database is unavailable")
	}
	if c == nil {
		return errors.New("audit request context is unavailable")
	}
	action = strings.TrimSpace(action)
	targetType = strings.TrimSpace(targetType)
	purpose = strings.TrimSpace(purpose)
	if action == "" || targetType == "" || purpose == "" {
		return errors.New("sensitive access audit requires action, target, and purpose")
	}
	detail, err := json.Marshal(map[string]string{"purpose": purpose})
	if err != nil {
		return err
	}
	actorType, _ := c.Get("role")
	role, _ := actorType.(string)
	if strings.TrimSpace(role) == "" {
		role = "unknown"
	}
	merchantRef := merchantID
	return s.db.Create(&model.AuditLog{
		ActorID:    c.GetUint("user_id"),
		ActorType:  role,
		Action:     action,
		TargetType: targetType,
		TargetID:   targetID,
		MerchantID: &merchantRef,
		IP:         sanitizeAuditIP(c.ClientIP()),
		UserAgent:  truncateAuditUserAgent(c.GetHeader("User-Agent")),
		Detail:     string(detail),
	}).Error
}

// AppendAuditTx appends one audit row using the caller's transaction. Sensitive
// mutations must call it before commit and return its error to roll back state.
//
// Stored attribution is actor id/type, action, target, merchant, time, the
// actor IP (only when it parses as an IP) and a truncated user-agent. Actor
// and target names are never stored. Detail keeps the server-generated
// purpose plus a whitelist of numeric/boolean/status-enum summary fields
// (see sanitizeAuditDetail); free text such as remarks, reasons, notes,
// phone numbers, passwords and tokens never enters the audit row.
func AppendAuditTx(tx *gorm.DB, event AuditEvent) error {
	if tx == nil {
		return errors.New("audit transaction is unavailable")
	}
	input := event.Input
	action := strings.TrimSpace(input.Action)
	if action == "" {
		return errors.New("audit action is required")
	}
	detail, err := json.Marshal(sanitizeAuditDetail(action, input.Detail))
	if err != nil {
		return err
	}
	actorType := strings.TrimSpace(event.Actor.Type)
	if actorType == "" {
		actorType = "unknown"
	}
	log := &model.AuditLog{
		ActorID:    event.Actor.ID,
		ActorType:  actorType,
		Action:     action,
		TargetType: strings.TrimSpace(input.TargetType),
		TargetID:   input.TargetID,
		MerchantID: input.MerchantID,
		IP:         sanitizeAuditIP(event.Actor.IP),
		UserAgent:  truncateAuditUserAgent(event.Actor.UserAgent),
		Detail:     string(detail),
	}
	return tx.Create(log).Error
}

// sanitizeAuditIP keeps the actor IP only when it really is an IP address,
// so arbitrary caller text cannot be stuffed into the IP column.
func sanitizeAuditIP(value string) string {
	value = strings.TrimSpace(value)
	if value == "" || net.ParseIP(value) == nil {
		return ""
	}
	return trimTo(value, 80)
}

// truncateAuditUserAgent caps the user-agent at the column width and strips
// control characters.
func truncateAuditUserAgent(value string) string {
	value = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, strings.TrimSpace(value))
	return trimTo(value, 255)
}

// auditDetailNumericKeys / auditDetailBoolKeys / auditDetailStatusKeys are
// the only caller-supplied Detail fields that may be persisted: amounts,
// counts and ids as numbers, flags as booleans, and short status/role enums
// as strings. Everything else (remark, reason, note, phone, password,
// token, name, code, nested snapshots, ...) is dropped.
var auditDetailNumericKeys = map[string]bool{
	"amount": true, "amount_cents": true, "total_amount_cents": true,
	"refund_amount_cents": true, "discount_amount_cents": true,
	"threshold_cents": true, "price_cents": true, "count": true,
	"quota": true, "quota_delta": true, "duration_days": true,
	"package_id": true, "reviewer_id": true, "order_id": true,
	"coupon_id": true, "merchant_id": true, "store_id": true,
	"target_id": true, "quantity": true,
	"sms_otp_deleted": true, "email_otp_deleted": true,
	"sensitive_audits_deleted": true, "general_audits_deleted": true,
	"orders_pii_anonymized": true, "customer_profiles_deleted": true,
	"stores": true, "users": true, "customer_profiles": true,
	"coupons_pii": true, "orders_pii": true, "group_buy_links": true,
	"disabled_links":     true,
	"payment_mark_cycle": true, "payment_mark_event_id": true,
}

var auditDetailBoolKeys = map[string]bool{
	"full_refund": true, "approve": true, "auto_renew": true,
	"enabled": true, "is_lifetime": true, "connected": true, "sync_stopped": true,
}

var auditDetailStatusKeys = map[string]bool{
	"status": true, "status_before": true, "status_after": true,
	"audit_status": true, "subscription_status": true,
	"refund_status": true, "payment_status": true, "review_status": true,
	"result": true, "member_level": true, "subscription_plan": true,
	"reviewer_role": true, "operator_role": true, "owner_type": true,
	"channel": true, "payment_channel": true, "request_type": true, "scenario": true,
}

// auditStatusValuePattern accepts only short enum-like tokens starting with
// a letter, so a bare phone number or other digit string can never pass as
// a status value.
var auditStatusValuePattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]{0,39}$`)

// auditDetailVersionKeys carry compliance-document versions for consent
// evidence; values must look like document versions, never free text.
var auditDetailVersionKeys = map[string]bool{
	"agreement_version": true, "privacy_version": true,
	"subscription_rules_version": true, "data_processing_version": true,
}

var auditVersionValuePattern = regexp.MustCompile(`^v[0-9]+\.[0-9]+[A-Za-z0-9._-]{0,40}$`)

// sanitizeAuditDetail builds the persisted Detail: the server-generated
// purpose for the action (a caller-supplied purpose is ignored) plus the
// whitelisted summary fields above, type-checked one by one.
func sanitizeAuditDetail(action string, detail map[string]interface{}) map[string]interface{} {
	sanitized := map[string]interface{}{"purpose": auditPurposeForAction(action)}
	for key, value := range detail {
		switch {
		case auditDetailNumericKeys[key]:
			if number, ok := auditDetailNumber(value); ok {
				sanitized[key] = number
			}
		case auditDetailBoolKeys[key]:
			if flag, ok := value.(bool); ok {
				sanitized[key] = flag
			}
		case auditDetailStatusKeys[key]:
			if text, ok := value.(string); ok && auditStatusValuePattern.MatchString(strings.TrimSpace(text)) {
				sanitized[key] = strings.TrimSpace(text)
			}
		case auditDetailVersionKeys[key]:
			if text, ok := value.(string); ok && auditVersionValuePattern.MatchString(strings.TrimSpace(text)) {
				sanitized[key] = strings.TrimSpace(text)
			}
		}
	}
	return sanitized
}

// auditDetailNumber accepts integer-valued numbers only; strings (which
// could carry a phone number) and fractional values are dropped.
func auditDetailNumber(value interface{}) (int64, bool) {
	switch number := value.(type) {
	case int:
		return int64(number), true
	case int8:
		return int64(number), true
	case int16:
		return int64(number), true
	case int32:
		return int64(number), true
	case int64:
		return number, true
	case uint:
		return int64(number), number <= math.MaxInt64
	case uint8:
		return int64(number), true
	case uint16:
		return int64(number), true
	case uint32:
		return int64(number), true
	case uint64:
		return int64(number), number <= math.MaxInt64
	case float32:
		return auditDetailFloat(float64(number))
	case float64:
		return auditDetailFloat(number)
	case json.Number:
		parsed, err := number.Int64()
		return parsed, err == nil
	default:
		return 0, false
	}
}

func auditDetailFloat(value float64) (int64, bool) {
	if math.IsNaN(value) || math.IsInf(value, 0) || value != math.Trunc(value) || value > math.MaxInt64 || value < math.MinInt64 {
		return 0, false
	}
	return int64(value), true
}

func auditPurposeForAction(action string) string {
	switch action {
	case "admin_role_create":
		return "创建管理员角色"
	case "admin_role_update":
		return "调整管理员角色与权限"
	case "admin_account_create":
		return "创建普通管理员账号"
	case "admin_account_update":
		return "调整普通管理员账号状态或角色"
	case "merchant_terms_agreed":
		return "商家注册同意服务协议、隐私政策与订阅规则"
	case "merchant_terms_reagreed":
		return "商家重新同意重大变更后的服务协议、隐私政策与订阅规则"
	case "merchant_data_exit_requested":
		return "商家提交注销或数据退出申请"
	case "merchant_data_exit_executed":
		return "超管审核后执行商家注销或数据删除"
	case "merchant_authorization_revoked":
		return "商家撤销第三方或营销授权"
	case "merchant_subscription_contract_confirmed":
		return "商家确认订阅合同"
	case "merchant_invoice_requested":
		return "商家提交发票申请"
	case "merchant_subscription_refund_requested":
		return "商家提交订阅退款申请"
	case "customer_privacy_requested":
		return "顾客提交个人信息权利申请"
	case "data_retention_cleanup_executed":
		return "执行过期数据清理删除作业"
	case "merchant_staff_created":
		return "商家创建店员账号"
	case "merchant_staff_status_updated":
		return "商家启用或停用店员账号"
	case "merchant_staff_password_reset":
		return "商家重置店员密码"
	case "merchant_order_refund":
		return "商家退款处理"
	case "merchant_order_payment_confirm":
		return "商家确认收到顾客付款"
	case "merchant_order_payment_mark_reject":
		return "商家驳回顾客付款标记，未核实到到账"
	case "merchant_store_disable":
		return "商家停用门店"
	case "merchant_product_disable":
		return "商家下架商品"
	case "merchant_promotion_delete":
		return "商家删除促销活动"
	case "admin_order_refund":
		return "平台退款处理"
	case "merchant_order_detail_view":
		return "履约与售后查询"
	case "merchant_customer_lead_list_view":
		return "客户跟进"
	case "admin_customer_lead_update":
		return "更新商家顾客线索状态或跟进备注"
	case "admin_merchant_store_create":
		return "平台创建商家门店"
	case "admin_merchant_store_update":
		return "平台更新商家门店信息"
	case "admin_merchant_store_disable":
		return "平台停用商家门店"
	case "merchant_follow_up_create":
		return "创建商家跟进记录"
	case "merchant_follow_up_status_update":
		return "更新商家跟进状态"
	case "merchant_subscription_payment_confirm":
		return "确认订阅收款"
	case "platform_expense_create":
		return "登记平台已发生运营费用"
	case "platform_expense_reversal_create":
		return "冲正已登记的平台运营费用"
	case "merchant_payment_config_review":
		return "收款配置审核"
	case "merchant_payment_config_save":
		return "保存商家收款配置"
	case "merchant_settlement_create":
		return "生成商家结算"
	case "merchant_settlement_paid":
		return "标记商家结算已付款"
	case "merchant_status_update":
		return "调整商家状态"
	case "merchant_self_service_free_activated":
		return "商家自助注册开通基础免费版"
	case "merchant_historical_pending_free_activated":
		return "历史干净待审核商家转基础免费版"
	case "merchant_onboarding_submitted":
		return "提交商家入驻审核"
	case "merchant_onboarding_approved":
		return "通过商家入驻审核"
	case "merchant_onboarding_rejected":
		return "拒绝商家入驻审核"
	case "merchant_onboarding_resubmitted":
		return "重新提交商家入驻审核"
	case "support_ticket_create":
		return "商家提交服务工单"
	case "support_ticket_reply":
		return "超管回复服务工单"
	case "support_ticket_status_update":
		return "更新服务工单状态"
	case "merchant_subscription_open":
		return "开通商家订阅"
	case "merchant_subscription_pause":
		return "暂停商家订阅"
	case "merchant_subscription_resume":
		return "恢复商家订阅"
	case "merchant_subscription_stop":
		return "停止商家订阅"
	case "user_status_update":
		return "调整用户状态"
	case "user_phone_update":
		return "修改用户手机号"
	case "user_member_adjust":
		return "调整用户会员权益"
	case "admin_login_success":
		return "管理员登录成功"
	case "merchant_coupon_issue":
		return "系统发放奖励优惠券"
	case "merchant_coupon_redeem":
		return "商家核销奖励优惠券"
	case "merchant_coupon_void":
		return "商家作废奖励优惠券"
	case "merchant_coupon_consume":
		return "订单付款核销奖励优惠券"
	case "merchant_order_close":
		return "商家取消订单"
	case "admin_login_locked":
		return "管理员密码登录失败次数过多，账号暂时锁定"
	case "merchant_login_locked":
		return "商家密码登录失败次数过多，账号暂时锁定"
	case "user_login_locked":
		return "用户密码登录失败次数过多，账号暂时锁定"
	default:
		return action
	}
}

func appendOptionalAuditTx(tx *gorm.DB, events []AuditEvent) error {
	if len(events) == 0 {
		return nil
	}
	if len(events) != 1 {
		return errors.New("exactly one audit event is allowed")
	}
	return AppendAuditTx(tx, events[0])
}

func (s *AuditService) List(filter AuditListFilter, page, pageSize int) ([]model.AuditLog, int64, error) {
	var logs []model.AuditLog
	query := s.db.Model(&model.AuditLog{})

	if filter.Action != "" {
		query = query.Where("action = ?", filter.Action)
	}
	if filter.ActorType != "" {
		query = query.Where("actor_type = ?", filter.ActorType)
	}
	if filter.TargetType != "" {
		query = query.Where("target_type = ?", filter.TargetType)
	}
	if filter.ReviewStatus != "" {
		query = query.Where("review_status = ?", filter.ReviewStatus)
	}
	if filter.MerchantID > 0 {
		query = query.Where("merchant_id = ?", filter.MerchantID)
	}
	if filter.StartAt != nil {
		query = query.Where("created_at >= ?", *filter.StartAt)
	}
	if filter.EndBefore != nil {
		query = query.Where("created_at < ?", *filter.EndBefore)
	}
	if keyword := strings.TrimSpace(filter.Keyword); keyword != "" {
		like := "%" + keyword + "%"
		query = query.Where("actor_name LIKE ? OR target_name LIKE ? OR action LIKE ? OR detail LIKE ?", like, like, like, like)
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if err := query.Order("created_at desc, id desc").Offset((page - 1) * pageSize).Limit(pageSize).Find(&logs).Error; err != nil {
		return nil, 0, err
	}
	return logs, total, nil
}

// MarkReviewed marks a pending audit log reviewed. The reviewer is an
// admin (route is system_admin/super-admin), so self-review is prohibited
// when the log's actor is the same admin account (admin/super_admin
// actor types share the admin_users id space; merchant/user actor ids
// are a different space and do not collide). Already-reviewed logs keep
// their first reviewer (idempotent repeat).
func (s *AuditService) MarkReviewed(id uint, reviewerID uint, _ string) (*model.AuditLog, error) {
	if reviewerID == 0 {
		return nil, errors.New("audit reviewer is required")
	}
	var log model.AuditLog
	if err := s.db.First(&log, id).Error; err != nil {
		return nil, err
	}
	if log.ReviewStatus == "pending" && isAuditSelfReview(log, reviewerID) {
		return nil, errors.New("不能复核自己产生的审计记录")
	}
	now := time.Now()
	result := s.db.Model(&model.AuditLog{}).
		Where("id = ? AND review_status = ?", id, "pending").
		Where("NOT (actor_id = ? AND actor_type IN ?)", reviewerID, []string{"admin", "super_admin"}).
		UpdateColumns(map[string]interface{}{
			"review_status": "reviewed",
			"reviewed_by":   reviewerID,
			"reviewed_at":   now,
		})
	if result.Error != nil {
		return nil, result.Error
	}
	if err := s.db.First(&log, id).Error; err != nil {
		return nil, err
	}
	if result.RowsAffected == 0 && log.ReviewStatus == "pending" {
		// Lost a race with the self-review guard above.
		return nil, errors.New("不能复核自己产生的审计记录")
	}
	return &log, nil
}

func isAuditSelfReview(log model.AuditLog, reviewerID uint) bool {
	return reviewerID != 0 && log.ActorID == reviewerID &&
		(log.ActorType == "admin" || log.ActorType == "super_admin")
}

func (s *AuditService) actorName(actorID uint, actorType string) string {
	return auditActorName(s.db, actorID, actorType)
}

func auditActorName(db *gorm.DB, actorID uint, actorType string) string {
	if actorID == 0 {
		return "system"
	}
	if actorType == "super_admin" || actorType == "admin" {
		var admin model.AdminUser
		if err := db.First(&admin, actorID).Error; err == nil {
			if admin.DisplayName != "" {
				return admin.DisplayName
			}
			return admin.Username
		}
	}
	var user model.User
	if err := db.First(&user, actorID).Error; err == nil {
		if user.DisplayName != "" {
			return user.DisplayName
		}
		if user.Phone != "" {
			return user.Phone
		}
		return user.Email
	}
	return "unknown"
}

func trimTo(value string, max int) string {
	if len([]rune(value)) <= max {
		return value
	}
	runes := []rune(value)
	return string(runes[:max])
}
