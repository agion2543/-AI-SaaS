package service

import (
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"go-web-gin-health/internal/dto"
	"go-web-gin-health/internal/model"
)

// ---- Customer privacy-rights requests (customer-service flow) ----

const customerPrivacyTicketPrefix = "[顾客权利申请] "

var customerPrivacyRequestTypes = map[string]string{
	"query":            "查询个人信息",
	"correction":       "更正个人信息",
	"deletion":         "删除个人信息",
	"withdraw_consent": "撤回同意",
}

var customerPhonePattern = regexp.MustCompile(`^1[3-9][0-9]{9}$`)

type CustomerPrivacyRequestResult struct {
	TicketID    uint   `json:"ticket_id"`
	Status      string `json:"status"`
	RequestType string `json:"request_type"`
	Note        string `json:"note"`
}

// CreateCustomerPrivacyRequest files a customer privacy-rights request as
// a support ticket for the store's merchant / platform customer service.
// It is NOT self-service deletion: submitting changes nothing. Handling
// requires identity verification (the phone must match order records)
// before any query, correction or deletion is performed, and the outcome
// is replied on the ticket. The phone is stored only on the ticket for
// handling contact; the audit row carries no phone number.
func (s *MerchantService) CreateCustomerPrivacyRequest(req dto.CustomerPrivacyRequest, audit AuditEvent) (CustomerPrivacyRequestResult, error) {
	label, ok := customerPrivacyRequestTypes[strings.TrimSpace(req.RequestType)]
	if !ok {
		return CustomerPrivacyRequestResult{}, errors.New("申请类型无效")
	}
	phone := strings.TrimSpace(req.Phone)
	if !customerPhonePattern.MatchString(phone) {
		return CustomerPrivacyRequestResult{}, errors.New("请填写正确的 11 位手机号，以便客服核验身份")
	}
	description := strings.TrimSpace(req.Description)
	if len([]rune(description)) > 500 {
		return CustomerPrivacyRequestResult{}, errors.New("申请说明不能超过 500 字")
	}
	var result CustomerPrivacyRequestResult
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var store model.Store
		if err := tx.First(&store, req.StoreID).Error; err != nil {
			return errors.New("门店不存在")
		}
		title := customerPrivacyTicketPrefix + label
		var openCount int64
		if err := tx.Model(&model.SupportTicket{}).
			Where("merchant_id = ? AND title = ? AND status IN ? AND content LIKE ?",
				store.MerchantID, title, []string{"open", "in_progress"}, "%联系电话："+phone+"%").
			Count(&openCount).Error; err != nil {
			return err
		}
		if openCount > 0 {
			return errors.New("已有同类申请正在处理中，请勿重复提交")
		}
		content := "申请类型：" + strings.TrimSpace(req.RequestType) + "\n联系电话：" + phone +
			"\n处理要求：先核验身份（手机号须与订单记录一致）再处理；提交申请不自动删除或修改数据；" +
			"依法须保留的交易记录隔离保存并向顾客说明；处理结果在本工单回复并通知顾客。"
		if description != "" {
			content += "\n顾客说明：" + description
		}
		ticket := &model.SupportTicket{MerchantID: store.MerchantID, Title: title, Content: content, Category: "privacy", Status: "open"}
		if err := tx.Create(ticket).Error; err != nil {
			return err
		}
		event := audit
		event.Input.Action = "customer_privacy_requested"
		event.Input.TargetType = "support_ticket"
		event.Input.TargetID = ticket.ID
		merchantID := store.MerchantID
		event.Input.MerchantID = &merchantID
		event.Input.Detail = map[string]interface{}{
			"request_type": strings.TrimSpace(req.RequestType),
			"store_id":     store.ID,
			"status":       "open",
		}
		if err := AppendAuditTx(tx, event); err != nil {
			return err
		}
		result = CustomerPrivacyRequestResult{
			TicketID: ticket.ID, Status: ticket.Status, RequestType: strings.TrimSpace(req.RequestType),
			Note: "申请已提交客服处理。提交不自动删除或修改数据；客服核验身份后处理并回复结果。",
		}
		return nil
	})
	return result, err
}

