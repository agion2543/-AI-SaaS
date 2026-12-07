const api=require('../../utils/api')
Page({data:{order:{},error:''},onLoad(o){this.setData({orderNo:o.order_no||''});this.load()},
 async load(){try{const res=await api.fetchOrder(this.data.orderNo);this.setData({order:(res.data&&res.data.order)||res.data||{}})}catch(e){this.setData({error:e.message})}},
 async markPaid(){try{await api.markPaid(this.data.orderNo);this.load()}catch(e){this.setData({error:e.message})}},
 async cancel(){try{await api.cancelOrder(this.data.orderNo);this.load()}catch(e){this.setData({error:e.message})}},
 async jsapi(){try{await api.jsapiPay(this.data.orderNo)}catch(e){wx.showToast({title:e.message,icon:'none'})}}})
