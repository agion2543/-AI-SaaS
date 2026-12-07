package controller

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"go-web-gin-health/internal/config"
	"go-web-gin-health/internal/utils"
)

// WechatMPController is the mini-program skeleton: WeChat login (code2session)
// and JSAPI pay entry points. Without a real AppID/secret (operating subject
// not yet landed) every endpoint is disabled with an explicit 503; it never
// fabricates an openid or a payment result. H5 ordering remains the fallback.
type WechatMPController struct {
	cfg *config.Config
}

func NewWechatMPController(cfg *config.Config) *WechatMPController {
	return &WechatMPController{cfg: cfg}
}

func (ctl *WechatMPController) configured() bool {
	return ctl.cfg != nil && strings.TrimSpace(ctl.cfg.WechatMPAppID) != "" && strings.TrimSpace(ctl.cfg.WechatMPAppSecret) != ""
}

func (ctl *WechatMPController) disabled(c *gin.Context, feature string) {
	if !ctl.configured() {
		utils.Error(c, http.StatusServiceUnavailable, feature+"未开通：小程序 AppID/密钥未配置（待经营主体落地后接入），请使用 H5 点单")
		return
	}
	utils.Error(c, http.StatusServiceUnavailable, feature+"尚未接入：接口骨架已预留，待真机联调后启用，请使用 H5 点单")
}

func (ctl *WechatMPController) Login(c *gin.Context) {
	ctl.disabled(c, "微信登录")
}

func (ctl *WechatMPController) JSAPIPay(c *gin.Context) {
	ctl.disabled(c, "微信 JSAPI 支付")
}