// ---- Subscription contract confirmation records ----

type SubscriptionContractRecord struct {
	OrderNo          string    `json:"order_no"`
	OrderID          uint      `json:"order_id"`
	AmountCents      int64     `json:"amount_cents"`
	AgreementVersion string    `json:"agreement_version"`
	ConfirmedAt      time.Time `json:"confirmed_at"`
	AlreadyConfirmed bool      `json:"already_confirmed,omitempty"`
}

// ConfirmSubscriptionContract records the merchant's explicit confirmation
// of the subscription contract for one of its own paid subscription
// orders. The record is an audit row (account, time, IP, UA, document
// version, amount) exempt from retention cleanup. It does not create a
// signed contract document; the operating entity is still a placeholder
// pending business-licence registration and lawyer review.
func (s *MerchantService) ConfirmSubscriptionContract(merchantID uint, req dto.MerchantContractConfirmRequest, audit AuditEvent) (SubscriptionContractRecord, error) {
	if !req.AgreedTerms || strings.TrimSpace(req.AgreementVersion) != LegalDocsVersion {
		return SubscriptionContractRecord{}, errors.New("请先阅读并勾选确认最新版《商家服务协议》与《订阅服务规则》")
	}
	var record SubscriptionContractRecord
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var order model.Order
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("order_no = ? AND merchant_id = ? AND order_type = ?", strings.TrimSpace(req.OrderNo), merchantID, "merchant_subscription").
			First(&order).Error; err != nil {
			return errors.New("订阅订单不存在")
		}
		if order.PaidAt == nil || order.TotalAmount <= 0 {
			return errors.New("该订阅订单尚未确认付款，付款确认后再确认合同")
		}
		record = SubscriptionContractRecord{
			OrderNo: order.OrderNo, OrderID: order.ID, AmountCents: order.TotalAmount,
			AgreementVersion: LegalDocsVersion,
		}
		var existing model.AuditLog
		err := tx.Where("merchant_id = ? AND action = ? AND target_id = ?", merchantID, "merchant_subscription_contract_confirmed", order.ID).
			Order("created_at asc, id asc").First(&existing).Error
		if err == nil {
			record.ConfirmedAt = existing.CreatedAt
			record.AlreadyConfirmed = true
			return nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		event := audit
		event.Input.Action = "merchant_subscription_contract_confirmed"
		event.Input.TargetType = "order"
		event.Input.TargetID = order.ID
		event.Input.MerchantID = &merchantID
		event.Input.Detail = map[string]interface{}{
			"agreement_version":          LegalDocsVersion,
			"subscription_rules_version": LegalDocsVersion,
			"amount_cents":               order.TotalAmount,
			"order_id":                   order.ID,
			"status":                     "confirmed",
		}
		if err := AppendAuditTx(tx, event); err != nil {
			return err
		}
		record.ConfirmedAt = time.Now()
		return nil
	})
	return record, err
}

func (s *MerchantService) ListSubscriptionContractRecords(merchantID uint) ([]SubscriptionContractRecord, error) {
	var logs []model.AuditLog
	if err := s.db.Where("merchant_id = ? AND action = ?", merchantID, "merchant_subscription_contract_confirmed").
		Order("created_at desc, id desc").Limit(50).Find(&logs).Error; err != nil {
		return nil, err
	}
	records := make([]SubscriptionContractRecord, 0, len(logs))
	for _, log := range logs {
		var detail map[string]interface{}
		_ = json.Unmarshal([]byte(log.Detail), &detail)
		record := SubscriptionContractRecord{OrderID: log.TargetID, ConfirmedAt: log.CreatedAt}
		if v, ok := detail["agreement_version"].(string); ok {
			record.AgreementVersion = v
		}
		if v, ok := detail["amount_cents"].(float64); ok {
			record.AmountCents = int64(v)
		}
		var order model.Order
		if err := s.db.Select("order_no").First(&order, log.TargetID).Error; err == nil {
			record.OrderNo = order.OrderNo
		}
		records = append(records, record)
	}
	return records, nil
}

