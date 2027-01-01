package dto

type CreateOrderRequest struct {
	PackageID      uint   `json:"package_id" binding:"required"`
	PaymentChannel string `json:"payment_channel" binding:"required"`
	PayMode        string `json:"pay_mode,omitempty"`
	AutoRenew      bool   `json:"auto_renew"`
}

type CustomerOrderItemRequest struct {
	ProductID uint  `json:"product_id" binding:"required"`
	Quantity  int   `json:"quantity" binding:"required,min=1"`
	Price     int64 `json:"price"`
}

type CreateCustomerOrderRequest struct {
	StoreID        uint                       `json:"store_id" binding:"required"`
	CustomerPhone  string                     `json:"customer_phone"`
	CustomerNote   string                     `json:"customer_note"`
	ShareCode      string                     `json:"share_code"`
	CouponNo       string                     `json:"coupon_no"`
	PaymentChannel string                     `json:"payment_channel"`
	PayMode        string                     `json:"pay_mode"`
	RequestKey     string                     `json:"request_key,omitempty"`
	AccessToken    string                     `json:"access_token,omitempty"`
	Items          []CustomerOrderItemRequest `json:"items" binding:"required"`
}

// CreateCounterOrderRequest is a merchant-placed order (代客点单).
// TableNo 0 means takeout; prices are always recomputed server-side.
type CreateCounterOrderRequest struct {
	StoreID uint                       `json:"store_id" binding:"required"`
	TableNo int                        `json:"table_no"`
	Items   []CustomerOrderItemRequest `json:"items" binding:"required"`
}

type AppendCustomerOrderItemsRequest struct {
	CustomerNote       string                     `json:"customer_note"`
	RequestKey         string                     `json:"request_key,omitempty"`
	RequestFingerprint string                     `json:"-"`
	Items              []CustomerOrderItemRequest `json:"items" binding:"required"`
}

type RecoverCustomerOrderRequest struct {
	RequestKey  string `json:"request_key" binding:"required"`
	AccessToken string `json:"access_token" binding:"required"`
}

type RecoverCustomerOrderAppendRequest struct {
	RequestKey string `json:"request_key" binding:"required"`
}

type RetryCustomerOrderPaymentRequest struct {
	PayMode string `json:"pay_mode"`
}

type ReviewCustomerOrderRequest struct {
	Rating int    `json:"rating" binding:"required,min=1,max=5"`
	Review string `json:"review"`
}

type MerchantOrderFilterRequest struct {
	Status   string `form:"status"`
	StoreID  uint   `form:"store_id"`
	Page     int    `form:"page"`
	PageSize int    `form:"page_size"`
}

// CloseMerchantOrderRequest optionally distinguishes a merchant rejection
// (拒单, action="reject" with a required reason) from a plain close.
// Rejecting a refund is NOT a close action and has no representation here.
type CloseMerchantOrderRequest struct {
	Action string `json:"action"`
	Reason string `json:"reason"`
}

// RejectPaymentMarkRequest carries the preset rejection reason code
// and an optional customer-visible note (C1 backend; merchant UI is C2).
type RejectPaymentMarkRequest struct {
	ReasonCode string `json:"reason_code"`
	ReasonNote string `json:"reason_note"`
}

type UpdateMerchantOrderNoteRequest struct {
	MerchantNote string `json:"merchant_note"`
}

// CustomerRefundRequest is only a request to the merchant; it never
// executes a refund or changes order/payment state by itself.
type CustomerRefundRequest struct {
	AmountCents int64  `json:"amount_cents"`
	Reason      string `json:"reason"`
}

type RejectCustomerRefundRequest struct {
	Reason string `json:"reason"`
}

type RefundOrderRequest struct {
	Amount         int64  `json:"amount"`
	Full           bool   `json:"full"`
	Reason         string `json:"reason"`
	IdempotencyKey string `json:"idempotency_key,omitempty"`
}

// RefundReviewRequest is the super-admin decision on a pending-review
// refund (M2). Approve dispatches the refund; reject releases the
// reservation. A rejection reason is required.
type RefundReviewRequest struct {
	Approve bool   `json:"approve"`
	Reason  string `json:"reason"`
}

// RefundReviewThresholdRequest sets the M2 review threshold in cents
// (0..100000000; default 100000 = 1000 yuan; 0 means every refund needs
// review).
type RefundReviewThresholdRequest struct {
	ThresholdCents int64 `json:"threshold_cents"`
}

type PaymentCallbackRequest struct {
	OrderNo        string      `json:"order_no" binding:"required"`
	TransactionNo  string      `json:"transaction_no" binding:"required"`
	PaymentChannel string      `json:"payment_channel" binding:"required"`
	Amount         int64       `json:"amount" binding:"required"`
	Status         string      `json:"status" binding:"required,oneof=success failed"`
	RawPayload     interface{} `json:"raw_payload"`
}

type RedeemCardRequest struct {
	Code string `json:"code" binding:"required"`
}

type BindDeviceRequest struct {
	DeviceID string `json:"device_id" binding:"required"`
}
