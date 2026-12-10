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
echo "CREATE TABLE \`merchants\` (id bigint);"
echo "CREATE TABLE \`orders\` (id bigint);"
echo "-- Dump completed on 2026-12-10 03:17:01"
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
    if os.environ.get("FAKE_APP_START_SLEEP"): __import__("time").sleep(float(os.environ["FAKE_APP_START_SLEEP"]))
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
with open(os.path.join(state, "armed.argv"), "a") as fh:
    fh.write(" ".join(sys.argv[1:]) + "\n")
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
user = args[args.index("-u") + 1] if "-u" in args else ""
with open(os.path.join(state, "mysql_calls.log"), "a") as fh:
    fh.write(f"user={user} sql={sql[:400]!r}\n")
with open(os.path.join(state, "mysql_args.log"), "a") as fh:
    fh.write(" ".join(args) + "\n")
# Credential-environment classification only; never log password values.
_pwd = os.environ.get("MYSQL_PWD")
_pwd_class = "unset" if _pwd is None else ("expected" if _pwd == os.environ.get("FAKE_EXPECTED_MYSQL_PWD", "synthetic") else "other")
with open(os.path.join(state, "mysql_env.log"), "a") as fh:
    fh.write(f"user={user} db_password={'set' if 'DB_PASSWORD' in os.environ else 'unset'} mysql_pwd={_pwd_class}\n")
try:
    fds = []
    for fd in os.listdir("/proc/self/fd"):
        try: fds.append(os.readlink("/proc/self/fd/"+fd))
        except OSError: pass
    write("mysql_fds", "\n".join(fds))
except OSError:
    pass
if os.environ.get("FAKE_MYSQL_SLEEP") and "super_read_only" in sql:
    __import__("time").sleep(float(os.environ["FAKE_MYSQL_SLEEP"]))
# Restricted drill user lifecycle (P0)
m = re.search(r"CREATE USER '([^']+)'@'localhost'", sql)
if m:
    write("user_"+m.group(1), "created")
    g = re.search(r"GRANT (.+?) ON `([^`]+)`\.\*", sql, re.S)
    write("grants_"+m.group(1), (g.group(1).replace("\n", " ") + "|" + g.group(2)) if g else "")
    sys.exit(0)
m = re.search(r"SHOW GRANTS FOR '([^']+)'@'localhost'", sql)
if m:
    rec = read("grants_"+m.group(1))
    if not rec: sys.exit(1)
    privs, db = rec.rsplit("|", 1)
    if os.environ.get("FAKE_GRANTS_DANGEROUS"):
        print(f"GRANT ALL PRIVILEGES ON *.* TO '{m.group(1)}'@'localhost' WITH GRANT OPTION")
    else:
        usage_tail = " WITH GRANT OPTION" if os.environ.get("FAKE_GRANTS_USAGE_TAIL") else ""
        extra = ", CREATE ROUTINE" if os.environ.get("FAKE_GRANTS_EXTRA") else ""
        print(f"GRANT USAGE ON *.* TO `{m.group(1)}`@`localhost`{usage_tail}")
        print(f"GRANT {privs}{extra} ON `{db}`.* TO `{m.group(1)}`@`localhost`")
    sys.exit(0)
m = re.search(r"DROP USER IF EXISTS '([^']+)'@'localhost'", sql)
if m:
    for prefix in ("user_", "grants_"):
        try: os.unlink(os.path.join(state, prefix+m.group(1)))
        except OSError: pass
    sys.exit(0)
m = re.search(r"FROM mysql\.user WHERE User LIKE 'sq_drill_%'", sql)
if m:
    if os.environ.get("FAKE_RESIDUAL_QUERY_FAIL"): sys.exit(1)
    for name in sorted(os.listdir(state)):
        if name.startswith("user_sq_drill_"): print(name[5:])
    sys.exit(0)
m = re.search(r"FROM mysql\.user WHERE User='([^']+)'", sql)
if m:
    print("1" if os.path.exists(os.path.join(state, "user_"+m.group(1))) else "0"); sys.exit(0)
if "SELECT TABLE_NAME, IFNULL(ENGINE,'')" in sql:
    print("merchants\tInnoDB"); print("orders\tInnoDB"); sys.exit(0)
if "information_schema.VIEWS" in sql:
    print("0\t0\t0"); sys.exit(0)
if "__section__" in sql:
    if os.environ.get("FAKE_EXP_QUERY_FAIL"): sys.exit(1)
    count = int(read("exp_count", "0")) + 1
    write("exp_count", str(count))
    fixture = os.environ["FAKE_EXPECTATIONS"]
    if count >= 2 and os.environ.get("FAKE_EXPECTATIONS_2"):
        fixture = os.environ["FAKE_EXPECTATIONS_2"]
    sys.stdout.write(open(fixture).read()); sys.exit(0)
if re.search(r"(?mi)^(system|source|tee|pager)\s|^\\!", sql):
    # mysql client command in stdin: --binary-mode turns it into a SQL
    # error (no execution); without it the client would execute as OS user.
    if "--binary-mode" in args:
        sys.exit(1)
    write("sentinel_client_command", "1")
    sys.exit(0)
if "CREATE TABLE" in sql:
    write("imported.sql", sql)
    if os.environ.get("FAKE_IMPORT_FAIL"): sys.exit(1)
    # Cross-database / dangerous dump content: a restricted drill user is
    # denied (sentinel untouched); root would have executed it.
    if re.search(r"(?i)(DROP\s+DATABASE\s+`?saas_billing|USE\s+`?saas_billing|CREATE\s+USER|GRANT\s|INTO\s+(OUTFILE|DUMPFILE))", sql):
        if user.startswith("sq_drill_"):
            sys.exit(1)
        write("sentinel_destroyed", "1")
    write("import_user", user)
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
    if os.environ.get("FAKE_RESIDUAL_QUERY_FAIL"): sys.exit(1)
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
  export FAKE_EXPECTED_MYSQL_PWD=synthetic
  unset DB_PASSWORD MYSQL_PWD
  unset FAKE_DUMP_SLEEP FAKE_DUMP_FAIL FAKE_OTHER_CONN FAKE_EXPECTATIONS_2 FAKE_TIMER_STOP_NOOP \
        FAKE_ARM_FAIL FAKE_SHOW_FAIL FAKE_RO_FAIL_ON FAKE_RO_FAIL_OFF FAKE_APP_START_FAIL \
        FAKE_HEALTH_FAIL FAKE_IMPORT_FAIL FAKE_DROP_FAIL FAKE_EXP_QUERY_FAIL FAKE_DF_AVAIL_KB \
        FAKE_RESIDUAL_QUERY_FAIL FAKE_GRANTS_DANGEROUS FAKE_APP_START_SLEEP FAKE_GRANTS_EXTRA FAKE_GRANTS_USAGE_TAIL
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
case "$(cat "$FAKE_STATE/import_user")" in sq_drill_*) ok "dump imported as restricted drill user";; *) bad "dump imported as restricted drill user";; esac
ls "$FAKE_STATE"/user_sq_drill_* >/dev/null 2>&1 && bad "drill user dropped after drill" || ok "drill user dropped after drill"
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


# ---------- review-fix scenarios: P0/P1-1..P1-4/P2-1 ----------
# P0: cross-database dump denied for restricted user, sentinel intact
setup_env crossdb; rc="$(run_backup)"; assert_eq "$rc" 0 "crossdb setup backup"
MANIFEST="$(latest_manifest)"
printf -- '-- evil\nCREATE TABLE merchants (id bigint);\nDROP DATABASE `saas_billing`;\nCREATE USER evil;\n' > "$ENV_DIR/evil.sql"
DB_NAME_FILE="$(grep '^database_backup=' "$MANIFEST" | cut -d= -f2)"
"$FAKEBIN/age" -R "$AGE_RECIPIENTS_FILE" "$ENV_DIR/evil.sql" > "$BACKUP_DIR/$DB_NAME_FILE"
NEW_SHA="$(sha256sum "$BACKUP_DIR/$DB_NAME_FILE" | cut -d' ' -f1)"; NEW_BYTES="$(stat -c %s "$BACKUP_DIR/$DB_NAME_FILE")"
printf '%s  %s\n' "$NEW_SHA" "$DB_NAME_FILE" > "$BACKUP_DIR/$DB_NAME_FILE.sha256"
sed -i "s/^database_backup_sha256=.*/database_backup_sha256=$NEW_SHA/; s/^database_backup_bytes=.*/database_backup_bytes=$NEW_BYTES/" "$MANIFEST"
rc="$(run_drill --manifest "$MANIFEST" --manifest-sha256 "$(sha256sum "$MANIFEST" | cut -d' ' -f1)")"
assert_eq "$rc" 1 "cross-database dump import denied"
[[ ! -e "$FAKE_STATE/sentinel_destroyed" ]] && ok "production sentinel intact" || bad "production sentinel intact"
assert_not_contains "$OPS_STATE_DIR/restore-drill-latest.txt" "result=passed" "crossdb not passed"
# P0: dangerous grants detected before import
setup_env grants; rc="$(run_backup)"; assert_eq "$rc" 0 "grants setup backup"
MANIFEST="$(latest_manifest)"; export FAKE_GRANTS_DANGEROUS=1
rc="$(run_drill --manifest "$MANIFEST" --manifest-sha256 "$(sha256sum "$MANIFEST" | cut -d' ' -f1)")"
assert_eq "$rc" 1 "dangerous drill grants rejected"
unset FAKE_GRANTS_DANGEROUS
grep -qF 'saas\\_restore\\_drill' "$FAKE_STATE/mysql_calls.log" && ok "grant scope underscores escaped" || bad "grant scope underscores escaped"
grep -q '^TimeoutStartSec=' "$(dirname "$SCRIPT_DIR")/deploy/trial/shangqing-restore-drill.service" && ok "drill unit timeout configured" || bad "drill unit timeout configured"
# P1-1: swapping source manifest/cipher after snapshot has no effect
setup_env toctou; rc="$(run_backup)"; assert_eq "$rc" 0 "toctou setup backup"
MANIFEST="$(latest_manifest)"; ANCHOR="$(sha256sum "$MANIFEST" | cut -d' ' -f1)"
cat > "$ENV_DIR/common-wrapper.py" <<PYEOF
#!/usr/bin/env python3
import os, subprocess, sys
args = sys.argv[1:]
if len(args) > 2 and args[0] == "snapshot-copy" and "database-" in args[1]:
    rc = subprocess.call([sys.executable, os.environ["REAL_COMMON"]] + args)
    # Attacker swaps the SOURCE files after the drill snapshotted them.
    with open(os.environ["TOCTOU_MANIFEST"], "a") as fh: fh.write("evil=1\n")
    with open(os.environ["TOCTOU_DB_CIPHER"], "wb") as fh:
        fh.write(b"AGEFAKE1\nCREATE TABLE evil (id bigint);\n")
    sys.exit(rc)