// ---- Invoice application records ----

const invoiceTicketPrefix = "[发票申请] "

// CreateInvoiceRequest files an invoice application for one of the
// merchant's own paid subscription orders as an audited support ticket.
// Issuing is manual: the invoicing entity is still a placeholder pending
// business-licence registration, so the application is only registered
// here and handled/replied by platform customer service.
func (s *MerchantService) CreateInvoiceRequest(merchantID uint, req dto.MerchantInvoiceRequest, audit AuditEvent) (*model.SupportTicket, error) {
	title := strings.TrimSpace(req.InvoiceTitle)
	if title == "" || len([]rune(title)) > 120 {
		return nil, errors.New("请填写发票抬头（120 字以内）")
	}
	taxNo := strings.TrimSpace(req.TaxNo)
	if len(taxNo) > 40 {
		return nil, errors.New("税号过长")
	}
	email := strings.TrimSpace(req.Email)
	if email != "" && !strings.Contains(email, "@") {
		return nil, errors.New("接收邮箱格式不正确")
	}
	note := strings.TrimSpace(req.Note)
	if len([]rune(note)) > 300 {
		return nil, errors.New("备注不能超过 300 字")
	}
	var ticket *model.SupportTicket
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var order model.Order
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("order_no = ? AND merchant_id = ? AND order_type = ?", strings.TrimSpace(req.OrderNo), merchantID, "merchant_subscription").
			First(&order).Error; err != nil {
			return errors.New("订阅订单不存在")
		}
		if order.PaidAt == nil || order.TotalAmount <= 0 {
			return errors.New("该订阅订单尚未确认付款，付款确认后再申请发票")
		}
		ticketTitle := invoiceTicketPrefix + order.OrderNo
		var openCount int64
		if err := tx.Model(&model.SupportTicket{}).
			Where("merchant_id = ? AND title = ? AND status IN ?", merchantID, ticketTitle, []string{"open", "in_progress", "resolved"}).
			Count(&openCount).Error; err != nil {
			return err
		}
		if openCount > 0 {
			return errors.New("该订单已有发票申请记录，请勿重复提交")
		}
		content := "订阅订单：" + order.OrderNo + "\n发票抬头：" + title
		if taxNo != "" {
			content += "\n税号：" + taxNo
		}
		if email != "" {
			content += "\n接收邮箱：" + email
		}
		content += "\n处理要求：开票主体待营业执照落地后填写，现阶段仅登记申请；开具后在本工单回复发票信息。"
		if note != "" {
			content += "\n商家备注：" + note
		}
		ticket = &model.SupportTicket{MerchantID: merchantID, Title: ticketTitle, Content: content, Category: "subscription", Status: "open"}
		if err := tx.Create(ticket).Error; err != nil {
			return err
		}
		event := audit
		event.Input.Action = "merchant_invoice_requested"
		event.Input.TargetType = "support_ticket"
		event.Input.TargetID = ticket.ID
		event.Input.MerchantID = &merchantID
		event.Input.Detail = map[string]interface{}{
			"order_id":     order.ID,
			"amount_cents": order.TotalAmount,
			"status":       "open",
		}
		return AppendAuditTx(tx, event)
	})
	if err != nil {
		return nil, err
	}
	return ticket, nil
}

func (s *MerchantService) ListInvoiceRequests(merchantID uint) ([]model.SupportTicket, error) {
	var rows []model.SupportTicket
	err := s.db.Where("merchant_id = ? AND title LIKE ?", merchantID, invoiceTicketPrefix+"%").
		Order("created_at desc, id desc").Limit(50).Find(&rows).Error
	return rows, err
}

// ---- Subscription refund application records ----

const subscriptionRefundTicketPrefix = "[订阅退款申请] "

var subscriptionRefundScenarios = map[string]string{
	"voluntary_stop":                "主动停用",
	"system_failure":                "系统故障",
	"violation_termination_dispute": "违规终止争议",
	"other":                         "其他",
}

