// Package openapi 把 Swagger 2.0 规格转换为 OpenAPI 3.0 规格。
//
// 转换动机：Swagger 2.0 的 securityDefinitions 只支持 apiKey / oauth2 / basic，
// 无法表达「值前要拼 Bearer 」这一约定，导入 Apifox 等工具后鉴权请求头缺少前缀；
// 而 @securityDefinitions.http / @scheme 又不被 swag 识别，注解侧无解。
// 本包在规格落地后再加工一层，把 Authorization 头型的 apiKey 方案改写为
// OpenAPI 3 的 {type: http, scheme: bearer}，并默认丢弃与之重复的 Authorization
// 请求头参数，使导入结果开箱即用。
//
// 与项目无关，仅依赖标准库：运行时端点见 internal/router/openapi.go，
// 离线生成文件见 tools/openapi。
package openapi

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

const (
	// Version 输出的 OpenAPI 规范版本
	Version = "3.0.3"
	// refPrefix2 / refPrefix3 定义引用前缀，Swagger 2.0 的 definitions 在 3.0 中位于 components.schemas
	refPrefix2 = "#/definitions/"
	refPrefix3 = "#/components/schemas/"
	// jsonContentType 缺省的请求/响应内容类型
	jsonContentType = "application/json"
	// authHeaderName Bearer 认证承载请求头的名称
	authHeaderName = "Authorization"
)

// Options 转换选项
type Options struct {
	// KeepAuthParam 保留请求头参数 Authorization。
	// 默认删除，避免与 http + bearer 认证方案重复下发同名请求头。
	KeepAuthParam bool
}

// FromJSON 解析 Swagger 2.0 规格并转换为 OpenAPI 3.0 规格，返回缩进后的 JSON（含末尾换行）
func FromJSON(raw []byte, opts Options) ([]byte, error) {
	var v2 map[string]any
	if err := json.Unmarshal(raw, &v2); err != nil {
		return nil, fmt.Errorf("parse Swagger 2.0 spec failed: %w", err)
	}

	data, err := json.MarshalIndent(Convert(v2, opts), "", "    ")
	if err != nil {
		return nil, fmt.Errorf("marshal OpenAPI 3.0 spec failed: %w", err)
	}
	return append(data, '\n'), nil
}

// Convert 按 OpenAPI 3 规则重建整份文档
func Convert(v2 map[string]any, opts Options) map[string]any {
	v3 := make(map[string]any, len(v2))
	for key, val := range v2 {
		switch key {
		case "swagger", "host", "basePath", "schemes", "definitions", "securityDefinitions", "paths":
			// 这些字段在 3.0 中的位置/写法不同，下面单独重建
		case "consumes", "produces":
			// 全局内容类型下沉到各操作的 requestBody / responses
		default:
			// info / tags / security / externalDocs 及 x- 扩展原样保留
			v3[key] = rewriteRefs(val)
		}
	}

	v3["openapi"] = Version
	if servers := buildServers(v2); len(servers) > 0 {
		v3["servers"] = servers
	}
	v3["paths"] = convertPaths(v2, opts)
	if components := buildComponents(v2); len(components) > 0 {
		v3["components"] = components
	}
	return v3
}

// buildServers 由 host / basePath / schemes 组装 servers（BasePath 为 / 且 host 为空时不产出，走相对路径）
func buildServers(v2 map[string]any) []any {
	basePath, _ := v2["basePath"].(string)
	host, _ := v2["host"].(string)

	if host == "" {
		if basePath == "" || basePath == "/" {
			return nil
		}
		return []any{map[string]any{"url": basePath}}
	}

	schemes, _ := v2["schemes"].([]any)
	if len(schemes) == 0 {
		schemes = []any{"https"}
	}

	servers := make([]any, 0, len(schemes))
	for _, item := range schemes {
		scheme, _ := item.(string)
		if scheme == "" {
			continue
		}
		servers = append(servers, map[string]any{"url": scheme + "://" + host + basePath})
	}
	return servers
}

// buildComponents 组装 components.schemas 与 components.securitySchemes
func buildComponents(v2 map[string]any) map[string]any {
	components := map[string]any{}

	if definitions, ok := v2["definitions"].(map[string]any); ok && len(definitions) > 0 {
		schemas := make(map[string]any, len(definitions))
		for name, definition := range definitions {
			schemas[name] = rewriteRefs(definition)
		}
		components["schemas"] = schemas
	}

	if schemes := buildSecuritySchemes(v2); len(schemes) > 0 {
		components["securitySchemes"] = schemes
	}
	return components
}

