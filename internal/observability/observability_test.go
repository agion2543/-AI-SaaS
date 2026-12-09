package observability

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCollectorSnapshotRatesBucketsAndRoutes(t *testing.T) {
	c := NewCollector(100 * time.Millisecond)
	c.Record("GET", "/api/v1/customer/stores/:id", 200, 5*time.Millisecond)
	c.Record("GET", "/api/v1/customer/stores/:id", 404, 60*time.Millisecond)
	c.Record("POST", "/api/v1/customer/orders", 500, 250*time.Millisecond)
	c.Record("GET", "", 200, 2*time.Second)

	snap := c.Snapshot()
	if snap.TotalRequests != 4 || snap.Status2xx != 2 || snap.Status4xx != 1 || snap.Status5xx != 1 {
		t.Fatalf("unexpected status counts: %+v", snap)
	}
	if snap.ErrorRate != 0.25 || snap.ClientErrorRate != 0.25 {
		t.Fatalf("unexpected rates: %v %v", snap.ErrorRate, snap.ClientErrorRate)
	}
	if snap.SlowRequests != 2 || snap.LastServerErrorAt == nil || snap.LastSlowRequestAt == nil {
		t.Fatalf("slow/error tracking missing: %+v", snap)
	}
	if len(snap.TopRoutes) != 3 || snap.TopRoutes[0].Requests != 2 {
		t.Fatalf("unexpected top routes: %+v", snap.TopRoutes)
	}
	var bucketTotal int64
	for _, b := range snap.LatencyBuckets {
		bucketTotal += b.Count
	}
	if bucketTotal != 4 {
		t.Fatalf("buckets must sum to total, got %d", bucketTotal)
	}
}

func TestCollectorEmptySnapshotHasZeroRates(t *testing.T) {
	snap := NewCollector(0).Snapshot()
	if snap.TotalRequests != 0 || snap.ErrorRate != 0 || snap.AverageMs != 0 {
		t.Fatalf("empty snapshot must not invent values: %+v", snap)
	}
	if snap.SlowThresholdMs != 1000 {
		t.Fatalf("default slow threshold = %dms, want 1000", snap.SlowThresholdMs)
	}
}

func writeStatusFile(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestBuildStatusParsesWhitelistedOpsFieldsOnly(t *testing.T) {
	now := time.Date(2026, 12, 5, 23, 0, 0, 0, time.UTC)
	manifest := writeStatusFile(t, "manifest.txt", strings.Join([]string{
		"format=shangqing-backup-manifest-v1",
		"created_at=2026-12-05T21:00:00Z",
		"database_backup=secret-name.sql.age",
		"database_backup_bytes=12345",
		"database_backup_sha256=deadbeef",
		"uploads_backup_bytes=678",
	}, "\n"))
	drill := writeStatusFile(t, "drill.txt", "2026-12-05T20:00:00Z result=passed backup=secret-name.sql.age duration_seconds=5 tables=55 merchants=4 orders=25 drill_db_dropped=yes\n")
	health := writeStatusFile(t, "health-state", "ok\n")

	status := RuntimeStatus{
		Backup:       backupStatus(manifest, now),
		RestoreDrill: restoreDrillStatus(drill, now),
		Healthcheck:  healthcheckStatus(health, filepath.Join(t.TempDir(), "ALERT")),
	}
	if status.Backup.Status != "available" || status.Backup.DatabaseBackupBytes != 12345 || status.Backup.UploadsBackupBytes != 678 {
		t.Fatalf("unexpected backup status: %+v", status.Backup)
	}
	if status.Backup.Stale {
		t.Fatalf("2h-old backup must not be stale")
	}
	if status.RestoreDrill.Status != "passed" || status.RestoreDrill.DurationSeconds != 5 {
		t.Fatalf("unexpected drill status: %+v", status.RestoreDrill)
	}
	if status.Healthcheck.State != "ok" || status.Healthcheck.AlertActive {
		t.Fatalf("unexpected healthcheck status: %+v", status.Healthcheck)
	}
}

func TestBuildStatusDegradesToUnavailableWithoutFiles(t *testing.T) {
	now := time.Now()
	missing := filepath.Join(t.TempDir(), "missing")
	if got := backupStatus(missing, now); got.Status != "unavailable" {
		t.Fatalf("backup = %+v", got)
	}
	if got := restoreDrillStatus(missing, now); got.Status != "unavailable" {
		t.Fatalf("drill = %+v", got)
	}
	if got := healthcheckStatus(missing, missing); got.State != "unavailable" {
		t.Fatalf("healthcheck = %+v", got)
	}
	if got := databaseStatus(nil); got.Status != "unavailable" {
		t.Fatalf("database = %+v", got)
	}
}

func TestBackupStaleAfter36Hours(t *testing.T) {
	manifest := writeStatusFile(t, "manifest.txt", "created_at=2026-12-03T00:00:00Z\ndatabase_backup_bytes=1\n")
	now := time.Date(2026, 12, 5, 23, 0, 0, 0, time.UTC)
	if got := backupStatus(manifest, now); !got.Stale {
		t.Fatalf("old backup must be stale: %+v", got)
	}
}

func TestRestoreDrillCommitFailedMarkerIsUntrusted(t *testing.T) {
	now := time.Date(2026, 12, 5, 23, 0, 0, 0, time.UTC)
	drill := writeStatusFile(t, "drill.txt", "2026-12-05T20:00:00Z result=passed duration_seconds=5\n")
	if err := os.WriteFile(drill+".commit-failed", []byte("latest_untrusted_manual_review_required\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := restoreDrillStatus(drill, now); got.Status != "untrusted" {
		t.Fatalf("marker present must be untrusted, got %+v", got)
	}
}

func TestFailsafeStatusStates(t *testing.T) {
	now := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	manual := writeStatusFile(t, "failsafe.txt",
		"status=manual_review\nreason=preclaim_budget_exhausted\nphase=FAILSAFE_TAKEOVER\nbatch_id=x\nupdated_at=2026-12-09T23:00:00Z\n")
	got := failsafeStatus(manual, now)
	if got.Status != "manual_review" || got.Reason != "preclaim_budget_exhausted" || got.Phase != "FAILSAFE_TAKEOVER" {
		t.Fatalf("manual_review = %+v", got)
	}
	okFile := writeStatusFile(t, "failsafe-ok.txt", "status=ok\nreason=recovered\nphase=FAILED\nupdated_at=2026-12-09T23:00:00Z\n")
	if got := failsafeStatus(okFile, now); got.Status != "ok" {
		t.Fatalf("ok = %+v", got)
	}
	bad := writeStatusFile(t, "failsafe-bad.txt", "status=passed\nreason=<script>\nphase=NOPE\n")
	if got := failsafeStatus(bad, now); got.Status != "unknown" || got.Reason != "" || got.Phase != "" {
		t.Fatalf("unknown enum must degrade, got %+v", got)
	}
	if got := failsafeStatus(filepath.Join(t.TempDir(), "missing"), now); got.Status != "unavailable" {
		t.Fatalf("missing = %+v", got)
	}
}
