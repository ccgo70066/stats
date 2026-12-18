package stats

import (
	"encoding/csv"
	"net/http"
	"strconv"
	"time"

	"github.com/ai-go-hub/ai-go-admin/internal/handler"
	"github.com/ai-go-hub/ai-go-admin/internal/kit/httpx"
	"github.com/ai-go-hub/ai-go-admin/internal/middleware"
	"github.com/ai-go-hub/ai-go-admin/internal/service"
	svcPromotion "github.com/ai-go-hub/ai-go-admin/internal/service/admin/promotion"
	svcStats "github.com/ai-go-hub/ai-go-admin/internal/service/admin/stats"

	"github.com/gin-gonic/gin"
)

// reportOptsBuilder 查询选项构造能力：控制器泛型参数随所读宽表模型而变，
// 而报表过滤器解析只依赖请求体与分页排序，与模型无关，故此处按能力抽象而非具体控制器类型
type reportOptsBuilder interface {
	BuildSerOpts(c *gin.Context, action string, opts handler.Request) service.Options
}

// bindReportFilter 解析列表 / 导出请求体并构建报表过滤器：
// 数据权限取业务员编码白名单（与业务员列表同口径），级联筛选经 promotion 解析为编码集合后取交集；
// shortCircuited=true 表示当前账号零可见或筛选未命中任何业务员，调用方直接返回空结果
func bindReportFilter(c *gin.Context, h reportOptsBuilder, channelSvc *svcPromotion.PromotionChannelService, noPaging bool) (*svcStats.ReportFilter, bool, bool) {
	var req handler.ListRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.WithMessage("invalid parameters: "+err.Error()))
		return nil, false, false
	}
	admin := middleware.GetAdmin(c)
	if admin == nil {
		httpx.Fail(c, httpx.WithCode(http.StatusUnauthorized), httpx.WithMessage("not logged in"))
		return nil, false, false
	}

	ctx := c.Request.Context()
	opts := h.BuildSerOpts(c, "List", req.Request)
	if noPaging {
		opts.Page, opts.Limit = 1, 0
	}
	permCodes, err := channelSvc.VisibleChannelCodes(ctx, admin.ID)
	if err != nil {
		httpx.Fail(c, httpx.WithMessage("data permission check failed: "+err.Error()))
		return nil, false, false
	}
	f, shortCircuited, err := svcStats.BuildReportFilter(ctx, opts, permCodes, svcPromotion.ResolveChannelCodesByCascade)
	if err != nil {
		httpx.Fail(c, httpx.WithMessage("filter processing failed: "+err.Error()))
		return nil, false, false
	}
	return f, shortCircuited, true
}

// writeReportCSV 输出 UTF-8 BOM 的 CSV 流（Excel 直接打开不乱码），文件名为前缀 + 导出日期
func writeReportCSV(c *gin.Context, prefix string, titles []string, rows [][]string) {
	filename := prefix + "_" + time.Now().Format("20060102") + ".csv"
	c.Header("Content-Type", "text/csv; charset=utf-8")
	c.Header("Content-Disposition", `attachment; filename="`+filename+`"`)
	c.Status(http.StatusOK)

	w := csv.NewWriter(c.Writer)
	_, _ = c.Writer.Write([]byte("\xEF\xBB\xBF"))
	_ = w.Write(titles)
	for _, row := range rows {
		_ = w.Write(row)
	}
	w.Flush()
}

func csvNum(v any) string {
	switch t := v.(type) {
	case float64:
		return strconv.FormatFloat(t, 'f', 2, 64)
	case int64:
		return strconv.FormatInt(t, 10)
	case int:
		return strconv.Itoa(t)
	default:
		return ""
	}
}

func csvOpt(p *float64) string {
	if p == nil {
		return ""
	}
	return csvNum(*p)
}
