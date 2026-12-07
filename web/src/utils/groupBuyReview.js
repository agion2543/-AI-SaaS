// 团购入口审核展示标签：未知原始码统一中文兜底，不直接展示英文码。
export const groupBuyChannelLabel = (value) => ({ meituan: '美团 / 大众点评', douyin: '抖音' }[value] || '其他平台')
export const groupBuyReviewStatusLabel = (value) => ({ pending: '待人工复核', approved: '已通过', rejected: '已拒绝' }[value] || '其他状态')
export const groupBuyReviewMethodLabel = (value) => ({ auto: '系统自动', manual: '人工处理' }[value] || '旧记录')
export const groupBuyPartyStatusLabel = (value) => ({
  active: '已启用',
  pending: '待处理',
  suspended: '已暂停',
  paused: '已暂停',
  disabled: '已停用',
  closed: '已关闭'
}[value] || (value ? '其他状态' : '—'))
export const groupBuyActionLabel = (value) => ({
  approve: '人工审核通过',
  platform_approve: '人工审核通过',
  reject: '人工审核拒绝',
  platform_reject: '人工审核拒绝',
  suspend: '平台暂停',
  platform_suspend: '平台暂停',
  resume: '恢复入口',
  platform_resume: '恢复入口',
  system_approved: '系统自动通过',
  system_pending: '转人工复核',
  system_rejected: '系统自动拒绝',
  merchant_link_created: '商家提交入口',
  merchant_destination_changed: '商家改链并重新审核',
  merchant_link_updated: '商家调整入口状态',
  demo_seeded: '演示数据初始化'
}[value] || '其他操作')
export const groupBuyActorTypeLabel = (value) => ({
  admin: '平台管理员',
  super_admin: '超级管理员',
  merchant: '商家',
  merchant_admin: '商家管理员',
  system: '系统规则'
}[value] || '其他操作者')
