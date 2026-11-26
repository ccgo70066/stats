// Package i18n 提供轻量多语言文案能力：按 key 从内嵌 YAML 语言包取译文，
// 语言缺失或词条未定义时回退英文；并定义代理端（/api）全部响应文案的 key 目录
package i18n

import (
	"embed"
	"errors"
	"fmt"
	"strings"

	"go.yaml.in/yaml/v3"
)

//go:embed locales/*.yaml
var localeFS embed.FS

// fallbackLang 找不到译文时的回退语言
const fallbackLang = "en"

// 代理端（/api）响应文案 key，与各 locales/*.yaml 词条一一对应
const (
	KeyInvalidParameters     = "invalid_parameters"       // 请求参数绑定失败（附技术细节）
	KeyQueryFailed           = "query_failed"             // 查询失败（附技术细节）
	KeyUpdateFailed          = "update_failed"            // 更新失败（附技术细节）
	KeyWithdrawApplyFailed   = "withdraw_apply_failed"    // 提现申请失败（附技术细节）
	KeyLogoutFailed          = "logout_failed"            // 注销失败（附技术细节）
	KeyNotLoggedIn           = "not_logged_in"            // 会话缺失兜底
	KeyPleaseLogInFirst      = "please_log_in_first"      // 未携带 Bearer 令牌
	KeyTokenInvalidOrExpired = "token_invalid_or_expired" // 令牌无效或过期
	KeyPleaseLogInAgain      = "please_log_in_again"      // 令牌类型不符 / 代理查询失败
	KeyAccountDisabled       = "account_disabled"         // 账号被禁用
	KeyThirdPartyNotBound    = "third_party_not_bound"    // openid 未绑定平台用户
	KeyQueryBindingFailed    = "query_binding_failed"     // 查询第三方绑定失败
	KeyNoLoginPermission     = "no_login_permission"      // 未绑定代理，无登录权限
	KeyTokenSaveFailed       = "token_save_failed"        // 登录令牌入库失败
)

// catalogs 语言标识 -> (key -> 模板文案)，init 时从内嵌语言包一次性加载
var catalogs map[string]map[string]string

func init() {
	entries, err := localeFS.ReadDir("locales")
	if err != nil {
		panic("i18n: read embedded locales failed: " + err.Error())
	}
	catalogs = make(map[string]map[string]string, len(entries))
	for _, e := range entries {
		raw, err := localeFS.ReadFile("locales/" + e.Name())
		if err != nil {
			continue
		}
		var m map[string]string
		if err := yaml.Unmarshal(raw, &m); err != nil {
			panic("i18n: parse " + e.Name() + ": " + err.Error())
		}
		catalogs[normalizeLang(strings.TrimSuffix(e.Name(), ".yaml"))] = m
	}
}

// normalizeLang 归一语言标识：小写、去首尾空白、截掉区域子标签（zh-cn -> zh、pt-br -> pt）
func normalizeLang(lang string) string {
	lang = strings.ToLower(strings.TrimSpace(lang))
	if i := strings.IndexByte(lang, '-'); i >= 0 {
		lang = lang[:i]
	}
	return lang
}

// T 返回 lang 下 key 的文案，占位符 {0}、{1}... 依次以 args 填充；
// lang 无语言包或词条缺失时回退英文，英文亦缺失时原样返回 key
func T(lang, key string, args ...any) string {
	tpl := lookup(normalizeLang(lang), key)
	if tpl == "" {
		tpl = lookup(fallbackLang, key)
	}
	if tpl == "" {
		return key
	}
	for i, a := range args {
		tpl = strings.ReplaceAll(tpl, fmt.Sprintf("{%d}", i), fmt.Sprint(a))
	}
	return tpl
}

func lookup(lang, key string) string {
	if m, ok := catalogs[lang]; ok {
		return m[key]
	}
	return ""
}

// keyError 携带语言包 key 的错误，Error() 输出英文兜底文案，
// 冒泡至 handler 后由 httpx 按请求语言翻译
type keyError struct {
	key  string
	args []any
}

func (e *keyError) Error() string { return T(fallbackLang, e.key, e.args...) }

// New 构造携带语言包 key 的错误，服务层以此替代 errors.New 使响应可按请求语言翻译
func New(key string, args ...any) error { return &keyError{key: key, args: args} }

// Message 将错误转为某语言下的文案：携带 key 的错误按 lang 翻译，
// 其余错误（校验器详情、数据库原始错误等技术文本）原样返回
func Message(lang string, err error) string {
	if err == nil {
		return ""
	}
	var ke *keyError
	if errors.As(err, &ke) {
		return T(lang, ke.key, ke.args...)
	}
	return err.Error()
}
