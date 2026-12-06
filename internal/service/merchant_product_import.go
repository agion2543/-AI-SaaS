package service

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/url"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"
	"gorm.io/gorm"

	"go-web-gin-health/internal/model"
)

var ErrProductImportInvalid = errors.New("商品导入文件存在错误，未导入任何商品")

const (
	maxProductImportRows     = 500
	maxProductImportColumns  = 30
	maxProductImportXMLEntry = 10 << 20
)

type ProductImportRow struct {
	RowNumber            int      `json:"row_number"`
	Name                 string   `json:"name"`
	Category             string   `json:"category"`
	PriceCents           int64    `json:"price_cents"`
	PriceYuan            string   `json:"price_yuan"`
	Description          string   `json:"description,omitempty"`
	Status               string   `json:"status"`
	Sort                 int      `json:"sort"`
	SalesUnit            string   `json:"sales_unit,omitempty"`
	Specification        string   `json:"specification,omitempty"`
	MinimumOrderQuantity int      `json:"minimum_order_quantity"`
	ImageURL             string   `json:"image_url,omitempty"`
	Errors               []string `json:"errors"`
}

type ProductImportResult struct {
	StoreID     uint               `json:"store_id"`
	DryRun      bool               `json:"dry_run"`
	Imported    bool               `json:"imported"`
	TotalRows   int                `json:"total_rows"`
	ValidRows   int                `json:"valid_rows"`
	ErrorRows   int                `json:"error_rows"`
	ImportedNum int                `json:"imported_count"`
	Rows        []ProductImportRow `json:"rows"`
}

var productImportHeaders = map[string]string{
	"商品名称": "name", "商品名": "name", "名称": "name", "name": "name", "product_name": "name",
	"价格": "price", "价格（元）": "price", "价格(元)": "price", "售价": "price", "售价（元）": "price", "售价(元)": "price", "price": "price", "price_yuan": "price",
	"分类": "category", "商品分类": "category", "category": "category",
	"描述": "description", "商品描述": "description", "description": "description",
	"状态": "status", "商品状态": "status", "status": "status",
	"排序": "sort", "sort": "sort",
	"销售单位": "sales_unit", "单位": "sales_unit", "sales_unit": "sales_unit",
	"规格": "specification", "规格说明": "specification", "specification": "specification",
	"最低购买量": "minimum_order_quantity", "起订量": "minimum_order_quantity", "minimum_order_quantity": "minimum_order_quantity",
	"图片": "image_url", "图片url": "image_url", "图片URL": "image_url", "image_url": "image_url",
}

func ParseProductImportFile(filename string, content []byte) ([][]string, error) {
	switch strings.ToLower(filepath.Ext(filename)) {
	case ".csv", ".tsv":
		return parseProductImportCSV(content)
	case ".xlsx":
		return parseProductImportXLSX(content)
	default:
		return nil, errors.New("仅支持 .xlsx、.csv、.tsv 文件")
	}
}

func parseProductImportCSV(content []byte) ([][]string, error) {
	content = bytes.TrimPrefix(content, []byte{0xef, 0xbb, 0xbf})
	if !utf8.Valid(content) {
		decoded, err := simplifiedchinese.GB18030.NewDecoder().Bytes(content)
		if err != nil {
			return nil, errors.New("CSV 文件编码无法识别，请另存为 UTF-8 CSV 或 XLSX")
		}
		content = decoded
	}
	firstLine := strings.SplitN(string(content), "\n", 2)[0]
	delimiter := ','
	if strings.Count(firstLine, "\t") > strings.Count(firstLine, ",") {
		delimiter = '\t'
	} else if strings.Count(firstLine, ";") > strings.Count(firstLine, ",") {
		delimiter = ';'
	}
	reader := csv.NewReader(bytes.NewReader(content))
	reader.Comma = delimiter
	reader.FieldsPerRecord = -1
	reader.TrimLeadingSpace = true
	rows, err := reader.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("CSV 解析失败：%w", err)
	}
	return rows, nil
}

type xlsxSharedStrings struct {
	Items []struct {
		Texts []string `xml:"t"`
		Runs  []struct {
			Text string `xml:"t"`
		} `xml:"r"`
	} `xml:"si"`
}
type xlsxSheet struct {
	Rows []struct {
		Number int `xml:"r,attr"`
		Cells  []struct {
			Ref    string `xml:"r,attr"`
			Type   string `xml:"t,attr"`
			Value  string `xml:"v"`
			Inline *struct {
				Texts []string `xml:"t"`
				Runs  []struct {
					Text string `xml:"t"`
				} `xml:"r"`
			} `xml:"is"`
		} `xml:"c"`
	} `xml:"sheetData>row"`
}

