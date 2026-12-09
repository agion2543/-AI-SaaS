#!/usr/bin/env bash
# Synthetic integration tests for backup + failsafe + restore drill.
# Fakes: age, mysqldump, mysql, systemctl, systemd-run, curl, df.
# No real server, database, identity or production path is touched.
set -uo pipefail
umask 077
SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd -P)"
ROOT="$(mktemp -d /tmp/shangqing-backup-test.XXXXXXXX)"
trap 'rm -rf -- "$ROOT"' EXIT
PASS=0; FAIL=0
ok() { PASS=$((PASS+1)); echo "ok - $1"; }
bad() { FAIL=$((FAIL+1)); echo "FAIL - $1" >&2; }
assert_eq() { [[ "$1" == "$2" ]] && ok "$3" || bad "$3 (expected=$2 actual=$1)"; }
assert_contains() { grep -q -- "$2" "$1" 2>/dev/null && ok "$3" || bad "$3 (missing '$2' in $1)"; }
assert_not_contains() { grep -q -- "$2" "$1" 2>/dev/null && bad "$3 (unexpected '$2')" || ok "$3"; }

FAKEBIN="$ROOT/fakebin"; mkdir -p "$FAKEBIN"
cat > "$FAKEBIN/age" <<'PY'
#!/usr/bin/env python3
import os, sys
log = os.environ.get("FAKE_LOG")
if log:
    with open(log, "a") as fh: fh.write("age " + " ".join(sys.argv[1:]) + "\n")
args = sys.argv[1:]
if "-d" in args:
    out = args[args.index("-o") + 1]; src = args[-1]
    data = open(src, "rb").read()
    if not data.startswith(b"AGEFAKE1\n"): sys.exit(1)
    open(out, "wb").write(data[9:])
elif "-R" in args:
    sys.stdout.buffer.write(b"AGEFAKE1\n" + open(args[-1], "rb").read())
else:
    sys.exit(2)
PY
cat > "$FAKEBIN/age-keygen" <<'PY'
#!/usr/bin/env python3
import sys
args = sys.argv[1:]
if "-o" in args: open(args[args.index("-o")+1], "w").write("AGE-SECRET-KEY-FAKE\n")
elif "-y" in args: print("age1fake")
PY
cat > "$FAKEBIN/mysqldump" <<'EOS'
#!/usr/bin/env bash
[[ -n "${FAKE_DUMP_SLEEP:-}" ]] && sleep "$FAKE_DUMP_SLEEP"
[[ -n "${FAKE_DUMP_FAIL:-}" ]] && exit 1
echo "-- synthetic dump"
echo "CREATE TABLE merchants (id bigint);"
echo "CREATE TABLE orders (id bigint);"
EOS
cat > "$FAKEBIN/curl" <<'EOS'
#!/usr/bin/env bash
[[ -n "${FAKE_HEALTH_FAIL:-}" ]] && exit 1
[[ "$(cat "$FAKE_STATE/app_active" 2>/dev/null)" == "1" ]]
EOS
cat > "$FAKEBIN/df" <<'EOS'
#!/usr/bin/env bash
echo "Filesystem 1024-blocks Used Available Capacity Mounted"
echo "fake 100000000 1 ${FAKE_DF_AVAIL_KB:-90000000} 1% /tmp"
EOS
cat > "$FAKEBIN/systemctl" <<'PY'
#!/usr/bin/env python3
import os, sys
state = os.environ["FAKE_STATE"]
args = [a for a in sys.argv[1:]]
def read(name, default=""):
    try: return open(os.path.join(state, name)).read().strip()
    except OSError: return default
def write(name, value):
    open(os.path.join(state, name), "w").write(value)
cmd = args[0] if args else ""
unit = args[-1] if args else ""
if cmd == "is-active":
    if unit.endswith(".timer"):
        sys.exit(0 if read("timer_"+unit) == "waiting" else 3)
    sys.exit(0 if read("app_active", "1") == "1" else 3)
