package openapi

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

// docTemplateDecl swag 生成的 docs.go 中内嵌文档模板的声明前缀（后接反引号原始字符串）
const docTemplateDecl = "const docTemplate = `"

// backtickConcat 拆分原始字符串时用于拼接反引号的 Go 片段
const backtickConcat = " + \"`\" + "

// actionPattern 匹配任意 Go 文本动作，用于识别模板中未被支持的写法
var actionPattern = regexp.MustCompile(`\{\{[^}]*\}\}`)

// 文档模板里的 Go 文本动作用 sentinel 换出后再走 JSON 解析，转换完换回，
// 使 swag 运行时注入的 info 字段保持注入语义（值仍由注解的 @title/@version/@description 决定）。
const (
	sentinelTitle       = `"__OPENAPI_TMPL_TITLE__"`
	sentinelDescription = `"__OPENAPI_TMPL_DESCRIPTION__"`
	sentinelVersion     = `"__OPENAPI_TMPL_VERSION__"`
)

// tmplActions 模板动作到占位值的映射，顺序即替换顺序
var tmplActions = [][2]string{
	{`"{{.Title}}"`, sentinelTitle},
	{`"{{escape .Description}}"`, sentinelDescription},
	{`"{{.Version}}"`, sentinelVersion},
	// host / basePath / schemes 在 OpenAPI 3 中由 servers 表达，取具体值重建，无需占位
	{`"{{.Host}}"`, `""`},
	{`"{{.BasePath}}"`, `""`},
	{`{{ marshal .Schemes }}`, `null`},
}

// PatchDocTemplate 把 swag 生成的 docs.go 中内嵌的 Swagger 2.0 文档模板替换为 OpenAPI 3.0，
// 使 /swagger/doc.json 直接输出 3.0，Apifox 等工具沿用原同步地址即可拿到 http + bearer 认证方案。
//
// concrete 为解析后的 docs/swagger.json：模板中的 host/basePath/schemes 是待注入的动作，
// 无法参与 3.0 的 servers 推导，故转换前先以具体值覆盖。
func PatchDocTemplate(source []byte, concrete map[string]any, opts Options) ([]byte, error) {
	start := strings.Index(string(source), docTemplateDecl)
	if start < 0 {
		return nil, fmt.Errorf("docTemplate declaration not found, swag output format may have changed")
	}

	bodyStart := start + len(docTemplateDecl)
	relEnd := strings.Index(string(source[bodyStart:]), "`")
	if relEnd < 0 {
		return nil, fmt.Errorf("docTemplate raw string is not closed")
	}

	tmpl := string(source[bodyStart : bodyStart+relEnd])
	// 逐个换出已知动作，剩余的说明是本项目尚未支持的写法，宁可报错也不要产出半成品文档
	for _, pair := range tmplActions {
		tmpl = strings.ReplaceAll(tmpl, pair[0], pair[1])
	}
	if leftover := actionPattern.FindString(tmpl); leftover != "" {
		return nil, fmt.Errorf("doc template contains unsupported action %s, add mapping in tmplActions of pkg/openapi/template.go", leftover)
	}

	v2 := map[string]any{}
	if err := json.Unmarshal([]byte(tmpl), &v2); err != nil {
		return nil, fmt.Errorf("parse doc template failed: %w", err)
	}
	applyConcreteServers(v2, concrete)

	// 与 FromJSON 同样的缩进，仅不带文件尾换行（模板闭合反引号前保持原样）
	data, err := json.MarshalIndent(Convert(v2, opts), "", "    ")
	if err != nil {
		return nil, fmt.Errorf("marshal OpenAPI 3.0 doc template failed: %w", err)
	}

	doc := restoreTmplActions(string(data))
	out := append([]byte{}, source[:start+len("const docTemplate = ")]...)
	out = append(out, rawStringLiteral(doc)...)
	out = append(out, source[bodyStart+relEnd+1:]...)
	return out, nil
}

// applyConcreteServers 用生成文件的具体值覆盖模板中的 host/basePath/schemes 占位
func applyConcreteServers(v2, concrete map[string]any) {
	for _, key := range []string{"host", "basePath", "schemes"} {
		if val, ok := concrete[key]; ok && val != nil && val != "" {
			v2[key] = val
			continue
		}
		delete(v2, key)
	}
}

// restoreTmplActions 把占位值换回 Go 文本动作
func restoreTmplActions(doc string) string {
	replacer := strings.NewReplacer(
		sentinelTitle, `"{{.Title}}"`,
		sentinelDescription, `"{{escape .Description}}"`,
		sentinelVersion, `"{{.Version}}"`,
	)
	return replacer.Replace(doc)
}

// rawStringLiteral 生成 Go 反引号原始字符串字面量；文档内容含反引号时拆分并拼接
func rawStringLiteral(doc string) string {
	if !strings.Contains(doc, "`") {
		return "`" + doc + "`"
	}

	segs := make([]string, 0, strings.Count(doc, "`")+1)
	for _, part := range strings.Split(doc, "`") {
		segs = append(segs, "`"+part+"`")
	}
	return strings.Join(segs, backtickConcat)
}