os.execv(sys.executable, [sys.executable, os.environ["REAL_COMMON"]] + args)
PYEOF
export TOCTOU_MANIFEST="$MANIFEST" TOCTOU_DB_CIPHER="$BACKUP_DIR/$(grep '^database_backup=' "$MANIFEST" | cut -d= -f2)"
export REAL_COMMON="$SCRIPT_DIR/shangqing-backup-common.py" SHANGQING_BACKUP_COMMON="$ENV_DIR/common-wrapper.py"
rc="$(run_drill --manifest "$MANIFEST" --manifest-sha256 "$ANCHOR")"
assert_eq "$rc" 0 "source swap after snapshot does not affect anchored drill"
unset SHANGQING_BACKUP_COMMON TOCTOU_MANIFEST TOCTOU_DB_CIPHER REAL_COMMON
# P1-2: gzip tar and oversized/sparse uploads rejected pre-extract
setup_env bomb; rc="$(run_backup)"; assert_eq "$rc" 0 "bomb setup backup"
MANIFEST="$(latest_manifest)"
UP_NAME="$(grep '^uploads_backup=' "$MANIFEST" | cut -d= -f2)"
cp "$BACKUP_DIR/$UP_NAME" "$ENV_DIR/uploads-cipher.bak"; cp "$BACKUP_DIR/$UP_NAME.sha256" "$ENV_DIR/uploads-cipher.sha256.bak"
python3 - "$ENV_DIR" <<'PYEOF'
import gzip, io, os, sys, tarfile
d = sys.argv[1]
with tarfile.open(os.path.join(d, "bomb.tar.gz"), "w:gz") as tf:
    info = tarfile.TarInfo("uploads"); info.type = tarfile.DIRTYPE; tf.addfile(info)
    data = b"\0" * (5 * 1024 * 1024)
    info = tarfile.TarInfo("uploads/big.bin"); info.size = len(data)
    tf.addfile(info, io.BytesIO(data))
with tarfile.open(os.path.join(d, "sparse.tar"), "w", format=tarfile.PAX_FORMAT) as tf:
    info = tarfile.TarInfo("uploads"); info.type = tarfile.DIRTYPE; tf.addfile(info)
    info = tarfile.TarInfo("uploads/sparse.bin"); info.size = 1024
    info.pax_headers = {"GNU.sparse.major": "1", "GNU.sparse.minor": "0",
                        "GNU.sparse.name": "uploads/sparse.bin", "GNU.sparse.realsize": "1073741824"}
    tf.addfile(info, io.BytesIO(b"\0" * 1024))
PYEOF
for bomb in bomb.tar.gz sparse.tar; do
  "$FAKEBIN/age" -R "$AGE_RECIPIENTS_FILE" "$ENV_DIR/$bomb" > "$BACKUP_DIR/$UP_NAME"
  NEW_SHA="$(sha256sum "$BACKUP_DIR/$UP_NAME" | cut -d' ' -f1)"; NEW_BYTES="$(stat -c %s "$BACKUP_DIR/$UP_NAME")"
  printf '%s  %s\n' "$NEW_SHA" "$UP_NAME" > "$BACKUP_DIR/$UP_NAME.sha256"
  cp "$MANIFEST" "$ENV_DIR/manifest.bak"
  sed -i "s/^uploads_backup_sha256=.*/uploads_backup_sha256=$NEW_SHA/; s/^uploads_backup_bytes=.*/uploads_backup_bytes=$NEW_BYTES/" "$MANIFEST"
  rc="$(run_drill --manifest "$MANIFEST" --manifest-sha256 "$(sha256sum "$MANIFEST" | cut -d' ' -f1)")"
  assert_eq "$rc" 1 "uploads bomb rejected: $bomb"
  cp "$ENV_DIR/manifest.bak" "$MANIFEST"
done
cp "$ENV_DIR/uploads-cipher.bak" "$BACKUP_DIR/$UP_NAME"; cp "$ENV_DIR/uploads-cipher.sha256.bak" "$BACKUP_DIR/$UP_NAME.sha256"
# P1-4: residual query failure caps at incomplete
export FAKE_RESIDUAL_QUERY_FAIL=1
rc="$(run_drill --manifest "$MANIFEST" --manifest-sha256 "$(sha256sum "$MANIFEST" | cut -d' ' -f1)")"
assert_eq "$rc" 3 "residual query failure caps incomplete"
unset FAKE_RESIDUAL_QUERY_FAIL
# P1-3: log write failure never advances latest to passed
rm -f "$OPS_STATE_DIR/restore-drill.log"; mkdir "$OPS_STATE_DIR/restore-drill.log"
rc="$(run_drill --manifest "$MANIFEST" --manifest-sha256 "$(sha256sum "$MANIFEST" | cut -d' ' -f1)")"
assert_eq "$rc" 1 "record log failure nonzero exit"
assert_not_contains "$OPS_STATE_DIR/restore-drill-latest.txt" "result=passed" "latest not passed when log fails"
rmdir "$OPS_STATE_DIR/restore-drill.log"
# P2-1: empty uploads anchored drill passes
setup_env emptyup
rm -rf "$APP_DIR/uploads/sub" "$APP_DIR/uploads/empty" "$APP_DIR/uploads/a.txt"
rc="$(run_backup)"; assert_eq "$rc" 0 "empty uploads backup"
MANIFEST="$(latest_manifest)"
rc="$(run_drill --manifest "$MANIFEST" --manifest-sha256 "$(sha256sum "$MANIFEST" | cut -d' ' -f1)")"
assert_eq "$rc" 0 "empty uploads anchored drill passed"
assert_contains "$OPS_STATE_DIR/restore-drill-latest.txt" "result=passed" "empty uploads latest passed"

# ---------- third-round: client commands / DEFINER / grants exact ----------
replace_db_cipher() { # sql_file; rewrites manifest sha/bytes for database cipher
  local name sha bytes
  name="$(grep '^database_backup=' "$MANIFEST" | cut -d= -f2)"
  "$FAKEBIN/age" -R "$AGE_RECIPIENTS_FILE" "$1" > "$BACKUP_DIR/$name"
  sha="$(sha256sum "$BACKUP_DIR/$name" | cut -d' ' -f1)"; bytes="$(stat -c %s "$BACKUP_DIR/$name")"
  printf '%s  %s\n' "$sha" "$name" > "$BACKUP_DIR/$name.sha256"
  sed -i "s/^database_backup_sha256=.*/database_backup_sha256=$sha/; s/^database_backup_bytes=.*/database_backup_bytes=$bytes/" "$MANIFEST"
}
setup_env clientcmd; rc="$(run_backup)"; assert_eq "$rc" 0 "clientcmd setup backup"
MANIFEST="$(latest_manifest)"
printf -- 'CREATE TABLE merchants (id bigint);\nsystem touch %s/pwned\n' "$ENV_DIR" > "$ENV_DIR/evil.sql"
replace_db_cipher "$ENV_DIR/evil.sql"
rc="$(run_drill --manifest "$MANIFEST" --manifest-sha256 "$(sha256sum "$MANIFEST" | cut -d' ' -f1)")"
assert_eq "$rc" 1 "client-command dump rejected"
[[ ! -e "$FAKE_STATE/sentinel_client_command" && ! -e "$ENV_DIR/pwned" ]] && ok "client command not executed" || bad "client command not executed"
assert_contains "$FAKE_STATE/mysql_args.log" "--binary-mode" "import uses binary-mode"
assert_contains "$FAKE_STATE/mysql_args.log" "--local-infile=0" "import disables local infile"
assert_not_contains "$OPS_STATE_DIR/restore-drill-latest.txt" "result=passed" "clientcmd not passed"
# DEFINER/GTID dump: normalised private copy imports and passes anchored
setup_env definer; rc="$(run_backup)"; assert_eq "$rc" 0 "definer setup backup"
MANIFEST="$(latest_manifest)"
cat > "$ENV_DIR/definer.sql" <<'SQL'
SET @MYSQLDUMP_TEMP_LOG_BIN = @@SESSION.SQL_LOG_BIN;
SET @@SESSION.SQL_LOG_BIN= 0;
SET @@GLOBAL.GTID_PURGED=/*!80000 '+'*/ 'uuid:1-5';
CREATE TABLE merchants (id bigint, note varchar(99));
INSERT INTO merchants VALUES (1,'DEFINER=`root`@`localhost`');
/*!50003 CREATE*/ /*!50017 DEFINER=`root`@`localhost`*/ /*!50003 TRIGGER trg BEFORE INSERT ON merchants FOR EACH ROW SET NEW.id=NEW.id */;;
SQL
replace_db_cipher "$ENV_DIR/definer.sql"
rc="$(run_drill --manifest "$MANIFEST" --manifest-sha256 "$(sha256sum "$MANIFEST" | cut -d' ' -f1)")"
assert_eq "$rc" 0 "definer/gtid anchored drill passed"
assert_not_contains "$FAKE_STATE/imported.sql" "GTID_PURGED" "gtid purged stripped before import"
assert_not_contains "$FAKE_STATE/imported.sql" "50017 DEFINER" "trigger definer stripped before import"
assert_contains "$FAKE_STATE/imported.sql" "DEFINER=\`root\`@\`localhost\`" "string literal definer preserved"
# grants exact-set: extra privilege and USAGE tail rejected
setup_env grants_exact; rc="$(run_backup)"; assert_eq "$rc" 0 "grants-exact setup backup"
MANIFEST="$(latest_manifest)"; ANCHOR="$(sha256sum "$MANIFEST" | cut -d' ' -f1)"
export FAKE_GRANTS_EXTRA=1
rc="$(run_drill --manifest "$MANIFEST" --manifest-sha256 "$ANCHOR")"
assert_eq "$rc" 1 "extra CREATE ROUTINE grant rejected"
unset FAKE_GRANTS_EXTRA; export FAKE_GRANTS_USAGE_TAIL=1
rc="$(run_drill --manifest "$MANIFEST" --manifest-sha256 "$ANCHOR")"
assert_eq "$rc" 1 "usage grant-option tail rejected"
unset FAKE_GRANTS_USAGE_TAIL
# oversize cipher snapshot rejected by declared cap
setup_env snapcap; rc="$(run_backup)"; assert_eq "$rc" 0 "snapcap setup backup"
MANIFEST="$(latest_manifest)"
DB_NAME_FILE="$(grep '^database_backup=' "$MANIFEST" | cut -d= -f2)"
printf 'padding-padding-padding' >> "$BACKUP_DIR/$DB_NAME_FILE"
rc="$(run_drill --manifest "$MANIFEST" --manifest-sha256 "$(sha256sum "$MANIFEST" | cut -d' ' -f1)")"
assert_eq "$rc" 1 "oversize cipher snapshot rejected"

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
[[ "$?" != 0 ]] && ok "late helper stop-unverified fail-closed" || bad "late helper stop-unverified fail-closed"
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
assert_eq "$(state_phase)" "FAILED" "takeover batch terminalised unpublished"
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