if cmd == "stop":
    if unit.endswith(".timer"):
        if not os.environ.get("FAKE_TIMER_STOP_NOOP"): write("timer_"+unit, "inactive")
    else:
        write("app_active", "0")
    sys.exit(0)
if cmd == "start":
    if os.environ.get("FAKE_APP_START_FAIL"): sys.exit(1)
    write("app_active", "1"); sys.exit(0)
if cmd == "show":
    if os.environ.get("FAKE_SHOW_FAIL"): sys.exit(1)
    props = []
    i = 0
    while i < len(args):
        if args[i] == "-p": props.append(args[i+1]); i += 2
        else: i += 1
    values = {}
    if unit.endswith(".timer"):
        values = {"LoadState": "loaded", "ActiveState": read("timer_"+unit, "inactive"),
                  "NextElapseUSecMonotonic": "123456"}
    elif unit.endswith(".service") and "failsafe" in unit:
        values = {"LoadState": "loaded", "ActiveState": "inactive"}
    else:
        values = {"LoadState": "loaded",
                  "ActiveState": "active" if read("app_active", "1") == "1" else "inactive",
                  "InvocationID": "fake-invocation"}
    if "--value" in args:
        print(values.get(props[0], ""))
    else:
        for p in props: print(f"{p}={values.get(p,'')}")
    sys.exit(0)
sys.exit(0)
PY
cat > "$FAKEBIN/systemd-run" <<'PY'
#!/usr/bin/env python3
import os, sys
if os.environ.get("FAKE_ARM_FAIL"): sys.exit(1)
state = os.environ["FAKE_STATE"]
unit = ""
for a in sys.argv[1:]:
    if a.startswith("--unit="): unit = a.split("=", 1)[1]
open(os.path.join(state, "timer_"+unit+".timer"), "w").write("waiting")
with open(os.path.join(state, "armed"), "a") as fh:
    fh.write(unit + " " + " ".join(sys.argv[-2:]) + "\n")
PY
cat > "$FAKEBIN/mysql" <<'PY'
#!/usr/bin/env python3
import os, re, sys
state = os.environ["FAKE_STATE"]
args = sys.argv[1:]
def read(name, default=""):
    try: return open(os.path.join(state, name)).read().strip()
    except OSError: return default
def write(name, value):
    open(os.path.join(state, name), "w").write(value)
sql = ""
if "-e" in args:
    sql = args[args.index("-e") + 1]
else:
    sql = sys.stdin.read()
if "__section__" in sql:
    if os.environ.get("FAKE_EXP_QUERY_FAIL"): sys.exit(1)
    count = int(read("exp_count", "0")) + 1
    write("exp_count", str(count))
    fixture = os.environ["FAKE_EXPECTATIONS"]
    if count >= 2 and os.environ.get("FAKE_EXPECTATIONS_2"):
        fixture = os.environ["FAKE_EXPECTATIONS_2"]
    sys.stdout.write(open(fixture).read()); sys.exit(0)
if "CREATE TABLE" in sql:
    if os.environ.get("FAKE_IMPORT_FAIL"): sys.exit(1)
    sys.exit(0)
if "super_read_only" in sql and "SET GLOBAL" in sql:
    if "ON" in sql:
        if os.environ.get("FAKE_RO_FAIL_ON"): sys.exit(1)
        write("super_read_only", "1")
    else:
        if os.environ.get("FAKE_RO_FAIL_OFF"): sys.exit(1)
        write("super_read_only", "0")
    sys.exit(0)
if "SELECT @@global.super_read_only" in sql:
    print(read("super_read_only", "0")); sys.exit(0)
if "PROCESSLIST" in sql:
    print(f"{os.environ.get('FAKE_OTHER_CONN','0')}\t0\t0"); sys.exit(0)
m = re.search(r"SCHEMA_NAME LIKE 'saas_restore_drill_%'", sql)
if m:
    for name in sorted(os.listdir(state)):
        if name.startswith("db_"): print(name[3:])
    sys.exit(0)
m = re.search(r"SCHEMA_NAME='([^']+)'", sql)
if m:
    print("1" if os.path.exists(os.path.join(state, "db_"+m.group(1))) else "0"); sys.exit(0)
