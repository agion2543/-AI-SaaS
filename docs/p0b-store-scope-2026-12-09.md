# P0-B 权限校验

财务 summary/orders/refunds/reconciliation 的 store_id 后端校验门店属于登录 merchant_id，跨租户/不存在拒绝，不回退全店。merchant_id 只取登录上下文。
店员现状：User 无授权门店字段，财务路由不在店员白名单（403）；因此店员不能看任何门店财务。若未来开放店员财务，必须先建授权门店关系再校验，不能仅验商家归属。