# ---------- review-fix scenarios: P1-6/P1-7/P1-8 ----------
make_state() { # batch nonce phase intent_stop intent_ro backup_pid
  mkdir -p "$OPS_STATE_DIR/failsafe"
  python3 "$SCRIPT_DIR/shangqing-backup-common.py" state-create \
    --state "$OPS_STATE_DIR/failsafe/$1.state" --lock "$OPS_STATE_DIR/failsafe/state.lock" \
    --set "batch_id=$1" --set "nonce=$2" --set "phase=$3" \
    --set "orig_app_active=active" --set "orig_super_read_only=off" \
    --set "intent_stop_app=$4" --set "intent_set_read_only=$5" \
    --set "app_service=saas-server" --set "health_url=http://127.0.0.1/health" \
    --set "deadline_epoch=9999999999" --set "retry_count=0" \
    --set "backup_pid=$6" --set "backup_starttime=unknown" \
    --set "watchdog_count=0" --set "watchdog_arm_failed=false" >/dev/null
}
NONCE1="$(printf 'a%.0s' {1..32})"; NONCE2="$(printf 'b%.0s' {1..32})"
# P1-7 gate: old RECOVERY_FAILED blocks a new backup pause
setup_env gate_old
make_state "20261209-010101-aaaa1111" "$NONCE1" "RECOVERY_FAILED" "true" "true" "999999"
rc="$(run_backup)"; [[ "$rc" != 0 ]] && ok "old recovery-failed blocks new backup" || bad "old recovery-failed blocks new backup"
assert_eq "$(cat "$FAKE_STATE/app_active")" 1 "gate leaves app running"
[[ -z "$(latest_manifest)" ]] && ok "gate publishes nothing" || bad "gate publishes nothing"
# P1-7 defence: old helper defers while a newer batch is PAUSED
setup_env defer_old
make_state "20261209-010101-aaaa1111" "$NONCE1" "FAILSAFE_TAKEOVER" "true" "true" "999999"
make_state "20261209-020202-bbbb2222" "$NONCE2" "PAUSED" "true" "true" "999998"
echo 0 > "$FAKE_STATE/app_active"; echo 1 > "$FAKE_STATE/super_read_only"
bash "$SCRIPT_DIR/shangqing-backup-failsafe.sh" "20261209-010101-aaaa1111" "$NONCE1" > "$ENV_DIR/helper.out" 2>&1
assert_eq "$?" 0 "old helper defers to newer pause"
assert_eq "$(cat "$FAKE_STATE/app_active")" 0 "old helper does not start app during new pause"
assert_eq "$(cat "$FAKE_STATE/super_read_only")" 1 "old helper does not lift read-only during new pause"
# P1-6: helper recovers, backup then stops app and dies; watchdog re-recovers
setup_env pause_race
make_state "20261209-010101-aaaa1111" "$NONCE1" "ARMED" "true" "false" "$$"
# backup_pid is this test shell (alive) but starttime unknown -> treated dead;
# use a live sleep as the backup process for the first helper pass.
sleep 30 & fake_backup_pid=$!
sed -i "s/^backup_pid=.*/backup_pid=$fake_backup_pid/; s/^backup_starttime=.*/backup_starttime=$(awk '{print $22}' /proc/$fake_backup_pid/stat)/" \
  "$OPS_STATE_DIR/failsafe/20261209-010101-aaaa1111.state"
bash "$SCRIPT_DIR/shangqing-backup-failsafe.sh" "20261209-010101-aaaa1111" "$NONCE1" > "$ENV_DIR/helper.out" 2>&1
assert_eq "$?" 0 "helper first recovery in pause race"
assert_contains "$FAKE_STATE/armed" "watchdog" "watchdog armed before backup acts"
echo 0 > "$FAKE_STATE/app_active"   # backup stops app after helper recovery
kill -KILL "$fake_backup_pid" 2>/dev/null; wait "$fake_backup_pid" 2>/dev/null
bash "$SCRIPT_DIR/shangqing-backup-failsafe.sh" "20261209-010101-aaaa1111" "$NONCE1" > "$ENV_DIR/helper2.out" 2>&1
assert_eq "$?" 0 "watchdog re-recovery after backup death"
assert_eq "$(cat "$FAKE_STATE/app_active")" 1 "app restored by watchdog"
assert_eq "$(sed -n 's/^phase=//p' "$OPS_STATE_DIR/failsafe/20261209-010101-aaaa1111.state")" "FAILED" "pause-race batch terminal unpublished"
# P1-8: helper killed during recovery; watchdog invocation resumes
setup_env helper_killed
make_state "20261209-010101-aaaa1111" "$NONCE1" "PAUSED" "true" "true" "999999"
echo 0 > "$FAKE_STATE/app_active"; echo 1 > "$FAKE_STATE/super_read_only"
export FAKE_APP_START_SLEEP=5
setsid bash "$SCRIPT_DIR/shangqing-backup-failsafe.sh" "20261209-010101-aaaa1111" "$NONCE1" > "$ENV_DIR/helper.out" 2>&1 & helper_pid=$!
sleep 1
assert_contains "$FAKE_STATE/armed" "watchdog" "watchdog armed before helper recovery"
kill -KILL -- "-$helper_pid" 2>/dev/null; wait "$helper_pid" 2>/dev/null
unset FAKE_APP_START_SLEEP
bash "$SCRIPT_DIR/shangqing-backup-failsafe.sh" "20261209-010101-aaaa1111" "$NONCE1" > "$ENV_DIR/helper2.out" 2>&1
assert_eq "$?" 0 "watchdog resumes after helper killed"
assert_eq "$(cat "$FAKE_STATE/app_active")" 1 "app restored after helper killed"
assert_eq "$(cat "$FAKE_STATE/super_read_only")" 0 "read-only lifted after helper killed"
# P1-8: watchdog arm failure leaves blocking marker
setup_env arm_fail
make_state "20261209-010101-aaaa1111" "$NONCE1" "PAUSED" "true" "false" "999999"
echo 0 > "$FAKE_STATE/app_active"
export FAKE_ARM_FAIL=1
bash "$SCRIPT_DIR/shangqing-backup-failsafe.sh" "20261209-010101-aaaa1111" "$NONCE1" > "$ENV_DIR/helper.out" 2>&1
[[ "$?" != 0 ]] && ok "watchdog arm failure reported nonzero" || bad "watchdog arm failure reported nonzero"
unset FAKE_ARM_FAIL
assert_eq "$(cat "$FAKE_STATE/app_active")" 1 "recovery still attempted when arm fails"
assert_eq "$(sed -n 's/^phase=//p' "$OPS_STATE_DIR/failsafe/20261209-010101-aaaa1111.state")" "FAILSAFE_TAKEOVER" "arm-failure marker retained"
rc="$(run_backup)"; [[ "$rc" != 0 ]] && ok "arm-failure marker blocks new backup" || bad "arm-failure marker blocks new backup"


# ---------- third-round: watchdog count / defer / alive tri-state ----------
# count update failure: no timer created, marker persisted, nonzero exit
setup_env wd_count_fail
make_state "20261209-010101-aaaa1111" "$NONCE1" "PAUSED" "true" "false" "999999"
echo 0 > "$FAKE_STATE/app_active"
cat > "$ENV_DIR/common-fail-increment.py" <<PYEOF
#!/usr/bin/env python3
import os, sys
if len(sys.argv) > 1 and sys.argv[1] == "state-increment":
    sys.exit(1)
os.execv(sys.executable, [sys.executable, os.environ["REAL_COMMON"]] + sys.argv[1:])
PYEOF
SHANGQING_BACKUP_COMMON="$ENV_DIR/common-fail-increment.py" REAL_COMMON="$SCRIPT_DIR/shangqing-backup-common.py" \
  bash "$SCRIPT_DIR/shangqing-backup-failsafe.sh" "20261209-010101-aaaa1111" "$NONCE1" > "$ENV_DIR/helper.out" 2>&1
[[ "$?" != 0 ]] && ok "watchdog count failure nonzero" || bad "watchdog count failure nonzero"
# G-P1-2 supersedes old expectation: count failure must NOT stop the created successor first
[[ "$(cat "$FAKE_STATE/timer_shangqing-backup-failsafe-20261209-010101-aaaa1111-watchdog1.timer" 2>/dev/null)" == "waiting" ]] && ok "count failure retains created successor timer" || bad "count failure retains created successor timer"
assert_eq "$(sed -n 's/^watchdog_arm_failed=//p' "$OPS_STATE_DIR/failsafe/20261209-010101-aaaa1111.state")" "true" "count failure marker persisted"
assert_eq "$(sed -n 's/^watchdog_count=//p' "$OPS_STATE_DIR/failsafe/20261209-010101-aaaa1111.state")" "0" "count not consumed on update failure"
# budget exhausted: marker, no timer, nonzero
setup_env wd_budget
make_state "20261209-010101-aaaa1111" "$NONCE1" "PAUSED" "true" "false" "999999"
sed -i 's/^watchdog_count=.*/watchdog_count=1/' "$OPS_STATE_DIR/failsafe/20261209-010101-aaaa1111.state"
echo 0 > "$FAKE_STATE/app_active"
FAILSAFE_MAX_WATCHDOG=1 bash "$SCRIPT_DIR/shangqing-backup-failsafe.sh" "20261209-010101-aaaa1111" "$NONCE1" > "$ENV_DIR/helper.out" 2>&1
[[ "$?" != 0 ]] && ok "watchdog budget exhausted nonzero" || bad "watchdog budget exhausted nonzero"
[[ ! -f "$FAKE_STATE/armed" ]] && ok "budget exhausted creates no timer" || bad "budget exhausted creates no timer"
assert_eq "$(sed -n 's/^watchdog_arm_failed=//p' "$OPS_STATE_DIR/failsafe/20261209-010101-aaaa1111.state")" "true" "budget marker persisted"
# defer arm failure: nonzero, marker, service untouched
setup_env defer_arm_fail
make_state "20261209-010101-aaaa1111" "$NONCE1" "FAILSAFE_TAKEOVER" "true" "true" "999999"
make_state "20261209-020202-bbbb2222" "$NONCE2" "PAUSED" "true" "true" "999998"
echo 0 > "$FAKE_STATE/app_active"; echo 1 > "$FAKE_STATE/super_read_only"
export FAKE_ARM_FAIL=1
bash "$SCRIPT_DIR/shangqing-backup-failsafe.sh" "20261209-010101-aaaa1111" "$NONCE1" > "$ENV_DIR/helper.out" 2>&1
[[ "$?" != 0 ]] && ok "defer arm failure nonzero" || bad "defer arm failure nonzero"
unset FAKE_ARM_FAIL
assert_eq "$(cat "$FAKE_STATE/app_active")" 0 "defer arm failure leaves app stopped"
assert_eq "$(cat "$FAKE_STATE/super_read_only")" 1 "defer arm failure leaves read-only"
assert_eq "$(sed -n 's/^watchdog_arm_failed=//p' "$OPS_STATE_DIR/failsafe/20261209-010101-aaaa1111.state")" "true" "defer arm failure marker"
# alive unknown (live pid, unknown starttime): no terminalise, watchdog armed
setup_env alive_unknown
sleep 30 & unknown_pid=$!
make_state "20261209-010101-aaaa1111" "$NONCE1" "PAUSED" "true" "false" "$unknown_pid"
echo 0 > "$FAKE_STATE/app_active"
bash "$SCRIPT_DIR/shangqing-backup-failsafe.sh" "20261209-010101-aaaa1111" "$NONCE1" > "$ENV_DIR/helper.out" 2>&1
assert_eq "$?" 0 "alive-unknown helper recovers and monitors"
assert_eq "$(cat "$FAKE_STATE/app_active")" 1 "alive-unknown app restored"
assert_eq "$(sed -n 's/^phase=//p' "$OPS_STATE_DIR/failsafe/20261209-010101-aaaa1111.state")" "FAILSAFE_TAKEOVER" "alive-unknown not terminalised"
kill -KILL "$unknown_pid" 2>/dev/null; wait "$unknown_pid" 2>/dev/null
bash "$SCRIPT_DIR/shangqing-backup-failsafe.sh" "20261209-010101-aaaa1111" "$NONCE1" > "$ENV_DIR/helper2.out" 2>&1
assert_eq "$?" 0 "confirmed-dead helper terminalises"
assert_eq "$(sed -n 's/^phase=//p' "$OPS_STATE_DIR/failsafe/20261209-010101-aaaa1111.state")" "FAILED" "confirmed-dead terminal"
# concurrent helpers: exactly one watchdog chain armed
setup_env helper_concurrent
make_state "20261209-010101-aaaa1111" "$NONCE1" "PAUSED" "true" "false" "999999"
echo 0 > "$FAKE_STATE/app_active"
export FAKE_APP_START_SLEEP=3
bash "$SCRIPT_DIR/shangqing-backup-failsafe.sh" "20261209-010101-aaaa1111" "$NONCE1" > "$ENV_DIR/helper1.out" 2>&1 & h1=$!
bash "$SCRIPT_DIR/shangqing-backup-failsafe.sh" "20261209-010101-aaaa1111" "$NONCE1" > "$ENV_DIR/helper2.out" 2>&1 & h2=$!
wait "$h1"; rc1=$?; wait "$h2"; rc2=$?
unset FAKE_APP_START_SLEEP
assert_eq "$(grep -c watchdog "$FAKE_STATE/armed")" 1 "concurrent helpers arm one watchdog"
assert_eq "$(cat "$FAKE_STATE/app_active")" 1 "concurrent helpers app restored"
# guard recheck: other batch appears after initial guard, before RO lift
setup_env guard_recheck
make_state "20261209-010101-aaaa1111" "$NONCE1" "PAUSED" "true" "true" "999999"
echo 0 > "$FAKE_STATE/app_active"; echo 1 > "$FAKE_STATE/super_read_only"
cat > "$ENV_DIR/common-guard-inject.py" <<PYEOF
#!/usr/bin/env python3
import os, subprocess, sys
args = sys.argv[1:]
if args and args[0] == "state-guard-recovery":
    counter = os.environ["GUARD_COUNTER"]
    n = int(open(counter).read()) if os.path.exists(counter) else 0
    open(counter, "w").write(str(n + 1))
    if n == 1:
        # A newer batch enters PAUSED between initial guard and action.
        state_dir = os.environ["OPS_STATE_DIR"] + "/failsafe"
        subprocess.call([sys.executable, os.environ["REAL_COMMON"], "state-create",
            "--state", state_dir + "/20261209-020202-bbbb2222.state",
            "--lock", state_dir + "/state.lock",
            "--set", "batch_id=20261209-020202-bbbb2222",
            "--set", "nonce=" + "b" * 32, "--set", "phase=PAUSED"])
