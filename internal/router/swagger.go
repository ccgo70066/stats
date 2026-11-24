package router

import (
	"encoding/json"
	"net/http"

	"github.com/ai-go-hub/ai-go-admin/pkg/openapi"

	"github.com/gin-gonic/gin"
	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"
	"github.com/swaggo/swag"
)

// openapiRoute OpenAPI 3.0 文档路径。
// 不能挂在 /swagger/ 下：该前缀已被 /swagger/*any 通配路由占用，gin 不允许 catch-all 与同前缀静态路径共存。
// air 的 build.exclude_unchanged=true 只认内容变化，校验热重载时需改动内容而非 touch。
const openapiRoute = "/openapi.json"

// registerSwaggerDocs 注册文档端点：仅非 release 模式开放，生产不暴露文档入口
//
//   - /swagger/*any     Swagger UI，规格由 docs 包内嵌模板提供
//   - /openapi.json     OpenAPI 3.0 规格，模板未回写时由内嵌的 2.0 规格即时转换
//
// 之所以要 OpenAPI 3.0：Swagger 2.0 的 securityDefinitions 无法表达 Bearer 前缀，
// 工具按 2.0 同步只会得到 API Key 鉴权组件，3.0 才能声明 type http + scheme bearer。
// make swagger 已把内嵌模板回写为 3.0，故 /swagger/doc.json 本身就是 3.0；
// 本端点作为别名保留，供直接按文件语义取规格的场景使用。
func registerSwaggerDocs(r *gin.Engine) {
	if gin.Mode() == gin.ReleaseMode {
		return
	}

	r.GET("/swagger/*any", ginSwagger.WrapHandler(swaggerFiles.Handler))
	r.GET(openapiRoute, openAPIDoc)
}

// openAPIDoc 输出 OpenAPI 3.0 规格。
// 数据源是已注册并渲染好的内嵌文档：make swagger 回写后即为 3.0 直接透传，
// 只跑了 swag init（仍是 2.0）时兜底做一次转换，两个端点都不会输出 2.0。
func openAPIDoc(c *gin.Context) {
	spec := swag.GetSwagger(swag.Name)
	if spec == nil {
		c.Data(http.StatusNotFound, "text/plain; charset=utf-8", []byte("swagger spec not registered, please run make swagger first"))
		return
	}

	raw := []byte(spec.ReadDoc())
	var probe struct {
		OpenAPI string `json:"openapi"`
	}
	// 解析失败交由下方转换分支返回明确错误
	if err := json.Unmarshal(raw, &probe); err == nil && probe.OpenAPI != "" {
		c.Data(http.StatusOK, "application/json; charset=utf-8", raw)
		return
	}

	data, err := openapi.FromJSON(raw, openapi.Options{})
	if err != nil {
		c.Data(http.StatusInternalServerError, "text/plain; charset=utf-8", []byte("generate OpenAPI 3.0 spec failed: "+err.Error()))
		return
	}
	c.Data(http.StatusOK, "application/json; charset=utf-8", data)
}