m = re.search(r"CREATE DATABASE `([^`]+)`", sql)
if m:
    write("db_"+m.group(1), "1"); sys.exit(0)
m = re.search(r"DROP DATABASE `([^`]+)`", sql)
if m:
    if os.environ.get("FAKE_DROP_FAIL"): sys.exit(1)
    try: os.unlink(os.path.join(state, "db_"+m.group(1)))
    except OSError: sys.exit(1)
    sys.exit(0)
sys.exit(0)
PY
chmod +x "$FAKEBIN"/*

make_expectations() { # path orphan applying
  python3 - "$1" "${2:-0}" "${3:-applied}" <<'PY'
import sys
path, orphan, state = sys.argv[1], sys.argv[2], sys.argv[3]
tables = ["app_schema_migrations","admin_users","merchant_plans","merchants","stores",
"store_products","orders","order_items","payment_records","refund_records",
"customer_profiles","users"]
lines = ["__section__\tcounts"]
for t in tables: lines.append(f"rows_{t}\t2")
for k in ["cross_orders_store_merchant","cross_refunds_merchant_order","cross_refunds_store_order"]:
    lines.append(f"{k}\t0")
orphans = ["orphan_stores_merchant","orphan_products_store","orphan_orders_merchant",
"orphan_orders_store","orphan_orders_user","orphan_items_order","orphan_items_product",
"orphan_payments_order","orphan_refunds_order","orphan_refunds_merchant",
"orphan_refunds_store","orphan_customers_merchant","orphan_users_merchant"]
for k in orphans: lines.append(f"{k}\t{orphan if k=='orphan_orders_merchant' else 0}")
sha = "a"*64
lines += ["__section__\tledger", f"schema-v1\t{sha}\tapplied\t{sha}",
          f"schema-v2\t{sha}\t{state}\t{sha if state=='applied' else ''}",
          "__section__\ttables"]
for t in tables: lines.append(f"{t}\tInnoDB\tutf8mb4_unicode_ci")
lines += ["__section__\ttriggers", "__section__\tobjects", "0\t0\t0"]
open(path, "w").write("\n".join(lines)+"\n")
PY
}

setup_env() { # name
  local dir="$ROOT/$1"
  mkdir -p "$dir/app/uploads/sub" "$dir/backups" "$dir/ops" "$dir/state" "$dir/tmp"
  echo "MYSQL_DSN=appuser:synthetic@tcp(127.0.0.1:3306)/saas_billing" > "$dir/app/.env"
  printf 'hello' > "$dir/app/uploads/a.txt"
  printf 'world!' > "$dir/app/uploads/sub/b.txt"
  mkdir -p "$dir/app/uploads/empty"
  echo 1 > "$dir/state/app_active"; echo 0 > "$dir/state/super_read_only"
  make_expectations "$dir/expectations.tsv"
  make_expectations "$dir/expectations-orphan.tsv" 1
  make_expectations "$dir/expectations-applying.tsv" 0 applying
  make_expectations "$dir/expectations-mismatch.tsv"
  sed -i 's/^rows_orders\t2/rows_orders\t3/' "$dir/expectations-mismatch.tsv"
  export SHANGQING_TEST_MODE=1 PATH="$FAKEBIN:$PATH" FAKE_STATE="$dir/state" FAKE_LOG="$dir/fake.log"
  export APP_DIR="$dir/app" BACKUP_DIR="$dir/backups" OPS_STATE_DIR="$dir/ops"
  export AGE_IDENTITY_FILE="$dir/identity.txt" AGE_RECIPIENTS_FILE="$dir/recipients.txt"
  export FAKE_EXPECTATIONS="$dir/expectations.tsv"
  export HEALTH_RETRY_SLEEP=0 BACKUP_PAUSE_HARD_SECONDS=120 BACKUP_PAUSE_SOFT_MARGIN_SECONDS=10
  export BACKUP_PAUSE_WAIT_SECONDS=0 RESTORE_DRILL_TMP_BASE="$dir/tmp"
  unset FAKE_DUMP_SLEEP FAKE_DUMP_FAIL FAKE_OTHER_CONN FAKE_EXPECTATIONS_2 FAKE_TIMER_STOP_NOOP \
        FAKE_ARM_FAIL FAKE_SHOW_FAIL FAKE_RO_FAIL_ON FAKE_RO_FAIL_OFF FAKE_APP_START_FAIL \
        FAKE_HEALTH_FAIL FAKE_IMPORT_FAIL FAKE_DROP_FAIL FAKE_EXP_QUERY_FAIL FAKE_DF_AVAIL_KB
  ENV_DIR="$dir"
}
run_backup() { bash "$SCRIPT_DIR/shangqing-backup.sh" > "$ENV_DIR/backup.out" 2>&1; echo $?; }
run_drill() { bash "$SCRIPT_DIR/shangqing-restore-drill.sh" "$@" > "$ENV_DIR/drill.out" 2>&1; echo $?; }
latest_manifest() { ls "$BACKUP_DIR"/backup-manifest-2*.txt 2>/dev/null | head -n 1; }
state_phase() { sed -n 's/^phase=//p' "$OPS_STATE_DIR"/failsafe/*.state | tail -n 1; }

# ---------- happy backup + restore ----------
setup_env happy
rc="$(run_backup)"; assert_eq "$rc" 0 "backup happy exit"
MANIFEST="$(latest_manifest)"; [[ -n "$MANIFEST" ]] && ok "manifest published" || bad "manifest published"
assert_eq "$(state_phase)" "PUBLISHED" "state published"
assert_eq "$(cat "$FAKE_STATE/app_active")" 1 "app recovered"
assert_eq "$(cat "$FAKE_STATE/super_read_only")" 0 "read-only lifted"
ANCHOR="$(sha256sum "$MANIFEST" | cut -d' ' -f1)"
rc="$(run_drill --manifest "$MANIFEST" --manifest-sha256 "$ANCHOR")"
assert_eq "$rc" 0 "restore with anchor passed"
assert_contains "$OPS_STATE_DIR/restore-drill-latest.txt" "result=passed" "latest passed"
assert_contains "$OPS_STATE_DIR/restore-drill-latest.txt" "cleanup=verified" "cleanup verified in record"
rc="$(run_drill --manifest "$MANIFEST")"
assert_eq "$rc" 3 "restore without anchor incomplete"
assert_contains "$OPS_STATE_DIR/restore-drill-latest.txt" "result=incomplete" "no-anchor capped"
: > "$FAKE_LOG"
rc="$(run_drill --manifest "$MANIFEST" --manifest-sha256 "$(printf 'b%.0s' {1..64})")"
assert_eq "$rc" 1 "wrong anchor failed"
assert_not_contains "$FAKE_LOG" "age -d" "wrong anchor does not decrypt"
assert_contains "$OPS_STATE_DIR/restore-drill-latest.txt" "result=failed" "old passed overwritten"

# corrupt ciphertext
cp "$MANIFEST" "$ENV_DIR/manifest.bak"
DB_CIPHER="$(grep '^database_backup=' "$MANIFEST" | cut -d= -f2)"
printf 'X' >> "$BACKUP_DIR/$DB_CIPHER"
rc="$(run_drill --manifest "$MANIFEST" --manifest-sha256 "$ANCHOR")"
assert_eq "$rc" 1 "corrupt ciphertext sha mismatch failed"
truncate -s -1 "$BACKUP_DIR/$DB_CIPHER"
# manifest injection
sed -i 's/^consistency=.*/consistency=$(id)/' "$MANIFEST"
rc="$(run_drill --manifest "$MANIFEST")"
assert_eq "$rc" 1 "manifest injection rejected pre-decrypt"
cp "$ENV_DIR/manifest.bak" "$MANIFEST"
# v1 manifest caps incomplete
python3 - "$MANIFEST" "$ENV_DIR/v1.txt" <<'PY'
import sys
fields = dict(l.rstrip("\n").split("=",1) for l in open(sys.argv[1]) if "=" in l)
keep = ["database_backup","database_backup_bytes","database_backup_sha256",
"uploads_backup","uploads_backup_bytes","uploads_backup_sha256"]
with open(sys.argv[2],"w") as fh:
    fh.write("format=shangqing-backup-manifest-v1\ncreated_at=2026-12-09T03:17:00+08:00\n")
    for k in keep: fh.write(f"{k}={fields[k]}\n")