os.execv(sys.executable, [sys.executable, os.environ["REAL_COMMON"]] + args)
PYEOF
SHANGQING_BACKUP_COMMON="$ENV_DIR/common-guard-inject.py" REAL_COMMON="$SCRIPT_DIR/shangqing-backup-common.py" \
GUARD_COUNTER="$ENV_DIR/guard-count" \
  bash "$SCRIPT_DIR/shangqing-backup-failsafe.sh" "20261209-010101-aaaa1111" "$NONCE1" > "$ENV_DIR/helper.out" 2>&1
assert_eq "$?" 0 "guard recheck defers with watchdog"
assert_eq "$(cat "$FAKE_STATE/super_read_only")" 1 "guard recheck does not lift read-only"
assert_eq "$(cat "$FAKE_STATE/app_active")" 0 "guard recheck does not start app"

# T-P1-4a: guard fails on corrupt other-batch state; successor already armed,
# service untouched; after removing corrupt state the successor recovers.
setup_env guard_corrupt
make_state "20261209-010101-aaaa1111" "$NONCE1" "PAUSED" "true" "true" "999999"
printf 'garbage without equals\n' > "$OPS_STATE_DIR/failsafe/20261209-020202-bbbb2222.state"
echo 0 > "$FAKE_STATE/app_active"; echo 1 > "$FAKE_STATE/super_read_only"
bash "$SCRIPT_DIR/shangqing-backup-failsafe.sh" "20261209-010101-aaaa1111" "$NONCE1" > "$ENV_DIR/helper.out" 2>&1
[[ "$?" != 0 ]] && ok "guard corrupt nonzero" || bad "guard corrupt nonzero"
assert_contains "$FAKE_STATE/armed" "watchdog" "guard corrupt successor armed before guard"
assert_eq "$(cat "$FAKE_STATE/app_active")" 0 "guard corrupt app untouched"
rm -f "$OPS_STATE_DIR/failsafe/20261209-020202-bbbb2222.state"
bash "$SCRIPT_DIR/shangqing-backup-failsafe.sh" "20261209-010101-aaaa1111" "$NONCE1" > "$ENV_DIR/helper2.out" 2>&1
assert_eq "$?" 0 "successor recovers after corrupt state removed"
assert_eq "$(cat "$FAKE_STATE/app_active")" 1 "guard corrupt eventual recovery"
# T-P1-4b: kill window simulated - repeating timer created, count not yet
# consumed; next helper recognises existing successor and recovers.
setup_env kill_window
make_state "20261209-010101-aaaa1111" "$NONCE1" "PAUSED" "true" "false" "999999"
echo waiting > "$FAKE_STATE/timer_shangqing-backup-failsafe-20261209-010101-aaaa1111-watchdog1.timer"
echo 0 > "$FAKE_STATE/app_active"
bash "$SCRIPT_DIR/shangqing-backup-failsafe.sh" "20261209-010101-aaaa1111" "$NONCE1" > "$ENV_DIR/helper.out" 2>&1
assert_eq "$?" 0 "kill-window successor recognised"
assert_eq "$(cat "$FAKE_STATE/app_active")" 1 "kill-window recovery completes"
# T-P1-4c: recovery lock held by another helper; second exits, successor exists
setup_env lock_contention
make_state "20261209-010101-aaaa1111" "$NONCE1" "FAILSAFE_TAKEOVER" "true" "false" "999999"
echo 0 > "$FAKE_STATE/app_active"
( flock -x "$OPS_STATE_DIR/failsafe/20261209-010101-aaaa1111.recovery.lock" sleep 3 ) & lock_pid=$!
sleep 1
bash "$SCRIPT_DIR/shangqing-backup-failsafe.sh" "20261209-010101-aaaa1111" "$NONCE1" > "$ENV_DIR/helper.out" 2>&1
assert_eq "$?" 0 "lock contention second helper exits clean"
assert_contains "$FAKE_STATE/armed" "watchdog" "lock contention successor armed"
wait "$lock_pid" 2>/dev/null
bash "$SCRIPT_DIR/shangqing-backup-failsafe.sh" "20261209-010101-aaaa1111" "$NONCE1" > "$ENV_DIR/helper2.out" 2>&1
assert_eq "$(cat "$FAKE_STATE/app_active")" 1 "lock contention eventual recovery"


# ---------- fifth-round: F-P1-1/2/3 ----------
B1="20261209-010101-aaaa1111"
# F-P1-1a: state missing, bounded preclaim budget stops own timer + marker
setup_env preclaim_missing
mkdir -p "$OPS_STATE_DIR/failsafe"
echo waiting > "$FAKE_STATE/timer_shangqing-backup-failsafe-$B1.timer"
for i in 1 2 3 4; do
  FAILSAFE_OWN_TIMER="shangqing-backup-failsafe-$B1.timer" FAILSAFE_PRECLAIM_MAX=5 \
    bash "$SCRIPT_DIR/shangqing-backup-failsafe.sh" "$B1" "$NONCE1" >/dev/null 2>&1
  [[ "$?" != 0 ]] || bad "preclaim missing nonzero run $i"
done
assert_eq "$(cat "$FAKE_STATE/timer_shangqing-backup-failsafe-$B1.timer")" waiting "preclaim timer alive before bound"
FAILSAFE_OWN_TIMER="shangqing-backup-failsafe-$B1.timer" FAILSAFE_PRECLAIM_MAX=5 \
  bash "$SCRIPT_DIR/shangqing-backup-failsafe.sh" "$B1" "$NONCE1" >/dev/null 2>&1
assert_eq "$(cat "$FAKE_STATE/timer_shangqing-backup-failsafe-$B1.timer")" inactive "preclaim bound stops own timer"
[[ -f "$OPS_STATE_DIR/failsafe/$B1.manual-review" ]] && ok "preclaim manual marker" || bad "preclaim manual marker"
assert_contains "$OPS_STATE_DIR/backup-failsafe-status" "status=manual_review" "preclaim summary manual_review"
alert_lines="$(wc -l < "$OPS_STATE_DIR/backup-failsafe-alert.log")"
[[ "$alert_lines" -le 3 ]] && ok "preclaim alert bounded ($alert_lines)" || bad "preclaim alert bounded ($alert_lines)"
# F-P1-1b: nonce mismatch burns only wrong chain, correct chain untouched
setup_env preclaim_nonce
make_state "$B1" "$NONCE1" "PAUSED" "true" "true" "999999"
echo 0 > "$FAKE_STATE/app_active"; echo 1 > "$FAKE_STATE/super_read_only"
echo waiting > "$FAKE_STATE/timer_shangqing-backup-failsafe-$B1.timer"
echo waiting > "$FAKE_STATE/timer_shangqing-backup-failsafe-$B1-watchdog9.timer"
for i in 1 2 3 4 5; do
  FAILSAFE_OWN_TIMER="shangqing-backup-failsafe-$B1-watchdog9.timer" FAILSAFE_PRECLAIM_MAX=5 \
    bash "$SCRIPT_DIR/shangqing-backup-failsafe.sh" "$B1" "$NONCE2" >/dev/null 2>&1
done
assert_eq "$(cat "$FAKE_STATE/timer_shangqing-backup-failsafe-$B1-watchdog9.timer")" inactive "wrong-nonce chain stopped"
assert_eq "$(cat "$FAKE_STATE/timer_shangqing-backup-failsafe-$B1.timer")" waiting "correct chain not stopped by wrong nonce"
bash "$SCRIPT_DIR/shangqing-backup-failsafe.sh" "$B1" "$NONCE1" > "$ENV_DIR/helper.out" 2>&1
assert_eq "$?" 0 "correct helper recovers after wrong-nonce bound"
assert_eq "$(cat "$FAKE_STATE/app_active")" 1 "app recovered after wrong-nonce bound"
# F-P1-1c: python missing still counts (pure bash) and stops own timer
setup_env preclaim_python
mkdir -p "$OPS_STATE_DIR/failsafe"
echo waiting > "$FAKE_STATE/timer_shangqing-backup-failsafe-$B1.timer"
for i in 1 2 3; do
  PYTHON_BIN=/nonexistent-python FAILSAFE_OWN_TIMER="shangqing-backup-failsafe-$B1.timer" FAILSAFE_PRECLAIM_MAX=3 \
    bash "$SCRIPT_DIR/shangqing-backup-failsafe.sh" "$B1" "$NONCE1" >/dev/null 2>&1
