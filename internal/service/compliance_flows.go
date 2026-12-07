package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"go-web-gin-health/internal/dto"
	"go-web-gin-health/internal/model"
)

// LegalConsentStatus is the merchant-facing re-consent state for the
// current compliance documents. NeedsReconsent is true when the latest
// recorded consent is missing or for an older version (material change).
type LegalConsentStatus struct {
	CurrentVersion string     `json:"current_version"`
	AgreedVersion  string     `json:"agreed_version"`
	NeedsReconsent bool       `json:"needs_reconsent"`
	LastAgreedAt   *time.Time `json:"last_agreed_at,omitempty"`
	AlreadyAgreed  bool       `json:"already_agreed,omitempty"`
}

var legalConsentActions = []string{"merchant_terms_agreed", "merchant_terms_reagreed"}

func (s *MerchantService) LegalConsentStatus(merchantID uint) (LegalConsentStatus, error) {
	status := LegalConsentStatus{CurrentVersion: LegalDocsVersion, NeedsReconsent: true}
	if s == nil || s.db == nil || merchantID == 0 {
		return status, errors.New("商家信息不存在")
	}
	var log model.AuditLog
	err := s.db.Where("merchant_id = ? AND action IN ?", merchantID, legalConsentActions).
		Order("created_at desc, id desc").First(&log).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return status, nil
	}
	if err != nil {
		return status, err
	}
	var detail map[string]interface{}
	_ = json.Unmarshal([]byte(log.Detail), &detail)
	if version, ok := detail["agreement_version"].(string); ok {
		status.AgreedVersion = strings.TrimSpace(version)
	}
	agreedAt := log.CreatedAt
	status.LastAgreedAt = &agreedAt
	status.NeedsReconsent = status.AgreedVersion != LegalDocsVersion
	return status, nil
}

// ReagreeLegalTerms records explicit re-consent to the current document
// version after a material change. It is idempotent for the current
// version and never fabricates consent for another version.
func (s *MerchantService) ReagreeLegalTerms(merchantID uint, req dto.MerchantLegalReconsentRequest, audit AuditEvent) (LegalConsentStatus, error) {
	if !req.AgreedTerms || strings.TrimSpace(req.AgreementVersion) != LegalDocsVersion {
		return LegalConsentStatus{}, errors.New("请先阅读并勾选同意最新版《商家服务协议》《隐私政策》《订阅服务规则》《商家数据处理与委托协议》")
	}
	current, err := s.LegalConsentStatus(merchantID)
	if err != nil {
		return LegalConsentStatus{}, err
	}
	if !current.NeedsReconsent {
		current.AlreadyAgreed = true
		return current, nil
	}
	if _, err := s.merchants.FindByID(merchantID); err != nil {
		return LegalConsentStatus{}, errors.New("商家信息不存在")
	}
	err = s.db.Transaction(func(tx *gorm.DB) error {
		event := audit
		event.Input.Action = "merchant_terms_reagreed"
		event.Input.TargetType = "merchant"
		event.Input.TargetID = merchantID
		event.Input.MerchantID = &merchantID
		event.Input.Detail = map[string]interface{}{
			"agreement_version":          LegalDocsVersion,
			"privacy_version":            LegalDocsVersion,
			"subscription_rules_version": LegalDocsVersion,
			"data_processing_version":    LegalDocsVersion,
		}
		return AppendAuditTx(tx, event)
	})
	if err != nil {
		return LegalConsentStatus{}, err
	}
	return s.LegalConsentStatus(merchantID)
}

const dataExitTicketPrefix = "[合规申请] "

var dataExitRequestTypes = map[string]struct {
	Title       string
	ConfirmText string
}{
	"account_cancellation": {Title: dataExitTicketPrefix + "商家注销申请", ConfirmText: "申请注销"},
	"data_export":          {Title: dataExitTicketPrefix + "数据导出申请", ConfirmText: "申请导出"},
	"data_deletion":        {Title: dataExitTicketPrefix + "数据删除申请", ConfirmText: "申请删除"},
}

// CreateDataExitRequest files a merchant cancellation / data-export /
// data-deletion application as an audited support ticket for platform
// handling. Filing a request does not itself delete data: export,
// legally-required retention and dispute holds are checked during
// handling, and the outcome is recorded on the ticket.
func (s *MerchantService) CreateDataExitRequest(merchantID uint, req dto.MerchantDataExitRequest, audit AuditEvent) (*model.SupportTicket, error) {
	spec, ok := dataExitRequestTypes[strings.TrimSpace(req.RequestType)]
	if !ok {
		return nil, errors.New("申请类型无效")
	}
	if strings.TrimSpace(req.ConfirmText) != spec.ConfirmText {
		return nil, fmt.Errorf("请完整输入“%s”确认提交", spec.ConfirmText)
	}
	reason := strings.TrimSpace(req.Reason)
	if len([]rune(reason)) > 500 {
		return nil, errors.New("申请说明不能超过 500 字")
	}
	var ticket *model.SupportTicket
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var merchant model.Merchant
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&merchant, merchantID).Error; err != nil {
			return errors.New("商家信息不存在")
		}
		var openCount int64
		if err := tx.Model(&model.SupportTicket{}).
			Where("merchant_id = ? AND title = ? AND status IN ?", merchantID, spec.Title, []string{"open", "in_progress"}).
			Count(&openCount).Error; err != nil {
			return err
		}
		if openCount > 0 {
			return errors.New("已有同类申请正在处理中，请勿重复提交")
		}
		content := "申请类型：" + strings.TrimSpace(req.RequestType) + "\n处理要求：先核对订阅/退款/争议与依法留存事项；注销或删除前提供数据导出申请机会；依法须保留的数据隔离保存并限制使用；处理结果在本工单回复。"
		if reason != "" {
			content += "\n商家说明：" + reason
		}
		ticket = &model.SupportTicket{MerchantID: merchantID, Title: spec.Title, Content: content, Category: "account", Status: "open"}
		if err := tx.Create(ticket).Error; err != nil {
			return err
		}
		event := audit
		event.Input.Action = "merchant_data_exit_requested"
		event.Input.TargetType = "support_ticket"
		event.Input.TargetID = ticket.ID
		event.Input.MerchantID = &merchantID
		event.Input.Detail = map[string]interface{}{"request_type": strings.TrimSpace(req.RequestType), "status": "open"}
		return AppendAuditTx(tx, event)
	})
	if err != nil {
		return nil, err
	}
	return ticket, nil
}

func (s *MerchantService) ListDataExitRequests(merchantID uint) ([]model.SupportTicket, error) {
	var rows []model.SupportTicket
	err := s.db.Where("merchant_id = ? AND title LIKE ?", merchantID, dataExitTicketPrefix+"%").
		Order("created_at desc, id desc").Limit(50).Find(&rows).Error
	return rows, err
}