// CreateSubscriptionRefundRequest files a refund application for one of
// the merchant's own paid subscription orders as an audited support
// ticket. Submitting does NOT refund anything automatically: platform
// customer service reviews the scenario and, if approved, refunds via
// the original payment path or another method agreed with the merchant,
// replying with the outcome on the ticket (per the subscription rules
// in legalDocs: consumed periods are generally not refunded for
// voluntary stops, sustained system failures are compensated or
// refunded by impact, violation terminations follow the agreement and
// degree of fault). The free-text reason stays on the ticket only; the
// audit row carries no reason or other sensitive detail.
func (s *MerchantService) CreateSubscriptionRefundRequest(merchantID uint, req dto.MerchantSubscriptionRefundRequest, audit AuditEvent) (*model.SupportTicket, error) {
	scenario := strings.TrimSpace(req.Scenario)
	label, ok := subscriptionRefundScenarios[scenario]
	if !ok {
		return nil, errors.New("请选择退款场景（主动停用/系统故障/违规终止争议/其他）")
	}
	reason := strings.TrimSpace(req.Reason)
	if reason == "" || len([]rune(reason)) > 500 {
		return nil, errors.New("请填写退款原因（500 字以内）")
	}
	var ticket *model.SupportTicket
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var order model.Order
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("order_no = ? AND merchant_id = ? AND order_type = ?", strings.TrimSpace(req.OrderNo), merchantID, "merchant_subscription").
			First(&order).Error; err != nil {
			return errors.New("订阅订单不存在")
		}
		if order.PaidAt == nil || order.TotalAmount <= 0 {
			return errors.New("该订阅订单尚未确认付款，付款确认后再申请退款")
		}
		ticketTitle := subscriptionRefundTicketPrefix + order.OrderNo
		var openCount int64
		if err := tx.Model(&model.SupportTicket{}).
			Where("merchant_id = ? AND title = ? AND status IN ?", merchantID, ticketTitle, []string{"open", "in_progress"}).
			Count(&openCount).Error; err != nil {
			return err
		}
		if openCount > 0 {
			return errors.New("该订单已有退款申请正在处理中，请勿重复提交")
		}
		content := "订阅订单：" + order.OrderNo + "\n退款场景：" + label + "（" + scenario + "）\n退款原因：" + reason +
			"\n处理要求：提交申请不自动退款；平台审核后通过原支付路径或双方确认的方式退还并告知处理结果；" +
			"商家主动停用的已消耗服务周期费用一般不予退款，未消耗部分可协商处理；" +
			"因系统持续故障导致约定服务长时间不可用的，按故障影响范围与持续时间补偿服务期或退还对应费用；" +
			"违规被终止服务的剩余费用按协议约定与过错程度处理；法律另有规定的从其规定。"
		ticket = &model.SupportTicket{MerchantID: merchantID, Title: ticketTitle, Content: content, Category: "subscription", Status: "open"}
		if err := tx.Create(ticket).Error; err != nil {
			return err
		}
		event := audit
		event.Input.Action = "merchant_subscription_refund_requested"
		event.Input.TargetType = "support_ticket"
		event.Input.TargetID = ticket.ID
		event.Input.MerchantID = &merchantID
		event.Input.Detail = map[string]interface{}{
			"order_id":     order.ID,
			"amount_cents": order.TotalAmount,
			"scenario":     scenario,
			"status":       "open",
		}
		return AppendAuditTx(tx, event)
	})
	if err != nil {
		return nil, err
	}
	return ticket, nil
}

func (s *MerchantService) ListSubscriptionRefundRequests(merchantID uint) ([]model.SupportTicket, error) {
	var rows []model.SupportTicket
	err := s.db.Where("merchant_id = ? AND title LIKE ?", merchantID, subscriptionRefundTicketPrefix+"%").
		Order("created_at desc, id desc").Limit(50).Find(&rows).Error
	return rows, err
}

// ---- Infringement complaints (manual review, disposition on ticket) ----

const infringementTicketPrefix = "[侵权投诉] "