done
assert_eq "$(cat "$FAKE_STATE/timer_shangqing-backup-failsafe-$B1.timer")" inactive "python-missing bound stops own timer"
# F-P1-1d: exec wrapper (script deleted after arm) bounded + marker
setup_env preclaim_exec
mkdir -p "$OPS_STATE_DIR/failsafe"
echo waiting > "$FAKE_STATE/timer_shangqing-backup-failsafe-$B1.timer"
python3 - "$SCRIPT_DIR/shangqing-backup-failsafe.sh" > "$ENV_DIR/wrapper.sh" <<'PYEOF'
import re, sys
src = open(sys.argv[1]).read()
m = re.search(r"EXEC_WRAPPER='(.*?)'\nactive_successor_timer", src, re.S)
sys.stdout.write(m.group(1))
PYEOF
for i in 1 2 3; do
  FAILSAFE_STATE_DIR="$OPS_STATE_DIR/failsafe" FAILSAFE_OWN_TIMER="shangqing-backup-failsafe-$B1.timer" \
  FAILSAFE_PRECLAIM_MAX=3 /bin/bash -c "$(cat "$ENV_DIR/wrapper.sh")" sh /nonexistent-helper.sh "$B1" "$NONCE1" >/dev/null 2>&1
  assert_eq "$?" 127 "exec wrapper rc127 run $i"
done
assert_eq "$(cat "$FAKE_STATE/timer_shangqing-backup-failsafe-$B1.timer")" inactive "exec-fail bound stops own timer"
[[ -f "$OPS_STATE_DIR/failsafe/$B1.manual-review" ]] && ok "exec-fail manual marker" || bad "exec-fail manual marker"
# F-P1-1e: alert log rotation
setup_env alert_rotate
mkdir -p "$OPS_STATE_DIR/failsafe"
python3 -c "open('$OPS_STATE_DIR/backup-failsafe-alert.log','w').write('x'*1100000)"
FAILSAFE_OWN_TIMER="shangqing-backup-failsafe-$B1.timer" \
  bash "$SCRIPT_DIR/shangqing-backup-failsafe.sh" "$B1" "$NONCE1" >/dev/null 2>&1
[[ -f "$OPS_STATE_DIR/backup-failsafe-alert.log.1" ]] && ok "alert log rotated" || bad "alert log rotated"
alert_size="$(stat -c %s "$OPS_STATE_DIR/backup-failsafe-alert.log")"
[[ "$alert_size" -lt 4096 ]] && ok "alert log bounded after rotation" || bad "alert log bounded after rotation ($alert_size)"
# F-P1-2a: terminal transition failure fail-closed, successors retained
setup_env terminal_fail
make_state "$B1" "$NONCE1" "PAUSED" "true" "true" "999999"
echo 0 > "$FAKE_STATE/app_active"; echo 1 > "$FAKE_STATE/super_read_only"
cat > "$ENV_DIR/common-wrap.py" <<PYEOF
#!/usr/bin/env python3
import os, sys
args = sys.argv[1:]
if os.environ.get("FAKE_FAIL_TERMINAL") and "state-transition" in args and "FAILED" in args:
    sys.exit(1)
os.execv(sys.executable, [sys.executable, "$SCRIPT_DIR/shangqing-backup-common.py"] + args)
PYEOF
FAKE_FAIL_TERMINAL=1 SHANGQING_BACKUP_COMMON="$ENV_DIR/common-wrap.py" \
  bash "$SCRIPT_DIR/shangqing-backup-failsafe.sh" "$B1" "$NONCE1" > "$ENV_DIR/helper.out" 2>&1
[[ "$?" != 0 ]] && ok "terminal transition failure nonzero" || bad "terminal transition failure nonzero"
assert_eq "$(sed -n 's/^phase=//p' "$OPS_STATE_DIR/failsafe/$B1.state")" "FAILSAFE_TAKEOVER" "terminal failure phase retained"
assert_not_contains "$ENV_DIR/helper.out" "takeover_recovery_complete" "terminal failure no complete claim"
[[ -f "$OPS_STATE_DIR/failsafe/$B1.manual-review" ]] && ok "terminal failure marker" || bad "terminal failure marker"
timer_still=0
for t in "$FAKE_STATE"/timer_shangqing-backup-failsafe-$B1*.timer; do
  [[ "$(cat "$t" 2>/dev/null)" == "waiting" ]] && timer_still=1
done
assert_eq "$timer_still" 1 "terminal failure successors retained"
bash "$SCRIPT_DIR/shangqing-backup-failsafe.sh" "$B1" "$NONCE1" > "$ENV_DIR/helper2.out" 2>&1
assert_eq "$?" 0 "terminal retry succeeds after fault clears"
assert_eq "$(sed -n 's/^phase=//p' "$OPS_STATE_DIR/failsafe/$B1.state")" "FAILED" "terminal retry phase FAILED"
# F-P1-2b: stop successors unverified -> nonzero + marker (already terminal)
setup_env stop_unverified
make_state "$B1" "$NONCE1" "FAILED" "true" "true" "999999"
echo waiting > "$FAKE_STATE/timer_shangqing-backup-failsafe-$B1.timer"
FAKE_TIMER_STOP_NOOP=1 bash "$SCRIPT_DIR/shangqing-backup-failsafe.sh" "$B1" "$NONCE1" > "$ENV_DIR/helper.out" 2>&1
[[ "$?" != 0 ]] && ok "stop unverified nonzero" || bad "stop unverified nonzero"
[[ -f "$OPS_STATE_DIR/failsafe/$B1.manual-review" ]] && ok "stop unverified marker" || bad "stop unverified marker"
# F-P1-3a: recovery lock open failure fail-closed, service untouched
setup_env lock_open_fail
make_state "$B1" "$NONCE1" "PAUSED" "true" "true" "999999"
echo 0 > "$FAKE_STATE/app_active"; echo 1 > "$FAKE_STATE/super_read_only"
mkdir -p "$OPS_STATE_DIR/failsafe/$B1.recovery.lock"
bash "$SCRIPT_DIR/shangqing-backup-failsafe.sh" "$B1" "$NONCE1" > "$ENV_DIR/helper.out" 2>&1
[[ "$?" != 0 ]] && ok "recovery lock open failure nonzero" || bad "recovery lock open failure nonzero"
assert_eq "$(cat "$FAKE_STATE/app_active")" 0 "lock open failure service untouched"
assert_eq "$(cat "$FAKE_STATE/super_read_only")" 1 "lock open failure read-only untouched"
# F-P1-3b: children do not inherit lock fds; killed helper's child cannot hold lock
setup_env fd_inherit
make_state "$B1" "$NONCE1" "PAUSED" "true" "true" "999999"
echo 0 > "$FAKE_STATE/app_active"; echo 1 > "$FAKE_STATE/super_read_only"
export FAKE_MYSQL_SLEEP=4
bash "$SCRIPT_DIR/shangqing-backup-failsafe.sh" "$B1" "$NONCE1" > "$ENV_DIR/helper.out" 2>&1 & helper_pid=$!
sleep 1
kill -KILL "$helper_pid" 2>/dev/null; wait "$helper_pid" 2>/dev/null
unset FAKE_MYSQL_SLEEP
assert_not_contains "$FAKE_STATE/mysql_fds" "recovery.lock" "mysql child has no recovery lock fd"
assert_not_contains "$FAKE_STATE/mysql_fds" "successor.lock" "mysql child has no successor lock fd"
bash "$SCRIPT_DIR/shangqing-backup-failsafe.sh" "$B1" "$NONCE1" > "$ENV_DIR/helper2.out" 2>&1
assert_eq "$?" 0 "successor recovers while killed helper child alive"
assert_eq "$(cat "$FAKE_STATE/app_active")" 1 "app recovered despite orphan child"
sleep 4
# F-P1-3c: arm argv carries runtime bound + own-timer identity
setup_env arm_argv
rc="$(run_backup)"; assert_eq "$rc" 0 "arm argv backup exit"
assert_contains "$FAKE_STATE/armed.argv" "RuntimeMaxSec=" "arm RuntimeMaxSec present"
assert_contains "$FAKE_STATE/armed.argv" "KillMode=control-group" "arm KillMode present"
assert_contains "$FAKE_STATE/armed.argv" "FAILSAFE_OWN_TIMER=" "arm own timer env present"
assert_contains "$FAKE_STATE/armed.argv" "exec_failed" "arm exec wrapper present"
# budget exhausted: manual marker + summary (manual terminalisation entry)
setup_env budget_manual
make_state "$B1" "$NONCE1" "FAILSAFE_TAKEOVER" "true" "false" "999999"
echo 0 > "$FAKE_STATE/app_active"
FAILSAFE_MAX_WATCHDOG=0 bash "$SCRIPT_DIR/shangqing-backup-failsafe.sh" "$B1" "$NONCE1" > "$ENV_DIR/helper.out" 2>&1
[[ "$?" != 0 ]] && ok "budget exhausted nonzero" || bad "budget exhausted nonzero"
[[ -f "$OPS_STATE_DIR/failsafe/$B1.manual-review" ]] && ok "budget exhausted manual marker" || bad "budget exhausted manual marker"
assert_contains "$OPS_STATE_DIR/backup-failsafe-status" "status=manual_review" "budget exhausted summary manual_review"


# ---------- sixth-round: G-P1-1/G-P1-2 ----------
# G-P1-1a: flock missing -> chain stopped at first failure, marker+summary
setup_env g_flock_missing
mkdir -p "$OPS_STATE_DIR/failsafe" "$ENV_DIR/noflock"
echo waiting > "$FAKE_STATE/timer_shangqing-backup-failsafe-$B1.timer"
for c in bash date install sha256sum cut grep sed stat mv chmod rm dirname head; do
  ln -sf "$(command -v "$c")" "$ENV_DIR/noflock/$c"
done
ln -sf "$(command -v python3)" "$ENV_DIR/noflock/python3"
ln -sf "$FAKEBIN/systemctl" "$ENV_DIR/noflock/systemctl"
PATH="$ENV_DIR/noflock" FAILSAFE_OWN_TIMER="shangqing-backup-failsafe-$B1.timer" FAILSAFE_PRECLAIM_MAX=5 \
  bash "$SCRIPT_DIR/shangqing-backup-failsafe.sh" "$B1" "$NONCE1" > "$ENV_DIR/helper.out" 2>&1
assert_eq "$?" 2 "flock missing rc2"
assert_eq "$(cat "$FAKE_STATE/timer_shangqing-backup-failsafe-$B1.timer")" inactive "flock missing stops own timer first run"
[[ -f "$OPS_STATE_DIR/failsafe/$B1.manual-review" ]] && ok "flock missing marker" || bad "flock missing marker"
assert_contains "$OPS_STATE_DIR/backup-failsafe-status" "status=manual_review" "flock missing summary manual_review"
# G-P1-1b: preclaim lock held past wait -> stop own chain (bounded)
setup_env g_lock_held
mkdir -p "$OPS_STATE_DIR/failsafe"
echo waiting > "$FAKE_STATE/timer_shangqing-backup-failsafe-$B1.timer"
( flock -x "$OPS_STATE_DIR/failsafe/$B1.preclaim.lock" sleep 3 ) & lock_pid=$!
sleep 0.5
FAILSAFE_OWN_TIMER="shangqing-backup-failsafe-$B1.timer" FAILSAFE_PRECLAIM_MAX=5 FAILSAFE_PRECLAIM_LOCK_WAIT_SECONDS=1 \
  bash "$SCRIPT_DIR/shangqing-backup-failsafe.sh" "$B1" "$NONCE1" > "$ENV_DIR/helper.out" 2>&1
