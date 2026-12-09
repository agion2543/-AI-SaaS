-- P0-A read-only evidence audit. SELECT only; do not run writes.
-- Orders aggregated alone (no JOIN) to avoid duplicate SUM.
SELECT order_type, (paid_at IS NOT NULL) AS has_paid_at,
  COALESCE(NULLIF(payment_channel,''),'(empty)') AS payment_channel, status,
  COUNT(*) AS orders, COALESCE(SUM(total_amount),0) AS amount_cents,
  SUM(CASE WHEN order_no LIKE 'DEMO-%' THEN 1 ELSE 0 END) AS demo_orders
FROM orders GROUP BY order_type, has_paid_at, payment_channel, status ORDER BY 1,2,3,4;
-- L0 candidates: valid trades not merchant_qr and without channel proof in orders alone.
SELECT id, merchant_id, store_id, order_no, total_amount, payment_channel, paid_at
FROM orders WHERE order_type='store_order' AND paid_at IS NOT NULL AND total_amount>0
  AND COALESCE(payment_channel,'') <> 'merchant_qr' ORDER BY id;
-- Payment records aggregated alone.
SELECT COALESCE(NULLIF(payment_channel,''),'(empty)') AS channel, status, COUNT(*) AS records,
  SUM(CASE WHEN transaction_no LIKE 'manual-%' THEN 1 ELSE 0 END) AS manual_txn
FROM payment_records GROUP BY payment_channel, status ORDER BY 1,2;
-- Refunds aggregated alone; mode extracted textually for MySQL/SQLite portability in review.
SELECT status,
  CASE WHEN raw_payload LIKE '%"manual_record"%' THEN 'manual_record' ELSE '(other/empty)' END AS mode,
  COUNT(*) AS records, COALESCE(SUM(amount),0) AS amount_cents
FROM refund_records GROUP BY status, mode ORDER BY 1,2;
-- R1-U candidates: successful, not manual_record (channel proof checked separately, not assumed).
SELECT id, merchant_id, store_id, order_id, refund_no, amount, created_at
FROM refund_records WHERE status='success'
  AND COALESCE(raw_payload,'') NOT LIKE '%"manual_record"%' ORDER BY id;
