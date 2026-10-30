// Package assets 内嵌运行时资源（验证码素材、静态图片、config、前端打包产物）
package assets

import "embed"

// 前端产物目录 static/ui 由 make web 生成（vite 构建后同步），虚拟目录 /ui 对外提供访问；
// 目录内保留 .gitkeep 占位，保证未构建时 go:embed 依然成立
//
//go:embed all:config all:asset all:static/images all:static/ui
var FS embed.FS
