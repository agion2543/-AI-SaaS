# UI V1 商家 PC 盘点（2026-12-06）

基线 dev/mainline 8bc564b。样板：经营总览 /merchant/dashboard。风格：专业、克制的现代 SaaS，平衡密度，主色 #2563eb。

## 现有路由
经营总览 dashboard；订单 orders、orders/:id；桌台 table-board；门店 stores、stores/:storeId/products；顾客 customers；优惠 promotions、coupons、promotion-calculator、group-buy、share/*；分析 ops-dashboard、ai；财务 finance；服务 announcements、tickets、payment-settings、profile、quick-onboarding；订阅 subscription。无库存管理功能，不设入口。店员仅订单/桌台/核销等白名单。

## 组件与布局
MerchantLayout：256px 深色侧栏（收起 64px）、48px 顶栏、内容 1440px 居中、窄屏抽屉菜单。PageHeader：面包屑+标题（路由 meta）+副标题+操作。PageHero：大渐变横幅，样板页不再使用。DataPanel/ActionCard：收敛为 12px 圆角、无阴影、克制标题。MetricCard：四卡模板，样板页改一条经营汇总带。

## 样板标准
页头 → 经营汇总带（净实收为主数字，订单/应收/待确认同带）→ 基础诊断（基础版）→ 收银口径 → 优先提醒 → 日报 → 优先动作 → 折叠详情。真实接口数据，口径文案保留；不编同环比。设置：侧栏底部小图标入口，抽屉内仅已有功能（订单提示音、浏览器通知、收款设置、商家信息、快速开通、公告、工单、订阅）。

## 第二批（订单与商品）
订单管理与商品管理沿用样板：PageHeader 页头、一条汇总带替代指标卡、12px 无阴影面板、#2563eb、中文眉题；状态页签与分类改为紧凑行内标签，表格列宽收紧至 1440 内容区可完整显示操作列，窄屏表格在自身容器横向滚动。订单详情退款抽屉汇总改为一条带；编辑/退款弹窗宽度适配窄屏。未改订单、退款、权限与商品业务逻辑，无库存入口。

## 第三批（桌台管理）
桌台看板沿用样板：PageHeader 页头、一条桌台汇总带（全部桌台为主数字，待处理/空闲/占用中/已收与待处理金额同带）、12px 无阴影桌卡与面板、去除状态渐变底色、状态筛选保持紧凑标签，详情抽屉宽度适配窄屏。未改桌台、订单、权限业务逻辑，无库存入口。
