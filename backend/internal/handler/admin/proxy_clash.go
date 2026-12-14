package admin

import (
	"crypto/rand"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/clash"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

type clashPreview struct {
	owner   int64
	expires time.Time
	nodes   []clash.Node
}
type clashPreviews struct {
	mu      sync.Mutex
	entries map[string]clashPreview
}

func (p *clashPreviews) store(owner int64, nodes []clash.Node) string {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.entries == nil {
		p.entries = make(map[string]clashPreview)
	}
	for k, v := range p.entries {
		if time.Now().After(v.expires) || v.owner == owner {
			delete(p.entries, k)
		}
	}
	if len(p.entries) >= 8 {
		return ""
	}
	key := rand.Text()
	const ttl = 10 * time.Minute
	p.entries[key] = clashPreview{owner, time.Now().Add(ttl), nodes}
	time.AfterFunc(ttl, func() { p.drop(key) })
	return key
}
func (p *clashPreviews) drop(key string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.entries, key)
}
func (p *clashPreviews) selectNodes(owner int64, key string, ids []int) []clash.Node {
	p.mu.Lock()
	defer p.mu.Unlock()
	entry, ok := p.entries[key]
	if !ok || entry.owner != owner || time.Now().After(entry.expires) || len(ids) > clash.MaxBatch {
		return nil
	}
	seen := make(map[int]bool)
	out := make([]clash.Node, 0, len(ids))
	for _, id := range ids {
		if id < 0 || id >= len(entry.nodes) || seen[id] {
			return nil
		}
		seen[id] = true
		out = append(out, entry.nodes[id])
	}
	return out
}

func clashAdmin(c *gin.Context) int64 {
	c.Header("Cache-Control", "no-store")
	sub, ok := middleware.GetAuthSubjectFromContext(c)
	role, _ := middleware.GetUserRoleFromContext(c)
	if !ok || sub.UserID <= 0 || role != "admin" || c.GetString("auth_method") != service.AuditAuthMethodJWT {
		response.Error(c, http.StatusForbidden, "请以管理员身份登录后台")
		return 0
	}
	return sub.UserID
}

func (h *ProxyHandler) PreviewClash(c *gin.Context) {
	owner := clashAdmin(c)
	if owner == 0 {
		return
	}
	var req struct {
		Content string `json:"content"`
		URL     string `json:"url"`
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, clash.MaxBytes*2)
	if c.ShouldBindJSON(&req) != nil || (req.Content == "") == (strings.TrimSpace(req.URL) == "") {
		response.BadRequest(c, "请选择 Clash YAML 文件或填写 HTTPS 订阅链接")
		return
	}
	ctx := c.Request.Context()
	if !clash.Ready(ctx) {
		response.Error(c, 503, "Clash 网关未就绪，请检查 Mihomo 服务")
		return
	}
	raw := []byte(req.Content)
	if strings.TrimSpace(req.URL) != "" {
		data, e := clash.Fetch(ctx, strings.TrimSpace(req.URL))
		if e != nil {
			response.BadRequest(c, "无法读取订阅，请检查 HTTPS 链接或上传 YAML 文件")
			return
		}
		raw = data
	}
	nodes, skipped, e := clash.Parse(raw)
	if e != nil {
		response.BadRequest(c, "未找到支持的节点，请选择包含 proxies 列表的 Clash YAML（最多 2 MiB）")
		return
	}
	ticket := h.previews.store(owner, nodes)
	if ticket == "" {
		response.Error(c, 429, "预览数量已达上限，请稍后重试")
		return
	}
	items := make([]gin.H, len(nodes))
	for i, n := range nodes {
		items[i] = gin.H{"id": i, "name": n.Name, "type": n.Type}
	}
	response.Success(c, gin.H{"ticket": ticket, "nodes": items, "skipped": skipped, "limit": clash.MaxBatch})
}

func (h *ProxyHandler) ImportClash(c *gin.Context) {
	owner := clashAdmin(c)
	if owner == 0 {
		return
	}
	var req struct {
		Ticket string `json:"ticket"`
		IDs    []int  `json:"ids"`
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 8192)
	if c.ShouldBindJSON(&req) != nil {
		response.BadRequest(c, "请重新选择节点")
		return
	}
	nodes := h.previews.selectNodes(owner, req.Ticket, req.IDs)
	if len(nodes) == 0 {
		response.BadRequest(c, "预览已过期或节点选择无效，请重新预览")
		return
	}
	result, err := h.adminService.ImportClash(c.Request.Context(), nodes)
	switch {
	case err == nil:
		h.previews.drop(req.Ticket)
		response.Success(c, result)
	case errors.Is(err, clash.ErrPolicy):
		response.BadRequest(c, "订阅指定的 TCP DNS 无法解析节点，请检查 nameserver-policy 和解析服务器的公网可用性")
	case errors.Is(err, clash.ErrLookup):
		response.BadRequest(c, "系统 DNS 未能解析节点域名。若订阅有专用 DNS，请导入包含 dns.nameserver-policy 的完整 YAML")
	case errors.Is(err, clash.ErrNode):
		response.BadRequest(c, "所选节点的地址格式无效或解析结果含非公网 IP，请更换节点")
	case errors.Is(err, clash.ErrLimit):
		response.BadRequest(c, "Clash 节点数量已达上限")
	case errors.Is(err, clash.ErrApply):
		response.BadRequest(c, "Mihomo 未接受节点配置，请检查协议、认证或传输参数")
	case errors.Is(err, clash.ErrRestore):
		response.Error(c, 503, "请检查 Clash 网关配置和运行状态")
	default:
		response.Error(c, 503, "导入未完成，请检查 Clash 网关连接或重新预览")
	}
}
