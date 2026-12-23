package service

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"log"
	"strings"
	"time"

	"gorm.io/gorm"

	"go-web-gin-health/internal/model"
)

// Z-2a partner feedback: share-experience entry ticket + partner order
// read. Welfare/benefit issuance and feedback callbacks are paused and
// intentionally not implemented here. The ticket only authorizes reading
// one completed order's whitelisted order data; it never carries rating
// or positive-review conditions.
const (
	PartnerFeedbackScope       = "feedback_order_read"
	PartnerFeedbackTicketTTL   = 10 * time.Minute
	DefaultPartnerFeedbackID   = "zhongcaoka"
	partnerFeedbackTicketBytes = 32
)

var (
	ErrPartnerFeedbackNotEligible = errors.New("partner feedback not eligible")
	ErrPartnerFeedbackInvalid     = errors.New("partner feedback ticket invalid")
	ErrPartnerFeedbackDisabled    = errors.New("partner feedback disabled")
)

type PartnerFeedbackService struct {
	db           *gorm.DB
	partnerID    string
	apiKeySHA256 string
	now          func() time.Time
}

func NewPartnerFeedbackService(db *gorm.DB, partnerID, apiKeySHA256 string) *PartnerFeedbackService {
	partnerID = strings.TrimSpace(partnerID)
	if partnerID == "" {
		partnerID = DefaultPartnerFeedbackID
	}
	return &PartnerFeedbackService{
		db:           db,
		partnerID:    partnerID,
		apiKeySHA256: strings.ToLower(strings.TrimSpace(apiKeySHA256)),
		now:          time.Now,
	}
}

type PartnerFeedbackTicketIssue struct {
	Ticket    string    `json:"ticket"`
	ExpiresAt time.Time `json:"expires_at"`
	Scope     string    `json:"scope"`
}

// IssueTicket mints a ticket for a completed, payment-satisfied store
// order. The customer proves ownership with the existing order access
// token, which itself is never shared with the partner.
func (s *PartnerFeedbackService) IssueTicket(orderNo, accessToken string) (*PartnerFeedbackTicketIssue, error) {
	var order model.Order
	if err := s.db.Where("order_no = ?", strings.TrimSpace(orderNo)).First(&order).Error; err != nil {
		return nil, ErrPartnerFeedbackNotEligible
	}
	if order.OrderType != "store_order" || !customerOrderAccessTokenMatches(&order, accessToken) {
		return nil, ErrPartnerFeedbackNotEligible
	}
	if order.Status != "completed" || !orderPaymentSatisfied(order) || order.MerchantID == nil || order.StoreID == nil {
		return nil, ErrPartnerFeedbackNotEligible
	}
	var secret [partnerFeedbackTicketBytes]byte
	if _, err := rand.Read(secret[:]); err != nil {
		return nil, err
	}
	ticket := base64.RawURLEncoding.EncodeToString(secret[:])
	now := s.now()
	row := model.PartnerFeedbackTicket{
		TokenHash:  hashPartnerFeedbackTicket(ticket),
		PartnerID:  s.partnerID,
		MerchantID: *order.MerchantID,
		StoreID:    *order.StoreID,
		OrderID:    order.ID,
		Scope:      PartnerFeedbackScope,
		ExpiresAt:  now.Add(PartnerFeedbackTicketTTL),
	}
	if err := s.db.Create(&row).Error; err != nil {
		return nil, err
	}
	return &PartnerFeedbackTicketIssue{Ticket: ticket, ExpiresAt: row.ExpiresAt, Scope: row.Scope}, nil
}

type PartnerFeedbackOrderItem struct {
	Name           string `json:"name"`
	Quantity       int    `json:"quantity"`
	UnitPriceCents int64  `json:"unit_price_cents"`
	SubtotalCents  int64  `json:"subtotal_cents"`
}

// PartnerFeedbackOrder is the whitelist response for the whole order:
// store, status, times, item prices/subtotals and order amounts (all
// amounts in cents). It never includes phone, payment credential,
// internal token, customer identity, or internal IDs. Diners is always
// null with DinersAvailable=false because the order model has no
// diner-count field; it is never fabricated.
type PartnerFeedbackOrder struct {
	OrderRef            string                     `json:"order_ref"`
	StoreName           string                     `json:"store_name"`
	Status              string                     `json:"status"`
	OrderedAt           time.Time                  `json:"ordered_at"`
	CompletedAt         time.Time                  `json:"completed_at"`
	Items               []PartnerFeedbackOrderItem `json:"items"`
	ItemsAvailable      bool                       `json:"items_available"`
	AmountCents         int64                      `json:"amount_cents"`
	DiscountAmountCents int64                      `json:"discount_amount_cents"`
	TotalAmountCents    int64                      `json:"total_amount_cents"`
	PaidAmountCents     int64                      `json:"paid_amount_cents"`
	Diners              *int                       `json:"diners"`
	DinersAvailable     bool                       `json:"diners_available"`
	FeedbackEligible    bool                       `json:"feedback_eligible"`
}