PY
cp "$ENV_DIR/v1.txt" "$BACKUP_DIR/v1-manifest.txt"
rc="$(run_drill --manifest "$BACKUP_DIR/v1-manifest.txt" --manifest-sha256 "$(sha256sum "$BACKUP_DIR/v1-manifest.txt" | cut -d' ' -f1)")"
assert_eq "$rc" 3 "v1 manifest capped incomplete"
# orphan / applying / import fail / cleanup fail / disk
export FAKE_EXPECTATIONS="$ENV_DIR/expectations-orphan.tsv"
rc="$(run_drill --manifest "$MANIFEST" --manifest-sha256 "$ANCHOR")"; assert_eq "$rc" 1 "orphan nonzero failed"
export FAKE_EXPECTATIONS="$ENV_DIR/expectations-applying.tsv"
rc="$(run_drill --manifest "$MANIFEST" --manifest-sha256 "$ANCHOR")"; assert_eq "$rc" 1 "applying ledger failed"
export FAKE_EXPECTATIONS="$ENV_DIR/expectations.tsv"
export FAKE_IMPORT_FAIL=1
rc="$(run_drill --manifest "$MANIFEST" --manifest-sha256 "$ANCHOR")"; assert_eq "$rc" 1 "import failure failed"
unset FAKE_IMPORT_FAIL
export FAKE_DROP_FAIL=1
rc="$(run_drill --manifest "$MANIFEST" --manifest-sha256 "$ANCHOR")"; assert_eq "$rc" 1 "cleanup drop failure forced failed"
assert_contains "$OPS_STATE_DIR/restore-drill-latest.txt" "cleanup_failed=yes" "cleanup failure recorded"
unset FAKE_DROP_FAIL; rm -f "$FAKE_STATE"/db_*
export FAKE_DF_AVAIL_KB=1
rc="$(run_drill --manifest "$MANIFEST" --manifest-sha256 "$ANCHOR")"; assert_eq "$rc" 1 "disk space precheck failed"
unset FAKE_DF_AVAIL_KB
# residual caps incomplete and is not deleted
mkdir -p "$RESTORE_DRILL_TMP_BASE/shangqing-restore-drill.residual"
rc="$(run_drill --manifest "$MANIFEST" --manifest-sha256 "$ANCHOR")"; assert_eq "$rc" 3 "residual caps incomplete"
[[ -d "$RESTORE_DRILL_TMP_BASE/shangqing-restore-drill.residual" ]] && ok "residual not auto-deleted" || bad "residual not auto-deleted"
rmdir "$RESTORE_DRILL_TMP_BASE/shangqing-restore-drill.residual"
# lock concurrency
( flock -x "$OPS_STATE_DIR/backup-restore.lock" sleep 3 ) & lock_pid=$!
sleep 0.5
rc="$(run_drill --manifest "$MANIFEST" --manifest-sha256 "$ANCHOR")"; assert_eq "$rc" 2 "concurrent drill lock rejected"
wait "$lock_pid" 2>/dev/null

