package dto

import "time"

type MerchantRegisterRequest struct {
	Name             string `json:"name" binding:"required,max=72"`
	ContactPhone     string `json:"contact_phone" binding:"required,len=11,numeric"`
	SMSCode          string `json:"sms_code" binding:"required,len=6,numeric"`
	Password         string `json:"password" binding:"required,min=6,max=72"`
	ConfirmPassword  string `json:"confirm_password" binding:"required,min=6,max=72"`
	AgreedTerms      bool   `json:"agreed_terms"`
	AgreementVersion string `json:"agreement_version" binding:"max=64"`
	ProductLine      string `json:"product_line" binding:"omitempty,oneof=shangqing zhongcaoka"`
}

type MerchantLoginRequest struct {
	Phone     string `json:"phone" binding:"required,len=11,numeric"`
	Password  string `json:"password"`
	LoginType string `json:"login_type"`
	SMSCode   string `json:"sms_code"`
}

type MerchantSendLoginCodeRequest struct {
	Phone string `json:"phone" binding:"required,len=11,numeric"`
}

type MerchantSendPasswordResetCodeRequest struct {
	Phone string `json:"phone" binding:"required,len=11,numeric"`
}

type MerchantResetPasswordRequest struct {
	Phone           string `json:"phone" binding:"required,len=11,numeric"`
	SMSCode         string `json:"sms_code" binding:"required,len=6,numeric"`
	NewPassword     string `json:"new_password" binding:"required,min=6,max=72"`
	ConfirmPassword string `json:"confirm_password" binding:"required,min=6,max=72"`
}

type MerchantChangePasswordRequest struct {
	OldPassword     string `json:"old_password" binding:"required,max=72"`
	NewPassword     string `json:"new_password" binding:"required,min=6,max=72"`
	ConfirmPassword string `json:"confirm_password" binding:"required,min=6,max=72"`
}

type MerchantRedeemCardRequest struct {
	Code string `json:"code" binding:"required,max=72"`
}

type UpdateMerchantInfoRequest struct {
	Name         string `json:"name" binding:"required,max=72"`
	ContactPhone string `json:"contact_phone" binding:"required,len=11,numeric"`
	ContactEmail string `json:"contact_email" binding:"omitempty,email"`
}

type CreateStoreRequest struct {
	Name          string `json:"name" binding:"required,max=72"`
	Address       string `json:"address"`
	ContactPhone  string `json:"contact_phone" binding:"required,len=11,numeric"`
	IsOpen        *bool  `json:"is_open"`
	BusinessHours string `json:"business_hours"`
	PauseReason   string `json:"pause_reason"`
	OrderMode     string `json:"order_mode" binding:"omitempty,oneof=pay_first submit_later"`
	AutoAccept    *bool  `json:"auto_accept"`
}

type UpdateStoreRequest struct {
	Name          string `json:"name" binding:"required,max=72"`
	Address       string `json:"address"`
	ContactPhone  string `json:"contact_phone" binding:"required,len=11,numeric"`
	Status        string `json:"status"`
	IsOpen        *bool  `json:"is_open"`
	BusinessHours string `json:"business_hours"`
	PauseReason   string `json:"pause_reason"`
	OrderMode     string `json:"order_mode" binding:"omitempty,oneof=pay_first submit_later"`
	AutoAccept    *bool  `json:"auto_accept"`
}

type SaveStoreProductRequest struct {
	StoreID              uint                            `json:"store_id" binding:"required,max=72"`
	Name                 string                          `json:"name" binding:"required,max=72"`
	Price                int64                           `json:"price" binding:"gte=0"`
	Description          string                          `json:"description"`
	ImageURL             string                          `json:"image_url"`
	Category             string                          `json:"category"`
	Status               string                          `json:"status" binding:"omitempty,oneof=active inactive"`
	Stock                *int                            `json:"stock" binding:"omitempty,gte=0"`
	Sort                 int                             `json:"sort"`
	SalesUnit            *string                         `json:"sales_unit"`
	Specification        *string                         `json:"specification"`
	MinimumOrderQuantity *int                            `json:"minimum_order_quantity"`
	PriceTiers           *[]StoreProductPriceTierRequest `json:"price_tiers"`
}

