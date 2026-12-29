export const sanitizeMerchantPhone = (value) => String(value ?? '').replace(/\D/g, '').slice(0, 11)

export const isValidMerchantPhone = (value) => /^1\d{10}$/.test(String(value ?? '').replace(/\D/g, ''))