# uploads tamper with recomputed sha+anchor still fails inventory
setup_env tamper; rc="$(run_backup)"; assert_eq "$rc" 0 "tamper setup backup"
MANIFEST="$(latest_manifest)"
mkdir -p "$ENV_DIR/evil/uploads"; printf 'evil!' > "$ENV_DIR/evil/uploads/a.txt"
python3 "$SCRIPT_DIR/shangqing-backup-common.py" create-uploads-tar "$ENV_DIR/evil/uploads" "$ENV_DIR/evil.tar" >/dev/null
UP_NAME="$(grep '^uploads_backup=' "$MANIFEST" | cut -d= -f2)"
"$FAKEBIN/age" -R "$AGE_RECIPIENTS_FILE" "$ENV_DIR/evil.tar" > "$BACKUP_DIR/$UP_NAME"
NEW_SHA="$(sha256sum "$BACKUP_DIR/$UP_NAME" | cut -d' ' -f1)"; NEW_BYTES="$(stat -c %s "$BACKUP_DIR/$UP_NAME")"
printf '%s  %s\n' "$NEW_SHA" "$UP_NAME" > "$BACKUP_DIR/$UP_NAME.sha256"
sed -i "s/^uploads_backup_sha256=.*/uploads_backup_sha256=$NEW_SHA/; s/^uploads_backup_bytes=.*/uploads_backup_bytes=$NEW_BYTES/" "$MANIFEST"
rc="$(run_drill --manifest "$MANIFEST" --manifest-sha256 "$(sha256sum "$MANIFEST" | cut -d' ' -f1)")"
assert_eq "$rc" 1 "uploads inventory mismatch failed despite recomputed sha"