type StoreProductPriceTierRequest struct {
	MinQuantity int   `json:"min_quantity"`
	Price       int64 `json:"price"`
}

type CreateCustomerLeadRequest struct {
	CustomerName  string `json:"customer_name"`
	CustomerPhone string `json:"customer_phone" binding:"required,len=11,numeric"`
	Message       string `json:"message"`
}

type SavePromotionRequest struct {
	StoreID      *uint  `json:"store_id"`
	Title        string `json:"title" binding:"required,max=72"`
	Description  string `json:"description"`
	Type         string `json:"type" binding:"omitempty,oneof=amount discount"`
	Threshold    int64  `json:"threshold"`
	Discount     int64  `json:"discount"`
	DiscountRate int    `json:"discount_rate"`
	Status       string `json:"status" binding:"omitempty,oneof=draft published inactive"`
	ValidFrom    string `json:"valid_from"`
	ValidTo      string `json:"valid_to"`
}

type GeneratePromotionDraftRequest struct {
	CustomerTag string `json:"customer_tag" binding:"omitempty,max=60"`
}

type OpsCampaignPlanRequest struct {
	PlaybookKey string `json:"playbook_key" binding:"omitempty,max=60"`
}

type GenerateAIMarketingCopyRequest struct {
	Scenario    string `json:"scenario" binding:"omitempty,max=60"`
	CustomerTag string `json:"customer_tag" binding:"omitempty,max=60"`
	Goal        string `json:"goal" binding:"omitempty,max=500"`
	ProductName string `json:"product_name" binding:"omitempty,max=120"`
}

type GenerateAIReferralCopyRequest struct {
	ProductName string `json:"product_name" binding:"omitempty,max=120"`
	Tone        string `json:"tone" binding:"omitempty,max=60"`
	Goal        string `json:"goal" binding:"omitempty,max=500"`
}

type MerchantAIChatMessage struct {
	Role    string `json:"role" binding:"required,oneof=user assistant"`
	Content string `json:"content" binding:"required,max=500"`
}

type MerchantAIChatRequest struct {
	Message string                  `json:"message" binding:"required,max=500"`
	History []MerchantAIChatMessage `json:"history" binding:"omitempty,max=6,dive"`
}

type CreateMerchantTaskRequest struct {
	Title   string     `json:"title" binding:"required,max=200"`
	Content string     `json:"content" binding:"omitempty,max=2000"`
	Source  string     `json:"source" binding:"omitempty,oneof=ai_chat task_manual"`
	DueAt   *time.Time `json:"due_at"`
}

// SetMonthlyGoalRequest sets the current month's operating target.
// Amount is in cents to avoid float drift; the month is derived
// server-side (Beijing) and merchant_id only from login context.
type SetMonthlyGoalRequest struct {
	TargetAmountCents int64 `json:"target_amount_cents" binding:"required,gt=0,lte=100000000000"`
}

type GenerateAIShareReviewRequest struct {
	StartDate string `json:"start_date" binding:"omitempty,max=10"`
	EndDate   string `json:"end_date" binding:"omitempty,max=10"`
}

type CreateMerchantSubscriptionOrderRequest struct {
	PlanID         uint   `json:"plan_id" binding:"required,max=72"`
	PaymentChannel string `json:"payment_channel"`
	PayMode        string `json:"pay_mode"`
}