assert_eq "$?" 1 "preclaim lock timeout rc1"
assert_eq "$(cat "$FAKE_STATE/timer_shangqing-backup-failsafe-$B1.timer")" inactive "preclaim lock timeout stops own timer"
assert_contains "$ENV_DIR/helper.out" "preclaim_counter_lock_unavailable" "preclaim lock timeout logged"
wait "$lock_pid" 2>/dev/null
# G-P1-1c: preclaim lock open failure (path is directory) -> stop own chain
setup_env g_lock_open
mkdir -p "$OPS_STATE_DIR/failsafe/$B1.preclaim.lock"
echo waiting > "$FAKE_STATE/timer_shangqing-backup-failsafe-$B1.timer"
FAILSAFE_OWN_TIMER="shangqing-backup-failsafe-$B1.timer" \
  bash "$SCRIPT_DIR/shangqing-backup-failsafe.sh" "$B1" "$NONCE1" > "$ENV_DIR/helper.out" 2>&1
[[ "$?" != 0 ]] && ok "preclaim lock open failure nonzero" || bad "preclaim lock open failure nonzero"
assert_eq "$(cat "$FAKE_STATE/timer_shangqing-backup-failsafe-$B1.timer")" inactive "preclaim lock open failure stops own timer"
# G-P1-1d: illegal PRECLAIM_MAX in helper counts with clamped default, bounded
setup_env g_param_illegal
mkdir -p "$OPS_STATE_DIR/failsafe"
echo waiting > "$FAKE_STATE/timer_shangqing-backup-failsafe-$B1.timer"
for i in 1 2 3 4 5; do
  FAILSAFE_OWN_TIMER="shangqing-backup-failsafe-$B1.timer" FAILSAFE_PRECLAIM_MAX=abc \
    bash "$SCRIPT_DIR/shangqing-backup-failsafe.sh" "$B1" "$NONCE1" >/dev/null 2>&1
done
assert_eq "$(cat "$FAKE_STATE/timer_shangqing-backup-failsafe-$B1.timer")" inactive "illegal preclaim max bounded stops timer"
# G-P1-1e: wrapper syntax-damaged script + illegal max + summary; concurrent wrapper
setup_env g_wrapper_syntax
mkdir -p "$OPS_STATE_DIR/failsafe"
echo waiting > "$FAKE_STATE/timer_shangqing-backup-failsafe-$B1.timer"
printf 'if [ ; then\n' > "$ENV_DIR/broken-helper.sh"
python3 - "$SCRIPT_DIR/shangqing-backup-failsafe.sh" > "$ENV_DIR/wrapper.sh" <<'PYEOF'
import re, sys
src = open(sys.argv[1]).read()
m = re.search(r"EXEC_WRAPPER='(.*?)'\nactive_successor_timer", src, re.S)
sys.stdout.write(m.group(1))
PYEOF
for i in 1 2 3 4 5; do
  FAILSAFE_STATE_DIR="$OPS_STATE_DIR/failsafe" FAILSAFE_OWN_TIMER="shangqing-backup-failsafe-$B1.timer" \
  FAILSAFE_PRECLAIM_MAX=abc /bin/bash -c "$(cat "$ENV_DIR/wrapper.sh")" sh "$ENV_DIR/broken-helper.sh" "$B1" "$NONCE1" >/dev/null 2>&1
  assert_eq "$?" 127 "wrapper syntax-damaged rc127 run $i"
done
assert_eq "$(cat "$FAKE_STATE/timer_shangqing-backup-failsafe-$B1.timer")" inactive "wrapper syntax/illegal-max bounded stops timer"
assert_contains "$OPS_STATE_DIR/backup-failsafe-status" "status=manual_review" "wrapper summary manual_review"
[[ -f "$OPS_STATE_DIR/failsafe/$B1.manual-review" ]] && ok "wrapper marker" || bad "wrapper marker"
# G-P1-1f: concurrent preclaim failures: atomic count, timer stopped, all nonzero
setup_env g_preclaim_concurrent
mkdir -p "$OPS_STATE_DIR/failsafe"
echo waiting > "$FAKE_STATE/timer_shangqing-backup-failsafe-$B1.timer"
pids=""
for i in $(seq 1 10); do
  FAILSAFE_OWN_TIMER="shangqing-backup-failsafe-$B1.timer" FAILSAFE_PRECLAIM_MAX=5 \
    bash "$SCRIPT_DIR/shangqing-backup-failsafe.sh" "$B1" "$NONCE1" > "$ENV_DIR/helper.$i.out" 2>&1 &
  pids="$pids $!"
done
conc_rc=0; for pid in $pids; do wait "$pid" || conc_rc=1; done
assert_eq "$conc_rc" 1 "concurrent preclaim all nonzero"
assert_eq "$(cat "$FAKE_STATE/timer_shangqing-backup-failsafe-$B1.timer")" inactive "concurrent preclaim stops timer"
conc_count="$(sed -n 's/^count=//p' "$OPS_STATE_DIR"/failsafe/$B1.preclaim-*.count | head -n 1)"
[[ "$conc_count" =~ ^[0-9]+$ && "$conc_count" -ge 5 ]] && ok "concurrent preclaim count atomic ($conc_count)" || bad "concurrent preclaim count atomic ($conc_count)"
# G-P1-2a: claim ok, increment+update+terminal writes all fail -> successor retained
setup_env g_combo_state_write
make_state "$B1" "$NONCE1" "PAUSED" "true" "true" "999999"
echo 0 > "$FAKE_STATE/app_active"; echo 1 > "$FAKE_STATE/super_read_only"
echo waiting > "$FAKE_STATE/timer_shangqing-backup-failsafe-$B1.timer"
cat > "$ENV_DIR/common-wrap.py" <<PYEOF
#!/usr/bin/env python3
import os, sys
args = sys.argv[1:]
if os.environ.get("FAKE_FAIL_STATE_WRITES"):
    if "state-increment" in args or "state-update" in args:
        sys.exit(1)
    if "state-transition" in args and "FAILED" in args:
        sys.exit(1)
os.execv(sys.executable, [sys.executable, "$SCRIPT_DIR/shangqing-backup-common.py"] + args)
PYEOF
FAKE_FAIL_STATE_WRITES=1 SHANGQING_BACKUP_COMMON="$ENV_DIR/common-wrap.py" FAILSAFE_PRECLAIM_MAX=5 \
  bash "$SCRIPT_DIR/shangqing-backup-failsafe.sh" "$B1" "$NONCE1" > "$ENV_DIR/helper.out" 2>&1
assert_eq "$?" 1 "combo state-write failure rc1"
assert_eq "$(sed -n 's/^phase=//p' "$OPS_STATE_DIR/failsafe/$B1.state")" "FAILSAFE_TAKEOVER" "combo phase nonterminal retained"
assert_eq "$(cat "$FAKE_STATE/timer_shangqing-backup-failsafe-$B1.timer")" waiting "combo successor timer retained"
assert_eq "$(cat "$FAKE_STATE/app_active")" 1 "combo app recovered"
assert_contains "$ENV_DIR/helper.out" "successors_stopped=0" "combo log successors not stopped"
assert_not_contains "$ENV_DIR/helper.out" "takeover_recovery_complete" "combo no complete claim"
[[ -f "$OPS_STATE_DIR/failsafe/$B1.manual-review" ]] && ok "combo marker" || bad "combo marker"
assert_contains "$OPS_STATE_DIR/backup-failsafe-status" "status=manual_review" "combo summary manual_review"
bash "$SCRIPT_DIR/shangqing-backup-failsafe.sh" "$B1" "$NONCE1" > "$ENV_DIR/helper2.out" 2>&1
assert_eq "$?" 0 "combo retry succeeds after fault clears"
assert_eq "$(sed -n 's/^phase=//p' "$OPS_STATE_DIR/failsafe/$B1.state")" "FAILED" "combo retry terminal FAILED"
assert_eq "$(cat "$FAKE_STATE/timer_shangqing-backup-failsafe-$B1.timer")" inactive "combo retry timers stopped"
# G-P1-2b: repeated count failure bounded by local counter, log matches timer
setup_env g_count_bound
make_state "$B1" "$NONCE1" "PAUSED" "true" "true" "999999"
echo 0 > "$FAKE_STATE/app_active"; echo 1 > "$FAKE_STATE/super_read_only"
echo waiting > "$FAKE_STATE/timer_shangqing-backup-failsafe-$B1.timer"
cp "$ENV_DIR/../g_combo_state_write/common-wrap.py" "$ENV_DIR/common-wrap.py" 2>/dev/null || cat > "$ENV_DIR/common-wrap.py" <<PYEOF
#!/usr/bin/env python3
import os, sys
args = sys.argv[1:]
if os.environ.get("FAKE_FAIL_STATE_WRITES"):
    if "state-increment" in args or "state-update" in args:
        sys.exit(1)
    if "state-transition" in args and "FAILED" in args:
        sys.exit(1)
os.execv(sys.executable, [sys.executable, "$SCRIPT_DIR/shangqing-backup-common.py"] + args)
PYEOF
for i in 1 2; do
  FAKE_FAIL_STATE_WRITES=1 SHANGQING_BACKUP_COMMON="$ENV_DIR/common-wrap.py" FAILSAFE_PRECLAIM_MAX=3 \
    bash "$SCRIPT_DIR/shangqing-backup-failsafe.sh" "$B1" "$NONCE1" > "$ENV_DIR/helper.$i.out" 2>&1
  assert_eq "$?" 1 "count-fail bound run $i rc1"
  assert_eq "$(cat "$FAKE_STATE/timer_shangqing-backup-failsafe-$B1.timer")" waiting "count-fail bound run $i successor retained"
done
FAKE_FAIL_STATE_WRITES=1 SHANGQING_BACKUP_COMMON="$ENV_DIR/common-wrap.py" FAILSAFE_PRECLAIM_MAX=3 \
  bash "$SCRIPT_DIR/shangqing-backup-failsafe.sh" "$B1" "$NONCE1" > "$ENV_DIR/helper.3.out" 2>&1
assert_eq "$?" 1 "count-fail bound exhausted rc1"
assert_eq "$(cat "$FAKE_STATE/timer_shangqing-backup-failsafe-$B1.timer")" inactive "count-fail bound exhausted stops timer"
assert_contains "$ENV_DIR/helper.3.out" "successors_stopped=1" "count-fail exhausted log matches stopped timer"
assert_not_contains "$ENV_DIR/helper.3.out" "successor_retained" "count-fail exhausted no retained claim"
assert_eq "$(sed -n 's/^phase=//p' "$OPS_STATE_DIR/failsafe/$B1.state")" "FAILSAFE_TAKEOVER" "count-fail exhausted phase manual"
[[ -f "$OPS_STATE_DIR/failsafe/$B1.manual-review" ]] && ok "count-fail exhausted marker" || bad "count-fail exhausted marker"
# G-P1-2c: marker path corrupted + state writes fail -> summary still manual, rc1
setup_env g_marker_corrupt
make_state "$B1" "$NONCE1" "PAUSED" "true" "true" "999999"
echo 0 > "$FAKE_STATE/app_active"; echo 1 > "$FAKE_STATE/super_read_only"
echo waiting > "$FAKE_STATE/timer_shangqing-backup-failsafe-$B1.timer"
mkdir -p "$OPS_STATE_DIR/failsafe/$B1.manual-review"
cat > "$ENV_DIR/common-wrap.py" <<PYEOF
#!/usr/bin/env python3
import os, sys
args = sys.argv[1:]
if os.environ.get("FAKE_FAIL_STATE_WRITES"):
    if "state-increment" in args or "state-update" in args:
        sys.exit(1)
    if "state-transition" in args and "FAILED" in args:
        sys.exit(1)
