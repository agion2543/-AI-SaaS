package observability

import (
	"context"
	"os"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"
)

// OpsPaths locates the operator-owned status files written by the trial
// ops scripts (backup manifest, restore drill record, healthcheck state).
// Only whitelisted fields are parsed and returned; file contents such as
// checksums, backup filenames, or alert text never leave this package.
type OpsPaths struct {
	BackupManifestPath string
	RestoreDrillPath   string
	HealthStatePath    string
	AlertActivePath    string
	FailsafeStatusPath string
}

const (
	// maxStatusFileBytes bounds reads of operator status files.
	maxStatusFileBytes = 64 << 10
	// backupStaleAfter mirrors the healthcheck script's 36h threshold.
	backupStaleAfter    = 36 * time.Hour
	databasePingTimeout = 2 * time.Second
)

type DatabaseStatus struct {
	Status          string  `json:"status"` // ready | unavailable
	PingMs          float64 `json:"ping_ms,omitempty"`
	OpenConnections int     `json:"open_connections,omitempty"`
	InUse           int     `json:"in_use,omitempty"`
	Idle            int     `json:"idle,omitempty"`
	WaitCount       int64   `json:"wait_count,omitempty"`
	WaitDurationMs  float64 `json:"wait_duration_ms,omitempty"`
	MaxOpen         int     `json:"max_open_connections,omitempty"`
}

type BackupStatus struct {
	Status              string     `json:"status"` // available | unavailable
	ManifestCreatedAt   *time.Time `json:"manifest_created_at,omitempty"`
	AgeHours            float64    `json:"age_hours,omitempty"`
	Stale               bool       `json:"stale"`
	DatabaseBackupBytes int64      `json:"database_backup_bytes,omitempty"`
	UploadsBackupBytes  int64      `json:"uploads_backup_bytes,omitempty"`
	Note                string     `json:"note"`
}

type RestoreDrillStatus struct {
	Status          string     `json:"status"` // passed | failed | unknown | unavailable
	RecordedAt      *time.Time `json:"recorded_at,omitempty"`
	AgeHours        float64    `json:"age_hours,omitempty"`
	DurationSeconds int64      `json:"duration_seconds,omitempty"`
	Note            string     `json:"note"`
}

type HealthcheckStatus struct {
	State       string `json:"state"` // ok | failed | unknown | unavailable
	AlertActive bool   `json:"alert_active"`
	Note        string `json:"note"`
}

type FailsafeStatus struct {
	Status    string     `json:"status"` // ok | takeover | recovery_failed | manual_review | unknown | unavailable
	Reason    string     `json:"reason,omitempty"`
	Phase     string     `json:"phase,omitempty"`
	UpdatedAt *time.Time `json:"updated_at,omitempty"`
	AgeHours  float64    `json:"age_hours,omitempty"`
	Note      string     `json:"note"`
}

type RuntimeStatus struct {
	GeneratedAt  time.Time          `json:"generated_at"`
	Requests     Snapshot           `json:"requests"`
	Database     DatabaseStatus     `json:"database"`
	Backup       BackupStatus       `json:"backup"`
	RestoreDrill RestoreDrillStatus `json:"restore_drill"`
	Healthcheck  HealthcheckStatus  `json:"healthcheck"`
	Failsafe     FailsafeStatus     `json:"failsafe"`
}

// BuildStatus assembles the runtime summary. Every section degrades to an
// explicit unavailable/unknown state instead of inventing values.
func BuildStatus(collector *Collector, db *gorm.DB, paths OpsPaths) RuntimeStatus {
	now := time.Now()
	status := RuntimeStatus{GeneratedAt: now}
	if collector != nil {
		status.Requests = collector.Snapshot()
	}
	status.Database = databaseStatus(db)
	status.Backup = backupStatus(paths.BackupManifestPath, now)
	status.RestoreDrill = restoreDrillStatus(paths.RestoreDrillPath, now)
	status.Healthcheck = healthcheckStatus(paths.HealthStatePath, paths.AlertActivePath)
	status.Failsafe = failsafeStatus(paths.FailsafeStatusPath, now)
	return status
}

func databaseStatus(db *gorm.DB) DatabaseStatus {
	if db == nil {
		return DatabaseStatus{Status: "unavailable"}
	}
	sqlDB, err := db.DB()
	if err != nil {
		return DatabaseStatus{Status: "unavailable"}
	}
	start := time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), databasePingTimeout)
	err = sqlDB.PingContext(ctx)
	cancel()
	if err != nil {
		// Never surface driver errors, DSNs, or hostnames.
		return DatabaseStatus{Status: "unavailable"}
	}
	stats := sqlDB.Stats()
	return DatabaseStatus{
		Status:          "ready",
		PingMs:          float64(time.Since(start)) / float64(time.Millisecond),
		OpenConnections: stats.OpenConnections,
		InUse:           stats.InUse,
		Idle:            stats.Idle,
		WaitCount:       stats.WaitCount,
		WaitDurationMs:  float64(stats.WaitDuration) / float64(time.Millisecond),
		MaxOpen:         stats.MaxOpenConnections,
	}
}

