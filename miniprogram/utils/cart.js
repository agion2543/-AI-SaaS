function prune(cart){const o={};Object.entries(cart||{}).forEach(([id,n])=>{const q=Number(n);if(Number.isInteger(q)&&q>0)o[id]=q});return o}
module.exports={
 load:(storeId)=>prune(wx.getStorageSync('cart_'+storeId)||{}),
 save:(storeId,cart)=>wx.setStorageSync('cart_'+storeId,prune(cart)),
 prune
}