func parseProductImportXLSX(content []byte) ([][]string, error) {
	archive, err := zip.NewReader(bytes.NewReader(content), int64(len(content)))
	if err != nil {
		return nil, errors.New("XLSX 文件无法打开，请确认文件未损坏")
	}
	entries := map[string]*zip.File{}
	var sheets []string
	for _, file := range archive.File {
		entries[file.Name] = file
		if strings.HasPrefix(file.Name, "xl/worksheets/") && strings.HasSuffix(file.Name, ".xml") {
			sheets = append(sheets, file.Name)
		}
	}
	if len(sheets) == 0 {
		return nil, errors.New("XLSX 文件中没有工作表")
	}
	sort.Strings(sheets)
	sheetName := sheets[0]
	if _, ok := entries["xl/worksheets/sheet1.xml"]; ok {
		sheetName = "xl/worksheets/sheet1.xml"
	}
	readEntry := func(name string) ([]byte, error) {
		file := entries[name]
		if file == nil {
			return nil, nil
		}
		if file.UncompressedSize64 > maxProductImportXMLEntry {
			return nil, errors.New("XLSX 工作表过大")
		}
		reader, err := file.Open()
		if err != nil {
			return nil, err
		}
		defer reader.Close()
		return io.ReadAll(io.LimitReader(reader, maxProductImportXMLEntry+1))
	}
	shared := []string{}
	if raw, err := readEntry("xl/sharedStrings.xml"); err != nil {
		return nil, err
	} else if len(raw) > 0 {
		var parsed xlsxSharedStrings
		if err := xml.Unmarshal(raw, &parsed); err != nil {
			return nil, errors.New("XLSX 共享文本解析失败")
		}
		for _, item := range parsed.Items {
			text := strings.Join(item.Texts, "")
			for _, run := range item.Runs {
				text += run.Text
			}
			shared = append(shared, text)
		}
	}
	raw, err := readEntry(sheetName)
	if err != nil {
		return nil, err
	}
	var sheet xlsxSheet
	if err := xml.Unmarshal(raw, &sheet); err != nil {
		return nil, errors.New("XLSX 工作表解析失败")
	}
	rows := make([][]string, 0, len(sheet.Rows))
	for _, sourceRow := range sheet.Rows {
		row := []string{}
		for _, cell := range sourceRow.Cells {
			column := xlsxColumnIndex(cell.Ref)
			if column < 0 || column >= maxProductImportColumns {
				continue
			}
			for len(row) <= column {
				row = append(row, "")
			}
			value := strings.TrimSpace(cell.Value)
			switch cell.Type {
			case "s":
				if index, err := strconv.Atoi(value); err == nil && index >= 0 && index < len(shared) {
					value = shared[index]
				} else {
					value = ""
				}
			case "inlineStr":
				value = ""
				if cell.Inline != nil {
					value = strings.Join(cell.Inline.Texts, "")
					for _, run := range cell.Inline.Runs {
						value += run.Text
					}
				}
			case "b":
				if value == "1" {
					value = "true"
				} else {
					value = "false"
				}
			}
			row[column] = strings.TrimSpace(value)
		}
		rows = append(rows, row)
	}
	return rows, nil
}

func xlsxColumnIndex(ref string) int {
	index := 0
	seen := false
	for _, char := range ref {
		if char < 'A' || char > 'Z' {
			break
		}
		seen = true
		index = index*26 + int(char-'A'+1)
	}
	if !seen {
		return -1
	}
	return index - 1
}

func normalizeProductImportKey(name, category string) string {
	normalize := func(value string) string {
		return strings.ToLower(strings.Join(strings.Fields(strings.TrimSpace(value)), " "))
	}
	return normalize(name) + "\x00" + normalize(category)
}

func parseImportPriceCents(value string) (int64, error) {
	value = strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(value, ",", ""), "¥", ""))
	value = strings.TrimSuffix(value, "元")
	if value == "" {
		return 0, errors.New("价格不能为空")
	}
	parts := strings.Split(value, ".")
	if len(parts) > 2 || parts[0] == "" {
		return 0, errors.New("价格格式不正确")
	}
	yuan, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || yuan < 0 || yuan > 100000000 {
		return 0, errors.New("价格必须是 0 到 1 亿元之间的金额")
	}
	cents := yuan * 100
	if len(parts) == 2 {
		if len(parts[1]) == 0 || len(parts[1]) > 2 {
			return 0, errors.New("价格最多保留两位小数")
		}
		fraction, err := strconv.ParseInt((parts[1] + "00")[:2], 10, 64)
		if err != nil {
			return 0, errors.New("价格格式不正确")
		}
		cents += fraction
	}
	return cents, nil
}

