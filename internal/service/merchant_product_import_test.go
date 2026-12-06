package service

import (
	"archive/zip"
	"bytes"
	"errors"
	"testing"

	"go-web-gin-health/internal/model"
)

func TestProductImportPreviewDuplicatesAndAtomicFailure(t *testing.T) {
	db := newOrderBoundaryTestDB(t)
	merchant, store, _ := createSyntheticPricingProduct(t, db, 100, 1, nil)
	svc := NewMerchantService(nil, db)
	csvContent := []byte("商品名称,价格（元）,分类,状态\n合成商品,2.00,合成,上架\n新品,12.50,主食,上架\n新品,13,主食,下架\n坏价,abc,主食,上架\n")
	preview, err := svc.ImportStoreProducts(merchant.ID, store.ID, "products.csv", csvContent, true)
	if err != nil {
		t.Fatal(err)
	}
	if preview.TotalRows != 4 || preview.ValidRows != 1 || preview.ErrorRows != 3 || preview.Imported {
		t.Fatalf("unexpected preview: %+v", preview)
	}
	result, err := svc.ImportStoreProducts(merchant.ID, store.ID, "products.csv", csvContent, false)
	if !errors.Is(err, ErrProductImportInvalid) || result == nil || result.Imported {
		t.Fatalf("invalid import result=%+v err=%v", result, err)
	}
	var count int64
	db.Model(&model.StoreProduct{}).Where("store_id = ?", store.ID).Count(&count)
	if count != 1 {
		t.Fatalf("failed import partially inserted rows, count=%d", count)
	}
}

func TestProductImportCSVAndXLSXSuccess(t *testing.T) {
	db := newOrderBoundaryTestDB(t)
	merchant, store, _ := createSyntheticPricingProduct(t, db, 100, 1, nil)
	svc := NewMerchantService(nil, db)
	result, err := svc.ImportStoreProducts(merchant.ID, store.ID, "products.csv", []byte("商品名称,价格（元）,分类\n牛肉面,18.5,主食\n柠檬茶,9,饮品\n"), false)
	if err != nil || !result.Imported || result.ImportedNum != 2 {
		t.Fatalf("csv import result=%+v err=%v", result, err)
	}
	xlsx := buildInlineStringXLSX(t)
	result, err = svc.ImportStoreProducts(merchant.ID, store.ID, "products.xlsx", xlsx, false)
	if err != nil || !result.Imported || result.ImportedNum != 1 {
		t.Fatalf("xlsx import result=%+v err=%v", result, err)
	}
	var product model.StoreProduct
	if err := db.Where("store_id = ? AND name = ?", store.ID, " XLSX商品 ").First(&product).Error; err == nil {
		t.Fatal("product name should be trimmed")
	}
	if err := db.Where("store_id = ? AND name = ?", store.ID, "XLSX商品").First(&product).Error; err != nil {
		t.Fatal(err)
	}
	if product.Price != 1234 || product.Category != "套餐" {
		t.Fatalf("unexpected xlsx product: %+v", product)
	}
}

func buildInlineStringXLSX(t *testing.T) []byte {
	t.Helper()
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	sheet := `<?xml version="1.0" encoding="UTF-8"?><worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>` +
		`<row r="1"><c r="A1" t="inlineStr"><is><t>商品名称</t></is></c><c r="B1" t="inlineStr"><is><t>价格（元）</t></is></c><c r="C1" t="inlineStr"><is><t>分类</t></is></c></row>` +
		`<row r="2"><c r="A2" t="inlineStr"><is><t> XLSX商品 </t></is></c><c r="B2"><v>12.34</v></c><c r="C2" t="inlineStr"><is><t>套餐</t></is></c></row>` +
		`</sheetData></worksheet>`
	file, err := writer.Create("xl/worksheets/sheet1.xml")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.Write([]byte(sheet)); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}