// RedeemTicket consumes the ticket exactly once (conditional update, so
// concurrent redemptions yield one success) and returns the whitelist
// order view. API key + ticket are both required. All failure modes
// return the same error to avoid enumeration.
func (s *PartnerFeedbackService) RedeemTicket(apiKey, ticket string) (*PartnerFeedbackOrder, error) {
	if s.apiKeySHA256 == "" {
		return nil, ErrPartnerFeedbackDisabled
	}
	if !s.apiKeyMatches(apiKey) || strings.TrimSpace(ticket) == "" {
		return nil, ErrPartnerFeedbackInvalid
	}
	now := s.now()
	hash := hashPartnerFeedbackTicket(strings.TrimSpace(ticket))
	result := s.db.Model(&model.PartnerFeedbackTicket{}).
		Where("token_hash = ? AND partner_id = ? AND scope = ? AND consumed_at IS NULL AND revoked_at IS NULL AND expires_at > ?",
			hash, s.partnerID, PartnerFeedbackScope, now).
		Update("consumed_at", now)
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected != 1 {
		log.Printf("partner_feedback redeem rejected partner=%s ticket_hash_prefix=%s", s.partnerID, hash[:8])
		return nil, ErrPartnerFeedbackInvalid
	}
	var row model.PartnerFeedbackTicket
	if err := s.db.Where("token_hash = ?", hash).First(&row).Error; err != nil {
		return nil, ErrPartnerFeedbackInvalid
	}
	var order model.Order
	if err := s.db.Where("id = ? AND merchant_id = ? AND store_id = ?", row.OrderID, row.MerchantID, row.StoreID).First(&order).Error; err != nil {
		return nil, ErrPartnerFeedbackInvalid
	}
	if order.Status != "completed" || !orderPaymentSatisfied(order) {
		return nil, ErrPartnerFeedbackInvalid
	}
	var store model.Store
	storeName := ""
	if err := s.db.Where("id = ? AND merchant_id = ?", row.StoreID, row.MerchantID).First(&store).Error; err == nil {
		storeName = store.Name
	}
	var items []model.OrderItem
	if err := s.db.Where("order_id = ?", order.ID).Order("id ASC").Find(&items).Error; err != nil {
		return nil, err
	}
	out := &PartnerFeedbackOrder{
		OrderRef:            partnerFeedbackOrderRef(hash, order.OrderNo),
		StoreName:           storeName,
		Status:              order.Status,
		OrderedAt:           order.CreatedAt,
		CompletedAt:         order.UpdatedAt,
		Items:               make([]PartnerFeedbackOrderItem, 0, len(items)),
		ItemsAvailable:      len(items) > 0,
		AmountCents:         order.Amount,
		DiscountAmountCents: order.DiscountAmount,
		TotalAmountCents:    order.TotalAmount,
		// Redemption only succeeds for completed, payment-satisfied
		// orders, so the system-confirmed paid amount equals the
		// payable total. This is a system record, not a claim of
		// channel arrival.
		PaidAmountCents:  order.TotalAmount,
		Diners:           nil,
		DinersAvailable:  false,
		FeedbackEligible: true,
	}
	for _, item := range items {
		out.Items = append(out.Items, PartnerFeedbackOrderItem{
			Name:           item.ProductNameSnapshot,
			Quantity:       item.Quantity,
			UnitPriceCents: item.UnitPrice,
			SubtotalCents:  item.Amount,
		})
	}
	log.Printf("partner_feedback redeem ok partner=%s ticket_hash_prefix=%s order_id=%d items=%d", s.partnerID, hash[:8], order.ID, len(items))
	return out, nil
}

// RevokeTickets revokes unconsumed tickets for one merchant order.
// Internal operation only; not exposed to the partner.
func (s *PartnerFeedbackService) RevokeTickets(merchantID, orderID uint) (int64, error) {
	now := s.now()
	result := s.db.Model(&model.PartnerFeedbackTicket{}).
		Where("merchant_id = ? AND order_id = ? AND consumed_at IS NULL AND revoked_at IS NULL", merchantID, orderID).
		Update("revoked_at", now)
	return result.RowsAffected, result.Error
}

func (s *PartnerFeedbackService) apiKeyMatches(apiKey string) bool {
	apiKey = strings.TrimSpace(apiKey)
	if apiKey == "" || s.apiKeySHA256 == "" {
		return false
	}
	sum := sha256.Sum256([]byte(apiKey))
	provided := hex.EncodeToString(sum[:])
	return subtle.ConstantTimeCompare([]byte(provided), []byte(s.apiKeySHA256)) == 1
}

func hashPartnerFeedbackTicket(ticket string) string {
	sum := sha256.Sum256([]byte(ticket))
	return hex.EncodeToString(sum[:])
}

func partnerFeedbackOrderRef(ticketHash, orderNo string) string {
	sum := sha256.Sum256([]byte(ticketHash + ":" + orderNo))
	return hex.EncodeToString(sum[:])[:32]
}
