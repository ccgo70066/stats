package router

import (
	"errors"
	"io"
	"io/fs"
	"log"
	"net/http"
	"path"
	"strings"

	assets "github.com/ai-go-hub/ai-go-admin"
	"github.com/ai-go-hub/ai-go-admin/internal/router/registry"

	"github.com/gin-gonic/gin"
)

// 前端后台页面以虚拟目录 /ui 对外托管，产物来自 go:embed 内嵌的 static/ui
//
// 虚拟目录前缀与物理目录保持一致（/ui <-> static/ui），便于按 URL 定位内嵌文件；
// 后台接口前缀（config 的 server.admin_base_route_path，默认 /admin）与此互不冲突
const (
	uiRoutePath = "/ui"
	uiEmbedDir  = "static/ui"
	uiIndexFile = "index.html"
	// vite 产物目录，文件名带内容哈希，可长缓存
	uiAssetsDir = "assets"
)

func init() {
	registry.Register(func(r *gin.Engine) {
		// 产物尚未构建内嵌时不注册托管路由，避免得到一个永远 404 的 /ui
		if _, err := assets.FS.Open(uiEmbedDir + "/" + uiIndexFile); err != nil {
			log.Printf("[warn] 未内嵌前端产物（%s/%s 缺失），%s 不可用；请执行 make web 后重新编译", uiEmbedDir, uiIndexFile, uiRoutePath)
			return
		}

		uiFS, err := fs.Sub(assets.FS, uiEmbedDir)
		if err != nil {
			log.Printf("[warn] 内嵌前端产物目录异常: %v", err)
			return
		}

		g := r.Group(uiRoutePath)
		// 禁止浏览器对响应做 MIME 嗅探，避免被伪装的静态文件当可执行内容渲染
		g.Use(func(c *gin.Context) {
			c.Header("X-Content-Type-Options", "nosniff")
			c.Next()
		})
		handler := serveUI(uiFS)
		g.GET("/*filepath", handler)
		g.HEAD("/*filepath", handler)
	})
}

// serveUI 返回托管内嵌前端产物的处理函数
//
// 未使用 http.FileServer：其面向磁盘目录的 index/重定向语义与内嵌 FS 组合会产生
// /index.html -> ./ 的自重定向，这里按解析出的文件路径直接吐内容，语义可控
func serveUI(uiFS fs.FS) gin.HandlerFunc {
	return func(c *gin.Context) {
		name, ok := resolveUIPath(uiFS, c.Param("filepath"))
		if !ok {
			c.Status(http.StatusNotFound)
			return
		}

		f, err := uiFS.Open(name)
		if err != nil {
			c.Status(http.StatusNotFound)
			return
		}
		defer f.Close()

		fi, err := f.Stat()
		if err != nil || fi.IsDir() {
			c.Status(http.StatusNotFound)
			return
		}

		rs, ok := f.(io.ReadSeeker)
		if !ok {
			http.Error(c.Writer, "unsupported range request", http.StatusInternalServerError)
			return
		}

		setUICacheHeader(c.Writer, name)

		// ServeContent 依据扩展名设置 Content-Type，并支持 Range 与条件请求
		http.ServeContent(c.Writer, c.Request, name, fi.ModTime(), rs)
	}
}

// setUICacheHeader 设置缓存策略
//
// 入口文件不缓存，保证发版后浏览器立刻取到新的资源引用；
// 带内容哈希的 assets 产物可长缓存 + immutable
func setUICacheHeader(w http.ResponseWriter, name string) {
	if name == uiIndexFile {
		w.Header().Set("Cache-Control", "no-cache")
		return
	}
	if strings.HasPrefix(name, uiAssetsDir+"/") {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	}
}

// resolveUIPath 将请求路径解析为内嵌产物中的文件路径
//
// 返回 ok=false 表示该请求不应被响应（文件不存在且不可回退）
func resolveUIPath(uiFS fs.FS, urlPath string) (string, bool) {
	// TrimLeft+Clean 归一化多重斜杠与尾部斜杠，使同一资源只对应一个缓存键
	name := path.Clean(strings.TrimLeft(urlPath, "/"))

	// 根路径与入口文件统一命中 index.html
	if name == "." || name == uiIndexFile {
		return uiIndexFile, true
	}

	// 以点开头（含占位的 .gitkeep 与穿越路径 ..）不对外暴露
	if strings.HasPrefix(name, ".") {
		return "", false
	}

	if fi, err := fs.Stat(uiFS, name); err == nil {
		if fi.IsDir() {
			// 目录仅允许命中其 index.html，不存在则 404，不暴露目录结构
			index := path.Join(name, uiIndexFile)
			if _, err := fs.Stat(uiFS, index); err != nil {
				return "", false
			}
			return index, true
		}
		return name, true
	} else if !errors.Is(err, fs.ErrNotExist) {
		// 路径非法按不存在处理，交由下面的回退规则收敛
		log.Printf("[warn] 检查内嵌前端产物 %q 失败: %v", name, err)
	}

	// 带扩展名的资源请求不做回退，避免把 HTML 当作 JS/CSS 返回
	if path.Ext(name) != "" {
		return "", false
	}

	// 未命中的无扩展名路径回退入口文件，前端路由可深链访问
	return uiIndexFile, true
}