type SaveMerchantPaymentConfigRequest struct {
	Channel      string `json:"channel" binding:"required,oneof=alipay wechat bank"`
	Mode         string `json:"mode" binding:"omitempty,oneof=direct platform service_provider"`
	AccountName  string `json:"account_name" binding:"required,max=72"`
	AccountType  string `json:"account_type" binding:"omitempty,oneof=personal merchant"`
	AccountNo    string `json:"account_no" binding:"required,max=72"`
	AlipayQRCode string `json:"alipay_qr_code"`
	WechatQRCode string `json:"wechat_qr_code"`
	AppID        string `json:"app_id"`
	ContactPhone string `json:"contact_phone" binding:"omitempty,len=11,numeric"`
	Remark       string `json:"remark"`
}

type ReviewMerchantPaymentConfigRequest struct {
	Status      string `json:"status" binding:"omitempty,oneof=enabled disabled"`
	AuditStatus string `json:"audit_status" binding:"required,oneof=pending approved rejected"`
	AuditRemark string `json:"audit_remark"`
}

// CreateSupportTicketRequest is a merchant service request (P3-2, v18).
// Category is validated against the whitelist in the service layer;
// title/content length limits are enforced there too (rune counts).
type CreateSupportTicketRequest struct {
	Title    string `json:"title" binding:"required,max=72"`
	Content  string `json:"content" binding:"required,max=72"`
	Category string `json:"category" binding:"required,max=72"`
}

type CreateMerchantStaffRequest struct {
	DisplayName string `json:"display_name" binding:"required,max=72"`
	Phone       string `json:"phone" binding:"required,len=11,numeric"`
	Password    string `json:"password" binding:"required,min=6,max=72"`
}
type UpdateMerchantStaffStatusRequest struct {
	Status string `json:"status" binding:"required,oneof=active disabled"`
}
type ResetMerchantStaffPasswordRequest struct {
	Password string `json:"password" binding:"required,min=6,max=72"`
}

type MerchantLegalReconsentRequest struct {
	AgreedTerms      bool   `json:"agreed_terms"`
	AgreementVersion string `json:"agreement_version" binding:"max=64"`
}

type MerchantDataExitRequest struct {
	RequestType string `json:"request_type" binding:"required,max=40"`
	ConfirmText string `json:"confirm_text" binding:"required,max=40"`
	Reason      string `json:"reason" binding:"max=2000"`
}

type CustomerPrivacyRequest struct {
	StoreID     uint   `json:"store_id" binding:"required"`
	RequestType string `json:"request_type" binding:"required,max=40"`
	Phone       string `json:"phone" binding:"required,len=11,numeric"`
	Description string `json:"description" binding:"max=2000"`
}

type InfringementComplaintRequest struct {
	StoreID     uint   `json:"store_id" binding:"required"`
	RightType   string `json:"right_type" binding:"required,max=40"`
	Contact     string `json:"contact" binding:"required,max=120"`
	Target      string `json:"target" binding:"required,max=200"`
	Description string `json:"description" binding:"max=2000"`
}

type MerchantContractConfirmRequest struct {
	OrderNo          string `json:"order_no" binding:"required,max=50"`
	AgreedTerms      bool   `json:"agreed_terms"`
	AgreementVersion string `json:"agreement_version" binding:"max=64"`
}

type MerchantInvoiceRequest struct {
	OrderNo      string `json:"order_no" binding:"required,max=50"`
	InvoiceTitle string `json:"invoice_title" binding:"required,max=120"`
	TaxNo        string `json:"tax_no" binding:"max=40"`
	Email        string `json:"email" binding:"max=120"`
	Note         string `json:"note" binding:"max=500"`
}

type MerchantSubscriptionRefundRequest struct {
	OrderNo  string `json:"order_no" binding:"required,max=50"`
	Scenario string `json:"scenario" binding:"required,max=40"`
	Reason   string `json:"reason" binding:"required,max=2000"`
}

type MerchantAuthorizationRevokeRequest struct {
	Channel     string `json:"channel" binding:"required,max=40"`
	ConfirmText string `json:"confirm_text" binding:"required,max=40"`
}
