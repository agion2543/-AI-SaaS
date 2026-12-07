import test from 'node:test'
import assert from 'node:assert/strict'
import { markMerchantNotificationsRead, merchantNotificationBadge, unreadMerchantNotificationCount } from './merchantNotifications.js'

test('notification unread count uses local read ids', () => {
  const data = new Map([['merchant_profile', JSON.stringify({ id: 7 })]])
  const storage = { getItem: (k) => data.get(k) || null, setItem: (k, v) => data.set(k, v) }
  const items = [{ id: 'a' }, { id: 'b' }]
  assert.equal(unreadMerchantNotificationCount(items, storage), 2)
  markMerchantNotificationsRead(items, storage)
  assert.equal(unreadMerchantNotificationCount(items, storage), 0)
  assert.equal(merchantNotificationBadge(120), '99+')
})
