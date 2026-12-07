const api=require('../../utils/api')
Page({data:{phone:'',coupons:[],error:''},onLoad(o){this.setData({storeId:o.store_id||getApp().globalData.storeId})},
 onPhone(e){this.setData({phone:e.detail.value})},
 async query(){if(!/^1\d{10}$/.test(this.data.phone.trim())){this.setData({error:'请输入11位手机号'});return}try{const res=await api.fetchCoupons(this.data.storeId,this.data.phone.trim());this.setData({coupons:api.list(res),error:''})}catch(e){this.setData({error:e.message})}}})