// buildSecuritySchemes 迁移安全方案：Authorization 头型 apiKey 改写为 http + bearer，
// 其余类型原样透传（oauth2 的流程字段在 3.0 中需嵌套 flows，若引入 oauth2 需回来补充）
func buildSecuritySchemes(v2 map[string]any) map[string]any {
	out := map[string]any{}
	v2Schemes, _ := v2["securityDefinitions"].(map[string]any)

	for name, item := range v2Schemes {
		definition, ok := item.(map[string]any)
		if !ok {
			continue
		}

		typ, _ := definition["type"].(string)
		in, _ := definition["in"].(string)
		key, _ := definition["name"].(string)

		scheme := map[string]any{}
		if typ == "apiKey" && in == "header" && strings.EqualFold(key, authHeaderName) {
			scheme["type"] = "http"
			scheme["scheme"] = "bearer"
			if description, ok := definition["description"].(string); ok {
				scheme["description"] = description
			}
		} else {
			for field, val := range definition {
				scheme[field] = val
			}
		}
		out[name] = scheme
	}
	return out
}

// convertPaths 转换路径表，路径级公共参数并入各操作
func convertPaths(v2 map[string]any, opts Options) map[string]any {
	v3Paths := map[string]any{}
	v2Paths, _ := v2["paths"].(map[string]any)

	for path, item := range v2Paths {
		pathItem, ok := item.(map[string]any)
		if !ok {
			continue
		}

		v3PathItem := map[string]any{}
		for field, val := range pathItem {
			if !isHTTPMethod(field) {
				// path 级的 parameters / $ref 等保留（parameters 已在操作级合并处理）
				v3PathItem[field] = rewriteRefs(val)
				continue
			}

			operation, ok := val.(map[string]any)
			if !ok {
				v3PathItem[field] = val
				continue
			}
			v3PathItem[field] = convertOperation(operation, pathItem, opts)
		}
		v3Paths[path] = v3PathItem
	}
	return v3Paths
}

// convertOperation 转换单个操作：body/formData 参数升为 requestBody，
// 其余参数类型信息下沉到 schema，响应补 content
func convertOperation(operation, pathItem map[string]any, opts Options) map[string]any {
	v3Op := make(map[string]any, len(operation))
	for field, val := range operation {
		switch field {
		case "parameters", "consumes", "produces", "responses":
			// 下面单独重建
		default:
			// summary / description / tags / operationId / security 等原样保留，
			// security 只按名称引用安全方案，无需改写
			v3Op[field] = val
		}
	}

	params := collectParams(operation, pathItem)
	produces := contentTypes(operation, pathItem, "produces")

	var parameters []any
	bodyParams := make([]map[string]any, 0, 1)
	formParams := make([]map[string]any, 0, 1)

	for _, param := range params {
		in, _ := param["in"].(string)
		name, _ := param["name"].(string)

		switch in {
		case "body":
			bodyParams = append(bodyParams, param)
			continue
		case "formData":
			formParams = append(formParams, param)
			continue
		case "header":
			if !opts.KeepAuthParam && strings.EqualFold(name, authHeaderName) {
				// 认证方案已声明 Bearer，重复的请求头参数会让工具下发两个 Authorization
				continue
			}
		}
		parameters = append(parameters, convertParameter(param))
	}

	if len(parameters) > 0 {
		v3Op["parameters"] = parameters
	}
	if requestBody := buildRequestBody(bodyParams, formParams, operation, pathItem); len(requestBody) > 0 {
		v3Op["requestBody"] = requestBody
	}
	if responses := convertResponses(operation["responses"], produces); len(responses) > 0 {
		v3Op["responses"] = responses
	}
	return v3Op
}

// collectParams 合并操作级与路径级参数（操作级优先，按 name+in 去重）
func collectParams(operation, pathItem map[string]any) []map[string]any {
	merged := make([]map[string]any, 0, 4)
	seen := make(map[string]bool, 4)

	appendAll := func(items any) {
		params, _ := items.([]any)
		for _, item := range params {
			param, ok := item.(map[string]any)
			if !ok {
				continue
			}
			key := fmt.Sprintf("%v/%v", param["name"], param["in"])
			if seen[key] {
				continue
			}
			seen[key] = true
			merged = append(merged, param)
		}
	}

	appendAll(operation["parameters"])
	appendAll(pathItem["parameters"])
	return merged
}

// convertParameter 把 Swagger 2.0 参数的类型字段收敛进 schema
func convertParameter(param map[string]any) map[string]any {
	out := map[string]any{}
	schema := map[string]any{}

	// 类型相关字段：移到 schema
	for _, field := range []string{"type", "format", "items", "default", "enum", "maximum", "minimum", "maxLength", "minLength", "pattern", "multipleOf"} {
		if val, ok := param[field]; ok {
			schema[field] = rewriteRefs(val)
		}
	}

	for field, val := range param {
		switch field {
		case "name", "in", "required", "description":
			out[field] = val
		case "example":
			// 3.0 的参数级 example 直接挂在参数上
			out["example"] = val
		case "collectionFormat":
			applyCollectionFormat(out, val)
		default:
			// type/format 等已进 schema，其余未知字段（含 x- 扩展）保留在参数层
			if _, moved := schema[field]; !moved {
				out[field] = val
			}
		}
	}

	if len(schema) > 0 {
		out["schema"] = schema
	}
	return out
}

