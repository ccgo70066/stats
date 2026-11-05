// Command openapi 由 Swagger 2.0 规格转出 OpenAPI 3.0 规格，并回写 swag 生成的文档模板（离线生成用）。
//
// 转换规则见 pkg/openapi，模板回写见 pkg/openapi/template.go；
// 服务内的实时端点见 internal/router/swagger.go（/openapi.json 与 /swagger/doc.json）。
// 由 make swagger 在 swag init 之后自动调用（make openapi3）。
//
// 用法：go run ./tools/openapi -i docs/swagger.json -o docs/openapi.json -patch-docs docs/docs.go
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"github.com/ai-go-hub/ai-go-admin/pkg/openapi"
)

func main() {
	var (
		input         string
		output        string
		patchDocs     string
		keepAuthParam bool
	)
	flag.StringVar(&input, "i", "docs/swagger.json", "输入的 Swagger 2.0 规格文件")
	flag.StringVar(&output, "o", "docs/openapi.json", "输出的 OpenAPI 3.0 规格文件")
	flag.StringVar(&patchDocs, "patch-docs", "docs/docs.go",
		"需回写内嵌文档模板的 swag 生成文件，置空则跳过（回写后 /swagger/doc.json 直接输出 OpenAPI 3）")
	flag.BoolVar(&keepAuthParam, "keep-auth-param", false,
		"保留请求头参数 Authorization（默认删除，避免与 http+bearer 认证方案重复下发同名请求头）")
	flag.Parse()

	err := run(input, output, patchDocs, keepAuthParam)
	if err != nil {
		fmt.Fprintln(os.Stderr, "错误:", err)
		os.Exit(1)
	}
}

// run 读取 Swagger 2.0 规格，转出 3.0 文件，并按需把 swag 内嵌模板改写为 3.0
func run(in, out, patchDocs string, keepAuthParam bool) error {
	raw, err := os.ReadFile(in)
	if err != nil {
		return fmt.Errorf("读取 %s 失败: %w", in, err)
	}
	opts := openapi.Options{KeepAuthParam: keepAuthParam}

	data, err := openapi.FromJSON(raw, opts)
	if err != nil {
		return err
	}
	if err := os.WriteFile(out, data, 0o644); err != nil {
		return fmt.Errorf("写入 %s 失败: %w", out, err)
	}
	fmt.Printf("已生成 OpenAPI %s 规格: %s（安全方案 http + bearer）\n", openapi.Version, out)

	if patchDocs == "" {
		return nil
	}
	return patchDocTemplate(raw, patchDocs, opts)
}

// patchDocTemplate 将 docs.go 内嵌的文档模板替换为 OpenAPI 3.0，使原 /swagger/doc.json 地址即含 bearer 认证方案
func patchDocTemplate(swagger2 []byte, patchDocs string, opts openapi.Options) error {
	source, err := os.ReadFile(patchDocs)
	if err != nil {
		return fmt.Errorf("读取 %s 失败: %w", patchDocs, err)
	}

	// host/basePath/schemes 在模板中是待注入的动作，取生成文件里的具体值参与 servers 推导
	var concrete map[string]any
	if err := json.Unmarshal(swagger2, &concrete); err != nil {
		return fmt.Errorf("解析 Swagger 2.0 规格失败: %w", err)
	}

	patched, err := openapi.PatchDocTemplate(source, concrete, opts)
	if err != nil {
		return err
	}
	if err := os.WriteFile(patchDocs, patched, 0o644); err != nil {
		return fmt.Errorf("写入 %s 失败: %w", patchDocs, err)
	}
	fmt.Printf("已回写 OpenAPI %s 文档模板: %s（/swagger/doc.json 随之输出 3.0）\n", openapi.Version, patchDocs)
	return nil
}