# ---------- backup failure modes ----------
setup_env stopped; echo 0 > "$FAKE_STATE/app_active"
rc="$(run_backup)"; [[ "$rc" != 0 ]] && ok "originally stopped app abort" || bad "originally stopped app abort"
assert_eq "$(cat "$FAKE_STATE/app_active")" 0 "originally stopped stays stopped"
[[ -z "$(latest_manifest)" ]] && ok "no manifest when originally stopped" || bad "no manifest when originally stopped"

setup_env ro_on; echo 1 > "$FAKE_STATE/super_read_only"
rc="$(run_backup)"; [[ "$rc" != 0 ]] && ok "originally read-only abort" || bad "originally read-only abort"
assert_eq "$(cat "$FAKE_STATE/super_read_only")" 1 "original read-only not claimed"

setup_env other_conn; export FAKE_OTHER_CONN=1
rc="$(run_backup)"; [[ "$rc" != 0 ]] && ok "unknown connection abort" || bad "unknown connection abort"
assert_eq "$(cat "$FAKE_STATE/app_active")" 1 "service recovered after conn abort"
[[ -z "$(latest_manifest)" ]] && ok "no manifest after conn abort" || bad "no manifest after conn abort"

setup_env mismatch; export FAKE_EXPECTATIONS_2="$ENV_DIR/expectations-mismatch.tsv"
rc="$(run_backup)"; [[ "$rc" != 0 ]] && ok "double capture mismatch abort" || bad "double capture mismatch abort"
assert_eq "$(cat "$FAKE_STATE/app_active")" 1 "service recovered after mismatch"
[[ -z "$(latest_manifest)" ]] && ok "no manifest after mismatch" || bad "no manifest after mismatch"

setup_env applying; export FAKE_EXPECTATIONS="$ENV_DIR/expectations-applying.tsv"
rc="$(run_backup)"; [[ "$rc" != 0 ]] && ok "applying ledger backup abort" || bad "applying ledger backup abort"

setup_env cancel_unconfirmed; export FAKE_TIMER_STOP_NOOP=1
rc="$(run_backup)"; [[ "$rc" != 0 ]] && ok "timer cancel unconfirmed no publish" || bad "timer cancel unconfirmed no publish"
[[ -z "$(latest_manifest)" ]] && ok "no manifest when cancel unconfirmed" || bad "no manifest when cancel unconfirmed"
assert_eq "$(state_phase)" "COMPLETING" "claimed state retained"
assert_eq "$(cat "$FAKE_STATE/app_active")" 1 "service up despite unconfirmed cancel"
# late helper after claim is a no-op
read -r _ batch nonce < "$FAKE_STATE/armed"
bash "$SCRIPT_DIR/shangqing-backup-failsafe.sh" "$batch" "$nonce" > "$ENV_DIR/helper.out" 2>&1
assert_eq "$?" 0 "late helper after claim no-op"
assert_eq "$(state_phase)" "COMPLETING" "late helper does not take over"

