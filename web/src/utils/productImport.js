export const productImportTemplateCsv = () => [
  '商品名称,价格（元）,分类,描述,状态,排序,销售单位,规格,最低购买量,图片URL',
  '示例牛肉面,18.50,主食,演示示例，导入前请替换,上架,10,份,,1,',
  '示例柠檬茶,9.00,饮品,演示示例，导入前请替换,上架,20,杯,,1,'
].join('\n')

export const validateProductImportFile = (file) => {
  if (!file) return '请选择 Excel 或 CSV 文件'
  if (!/\.(xlsx|csv|tsv)$/i.test(file.name || '')) return '仅支持 .xlsx、.csv、.tsv 文件'
  if (!file.size || file.size > 2 * 1024 * 1024) return '导入文件不能为空且不能超过 2MB'
  return ''
}
