const api=require('../../utils/api');const cartUtil=require('../../utils/cart');const {parseScene}=require('../../utils/scene')
Page({data:{store:{},products:[],cart:{},count:0,error:''},
 onLoad(options){const s=parseScene(options);getApp().globalData={...getApp().globalData,...s};this.setData({storeId:s.storeId,cart:cartUtil.load(s.storeId)});this.load()},
 async load(){try{const [a,b]=await Promise.all([api.fetchStore(this.data.storeId),api.fetchProducts(this.data.storeId)]);this.setData({store:a.data||{},products:api.list(b)});this.recount()}catch(e){this.setData({error:e.message})}},
 change(e){const id=e.currentTarget.dataset.id;const d=Number(e.currentTarget.dataset.d);const cart={...this.data.cart};cart[id]=(cart[id]||0)+d;const pruned=cartUtil.prune(cart);cartUtil.save(this.data.storeId,pruned);this.setData({cart:pruned});this.recount()},
 recount(){this.setData({count:Object.values(this.data.cart).reduce((s,n)=>s+n,0)})},
 goCart(){wx.navigateTo({url:'/pages/cart/cart?store_id='+this.data.storeId})},
 goCoupons(){wx.navigateTo({url:'/pages/coupons/coupons?store_id='+this.data.storeId})}})