func buildProductImportRows(table [][]string, existing map[string]bool) ([]ProductImportRow, error) {
	// Drop leading blank rows, then require a recognizable header.
	for len(table) > 0 && rowIsBlank(table[0]) {
		table = table[1:]
	}
	if len(table) < 2 {
		return nil, errors.New("文件至少需要表头和一行商品")
	}
	if len(table[0]) > maxProductImportColumns {
		return nil, errors.New("文件列数过多")
	}
	columns := map[string]int{}
	for index, header := range table[0] {
		key := strings.TrimSpace(strings.TrimPrefix(header, "\ufeff"))
		if field, ok := productImportHeaders[key]; ok {
			if _, duplicate := columns[field]; duplicate {
				return nil, fmt.Errorf("表头“%s”重复", header)
			}
			columns[field] = index
		} else if key != "" {
			// Unknown columns are ignored for compatibility with merchant sheets.
			continue
		}
	}
	if _, ok := columns["name"]; !ok {
		return nil, errors.New("缺少“商品名称”列")
	}
	if _, ok := columns["price"]; !ok {
		return nil, errors.New("缺少“价格（元）”列")
	}
	dataRows := table[1:]
	if len(dataRows) > maxProductImportRows {
		return nil, fmt.Errorf("单次最多导入 %d 行商品", maxProductImportRows)
	}
	seen := map[string]int{}
	rows := make([]ProductImportRow, 0, len(dataRows))
	for offset, cells := range dataRows {
		if rowIsBlank(cells) {
			continue
		}
		get := func(field string) string {
			index, ok := columns[field]
			if !ok || index >= len(cells) {
				return ""
			}
			return strings.TrimSpace(cells[index])
		}
		row := ProductImportRow{
			RowNumber: offset + 2, Name: get("name"), Category: get("category"),
			Description: get("description"), Status: "active", Sort: 100,
			SalesUnit: get("sales_unit"), Specification: get("specification"),
			MinimumOrderQuantity: 1, ImageURL: get("image_url"), Errors: []string{},
		}
		if row.Category == "" {
			row.Category = "默认分类"
		}
		if row.Name == "" {
			row.Errors = append(row.Errors, "商品名称不能为空")
		} else if len([]rune(row.Name)) > 120 {
			row.Errors = append(row.Errors, "商品名称不能超过 120 个字符")
		}
		if len([]rune(row.Category)) > 80 {
			row.Errors = append(row.Errors, "分类不能超过 80 个字符")
		}
		if len([]rune(row.Description)) > 500 {
			row.Errors = append(row.Errors, "描述不能超过 500 个字符")
		}
		price, err := parseImportPriceCents(get("price"))
		if err != nil {
			row.Errors = append(row.Errors, err.Error())
		} else {
			row.PriceCents = price
			row.PriceYuan = fmt.Sprintf("%d.%02d", price/100, price%100)
		}
		switch strings.ToLower(get("status")) {
		case "", "active", "上架", "已上架", "展示":
			row.Status = "active"
		case "inactive", "下架", "已下架", "隐藏":
			row.Status = "inactive"
		default:
			row.Errors = append(row.Errors, "状态只能填上架或下架")
		}
		if value := get("sort"); value != "" {
			sortValue, err := strconv.Atoi(value)
			if err != nil || sortValue < 1 || sortValue > 1000000 {
				row.Errors = append(row.Errors, "排序必须是 1 到 1000000 的整数")
			} else {
				row.Sort = sortValue
			}
		}
		if value := get("minimum_order_quantity"); value != "" {
			minimum, err := strconv.Atoi(value)
			if err != nil || minimum < 1 || minimum > 1000000000 {
				row.Errors = append(row.Errors, "最低购买量必须是正整数")
			} else {
				row.MinimumOrderQuantity = minimum
			}
		}
		if _, _, _, _, err := normalizeStoreProductPricing(row.SalesUnit, row.Specification, row.MinimumOrderQuantity, []model.ProductPriceTier{}, row.PriceCents); err != nil {
			row.Errors = append(row.Errors, err.Error())
		}
		if row.ImageURL != "" && !validProductImportImageURL(row.ImageURL) {
			row.Errors = append(row.Errors, "图片 URL 需以 http://、https:// 或 /uploads/ 开头")
		}
		if row.Name != "" {
			key := normalizeProductImportKey(row.Name, row.Category)
			if firstRow, duplicate := seen[key]; duplicate {
				row.Errors = append(row.Errors, fmt.Sprintf("与第 %d 行商品名称和分类重复", firstRow))
			} else {
				seen[key] = row.RowNumber
			}
			if existing[key] {
				row.Errors = append(row.Errors, "门店已有同名同分类商品")
			}
		}
		rows = append(rows, row)
	}
	if len(rows) == 0 {
		return nil, errors.New("文件中没有可导入的商品行")
	}
	return rows, nil
}

