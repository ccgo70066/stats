package httpx

import (
	"net/http"
	"time"

	"github.com/ai-go-hub/ai-go-admin/internal/kit/i18n"
	"github.com/gin-gonic/gin"
)

// Response 统一响应结构
type Response struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Time    int64  `json:"time"`
	Data    any    `json:"data,omitempty"`

	msgKey  string // 语言包 key，发送前按请求 lang 头翻译填充 Message
	msgArgs []any  // 译文模板的 {0}... 占位参数
	msgErr  error  // 携带 key 的错误，发送前按请求 lang 头翻译填充 Message
}

// applyLocale 发送前将 key 文案按当前请求语言（lang 头）翻译为 Message
func (r *Response) applyLocale(c *gin.Context) {
	switch {
	case r.msgKey != "":
		r.Message = i18n.T(Language(c), r.msgKey, r.msgArgs...)
	case r.msgErr != nil:
		r.Message = i18n.Message(Language(c), r.msgErr)
	}
}

// ---------- Functional Options ----------

// Option 响应选项函数
type Option func(*Response)

// WithCode 自定义业务码
func WithCode(code int) Option {
	return func(r *Response) { r.Code = code }
}

// WithMessage 自定义消息
func WithMessage(msg string) Option {
	return func(r *Response) { r.Message = msg }
}

// WithData 附带数据
func WithData(data any) Option {
	return func(r *Response) { r.Data = data }
}

// WithMsgKey 以语言包 key 设置消息，发送时按请求 lang 头翻译，args 依次填充 {0}... 占位符
func WithMsgKey(key string, args ...any) Option {
	return func(r *Response) { r.msgKey, r.msgArgs = key, args }
}

// WithMsgErr 以错误设置消息：i18n.New 构造的携带 key 的错误按请求语言翻译，其余原样输出
func WithMsgErr(err error) Option {
	return func(r *Response) { r.msgErr = err }
}

// Success 成功响应，默认 code = 0
func Success(c *gin.Context, opts ...Option) {
	r := &Response{Code: 0, Time: time.Now().Unix()}
	for _, opt := range opts {
		opt(r)
	}
	r.applyLocale(c)
	c.JSON(http.StatusOK, r)
}

// Fail 失败响应，默认 code = 1
func Fail(c *gin.Context, opts ...Option) {
	r := &Response{Code: 1, Time: time.Now().Unix()}
	for _, opt := range opts {
		opt(r)
	}
	r.applyLocale(c)
	c.JSON(http.StatusOK, r)
}

// ---------- 链式调用 ----------

// Writer 链式响应构建器
type Writer struct {
	c    *gin.Context
	resp *Response
}

// New 开启链式构建，默认 code = 0
func New(c *gin.Context) *Writer {
	return &Writer{c: c, resp: &Response{Code: 0, Time: time.Now().Unix()}}
}

// Code 自定义业务码
func (w *Writer) Code(code int) *Writer {
	w.resp.Code = code
	return w
}

// Message 自定义消息
func (w *Writer) Message(msg string) *Writer {
	w.resp.Message = msg
	return w
}

// Data 附带数据
func (w *Writer) Data(data any) *Writer {
	w.resp.Data = data
	return w
}

// Send 发送响应
func (w *Writer) Send() {
	w.c.JSON(http.StatusOK, w.resp)
}
