package controller

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"go-web-gin-health/internal/service"
	"go-web-gin-health/internal/utils"
)

// DataQualityController serves the read-only data-quality report.
// Route authorization (system_admin) is enforced by
// AdminAuthorization via the adminaccess route map. The handler never
// writes: anomalies are reported, not repaired.
type DataQualityController struct {
	db *gorm.DB
}

func NewDataQualityController(db *gorm.DB) *DataQualityController {
	return &DataQualityController{db: db}
}

func (ctl *DataQualityController) DataQuality(c *gin.Context) {
	report, err := service.RunDataQualityChecks(ctl.db)
	if err != nil {
		utils.Error(c, 500, "数据质量检查暂不可用")
		return
	}
	utils.Success(c, report)
}