func rowIsBlank(row []string) bool {
	for _, cell := range row {
		if strings.TrimSpace(cell) != "" {
			return false
		}
	}
	return true
}

func validProductImportImageURL(value string) bool {
	if strings.HasPrefix(value, "/uploads/") {
		return len([]rune(value)) <= 500
	}
	parsed, err := url.Parse(value)
	return err == nil && (parsed.Scheme == "http" || parsed.Scheme == "https") && parsed.Host != "" && len([]rune(value)) <= 500
}

func existingProductImportKeys(db *gorm.DB, storeID uint) (map[string]bool, error) {
	var products []model.StoreProduct
	if err := db.Select("name", "category").Where("store_id = ?", storeID).Find(&products).Error; err != nil {
		return nil, err
	}
	keys := make(map[string]bool, len(products))
	for _, product := range products {
		category := strings.TrimSpace(product.Category)
		if category == "" {
			category = "默认分类"
		}
		keys[normalizeProductImportKey(product.Name, category)] = true
	}
	return keys, nil
}

func summarizeProductImport(storeID uint, dryRun bool, rows []ProductImportRow) *ProductImportResult {
	result := &ProductImportResult{StoreID: storeID, DryRun: dryRun, TotalRows: len(rows), Rows: rows}
	for _, row := range rows {
		if len(row.Errors) > 0 {
			result.ErrorRows++
		} else {
			result.ValidRows++
		}
	}
	return result
}

func (s *MerchantService) ImportStoreProducts(merchantID, storeID uint, filename string, content []byte, dryRun bool, audit ...AuditEvent) (*ProductImportResult, error) {
	merchant, err := s.merchants.FindByID(merchantID)
	if err != nil || merchant.Status != "active" {
		return nil, errors.New("商家账号当前不可用，无法导入商品")
	}
	if _, err := s.stores.FindByMerchantAndID(merchantID, storeID); err != nil {
		return nil, errors.New("门店不存在")
	}
	table, err := ParseProductImportFile(filename, content)
	if err != nil {
		return nil, err
	}
	if dryRun {
		existing, err := existingProductImportKeys(s.db, storeID)
		if err != nil {
			return nil, err
		}
		rows, err := buildProductImportRows(table, existing)
		if err != nil {
			return nil, err
		}
		return summarizeProductImport(storeID, true, rows), nil
	}
	var result *ProductImportResult
	err = s.db.Transaction(func(tx *gorm.DB) error {
		// Re-check ownership and duplicates inside the transaction. Any row
		// error aborts before inserts, so a failed file never partially imports.
		var store model.Store
		if err := tx.Where("id = ? AND merchant_id = ?", storeID, merchantID).First(&store).Error; err != nil {
			return errors.New("门店不存在")
		}
		existing, err := existingProductImportKeys(tx, storeID)
		if err != nil {
			return err
		}
		rows, err := buildProductImportRows(table, existing)
		if err != nil {
			return err
		}
		result = summarizeProductImport(storeID, false, rows)
		if result.ErrorRows > 0 {
			return ErrProductImportInvalid
		}
		products := make([]model.StoreProduct, 0, len(rows))
		for _, row := range rows {
			products = append(products, model.StoreProduct{
				StoreID: storeID, Name: row.Name, Price: row.PriceCents,
				Description: row.Description, ImageURL: row.ImageURL, Category: row.Category,
				Status: row.Status, Sort: row.Sort, SalesUnit: row.SalesUnit,
				Specification: row.Specification, MinimumOrderQuantity: row.MinimumOrderQuantity,
				PriceTiers: []model.ProductPriceTier{},
			})
		}
		if err := tx.CreateInBatches(&products, 100).Error; err != nil {
			return err
		}
		result.Imported = true
		result.ImportedNum = len(products)
		if len(audit) > 0 {
			event := audit[0]
			event.Input.TargetType = "store"
			event.Input.TargetID = storeID
			event.Input.TargetName = store.Name
			event.Input.MerchantID = &merchantID
			event.Input.Detail = map[string]interface{}{"imported_count": len(products), "source": "product_import"}
			return appendOptionalAuditTx(tx, []AuditEvent{event})
		}
		return nil
	})
	if errors.Is(err, ErrProductImportInvalid) {
		return result, err
	}
	if err != nil {
		return nil, err
	}
	return result, nil
}
