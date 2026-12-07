const api=require('../../utils/api');const cartUtil=require('../../utils/cart')
Page({data:{items:[],total:0,error:''},onLoad(o){this.setData({storeId:o.store_id||getApp().globalData.storeId});this.load()},
 async load(){try{const res=await api.fetchProducts(this.data.storeId);const cart=cartUtil.load(this.data.storeId);const items=api.list(res).filter(p=>cart[p.id]).map(p=>({...p,quantity:cart[p.id]}));this.setData({items,total:items.reduce((s,p)=>s+p.price*p.quantity,0).toFixed(2)})}catch(e){this.setData({error:e.message})}},
 goConfirm(){wx.navigateTo({url:'/pages/confirm/confirm?store_id='+this.data.storeId})}})
