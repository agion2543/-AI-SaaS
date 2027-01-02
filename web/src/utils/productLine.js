export const isZhongcaokaOnly = (merchant) => merchant?.subscription_plan === '种草卡独立版'
// Registration opens the plan matching the chosen product line; the
// success toast must name that plan, not always the basic free plan.
export const registerSuccessMessage = (productLine) => productLine === 'zhongcaoka'
  ? '种草卡独立版已开通，正在进入工作台'
  : '基础免费版已开通，正在进入工作台'
export const zhongcaokaAllowedPaths = ['/m/merchant/experience-share','/m/merchant/products','/m/merchant/stores','/m/merchant/mine','/m/merchant/settings','/m/merchant/subscription','/m/merchant/subscription/pay','/m/merchant/notifications','/m/merchant/tickets','/m/merchant/staff','/m/merchant/about','/m/merchant/authorization']
