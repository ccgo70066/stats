package driver

import (
	"context"
	"fmt"
	"io"
	"mime"
	"net/url"
	"path"
	"strings"
	"sync"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

// MinioOptions MinIO 驱动初始化参数
type MinioOptions struct {
	Endpoint  string // 服务地址，形如 127.0.0.1:9000，不含 http(s)://
	AccessKey string // 访问密钥
	SecretKey string // 私密密钥
	Bucket    string // 存储桶名称
	UseSSL    bool   // 是否使用 HTTPS 连接
	Region    string // 区域，建桶时使用
	URLPrefix string // 文件访问 URL 前缀（复用 cdn.url），为空时回退为直连 MinIO 地址
}

// Minio MinIO（S3 兼容）对象存储上传驱动
type Minio struct {
	client    *minio.Client
	bucket    string
	region    string
	endpoint  string
	useSSL    bool
	urlPrefix string // 已去除结尾 / 的访问 URL 前缀（可能为空）
}

// ensuredBuckets 记录本进程内已完成「建桶 + 公开读策略」的桶，避免每次上传重复请求
var ensuredBuckets sync.Map

// NewMinio 创建 MinIO 驱动
func NewMinio(opts MinioOptions) (*Minio, error) {
	endpoint := strings.TrimSpace(opts.Endpoint)
	if endpoint == "" {
		return nil, fmt.Errorf("minio endpoint must not be empty")
	}
	if strings.TrimSpace(opts.Bucket) == "" {
		return nil, fmt.Errorf("minio bucket must not be empty")
	}
	// endpoint 不应携带协议前缀，minio-go 通过 Secure 选项决定 http/https
	endpoint = strings.TrimPrefix(strings.TrimPrefix(endpoint, "https://"), "http://")
	endpoint = strings.TrimSuffix(endpoint, "/")

	client, err := minio.New(endpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(opts.AccessKey, opts.SecretKey, ""),
		Secure: opts.UseSSL,
		Region: opts.Region,
	})
	if err != nil {
		return nil, fmt.Errorf("create minio client: %w", err)
	}

	return &Minio{
		client:    client,
		bucket:    opts.Bucket,
		region:    opts.Region,
		endpoint:  endpoint,
		useSSL:    opts.UseSSL,
		urlPrefix: strings.TrimRight(strings.TrimSpace(opts.URLPrefix), "/"),
	}, nil
}

// Save 保存文件到对象存储，storedFilename 为 / 分隔的相对路径（即对象 key）
func (m *Minio) Save(reader io.Reader, storedFilename string) error {
	key := m.objectKey(storedFilename)
	if key == "" {
		return fmt.Errorf("object storage path must not be empty")
	}

	ctx := context.Background()
	if err := m.ensureBucket(ctx); err != nil {
		return err
	}

	_, err := m.client.PutObject(ctx, m.bucket, key, reader, -1, minio.PutObjectOptions{
		ContentType: m.contentType(key),
	})
	if err != nil {
		return fmt.Errorf("upload to minio: %w", err)
	}
	return nil
}

// Delete 删除对象，入参可为完整访问 URL 或对象 key，不存在视为成功
func (m *Minio) Delete(storedFilename string) error {
	key := m.objectKey(storedFilename)
	if key == "" {
		return fmt.Errorf("object storage path must not be empty")
	}
	if err := m.client.RemoveObject(context.Background(), m.bucket, key, minio.RemoveObjectOptions{}); err != nil {
		return fmt.Errorf("delete minio object: %w", err)
	}
	return nil
}

// Url 返回文件的访问地址，复用 cdn.url 前缀；未配置时回退为直连 MinIO 地址
func (m *Minio) Url(storedFilename string) string {
	key := m.objectKey(storedFilename)
	return m.baseURL() + "/" + key
}

// Exists 判断对象是否存在
func (m *Minio) Exists(storedFilename string) bool {
	key := m.objectKey(storedFilename)
	if key == "" {
		return false
	}
	_, err := m.client.StatObject(context.Background(), m.bucket, key, minio.StatObjectOptions{})
	return err == nil
}

// FullPath 对象存储无磁盘路径，返回错误
func (m *Minio) FullPath(storedFilename string) (string, error) {
	return "", fmt.Errorf("minio object storage does not support disk path")
}

// ensureBucket 确保桶存在并设置为公开读，同一进程内每个桶仅执行一次
func (m *Minio) ensureBucket(ctx context.Context) error {
	if _, loaded := ensuredBuckets.LoadOrStore(m.bucket, struct{}{}); loaded {
		return nil
	}
	if err := m.setupBucket(ctx); err != nil {
		ensuredBuckets.Delete(m.bucket) // 失败时移除标记，允许下次重试
		return err
	}
	return nil
}

// setupBucket 建桶（若不存在）并设置匿名只读策略
func (m *Minio) setupBucket(ctx context.Context) error {
	exists, err := m.client.BucketExists(ctx, m.bucket)
	if err != nil {
		return fmt.Errorf("check minio bucket existence: %w", err)
	}
	if !exists {
		if err := m.client.MakeBucket(ctx, m.bucket, minio.MakeBucketOptions{Region: m.region}); err != nil {
			return fmt.Errorf("create minio bucket: %w", err)
		}
	}

	// 匿名只读策略：允许任何人读取桶内对象，使文件可通过 URL 直接访问
	policy := fmt.Sprintf(
		`{"Version":"2012-10-17","Statement":[{"Effect":"Allow","Principal":{"AWS":["*"]},"Action":["s3:GetObject"],"Resource":["arn:aws:s3:::%s/*"]}]}`,
		m.bucket,
	)
	if err := m.client.SetBucketPolicy(ctx, m.bucket, policy); err != nil {
		return fmt.Errorf("set public read policy for minio bucket: %w", err)
	}
	return nil
}

// baseURL 返回对象访问 URL 前缀（不含结尾 /）
func (m *Minio) baseURL() string {
	if m.urlPrefix != "" {
		return m.urlPrefix
	}
	scheme := "http"
	if m.useSSL {
		scheme = "https"
	}
	return fmt.Sprintf("%s://%s/%s", scheme, m.endpoint, m.bucket)
}

// objectKey 从对象 key 或完整访问 URL 中解析出对象 key
// 兼容三种入参：相对 key、cdn.url 前缀的完整 URL、直连 MinIO 的完整 URL
func (m *Minio) objectKey(s string) string {
	s = strings.TrimSpace(s)
	// 去除查询串与片段
	if i := strings.IndexAny(s, "?#"); i >= 0 {
		s = s[:i]
	}
	// 命中访问 URL 前缀则直接剥离
	if m.urlPrefix != "" && strings.HasPrefix(s, m.urlPrefix) {
		s = strings.TrimPrefix(s, m.urlPrefix)
	} else if strings.Contains(s, "://") {
		// 直连 MinIO 的绝对 URL：取 path 并剥离 /bucket 前缀
		if u, err := url.Parse(s); err == nil {
			s = strings.TrimPrefix(u.Path, "/"+m.bucket)
		}
	}
	return strings.TrimPrefix(path.Clean("/"+strings.TrimPrefix(s, "/")), "/")
}

// contentType 依据对象 key 的后缀推断 MIME 类型
func (m *Minio) contentType(key string) string {
	ext := path.Ext(key)
	if ext == "" {
		return "application/octet-stream"
	}
	if t := mime.TypeByExtension(ext); t != "" {
		return t
	}
	return "application/octet-stream"
}
