#!/usr/bin/env bash
set -euo pipefail
MYSQL="mysql -h127.0.0.1 -uroot -prootpass --batch --skip-column-names"
$MYSQL -e "SELECT VERSION();"
$MYSQL <<'SQL'
CREATE DATABASE IF NOT EXISTS idem_test CHARACTER SET utf8mb4;
USE idem_test;
DROP TABLE IF EXISTS merchant_ai_usage_logs;
CREATE TABLE merchant_ai_usage_logs (
  id BIGINT AUTO_INCREMENT PRIMARY KEY,
  merchant_id BIGINT NOT NULL,
  user_id BIGINT NULL,
  scenario VARCHAR(120) NULL,
  request_key VARCHAR(64) NULL,
  content_hash CHAR(64) NULL,
  status VARCHAR(16) NULL,
  result_text TEXT NULL,
  estimated_cost_cents BIGINT NOT NULL DEFAULT 0,
  UNIQUE KEY uk_idem (merchant_id, user_id, scenario, request_key)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
INSERT INTO merchant_ai_usage_logs (merchant_id,user_id,scenario,request_key) VALUES (1,NULL,NULL,NULL),(1,NULL,NULL,NULL);
INSERT INTO merchant_ai_usage_logs (merchant_id,user_id,scenario,request_key,content_hash,status,estimated_cost_cents) VALUES (1,2,'qa','k1','h1','reserved',100);
SQL
# concurrent same-key reserve: only one succeeds
for i in 1 2; do
  $MYSQL idem_test -e "INSERT INTO merchant_ai_usage_logs (merchant_id,user_id,scenario,request_key,content_hash,status) VALUES (1,2,'qa','k2','h2','reserved');" >/tmp/out$i 2>&1 &
done
wait || true
count=$($MYSQL idem_test -e "SELECT COUNT(*) FROM merchant_ai_usage_logs WHERE request_key='k2';")
[ "$count" = "1" ] || { echo "concurrent reserve count=$count"; exit 1; }
# same key different content detectable
hash=$($MYSQL idem_test -e "SELECT content_hash FROM merchant_ai_usage_logs WHERE request_key='k1';")
[ "$hash" = "h1" ] || exit 1
# cost口径
$MYSQL idem_test <<'SQL'
UPDATE merchant_ai_usage_logs SET status='completed' WHERE request_key='k1';
INSERT INTO merchant_ai_usage_logs (merchant_id,user_id,scenario,request_key,status,estimated_cost_cents) VALUES (1,2,'qa','k3','uncertain',100),(1,2,'qa','k4','failed',0);
SQL
completed=$($MYSQL idem_test -e "SELECT COALESCE(SUM(estimated_cost_cents),0) FROM merchant_ai_usage_logs WHERE status='completed';")
[ "$completed" = "100" ] || exit 1
$MYSQL -e "SELECT INDEX_NAME, GROUP_CONCAT(COLUMN_NAME) FROM information_schema.STATISTICS WHERE TABLE_SCHEMA='idem_test' AND INDEX_NAME='uk_idem' GROUP BY INDEX_NAME;"
echo "idempotency mysql validation passed"