os.execv(sys.executable, [sys.executable, "$SCRIPT_DIR/shangqing-backup-common.py"] + args)
PYEOF
FAKE_FAIL_STATE_WRITES=1 SHANGQING_BACKUP_COMMON="$ENV_DIR/common-wrap.py" FAILSAFE_PRECLAIM_MAX=5 \
  bash "$SCRIPT_DIR/shangqing-backup-failsafe.sh" "$B1" "$NONCE1" > "$ENV_DIR/helper.out" 2>&1
assert_eq "$?" 1 "marker-corrupt combo rc1"
assert_eq "$(cat "$FAKE_STATE/timer_shangqing-backup-failsafe-$B1.timer")" waiting "marker-corrupt successor retained"
assert_contains "$OPS_STATE_DIR/backup-failsafe-status" "status=manual_review" "marker-corrupt summary manual_review"
assert_contains "$ENV_DIR/helper.out" "manual_marker_write_failed" "marker-corrupt failure logged"


# ---------- final round: H-P1-1 numeric / H-P1-2 ownership ----------
# H-P1-1a: FAILSAFE_PRECLAIM_MAX=08 decimal-normalised, bounded at 8
setup_env h_preclaim_08
mkdir -p "$OPS_STATE_DIR/failsafe"
echo waiting > "$FAKE_STATE/timer_shangqing-backup-failsafe-$B1.timer"
for i in $(seq 1 7); do
  FAILSAFE_OWN_TIMER="shangqing-backup-failsafe-$B1.timer" FAILSAFE_PRECLAIM_MAX=08 \
    bash "$SCRIPT_DIR/shangqing-backup-failsafe.sh" "$B1" "$NONCE1" >/dev/null 2>&1
done
assert_eq "$(cat "$FAKE_STATE/timer_shangqing-backup-failsafe-$B1.timer")" waiting "preclaim max 08 timer alive at 7"
FAILSAFE_OWN_TIMER="shangqing-backup-failsafe-$B1.timer" FAILSAFE_PRECLAIM_MAX=08 \
  bash "$SCRIPT_DIR/shangqing-backup-failsafe.sh" "$B1" "$NONCE1" > "$ENV_DIR/helper.out" 2>&1
assert_eq "$(cat "$FAKE_STATE/timer_shangqing-backup-failsafe-$B1.timer")" inactive "preclaim max 08 stops at 8"
assert_not_contains "$ENV_DIR/helper.out" "value too great" "preclaim max 08 no octal error"
# H-P1-1b: 010 consistent helper/wrapper (decimal 10, clamped same)
setup_env h_preclaim_010
mkdir -p "$OPS_STATE_DIR/failsafe"
echo waiting > "$FAKE_STATE/timer_shangqing-backup-failsafe-$B1.timer"
python3 - "$SCRIPT_DIR/shangqing-backup-failsafe.sh" > "$ENV_DIR/wrapper.sh" <<'PYEOF'
import re, sys
src = open(sys.argv[1]).read()
m = re.search(r"EXEC_WRAPPER='(.*?)'\nactive_successor_timer", src, re.S)
sys.stdout.write(m.group(1))
PYEOF
for i in $(seq 1 9); do
  FAILSAFE_STATE_DIR="$OPS_STATE_DIR/failsafe" FAILSAFE_OWN_TIMER="shangqing-backup-failsafe-$B1.timer" \
  FAILSAFE_PRECLAIM_MAX=010 /bin/bash -c "$(cat "$ENV_DIR/wrapper.sh")" sh /nonexistent-helper.sh "$B1" "$NONCE1" >/dev/null 2>&1
done
assert_eq "$(cat "$FAKE_STATE/timer_shangqing-backup-failsafe-$B1.timer")" waiting "wrapper max 010 timer alive at 9"
FAILSAFE_STATE_DIR="$OPS_STATE_DIR/failsafe" FAILSAFE_OWN_TIMER="shangqing-backup-failsafe-$B1.timer" \
FAILSAFE_PRECLAIM_MAX=010 /bin/bash -c "$(cat "$ENV_DIR/wrapper.sh")" sh /nonexistent-helper.sh "$B1" "$NONCE1" >/dev/null 2>&1
assert_eq "$(cat "$FAKE_STATE/timer_shangqing-backup-failsafe-$B1.timer")" inactive "wrapper max 010 stops at 10"
# H-P1-1c: count=08 preset increments decimally, no fail-open claim
setup_env h_count_08
mkdir -p "$OPS_STATE_DIR/failsafe"
echo waiting > "$FAKE_STATE/timer_shangqing-backup-failsafe-$B1.timer"
hash="$(printf %s "$NONCE1" | sha256sum | cut -c1-12)"
printf 'count=08\nreason=preset\n' > "$OPS_STATE_DIR/failsafe/$B1.preclaim-initial-$hash.count"
FAILSAFE_OWN_TIMER="shangqing-backup-failsafe-$B1.timer" FAILSAFE_PRECLAIM_MAX=5 \
  bash "$SCRIPT_DIR/shangqing-backup-failsafe.sh" "$B1" "$NONCE1" > "$ENV_DIR/helper.out" 2>&1
assert_eq "$?" 1 "count 08 rc1 no fail-open"
assert_eq "$(cat "$FAKE_STATE/timer_shangqing-backup-failsafe-$B1.timer")" inactive "count 08 exhausted stops timer"
assert_eq "$(sed -n 's/^count=//p' "$OPS_STATE_DIR/failsafe/$B1.preclaim-initial-$hash.count")" 9 "count 08 increments to 9"
assert_not_contains "$ENV_DIR/helper.out" "takeover_claimed" "count 08 no claim"
# H-P1-1d: huge / negative / empty numeric config bounded, no arithmetic error
for badval in 999999999999999999999999 -1 ""; do
  setup_env "h_badnum_$(printf %s "$badval" | sha256sum | cut -c1-6)"
  mkdir -p "$OPS_STATE_DIR/failsafe"
  echo waiting > "$FAKE_STATE/timer_shangqing-backup-failsafe-$B1.timer"
  for i in 1 2 3 4 5; do
    FAILSAFE_OWN_TIMER="shangqing-backup-failsafe-$B1.timer" FAILSAFE_PRECLAIM_MAX="$badval" \
      bash "$SCRIPT_DIR/shangqing-backup-failsafe.sh" "$B1" "$NONCE1" > "$ENV_DIR/helper.out" 2>&1
  done
  assert_eq "$(cat "$FAKE_STATE/timer_shangqing-backup-failsafe-$B1.timer")" inactive "bad preclaim max [$badval] bounded"
  assert_not_contains "$ENV_DIR/helper.out" "integer expression expected" "bad preclaim max [$badval] no arithmetic error"
done
# H-P1-1e: wrapper huge max clamped to 20 and count=08 handled
setup_env h_wrapper_huge
mkdir -p "$OPS_STATE_DIR/failsafe"
echo waiting > "$FAKE_STATE/timer_shangqing-backup-failsafe-$B1.timer"
python3 - "$SCRIPT_DIR/shangqing-backup.sh" > "$ENV_DIR/wrapper.sh" <<'PYEOF'
import re, sys
src = open(sys.argv[1]).read()
m = re.search(r"EXEC_WRAPPER='(.*?)'\n\"\$SYSTEMD_RUN_BIN\"", src, re.S)
sys.stdout.write(m.group(1))
PYEOF
for i in $(seq 1 20); do
  FAILSAFE_STATE_DIR="$OPS_STATE_DIR/failsafe" FAILSAFE_OWN_TIMER="shangqing-backup-failsafe-$B1.timer" \
  FAILSAFE_PRECLAIM_MAX=999999999999999999999999 /bin/bash -c "$(cat "$ENV_DIR/wrapper.sh")" sh /nonexistent-helper.sh "$B1" "$NONCE1" >/dev/null 2>&1
done
assert_eq "$(cat "$FAKE_STATE/timer_shangqing-backup-failsafe-$B1.timer")" inactive "wrapper huge max clamped bounded"
# H-P1-2 H1-H4: holder in recovery, later helpers must not consume/stop.
# State writes fail for holder ensure; H2-H4 arrive while H1 holds lock.
setup_env h_concurrent_owner
make_state "$B1" "$NONCE1" "PAUSED" "true" "true" "999999"
echo 0 > "$FAKE_STATE/app_active"; echo 1 > "$FAKE_STATE/super_read_only"
echo waiting > "$FAKE_STATE/timer_shangqing-backup-failsafe-$B1.timer"
cat > "$ENV_DIR/common-wrap.py" <<PYEOF
#!/usr/bin/env python3
import os, sys
args = sys.argv[1:]
if os.environ.get("FAKE_FAIL_STATE_WRITES"):
    if "state-increment" in args or "state-update" in args:
        sys.exit(1)
    if "state-transition" in args and "FAILED" in args:
        sys.exit(1)
os.execv(sys.executable, [sys.executable, "$SCRIPT_DIR/shangqing-backup-common.py"] + args)
PYEOF
export FAKE_APP_START_SLEEP=4
FAKE_FAIL_STATE_WRITES=1 SHANGQING_BACKUP_COMMON="$ENV_DIR/common-wrap.py" FAILSAFE_PRECLAIM_MAX=3 \
  bash "$SCRIPT_DIR/shangqing-backup-failsafe.sh" "$B1" "$NONCE1" > "$ENV_DIR/h1.out" 2>&1 & h1=$!
sleep 1
for n in 2 3 4; do
  FAKE_FAIL_STATE_WRITES=1 SHANGQING_BACKUP_COMMON="$ENV_DIR/common-wrap.py" FAILSAFE_PRECLAIM_MAX=3 \
    bash "$SCRIPT_DIR/shangqing-backup-failsafe.sh" "$B1" "$NONCE1" > "$ENV_DIR/h$n.out" 2>&1
  assert_eq "$?" 0 "H$n non-owner exits clean"
  assert_contains "$ENV_DIR/h$n.out" "no_budget_consumed" "H$n no budget consumed"
  assert_not_contains "$ENV_DIR/h$n.out" "successor_repeating" "H$n no unverified repeating claim"
  assert_eq "$(cat "$FAKE_STATE/timer_shangqing-backup-failsafe-$B1.timer")" waiting "H$n holder timer retained"
