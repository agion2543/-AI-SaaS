package controller

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"go-web-gin-health/internal/config"
	"go-web-gin-health/internal/observability"
	"go-web-gin-health/internal/utils"
)

// RuntimeStatusController serves the read-only observability summary:
// in-memory request metrics, database pool state, and whitelisted backup /
// restore-drill / healthcheck status. Route authorization (system_admin)
// is enforced by AdminAuthorization via the adminaccess route map.
type RuntimeStatusController struct {
	collector *observability.Collector
	db        *gorm.DB
	paths     observability.OpsPaths
}

func NewRuntimeStatusController(collector *observability.Collector, db *gorm.DB, cfg *config.Config) *RuntimeStatusController {
	paths := observability.OpsPaths{}
	if cfg != nil {
		paths = observability.OpsPaths{
			BackupManifestPath: cfg.OpsBackupManifestPath,
			RestoreDrillPath:   cfg.OpsRestoreDrillPath,
			HealthStatePath:    cfg.OpsHealthStatePath,
			AlertActivePath:    cfg.OpsAlertActivePath,
			FailsafeStatusPath: cfg.OpsFailsafeStatusPath,
		}
	}
	return &RuntimeStatusController{collector: collector, db: db, paths: paths}
}

func (ctl *RuntimeStatusController) RuntimeStatus(c *gin.Context) {
	utils.Success(c, observability.BuildStatus(ctl.collector, ctl.db, ctl.paths))
}
