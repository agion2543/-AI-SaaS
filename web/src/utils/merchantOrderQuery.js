// H5-2B2-B: server-side order list query mapping for merchant mobile.
// Home pending list and order tabs no longer fetch the newest N orders and
// filter in the browser (old pending orders were pushed out of the sample);
// each view asks the backend for exactly its status set, paginated.

export const MERCHANT_HOME_PENDING_STATUSES = 'payment_confirming,submitted,received,accepted,preparing'

export function merchantHomePendingParams() {
  return { statuses: MERCHANT_HOME_PENDING_STATUSES, page: 1, page_size: 3 }
}

const TAB_FILTERS = {
  all: {},
  pending_payment: { statuses: 'pending,failed' },
  pending: { statuses: 'payment_confirming,submitted,received' },
  paid: { statuses: 'accepted,preparing' },
  completed: { statuses: 'completed,closed' },
  refunded: { refunded: 1 }
}

export function merchantOrderTabParams(tab, page, pageSize) {
  return { ...(TAB_FILTERS[tab] || {}), page, page_size: pageSize }
}

export const MERCHANT_ORDER_TAB_LABELS = {
  pending_payment: '待付款',
  pending: '待处理',
  paid: '进行中',
  completed: '已完成/已关闭',
  refunded: '已退款'
}
