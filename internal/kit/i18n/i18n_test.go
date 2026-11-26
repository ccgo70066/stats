package i18n

import (
	"errors"
	"testing"
)

func TestT(t *testing.T) {
	if got := T("de", KeyQueryFailed, "boom"); got != "Abfrage fehlgeschlagen: boom" {
		t.Fatalf("de: %s", got)
	}
	if got := T("zh-cn", KeyAccountDisabled); got != "账号已被禁用" {
		t.Fatalf("zh-cn: %s", got)
	}
	if got := T("fr", KeyNotLoggedIn); got != "not logged in" { // 无语言包回退英文
		t.Fatalf("fallback: %s", got)
	}
	if got := Message("ru", New(KeyNoLoginPermission)); got != "нет прав для входа" {
		t.Fatalf("keyed err: %s", got)
	}
	if got := Message("ru", errPlain); got != "raw technical error" {
		t.Fatalf("plain err: %s", got)
	}
}

var errPlain = errors.New("raw technical error") // 模拟非 key 错误
