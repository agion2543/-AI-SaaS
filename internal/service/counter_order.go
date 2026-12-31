package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"

	"go-web-gin-health/internal/dto"
	"go-web-gin-health/internal/model"
	"go-web-gin-health/internal/repository"
)

// CounterOrderOptions is everything the merchant mobile counter-order page
// needs in one call: the store's active products, configured tables and the
// display-only receiving QR config. Staff may read this (daily operation)
// but it never exposes payment-config editing fields such as account_no.
type CounterOrderOptions struct {
	Store         model.Store                  `json:"store"`
	Products      []model.StoreProduct         `json:"products"`
	Tables        []CounterOrderTable          `json:"tables"`
	PaymentConfig *model.MerchantPaymentConfig `json:"-"`
}

type CounterOrderTable struct {
	TableNo int    `json:"table_no"`
	Label   string `json:"label"`
}

func (s *OrderService) counterOrderStore(merchantID, storeID uint) (*model.Store, error) {
	store, err := s.stores.FindByIDWithMerchant(storeID)
	if err != nil || store.MerchantID != merchantID {
		return nil, errors.New("store not found")
	}
	if store.Status != "active" || store.Merchant.Status != "active" {
		return nil, errors.New("store is unavailable")
	}
	return store, nil
}

func (s *OrderService) CounterOrderOptions(merchantID, storeID uint) (*CounterOrderOptions, error) {
	store, err := s.counterOrderStore(merchantID, storeID)
	if err != nil {
		return nil, err
	}
	products, err := s.products.ListActiveByStore(storeID)
	if err != nil {
		return nil, err
	}
	tables := []CounterOrderTable{}
	var config model.StoreTableConfig
	if err := s.db.Where("store_id = ?", storeID).First(&config).Error; err == nil && config.TableCount > 0 {
		var rows []model.StoreTable
		_ = s.db.Where("store_id = ?", storeID).Find(&rows).Error
		labels := map[int]string{}
		for _, row := range rows {
			labels[row.TableNo] = row.TableLabel
		}
		for no := 1; no <= config.TableCount; no++ {
			label := strings.TrimSpace(labels[no])
			if label == "" {
				label = fmt.Sprintf("%d号桌", no)
			}
			tables = append(tables, CounterOrderTable{TableNo: no, Label: label})
		}
	}
	paymentConfig, err := loadPublicMerchantPaymentConfig(s.db, merchantID)
	if err != nil {
		return nil, err
	}
	return &CounterOrderOptions{Store: *store, Products: products, Tables: tables, PaymentConfig: paymentConfig}, nil
}

// CreateMerchantCounterOrder creates a store order on behalf of a customer
// who does not scan-order (代客点单). It reuses the store-order pricing,
// order_items writing and status machine; the only differences are the
// merchant_counter channel (statistics stay separable from scan orders),
// no coupon/promotion matching, and the table/takeout note. Payment stays
// the existing static merchant QR plus manual merchant confirmation; the
// QR display slot is where a future dynamic code will render.
func (s *OrderService) CreateMerchantCounterOrder(merchantID uint, req dto.CreateCounterOrderRequest) (*model.Order, *model.MerchantPaymentConfig, error) {
	store, err := s.counterOrderStore(merchantID, req.StoreID)
	if err != nil {
		return nil, nil, err
	}
	if !store.IsOpen {
		return nil, nil, errors.New("store is unavailable")
	}
	if err := requireMerchantAcceptsNewStoreOrders(store.Merchant, time.Now()); err != nil {
		return nil, nil, err
	}
	if blocked, plan, err := MaintenanceBlocksModule(s.db, MaintenanceModuleOrdering); err != nil {
		return nil, nil, err
	} else if blocked {
		return nil, nil, MaintenanceOrderBlockError(plan)
	}
	tableNote := "外带"
	if req.TableNo > 0 {
		var config model.StoreTableConfig
		if err := s.db.Where("store_id = ?", store.ID).First(&config).Error; err != nil || req.TableNo > config.TableCount {
			return nil, nil, errors.New("所选桌台不存在，请刷新后重试")
		}
		tableNote = fmt.Sprintf("%d号桌", req.TableNo)
		var row model.StoreTable
		if err := s.db.Where("store_id = ? AND table_no = ?", store.ID, req.TableNo).First(&row).Error; err == nil && strings.TrimSpace(row.TableLabel) != "" {
			tableNote = strings.TrimSpace(row.TableLabel)
		}
	} else if req.TableNo < 0 {
		return nil, nil, errors.New("所选桌台不存在，请刷新后重试")
	}
	orderItems, err := aggregateCustomerOrderItems(req.Items)
	if err != nil {
		return nil, nil, err
	}
	productIDs := make([]uint, 0, len(orderItems))
	for _, item := range orderItems {
		productIDs = append(productIDs, item.ProductID)
	}
	products, err := s.products.FindActiveByIDs(store.ID, productIDs)
	if err != nil {
		return nil, nil, err
	}
	if len(products) != len(productIDs) {
		return nil, nil, errors.New("some products are unavailable")
	}
	productMap := make(map[uint]model.StoreProduct, len(products))
	for _, product := range products {
		productMap[product.ID] = product
	}
	snapshots := make([]StoreOrderItemSnapshot, 0, len(orderItems))
	var total int64
	for _, item := range orderItems {
		snapshot, lineAmount, err := buildStoreOrderItemSnapshot(productMap[item.ProductID], item.Quantity)
		if err != nil {
			return nil, nil, err
		}
		total, err = addStoreOrderAmount(total, lineAmount)
		if err != nil {
			return nil, nil, err
		}
		snapshots = append(snapshots, snapshot)
	}
	itemsJSON, err := json.Marshal(snapshots)
	if err != nil {
		return nil, nil, err
	}
	var paymentConfig *model.MerchantPaymentConfig
	if total > 0 {
		paymentConfig, err = loadPublicMerchantPaymentConfig(s.db, merchantID)
		if err != nil {
			return nil, nil, err
		}
		if paymentConfig == nil {
			return nil, nil, errors.New("门店尚未启用已审核的商家收款码，暂不能代客点单收款")
		}
	}
	_, tokenHash, err := newCustomerOrderAccessToken()
	if err != nil {
		return nil, nil, errors.New("could not generate order access token")
	}
	// Submitted (not pending): the merchant is present at creation, so
	// manual payment confirmation is allowed without a customer
	// payment mark, reusing the existing confirm state machine.
	status := "submitted"
	order := &model.Order{
		OrderNo:                 fmt.Sprintf("CORD%d", time.Now().UnixNano()),
		CustomerAccessTokenHash: tokenHash,
		OrderType:               "store_order",
		MerchantID:              &store.MerchantID,
		StoreID:                 &store.ID,
		Amount:                  total,
		TotalAmount:             total,
		Items:                   string(itemsJSON),
		MerchantNote:            "代客点单 · " + tableNote,
		Status:                  status,
		PaymentChannel:          "merchant_qr",
		Channel:                 model.OrderChannelMerchantCounter,
		TableNo:                 req.TableNo,
		TableLabel:              tableNote,
	}
	order.OperationLogs = s.appendOrderLog("", "counter_order_created", "商家代客点单（"+tableNote+"），待顾客扫码付款后由商家确认收款")
	if err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := repository.NewOrderRepository(tx).Create(order); err != nil {
			return err
		}
		return writeStoreOrderItems(tx, order.ID, snapshots)
	}); err != nil {
		return nil, nil, err
	}
	order.Store = store
	order.Merchant = &store.Merchant
	return order, paymentConfig, nil
}