var infringementRightTypes = map[string]string{
	"copyright": "著作权",
	"trademark": "商标权",
	"portrait":  "肖像权",
	"patent":    "专利权",
	"other":     "其他权利",
}

type InfringementComplaintResult struct {
	TicketID  uint   `json:"ticket_id"`
	Status    string `json:"status"`
	RightType string `json:"right_type"`
	Note      string `json:"note"`
}

// CreateInfringementComplaint files a rights-holder complaint about a
// store's content as a support ticket. Submitting does NOT automatically
// take anything down: platform staff verify ownership materials, notify
// the merchant, may temporarily restrict display where warranted, accept
// the merchant's counter-statement, and record the disposition (reply +
// status) on the ticket. Contact details stay on the ticket only; the
// audit row carries no contact or free-text detail.
func (s *MerchantService) CreateInfringementComplaint(req dto.InfringementComplaintRequest, audit AuditEvent) (InfringementComplaintResult, error) {
	label, ok := infringementRightTypes[strings.TrimSpace(req.RightType)]
	if !ok {
		return InfringementComplaintResult{}, errors.New("权利类型无效")
	}
	contact := strings.TrimSpace(req.Contact)
	if !customerPhonePattern.MatchString(contact) && !strings.Contains(contact, "@") {
		return InfringementComplaintResult{}, errors.New("请填写正确的手机号或邮箱，以便核验与回复处置结果")
	}
	target := strings.TrimSpace(req.Target)
	if target == "" || len([]rune(target)) > 200 {
		return InfringementComplaintResult{}, errors.New("请填写被投诉内容（商品/图片/文案名称，200 字以内）")
	}
	description := strings.TrimSpace(req.Description)
	if len([]rune(description)) > 500 {
		return InfringementComplaintResult{}, errors.New("投诉说明不能超过 500 字")
	}
	var result InfringementComplaintResult
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var store model.Store
		if err := tx.First(&store, req.StoreID).Error; err != nil {
			return errors.New("门店不存在")
		}
		title := infringementTicketPrefix + label
		var openCount int64
		if err := tx.Model(&model.SupportTicket{}).
			Where("merchant_id = ? AND title = ? AND status IN ? AND content LIKE ?",
				store.MerchantID, title, []string{"open", "in_progress"}, "%投诉人联系方式："+contact+"%").
			Count(&openCount).Error; err != nil {
			return err
		}
		if openCount > 0 {
			return errors.New("已有同类投诉正在处理中，请勿重复提交")
		}
		content := "权利类型：" + strings.TrimSpace(req.RightType) + "\n投诉人联系方式：" + contact +
			"\n被投诉内容：" + target +
			"\n处理要求：先核验权属材料并通知商家；必要时临时下架或限制展示；商家可提交权属证明或申诉材料；" +
			"提交投诉不自动下架；处置结果在本工单回复并留记录，重复侵权或明显违法内容可限制或终止服务。"
		if description != "" {
			content += "\n投诉说明：" + description
		}
		ticket := &model.SupportTicket{MerchantID: store.MerchantID, Title: title, Content: content, Category: "infringement", Status: "open"}
		if err := tx.Create(ticket).Error; err != nil {
			return err
		}
		event := audit
		event.Input.Action = "infringement_complaint_filed"
		event.Input.TargetType = "support_ticket"
		event.Input.TargetID = ticket.ID
		merchantID := store.MerchantID
		event.Input.MerchantID = &merchantID
		event.Input.Detail = map[string]interface{}{
			"right_type": strings.TrimSpace(req.RightType),
			"store_id":   store.ID,
			"status":     "open",
		}
		if err := AppendAuditTx(tx, event); err != nil {
			return err
		}
		result = InfringementComplaintResult{
			TicketID: ticket.ID, Status: ticket.Status, RightType: strings.TrimSpace(req.RightType),
			Note: "投诉已提交人工审核。提交不自动下架；平台核验权属材料、通知商家后处置并回复结果。",
		}
		return nil
	})
	return result, err
}
