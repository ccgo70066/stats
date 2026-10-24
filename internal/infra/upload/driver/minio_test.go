package driver

import "testing"

// newTestMinio 构造一个仅用于纯逻辑测试的 MinIO 驱动（不触发任何网络请求）
func newTestMinio(t *testing.T, urlPrefix, bucket string, useSSL bool) *Minio {
	t.Helper()
	m, err := NewMinio(MinioOptions{
		Endpoint:  "127.0.0.1:9000",
		AccessKey: "minioadmin",
		SecretKey: "minioadmin",
		Bucket:    bucket,
		UseSSL:    useSSL,
		URLPrefix: urlPrefix,
	})
	if err != nil {
		t.Fatalf("NewMinio() 意外失败: %v", err)
	}
	return m
}

func TestNewMinioRejectsEmptyEndpoint(t *testing.T) {
	if _, err := NewMinio(MinioOptions{Bucket: "aigo"}); err == nil {
		t.Error("endpoint 为空时 NewMinio() 应返回错误")
	}
}

func TestNewMinioRejectsEmptyBucket(t *testing.T) {
	if _, err := NewMinio(MinioOptions{Endpoint: "127.0.0.1:9000"}); err == nil {
		t.Error("bucket 为空时 NewMinio() 应返回错误")
	}
}

func TestNewMinioNormalizesEndpoint(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"127.0.0.1:9000", "127.0.0.1:9000"},
		{"https://minio.example.com", "minio.example.com"},
		{"http://127.0.0.1:9000/", "127.0.0.1:9000"},
	}
	for _, c := range cases {
		m, err := NewMinio(MinioOptions{Endpoint: c.in, Bucket: "aigo"})
		if err != nil {
			t.Fatalf("NewMinio(%q) 意外失败: %v", c.in, err)
		}
		if m.endpoint != c.want {
			t.Errorf("endpoint = %q, want %q", m.endpoint, c.want)
		}
	}
}

func TestMinioUrlWithCDNPrefix(t *testing.T) {
	m := newTestMinio(t, "https://cdn.example.com/", "aigo", false)
	if got, want := m.Url("topic/2026/test.png"), "https://cdn.example.com/topic/2026/test.png"; got != want {
		t.Errorf("Url() = %q, want %q", got, want)
	}
}

func TestMinioUrlFallbackDirect(t *testing.T) {
	insecure := newTestMinio(t, "", "aigo", false)
	if got, want := insecure.Url("topic/test.png"), "http://127.0.0.1:9000/aigo/topic/test.png"; got != want {
		t.Errorf("Url()(http) = %q, want %q", got, want)
	}

	secure := newTestMinio(t, "", "aigo", true)
	if got, want := secure.Url("topic/test.png"), "https://127.0.0.1:9000/aigo/topic/test.png"; got != want {
		t.Errorf("Url()(https) = %q, want %q", got, want)
	}
}

func TestMinioObjectKey(t *testing.T) {
	cdn := newTestMinio(t, "https://cdn.example.com", "aigo", false)
	direct := newTestMinio(t, "", "aigo", false)

	cases := []struct {
		name string
		m    *Minio
		in   string
		want string
	}{
		{"相对 key", cdn, "topic/test.png", "topic/test.png"},
		{"前导斜杠", cdn, "/topic/test.png", "topic/test.png"},
		{"cdn 完整 URL", cdn, "https://cdn.example.com/topic/test.png", "topic/test.png"},
		{"cdn URL 带查询串", cdn, "https://cdn.example.com/topic/test.png?X-Amz=x", "topic/test.png"},
		{"直连完整 URL", direct, "http://127.0.0.1:9000/aigo/topic/test.png", "topic/test.png"},
		{"直连 URL 带查询串", direct, "http://127.0.0.1:9000/aigo/topic/test.png?a=b#c", "topic/test.png"},
		{"空字符串", cdn, "", ""},
	}
	for _, c := range cases {
		if got := c.m.objectKey(c.in); got != c.want {
			t.Errorf("%s: objectKey(%q) = %q, want %q", c.name, c.in, got, c.want)
		}
	}
}

// TestMinioUrlObjectKeyRoundTrip 校验 Url 生成的地址能被 objectKey 正确反解，
// 保证附件删除时 Delete(att.URL) 能还原出对象 key
func TestMinioUrlObjectKeyRoundTrip(t *testing.T) {
	keys := []string{"topic/test.png", "avatar/20261025/abc.jpg", "a/b/c.zip"}
	drivers := map[string]*Minio{
		"cdn":    newTestMinio(t, "https://cdn.example.com", "aigo", false),
		"direct": newTestMinio(t, "", "aigo", true),
	}
	for name, m := range drivers {
		for _, key := range keys {
			if got := m.objectKey(m.Url(key)); got != key {
				t.Errorf("%s: objectKey(Url(%q)) = %q, want %q", name, key, got, key)
			}
		}
	}
}

func TestMinioFullPathUnsupported(t *testing.T) {
	m := newTestMinio(t, "", "aigo", false)
	if _, err := m.FullPath("topic/test.png"); err == nil {
		t.Error("对象存储 FullPath() 应返回错误")
	}
}