// applyCollectionFormat 将 2.0 的 collectionFormat 映射为 3.0 的 style + explode
func applyCollectionFormat(out map[string]any, val any) {
	switch fmt.Sprint(val) {
	case "multi":
		out["style"] = "form"
		out["explode"] = true
	case "csv", "":
		out["style"] = "form"
		out["explode"] = false
	case "ssv":
		out["style"] = "spaceDelimited"
		out["explode"] = false
	case "tsv", "pipes":
		out["style"] = "pipeDelimited"
		out["explode"] = false
	}
}

// buildRequestBody 由 body / formData 参数组装 requestBody（Swagger 2.0 每操作至多一个 body）
func buildRequestBody(bodyParams, formParams []map[string]any, operation, pathItem map[string]any) map[string]any {
	content := map[string]any{}

	if len(bodyParams) > 0 {
		body := bodyParams[0]
		for _, media := range contentTypes(operation, pathItem, "consumes") {
			content[media] = map[string]any{"schema": rewriteRefs(body["schema"])}
		}
		if required, ok := body["required"].(bool); ok && required {
			return map[string]any{"required": true, "content": content}
		}
		return map[string]any{"content": content}
	}

	if len(formParams) > 0 {
		properties := map[string]any{}
		var required []any
		for _, param := range formParams {
			name, _ := param["name"].(string)
			if name == "" {
				continue
			}
			properties[name] = formProperty(param)
			if r, ok := param["required"].(bool); ok && r {
				required = append(required, name)
			}
		}
		schema := map[string]any{"type": "object", "properties": properties}
		if len(required) > 0 {
			sort.Slice(required, func(i, j int) bool { return fmt.Sprint(required[i]) < fmt.Sprint(required[j]) })
			schema["required"] = required
		}
		content["application/x-www-form-urlencoded"] = map[string]any{"schema": schema}
		return map[string]any{"content": content}
	}

	return nil
}

// formProperty 单个 formData 参数转为对象属性
func formProperty(param map[string]any) map[string]any {
	out := map[string]any{}
	for _, field := range []string{"type", "format", "items", "default", "enum"} {
		if val, ok := param[field]; ok {
			out[field] = rewriteRefs(val)
		}
	}
	if description, ok := param["description"].(string); ok {
		out["description"] = description
	}
	return out
}

// convertResponses 为响应补 content 层
func convertResponses(responses any, produces []string) map[string]any {
	out := map[string]any{}
	v2Responses, _ := responses.(map[string]any)

	for code, item := range v2Responses {
		response, ok := item.(map[string]any)
		if !ok {
			continue
		}

		v3Response := map[string]any{}
		for field, val := range response {
			switch field {
			case "schema", "examples", "headers":
				// schema 转 content；examples/headers 的 3.0 结构不同，本项目注解未使用
			default:
				v3Response[field] = rewriteRefs(val)
			}
		}

		if _, ok := v3Response["description"]; !ok {
			v3Response["description"] = ""
		}

		if schema, ok := response["schema"]; ok && schema != nil {
			content := map[string]any{}
			for _, media := range produces {
				content[media] = map[string]any{"schema": rewriteRefs(schema)}
			}
			v3Response["content"] = content
		}
		out[code] = v3Response
	}
	return out
}

// contentTypes 取操作级 consumes/produces，缺省回落到路径级再回落到 JSON
func contentTypes(operation, pathItem map[string]any, field string) []string {
	for _, source := range []map[string]any{operation, pathItem} {
		items, ok := source[field].([]any)
		if !ok || len(items) == 0 {
			continue
		}
		out := make([]string, 0, len(items))
		for _, item := range items {
			if media, ok := item.(string); ok && media != "" {
				out = append(out, media)
			}
		}
		if len(out) > 0 {
			return out
		}
	}
	return []string{jsonContentType}
}

// rewriteRefs 递归把 #/definitions/X 改写为 #/components/schemas/X
func rewriteRefs(v any) any {
	switch node := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(node))
		for key, val := range node {
			if ref, ok := val.(string); ok && key == "$ref" {
				out[key] = strings.Replace(ref, refPrefix2, refPrefix3, 1)
				continue
			}
			out[key] = rewriteRefs(val)
		}
		return out
	case []any:
		for i := range node {
			node[i] = rewriteRefs(node[i])
		}
		return node
	default:
		return v
	}
}

// isHTTPMethod 判断 path 项的字段是否为操作（HTTP 方法）
func isHTTPMethod(field string) bool {
	switch strings.ToLower(field) {
	case "get", "put", "post", "delete", "options", "head", "patch", "trace":
		return true
	}
	return false
}