# ---------- takeover race + signals ----------
setup_env takeover; export FAKE_DUMP_SLEEP=5
setsid bash "$SCRIPT_DIR/shangqing-backup.sh" > "$ENV_DIR/backup.out" 2>&1 & backup_pid=$!
for _ in $(seq 1 50); do grep -q '^phase=PAUSED' "$OPS_STATE_DIR"/failsafe/*.state 2>/dev/null && break; sleep 0.2; done
read -r _ batch nonce < "$FAKE_STATE/armed"
bash "$SCRIPT_DIR/shangqing-backup-failsafe.sh" "$batch" "$nonce" > "$ENV_DIR/helper.out" 2>&1
assert_eq "$?" 0 "failsafe takeover recovery"
wait "$backup_pid"; rc=$?
[[ "$rc" != 0 ]] && ok "taken-over backup fails" || bad "taken-over backup fails"
[[ -z "$(latest_manifest)" ]] && ok "taken-over batch not published" || bad "taken-over batch not published"
assert_eq "$(state_phase)" "FAILSAFE_TAKEOVER" "takeover state recorded"
assert_eq "$(cat "$FAKE_STATE/app_active")" 1 "app recovered by helper"
assert_eq "$(cat "$FAKE_STATE/super_read_only")" 0 "read-only lifted by helper"
bash "$SCRIPT_DIR/shangqing-backup-failsafe.sh" "$batch" "$nonce" >/dev/null 2>&1
assert_eq "$?" 0 "helper repeat idempotent"
bash "$SCRIPT_DIR/shangqing-backup-failsafe.sh" "$batch" "$(printf 'c%.0s' {1..32})" >/dev/null 2>&1
[[ "$?" != 0 ]] && ok "helper nonce mismatch rejected" || bad "helper nonce mismatch rejected"

setup_env sigterm; export FAKE_DUMP_SLEEP=5
setsid bash "$SCRIPT_DIR/shangqing-backup.sh" > "$ENV_DIR/backup.out" 2>&1 & backup_pid=$!
for _ in $(seq 1 50); do grep -q '^phase=PAUSED' "$OPS_STATE_DIR"/failsafe/*.state 2>/dev/null && break; sleep 0.2; done
kill -TERM -- "-$backup_pid" 2>/dev/null
wait "$backup_pid"; rc=$?
[[ "$rc" != 0 ]] && ok "SIGTERM backup nonzero" || bad "SIGTERM backup nonzero"
[[ -z "$(latest_manifest)" ]] && ok "SIGTERM batch not published" || bad "SIGTERM batch not published"
assert_eq "$(cat "$FAKE_STATE/app_active")" 1 "SIGTERM service recovered"
assert_eq "$(cat "$FAKE_STATE/super_read_only")" 0 "SIGTERM read-only lifted"

setup_env sigkill; export FAKE_DUMP_SLEEP=5
setsid bash "$SCRIPT_DIR/shangqing-backup.sh" > "$ENV_DIR/backup.out" 2>&1 & backup_pid=$!
for _ in $(seq 1 50); do grep -q '^phase=PAUSED' "$OPS_STATE_DIR"/failsafe/*.state 2>/dev/null && break; sleep 0.2; done
kill -KILL -- "-$backup_pid" 2>/dev/null
wait "$backup_pid" 2>/dev/null
assert_eq "$(cat "$FAKE_STATE/app_active")" 0 "SIGKILL leaves app stopped until failsafe"
read -r _ batch nonce < "$FAKE_STATE/armed"
bash "$SCRIPT_DIR/shangqing-backup-failsafe.sh" "$batch" "$nonce" > "$ENV_DIR/helper.out" 2>&1
assert_eq "$?" 0 "failsafe recovers after SIGKILL"
assert_eq "$(cat "$FAKE_STATE/app_active")" 1 "SIGKILL app recovered by failsafe"
[[ -z "$(latest_manifest)" ]] && ok "SIGKILL batch not published" || bad "SIGKILL batch not published"

echo "passed=$PASS failed=$FAIL"
[[ $FAIL -eq 0 ]]
