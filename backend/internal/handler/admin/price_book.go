package admin

import (
	"encoding/json"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"log/slog"
	"net/http"
)

func (h *ChannelHandler) Prices(c *gin.Context) {
	b := h.billingService.Book
	if b == nil {
		response.Error(c, 503, "定价服务未就绪")
		return
	}
	out, err := b.Overview(c.Request.Context())
	if err != nil {
		slog.Error("price_book.report", "error", err)
		response.Error(c, 500, "暂时无法读取价卡")
		return
	}
	response.Success(c, out)
}

func (h *ChannelHandler) UpdatePrices(c *gin.Context) {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok || subject.UserID <= 0 {
		response.Unauthorized(c, "请以管理员身份登录")
		return
	}
	b := h.billingService.Book
	if b == nil {
		response.Error(c, 503, "定价服务未就绪")
		return
	}
	ctx := c.Request.Context()
	var req struct {
		Version   int64              `json:"version"`
		Reason    string             `json:"reason"`
		Confirmed bool               `json:"confirmed"`
		Config    service.BookConfig `json:"config"`
		Restore   int64              `json:"restore"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 2<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil || req.Version <= 0 {
		response.BadRequest(c, "定价配置格式无效")
		return
	}
	var id int64
	var err error
	if req.Restore > 0 {
		if !req.Confirmed {
			response.BadRequest(c, "请确认需要回滚的版本")
			return
		}
		id, err = b.Restore(ctx, subject.UserID, req.Version, req.Restore)
	} else {
		id, err = b.Save(ctx, subject.UserID, req.Version, req.Config, req.Reason, req.Confirmed)
	}
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, gin.H{"version": id})
}

func (h *ChannelHandler) SyncPrices(c *gin.Context) {
	b := h.billingService.Book
	if b == nil {
		response.Error(c, 503, "定价服务未就绪")
		return
	}
	if err := b.Sync(c.Request.Context()); err != nil {
		response.BadRequest(c, "同步暂不可用，请一分钟后再试")
		return
	}
	response.Success(c, gin.H{"ok": true})
}

func (h *ChannelHandler) PreviewPrices(c *gin.Context) {
	var req struct {
		Models []string `json:"models"`
		Groups []int64  `json:"groups"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || len(req.Models) > 150 || len(req.Groups) > 50 {
		response.BadRequest(c, "模型或分组过多")
		return
	}
	b := h.billingService.Book
	if b == nil {
		response.Error(c, 503, "定价服务未就绪")
		return
	}
	result, err := b.Preview(c.Request.Context(), req.Models, req.Groups)
	if err != nil {
		response.Error(c, 500, "无法预览价格")
		return
	}
	response.Success(c, result)
}
