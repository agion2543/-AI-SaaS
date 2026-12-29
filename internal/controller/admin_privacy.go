package controller

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"go-web-gin-health/internal/adminaccess"
	"go-web-gin-health/internal/model"
	"go-web-gin-health/internal/service"
	"go-web-gin-health/internal/utils"
)

func adminRequestsFullCustomerContact(c *gin.Context) bool {
	return c.Query("include_contact") == "true"
}

func authorizeAdminCustomerContactRequest(c *gin.Context) (bool, bool) {
	if !adminRequestsFullCustomerContact(c) {
		return false, true
	}
	if c.GetString("role") == "super_admin" {
		return true, true
	}
	permissions, _ := c.Get("admin_permissions")
	stored, _ := permissions.(string)
	if adminaccess.HasPermission(stored, adminaccess.PermissionViewCustomerContact) {
		return true, true
	}
	utils.Error(c, http.StatusForbidden, "permission denied")
	c.Abort()
	return false, false
}

func recordAdminCustomerContactRead(c *gin.Context, audit *service.AuditService, targetType string, targetID uint, purpose string) bool {
	if audit == nil || audit.RecordSensitiveRead(c, "admin_customer_contact_view", targetType, targetID, 0, purpose) != nil {
		utils.Error(c, http.StatusInternalServerError, "failed to record sensitive access audit")
		c.Abort()
		return false
	}
	return true
}

// recordAdminCustomerOrderExport audits an export before any file is
// written; audit failure fails closed. targetID/merchantID identify the
// exported object when there is one (settlement export), else 0.
func recordAdminCustomerOrderExport(c *gin.Context, audit *service.AuditService, targetType string, targetID, merchantID uint) bool {
	if audit == nil {
		utils.Error(c, http.StatusInternalServerError, "failed to record sensitive access audit")
		c.Abort()
		return false
	}
	purpose := "导出平台客户/订单数据（脱敏联系方式）"
	if adminRequestsFullCustomerContact(c) {
		purpose = "导出平台客户/订单数据（完整联系方式）"
	}
	if err := audit.RecordSensitiveRead(c, "admin_customer_order_export", targetType, targetID, merchantID,
		purpose); err != nil {
		utils.Error(c, http.StatusInternalServerError, "failed to record sensitive access audit")
		c.Abort()
		return false
	}
	return true
}

func serializeAdminCustomerLead(lead model.CustomerLead, includeContact bool) gin.H {
	name, phone := lead.CustomerName, lead.CustomerPhone
	row := gin.H{
		"id": lead.ID, "merchant_id": lead.MerchantID, "store_id": lead.StoreID,
		"customer_name": name, "customer_phone": phone, "source": lead.Source,
		"status": lead.Status, "created_at": lead.CreatedAt, "updated_at": lead.UpdatedAt,
	}
	if !includeContact {
		row["customer_name"] = maskCustomerName(name)
		row["customer_phone"] = utils.MaskPhone(phone)
	} else {
		row["message"] = lead.Message
		row["follow_up_note"] = lead.FollowUpNote
	}
	if lead.Store.ID > 0 {
		row["store"] = gin.H{"id": lead.Store.ID, "name": lead.Store.Name}
	}
	return row
}

func serializeAdminUser(user model.User, includeContact bool) gin.H {
	phone, email := user.Phone, user.Email
	if !includeContact {
		phone = utils.MaskPhone(phone)
		email = utils.MaskEmail(email)
	}
	return gin.H{
		"id": user.ID, "uuid": user.UUID, "phone": phone, "email": email,
		"display_name": user.DisplayName, "role": user.Role, "status": user.Status,
		"member_level": user.MemberLevel, "current_package_id": user.CurrentPackageID,
		"expired_at": user.ExpiredAt, "remaining_quota": user.RemainingQuota,
		"auto_renew": user.AutoRenew, "created_at": user.CreatedAt, "updated_at": user.UpdatedAt,
	}
}

// serializeAdminCards masks card codes in list responses. The full code
// is returned only once, by the batch-generation response; listing must
// not re-expose every redeemable secret to finance.
func serializeAdminCards(cards []model.CardCode) []gin.H {
	rows := make([]gin.H, 0, len(cards))
	for _, card := range cards {
		row := gin.H{
			"id": card.ID, "batch_no": card.BatchNo,
			"code":       utils.MaskSensitiveValue(card.Code),
			"package_id": card.PackageID, "quota": card.Quota,
			"status": card.Status, "expired_at": card.ExpiredAt,
			"redeemed_by": card.RedeemedBy, "redeemed_at": card.RedeemedAt,
			"created_at": card.CreatedAt, "updated_at": card.UpdatedAt,
		}
		if card.Package.ID > 0 {
			row["package"] = gin.H{"id": card.Package.ID, "name": card.Package.Name}
		}
		rows = append(rows, row)
	}
	return rows
}

// serializeAdminMerchantPaymentConfig is the platform-admin DTO for a
// merchant's收款配置: account number, app id and contact details are
// masked (including the nested merchant contacts). QR codes and account
// name stay visible because finance review needs to verify them; the
// read itself is sensitive-audited by the handler. The merchant's own
// payment-config endpoints keep returning its full config.
func serializeAdminMerchantPaymentConfig(config *model.MerchantPaymentConfig) gin.H {
	if config == nil {
		return gin.H{}
	}
	row := gin.H{
		"id": config.ID, "merchant_id": config.MerchantID,
		"channel": config.Channel, "mode": config.Mode,
		"account_name":   config.AccountName,
		"account_type":   config.AccountType,
		"account_no":     utils.MaskSensitiveValue(config.AccountNo),
		"alipay_qr_code": config.AlipayQRCode,
		"wechat_qr_code": config.WechatQRCode,
		"app_id":         utils.MaskSensitiveValue(config.AppID),
		"status":         config.Status, "audit_status": config.AuditStatus,
		"audit_remark":  config.AuditRemark,
		"contact_phone": utils.MaskPhone(config.ContactPhone),
		"remark":        config.Remark,
		"created_at":    config.CreatedAt, "updated_at": config.UpdatedAt,
	}
	if config.Merchant.ID > 0 {
		row["merchant"] = gin.H{
			"id": config.Merchant.ID, "name": config.Merchant.Name,
			"contact_phone": utils.MaskPhone(config.Merchant.ContactPhone),
			"contact_email": utils.MaskEmail(config.Merchant.ContactEmail),
			"status":        config.Merchant.Status,
		}
	}
	return row
}

func maskCustomerName(value string) string {
	runes := []rune(strings.TrimSpace(value))
	if len(runes) == 0 {
		return ""
	}
	if len(runes) == 1 {
		return "*"
	}
	return string(runes[0]) + strings.Repeat("*", len(runes)-1)
}