done
wait "$h1"; h1_rc=$?
unset FAKE_APP_START_SLEEP
assert_eq "$h1_rc" 1 "H1 terminal failure rc1"
assert_eq "$(cat "$FAKE_STATE/timer_shangqing-backup-failsafe-$B1.timer")" waiting "H1 nonterminal successor retained after H2-H4"
assert_eq "$(sed -n 's/^phase=//p' "$OPS_STATE_DIR/failsafe/$B1.state")" "FAILSAFE_TAKEOVER" "H1 phase nonterminal with successor"
[[ -f "$OPS_STATE_DIR/failsafe/$B1.manual-review" ]] && ok "H1 marker present" || bad "H1 marker present"
assert_contains "$OPS_STATE_DIR/backup-failsafe-status" "status=manual_review" "H1 summary manual_review"
fail_count_val="$(sed -n 's/^count=//p' "$OPS_STATE_DIR/failsafe/$B1.watchdog-count-fail.count" 2>/dev/null)"
assert_eq "$fail_count_val" 1 "only holder consumed local failure budget"
bash "$SCRIPT_DIR/shangqing-backup-failsafe.sh" "$B1" "$NONCE1" > "$ENV_DIR/h5.out" 2>&1
assert_eq "$?" 0 "owner retry terminalises after fault clears"
assert_eq "$(sed -n 's/^phase=//p' "$OPS_STATE_DIR/failsafe/$B1.state")" "FAILED" "owner retry phase FAILED"
# H-P1-2b: successor lock failure bounded (owner), marker+summary, timer stops at bound
setup_env h_successor_lock_bound
make_state "$B1" "$NONCE1" "PAUSED" "true" "false" "999999"
echo 0 > "$FAKE_STATE/app_active"
echo waiting > "$FAKE_STATE/timer_shangqing-backup-failsafe-$B1.timer"
mkdir -p "$OPS_STATE_DIR/failsafe/$B1.successor.lock"
for i in 1 2; do
  FAILSAFE_PRECLAIM_MAX=3 bash "$SCRIPT_DIR/shangqing-backup-failsafe.sh" "$B1" "$NONCE1" > "$ENV_DIR/helper.$i.out" 2>&1
  assert_eq "$?" 1 "successor lock fail run $i rc1"
  assert_eq "$(cat "$FAKE_STATE/timer_shangqing-backup-failsafe-$B1.timer")" waiting "successor lock fail run $i timer retained"
done
FAILSAFE_PRECLAIM_MAX=3 bash "$SCRIPT_DIR/shangqing-backup-failsafe.sh" "$B1" "$NONCE1" > "$ENV_DIR/helper.3.out" 2>&1
assert_eq "$?" 1 "successor lock fail exhausted rc1"
assert_eq "$(cat "$FAKE_STATE/timer_shangqing-backup-failsafe-$B1.timer")" inactive "successor lock fail bounded stops timer"
[[ -f "$OPS_STATE_DIR/failsafe/$B1.manual-review" ]] && ok "successor lock fail marker" || bad "successor lock fail marker"
# P2-9 gate: residual staging blocks new backup, nothing published
setup_env h_staging_gate
mkdir -p "$BACKUP_DIR/.staging-20261209-010101-aaaa1111"
printf 'plaintext-placeholder\n' > "$BACKUP_DIR/.staging-20261209-010101-aaaa1111/.db.tmp"
rc="$(run_backup)"; [[ "$rc" != 0 ]] && ok "residual staging blocks backup" || bad "residual staging blocks backup"
[[ -z "$(latest_manifest)" ]] && ok "staging gate publishes nothing" || bad "staging gate publishes nothing"
[[ -f "$BACKUP_DIR/.staging-20261209-010101-aaaa1111/.db.tmp" ]] && ok "staging gate does not auto-delete" || bad "staging gate does not auto-delete"

# ---------- M2-2 caller credential isolation (capture_expectations) ----------
# A/C/D full-chain: parent exports a synthetic DB_PASSWORD and a stale
# MYSQL_PWD; the DSN password is unique so leakage is greppable. Every mysql
# child (admin, expectation capture, dump gate) must see DB_PASSWORD unset;
# app-user children must see MYSQL_PWD=expected, admin children unset.
setup_env caller_cred
sed -i 's#appuser:synthetic@#appuser:synthetic-caller-dsn-password@#' "$APP_DIR/.env"
export FAKE_EXPECTED_MYSQL_PWD=synthetic-caller-dsn-password
export DB_PASSWORD=synthetic-parent-db-password MYSQL_PWD=synthetic-stale-mysql-pwd
rc="$(run_backup)"; assert_eq "$rc" 0 "caller cred backup exit"
assert_not_contains "$FAKE_STATE/mysql_env.log" "db_password=set" "no mysql child inherits DB_PASSWORD"
assert_not_contains "$FAKE_STATE/mysql_env.log" "mysql_pwd=other" "no mysql child sees stale MYSQL_PWD"
[[ "$(grep -c '^user=appuser .*mysql_pwd=expected$' "$FAKE_STATE/mysql_env.log")" -ge 2 ]] \
  && ok "expectation/gate mysql children receive MYSQL_PWD only" \
  || bad "expectation/gate mysql children receive MYSQL_PWD only"
assert_not_contains "$FAKE_STATE/mysql_env.log" "user=root db_password=unset mysql_pwd=expected" "admin mysql gets no MYSQL_PWD"
for secret in synthetic-parent-db-password synthetic-stale-mysql-pwd synthetic-caller-dsn-password; do
  assert_not_contains "$ENV_DIR/backup.out" "$secret" "caller secret absent from backup output"
  assert_not_contains "$FAKE_STATE/mysql_args.log" "$secret" "caller secret absent from mysql args"
  assert_not_contains "$FAKE_STATE/mysql_calls.log" "$secret" "caller secret absent from mysql call log"
  assert_not_contains "$FAKE_STATE/mysql_env.log" "$secret" "caller secret absent from mysql env log"
done
unset DB_PASSWORD MYSQL_PWD
# B no-password: DSN parsing requires a password, so exercise the extracted
# run_capture_mysql helper directly against a real mock subprocess that
# reads its own environment (not a source grep).
setup_env caller_cred_nopass
cat > "$ENV_DIR/mock-mysql" <<'EOS'
#!/usr/bin/env bash
pwd_class=unset
if [[ -n "${MYSQL_PWD+x}" ]]; then
  [[ "$MYSQL_PWD" == "synthetic-caller-dsn-password" ]] && pwd_class=expected || pwd_class=other
fi
printf 'db_password=%s mysql_pwd=%s args=%s\n' \
  "${DB_PASSWORD+set}" "$pwd_class" "$*" > "$MOCK_ENV_OUT"
cat >/dev/null
EOS
chmod +x "$ENV_DIR/mock-mysql"
awk '/^run_capture_mysql\(\) \{/,/^\}/' "$SCRIPT_DIR/shangqing-backup.sh" > "$ENV_DIR/helper.sh"
[[ -s "$ENV_DIR/helper.sh" ]] && ok "run_capture_mysql helper extracted" || bad "run_capture_mysql helper extracted"
(
  export DB_PASSWORD=synthetic-parent-db-password MYSQL_PWD=synthetic-stale-mysql-pwd
  DB_PASSWORD="" DB_HOST=127.0.0.1 DB_PORT=3306 DB_USER=appuser DB_NAME=saas_billing
  MYSQL_BIN="$ENV_DIR/mock-mysql" MOCK_ENV_OUT="$ENV_DIR/nopass.env"
  export MOCK_ENV_OUT
  # shellcheck disable=SC1091
  source "$ENV_DIR/helper.sh"
  run_capture_mysql > "$ENV_DIR/nopass.out" 2> "$ENV_DIR/nopass.err" <<< "SELECT 1;"
)
assert_eq "$?" 0 "no-password capture mysql exit"
assert_eq "$(cat "$ENV_DIR/nopass.env")" "db_password= mysql_pwd=unset args=-h 127.0.0.1 -P 3306 -u appuser --batch --skip-column-names --binary-mode --local-infile=0 saas_billing" "no-password mysql inherits neither credential variable"
for secret in synthetic-parent-db-password synthetic-stale-mysql-pwd; do
  assert_not_contains "$ENV_DIR/nopass.out" "$secret" "no-password secret absent from stdout"
  assert_not_contains "$ENV_DIR/nopass.err" "$secret" "no-password secret absent from stderr"
  assert_not_contains "$ENV_DIR/nopass.env" "$secret" "no-password secret absent from args/env record"
done
# A helper-level with password: exported DB_PASSWORD must not reach child.
(
  export DB_PASSWORD=synthetic-caller-dsn-password MYSQL_PWD=synthetic-stale-mysql-pwd
  DB_HOST=127.0.0.1 DB_PORT=3306 DB_USER=appuser DB_NAME=saas_billing
  MYSQL_BIN="$ENV_DIR/mock-mysql" MOCK_ENV_OUT="$ENV_DIR/pass.env"
  export MOCK_ENV_OUT
  # shellcheck disable=SC1091
  source "$ENV_DIR/helper.sh"
  run_capture_mysql > "$ENV_DIR/pass.out" 2> "$ENV_DIR/pass.err" <<< "SELECT 1;"
)
assert_eq "$?" 0 "with-password capture mysql exit"
assert_eq "$(cat "$ENV_DIR/pass.env")" "db_password= mysql_pwd=expected args=-h 127.0.0.1 -P 3306 -u appuser --batch --skip-column-names --binary-mode --local-infile=0 saas_billing" "with-password mysql sees expected MYSQL_PWD, DB_PASSWORD unset"

# ---------- P1-5: install accepts drill incomplete (exit 3) ----------
setup_env install_ops
mkdir -p "$ENV_DIR/install-app/scripts" "$ENV_DIR/install-app/deploy/trial" "$ENV_DIR/units"
for f in shangqing-backup.sh shangqing-backup-failsafe.sh shangqing-backup-common.py shangqing-healthcheck.sh shangqing-restore-drill.sh; do
  printf '#!/usr/bin/env bash\nexit 0\n' > "$ENV_DIR/install-app/scripts/$f"
done
printf '#!/usr/bin/env bash\necho drill-ran >> "%s/install.log"\nexit 3\n' "$ENV_DIR" > "$ENV_DIR/install-app/scripts/shangqing-restore-drill.sh"
printf '#!/usr/bin/env bash\necho health-ran >> "%s/install.log"\nexit 0\n' "$ENV_DIR" > "$ENV_DIR/install-app/scripts/shangqing-healthcheck.sh"
for u in shangqing-backup.service shangqing-backup.timer shangqing-healthcheck.service shangqing-healthcheck.timer shangqing-restore-drill.service shangqing-restore-drill.timer; do
  cp "$(dirname "$SCRIPT_DIR")/deploy/trial/$u" "$ENV_DIR/install-app/deploy/trial/$u"
done
APP_DIR="$ENV_DIR/install-app" SYSTEMD_UNIT_DIR="$ENV_DIR/units" \
BACKUP_DIR="$ENV_DIR/backups" OPS_STATE_DIR="$ENV_DIR/ops" \
AGE_CONFIG_DIR="$ENV_DIR/agecfg" OPS_ENV_FILE="$ENV_DIR/ops.env" \
  bash "$SCRIPT_DIR/install-trial-ops.sh" > "$ENV_DIR/install.out" 2>&1
assert_eq "$?" 0 "install completes with drill incomplete"
assert_contains "$ENV_DIR/install.log" "health-ran" "healthcheck runs after incomplete drill"
assert_contains "$ENV_DIR/units/shangqing-restore-drill.service" "SuccessExitStatus=3" "drill unit accepts exit 3"

echo "passed=$PASS failed=$FAIL"
[[ $FAIL -eq 0 ]]
