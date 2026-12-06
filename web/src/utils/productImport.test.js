import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { productImportTemplateCsv, validateProductImportFile } from './productImport.js'

test('product import template has required columns and demo rows', () => {
  const csv = productImportTemplateCsv()
  assert.match(csv, /^商品名称,价格（元）,分类/)
  assert.match(csv, /演示示例/)
})

test('product import file validation limits type and size', () => {
  assert.equal(validateProductImportFile({ name: 'a.xlsx', size: 10 }), '')
  assert.match(validateProductImportFile({ name: 'a.xls', size: 10 }), /仅支持/)
  assert.match(validateProductImportFile({ name: 'a.csv', size: 3 * 1024 * 1024 }), /2MB/)
})

test('merchant products page wires preview before atomic import', () => {
  const page = readFileSync(new URL('../views/merchants/MerchantStoreProductsView.vue', import.meta.url), 'utf8')
  assert.match(page, /批量导入/)
  assert.match(page, /importMerchantStoreProducts\(storeId, importFile\.value, true\)/)
  assert.match(page, /importMerchantStoreProducts\(storeId, importFile\.value, false\)/)
  assert.match(page, /有错误时整批不导入/)
})
