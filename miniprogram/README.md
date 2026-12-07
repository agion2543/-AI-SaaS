# 商擎顾客小程序骨架

新增顾客入口，与 H5 共用同一 Go 后端（`/api/v1/customer/...`），H5 保留兜底。
页面：门店菜单、购物车、确认订单、订单详情/待付款、优惠券。
桌码 scene：`s=<门店ID>&t=<桌号>&c=<桌码>`（URL 编码），与 H5 桌码并存。

未具备条件（不虚构）：无正式 AppID（project.config.json 为游客模式 touristappid）、
无备案 HTTPS 域名（utils/config.js 的 apiBase 留空，接口层明确报错）、
微信登录与 JSAPI 支付后端骨架禁用态返回 503。
主体落地后：填 AppID、域名白名单、apiBase、商户号，再真机联调与审核发布。