// readStatusFile reads at most maxStatusFileBytes. Any error (missing,
// unreadable, oversized) yields ok=false; callers report unavailable.
func readStatusFile(path string) (string, bool) {
	if strings.TrimSpace(path) == "" {
		return "", false
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxStatusFileBytes {
		return "", false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", false
	}
	return string(data), true
}

func backupStatus(path string, now time.Time) BackupStatus {
	note := "仅汇总备份清单的生成时间与密文字节数，不含文件名、校验和或密钥；机外复制状态不在此证明范围内。"
	content, ok := readStatusFile(path)
	if !ok {
		return BackupStatus{Status: "unavailable", Note: note}
	}
	fields := parseKeyValueLines(content)
	createdAt, err := time.Parse(time.RFC3339, fields["created_at"])
	if err != nil {
		return BackupStatus{Status: "unavailable", Note: note}
	}
	age := now.Sub(createdAt)
	if age < 0 {
		age = 0
	}
	return BackupStatus{
		Status:              "available",
		ManifestCreatedAt:   &createdAt,
		AgeHours:            age.Hours(),
		Stale:               age > backupStaleAfter,
		DatabaseBackupBytes: parseNonNegativeInt(fields["database_backup_bytes"]),
		UploadsBackupBytes:  parseNonNegativeInt(fields["uploads_backup_bytes"]),
		Note:                note,
	}
}

func restoreDrillStatus(path string, now time.Time) RestoreDrillStatus {
	note := "仅汇总最近一次恢复演练的结果、时间与耗时；只证明本机备份可导入隔离库，不证明机外副本可恢复。"
	// A commit-failed marker means the latest record could not be rolled
	// back after a failed commit: it is untrusted and must never be
	// reported as passed, whatever result= it contains.
	if _, err := os.Stat(path + ".commit-failed"); err == nil {
		return RestoreDrillStatus{Status: "untrusted", Note: note}
	}
	content, ok := readStatusFile(path)
	if !ok {
		return RestoreDrillStatus{Status: "unavailable", Note: note}
	}
	line := strings.TrimSpace(content)
	if line == "" {
		return RestoreDrillStatus{Status: "unavailable", Note: note}
	}
	// Format: "<RFC3339> result=passed|failed backup=... duration_seconds=N ..."
	parts := strings.Fields(line)
	recordedAt, err := time.Parse(time.RFC3339, parts[0])
	if err != nil {
		return RestoreDrillStatus{Status: "unknown", Note: note}
	}
	result := "unknown"
	var duration int64
	for _, part := range parts[1:] {
		key, value, found := strings.Cut(part, "=")
		if !found {
			continue
		}
		switch key {
		case "result":
			if value == "passed" || value == "failed" || value == "incomplete" {
				result = value
			}
		case "duration_seconds":
			duration = parseNonNegativeInt(value)
		}
	}
	age := now.Sub(recordedAt)
	if age < 0 {
		age = 0
	}
	return RestoreDrillStatus{
		Status:          result,
		RecordedAt:      &recordedAt,
		AgeHours:        age.Hours(),
		DurationSeconds: duration,
		Note:            note,
	}
}

func healthcheckStatus(statePath, alertPath string) HealthcheckStatus {
	note := "来自本机健康检查脚本的状态文件；告警 webhook 是否配置或送达不在此证明范围内。"
	alertActive := false
	if strings.TrimSpace(alertPath) != "" {
		if _, err := os.Stat(alertPath); err == nil {
			alertActive = true
		}
	}
	content, ok := readStatusFile(statePath)
	if !ok {
		return HealthcheckStatus{State: "unavailable", AlertActive: alertActive, Note: note}
	}
	switch strings.TrimSpace(content) {
	case "ok":
		return HealthcheckStatus{State: "ok", AlertActive: alertActive, Note: note}
	case "failed":
		return HealthcheckStatus{State: "failed", AlertActive: alertActive, Note: note}
	default:
		return HealthcheckStatus{State: "unknown", AlertActive: alertActive, Note: note}
	}
}

func parseKeyValueLines(content string) map[string]string {
	fields := make(map[string]string)
	for _, line := range strings.Split(content, "\n") {
		key, value, found := strings.Cut(strings.TrimSpace(line), "=")
		if found && key != "" {
			fields[key] = strings.TrimSpace(value)
		}
	}
	return fields
}

func parseNonNegativeInt(value string) int64 {
	n, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
	if err != nil || n < 0 {
		return 0
	}
	return n
}

// failsafeStatus reads the backup failsafe summary written by the helper
// (status/reason/phase/updated_at only; the state file with its nonce is
// never read here). Unknown enum values degrade to "unknown", a missing
// file to "unavailable" -- neither is ever reported as ok.
func failsafeStatus(path string, now time.Time) FailsafeStatus {
	note := "来自备份失效保护助手的摘要状态；manual_review 表示需要人工处置，takeover/recovery_failed 表示恢复未终态化。"
	content, ok := readStatusFile(path)
	if !ok {
		return FailsafeStatus{Status: "unavailable", Note: note}
	}
	fields := parseKeyValueLines(content)
	status := fields["status"]
	switch status {
	case "ok", "takeover", "recovery_failed", "manual_review":
	default:
		return FailsafeStatus{Status: "unknown", Note: note}
	}
	out := FailsafeStatus{Status: status, Note: note}
	if reason := fields["reason"]; len(reason) <= 64 && reason != "" {
		valid := true
		for _, r := range reason {
			if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '_') {
				valid = false
				break
			}
		}
		if valid {
			out.Reason = reason
		}
	}
	switch fields["phase"] {
	case "ARMING", "ARMED", "PAUSED", "STAGED", "RESTORING", "COMPLETING",
		"FAILSAFE_TAKEOVER", "RECOVERY_FAILED", "FAILED", "PUBLISHED":
		out.Phase = fields["phase"]
	}
	if updatedAt, err := time.Parse(time.RFC3339, fields["updated_at"]); err == nil {
		out.UpdatedAt = &updatedAt
		age := now.Sub(updatedAt)
		if age < 0 {
			age = 0
		}
		out.AgeHours = age.Hours()
	}
	return out
}
