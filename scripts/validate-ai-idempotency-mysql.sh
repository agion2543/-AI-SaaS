#!/usr/bin/env bash
set -euo pipefail
MYSQL="mysql -h127.0.0.1 -uroot -prootpass --batch --skip-column-names"
$MYSQL -e "SELECT VERSION(), @@character_set_server;"
$MYSQL <<'SQL'
CREATE DATABASE IF NOT EXISTS idem_test CHARACTER SET utf8mb4;
USE idem_test;
DROP TABLE IF EXISTS merchant_ai_usage_logs;
CREATE TABLE merchant_ai_usage_logs (
  id BIGINT AUTO_INCREMENT PRIMARY KEY,
  merchant_id BIGINT NOT NULL, user_id BIGINT NULL, scenario VARCHAR(120) NULL,
  request_key VARCHAR(64) NULL, content_hash CHAR(64) NULL, status VARCHAR(16) NULL,
  result_text TEXT NULL, estimated_cost_cents BIGINT NOT NULL DEFAULT 0,
  UNIQUE KEY uk_idem (merchant_id, user_id, scenario, request_key)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
INSERT INTO merchant_ai_usage_logs (merchant_id,user_id,scenario,request_key) VALUES (1,NULL,NULL,NULL),(1,NULL,NULL,NULL);
INSERT INTO merchant_ai_usage_logs (merchant_id,user_id,scenario,request_key,content_hash,status,estimated_cost_cents) VALUES (1,2,'qa','k1','h1','reserved',100);
SQL
# concurrent reserve, record exit codes separately
set +e
$MYSQL idem_test -e "INSERT INTO merchant_ai_usage_logs (merchant_id,user_id,scenario,request_key,content_hash,status) VALUES (1,2,'qa','k2','h2','reserved');" >/tmp/o1 2>&1 & p1=$!
$MYSQL idem_test -e "INSERT INTO merchant_ai_usage_logs (merchant_id,user_id,scenario,request_key,content_hash,status) VALUES (1,2,'qa','k2','h2','reserved');" >/tmp/o2 2>&1 & p2=$!
wait $p1; e1=$?; wait $p2; e2=$?
set -e
echo "concurrent exits: $e1 $e2"
[ $(( (e1==0) + (e2==0) )) -eq 1 ] || { echo "expected exactly one success"; exit 1; }
count=$($MYSQL idem_test -e "SELECT COUNT(*) FROM merchant_ai_usage_logs WHERE request_key='k2';")
[ "$count" = "1" ] || exit 1
# same key same content replay: insert ignore keeps one row; different content rejected by hash check
$MYSQL idem_test -e "INSERT IGNORE INTO merchant_ai_usage_logs (merchant_id,user_id,scenario,request_key,content_hash,status) VALUES (1,2,'qa','k1','h1','reserved');"
count=$($MYSQL idem_test -e "SELECT COUNT(*) FROM merchant_ai_usage_logs WHERE request_key='k1';")
[ "$count" = "1" ] || exit 1
# same key different content: actual INSERT must hit unique-key conflict (DB layer only; Go app-layer rejection NOT COVERED)
before=$($MYSQL idem_test -e "SELECT CONCAT(content_hash,'|',status) FROM merchant_ai_usage_logs WHERE request_key='k1';")
set +e
$MYSQL idem_test -e "INSERT INTO merchant_ai_usage_logs (merchant_id,user_id,scenario,request_key,content_hash,status) VALUES (1,2,'qa','k1','hDIFF','reserved');" >/tmp/conflict.out 2>&1
conflict_exit=$?
set -e
echo "conflict insert exit=$conflict_exit"; cat /tmp/conflict.out
[ "$conflict_exit" -ne 0 ] || { echo "FAIL: different-content insert unexpectedly succeeded"; exit 1; }
grep -qi "duplicate" /tmp/conflict.out || { echo "FAIL: not a unique-key conflict"; exit 1; }
after=$($MYSQL idem_test -e "SELECT CONCAT(content_hash,'|',status) FROM merchant_ai_usage_logs WHERE request_key='k1';")
[ "$before" = "$after" ] || { echo "FAIL: original record changed"; exit 1; }
# four-state budget
$MYSQL idem_test <<'SQL'
UPDATE merchant_ai_usage_logs SET status='completed', result_text='answer' WHERE request_key='k1';
INSERT INTO merchant_ai_usage_logs (merchant_id,user_id,scenario,request_key,status,estimated_cost_cents) VALUES (1,2,'qa','k3','uncertain',100),(1,2,'qa','k4','failed',0),(1,2,'qa','k5','reserved',50);
SQL
completed=$($MYSQL idem_test -e "SELECT COALESCE(SUM(estimated_cost_cents),0) FROM merchant_ai_usage_logs WHERE status='completed';")
occupied=$($MYSQL idem_test -e "SELECT COALESCE(SUM(estimated_cost_cents),0) FROM merchant_ai_usage_logs WHERE status IN ('completed','reserved','uncertain');")
reserved_occ=$($MYSQL idem_test -e "SELECT COALESCE(SUM(estimated_cost_cents),0) FROM merchant_ai_usage_logs WHERE status='reserved';")
uncertain_occ=$($MYSQL idem_test -e "SELECT COALESCE(SUM(estimated_cost_cents),0) FROM merchant_ai_usage_logs WHERE status='uncertain';")
echo "completed_estimated_cost=$completed reserved_occupied_estimate=$reserved_occ uncertain_occupied_estimate=$uncertain_occ total_occupied_estimate=$occupied (DB-layer simulation, no business stats function called)"
[ "$completed" = "100" ] && [ "$occupied" = "250" ] || exit 1
# tombstone: clear result keeps key
$MYSQL idem_test -e "UPDATE merchant_ai_usage_logs SET result_text=NULL WHERE request_key='k1';"
count=$($MYSQL idem_test -e "SELECT COUNT(*) FROM merchant_ai_usage_logs WHERE request_key='k1' AND result_text IS NULL;")
[ "$count" = "1" ] || exit 1
$MYSQL -e "SELECT INDEX_NAME, SEQ_IN_INDEX, COLUMN_NAME FROM information_schema.STATISTICS WHERE TABLE_SCHEMA='idem_test' AND INDEX_NAME='uk_idem' ORDER BY SEQ_IN_INDEX;"
echo "index bytes estimate: merchant_id 8 + user_id 8 + scenario 120*4 + request_key 64*4 = 752 (utf8mb4 max)"
echo "application-layer identity validation: NOT COVERED (no business code change)"
echo "idempotency mysql validation passed"
