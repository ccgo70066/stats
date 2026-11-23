package registry

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// fakeRegistrar 记录装配进来的处理器，替代真实的队列服务
type fakeRegistrar struct {
	handlers map[string]Handler
	err      error
}

func (f *fakeRegistrar) Register(name string, h Handler) error {
	if f.err != nil {
		return f.err
	}
	f.handlers[name] = h
	return nil
}

// useConsumers 替换全局登记表并在用例结束后还原，避免用例间互相污染
func useConsumers(t *testing.T, cs ...Consumer) {
	t.Helper()
	old := Consumers
	Consumers = cs
	t.Cleanup(func() { Consumers = old })
}

func TestSetup(t *testing.T) {
	t.Run("按登记表逐项装配", func(t *testing.T) {
		useConsumers(t,
			Consumer{Name: "a_demo", Build: func() (Handler, error) {
				return func(_ context.Context, _ []byte) error { return nil }, nil
			}},
			Consumer{Name: "b_demo", Build: func() (Handler, error) {
				return func(_ context.Context, _ []byte) error { return nil }, nil
			}},
		)
		r := &fakeRegistrar{handlers: make(map[string]Handler)}
		if err := Setup(r); err != nil {
			t.Fatalf("装配失败: %v", err)
		}
		if len(r.handlers) != 2 || r.handlers["a_demo"] == nil || r.handlers["b_demo"] == nil {
			t.Fatalf("装配结果不符预期: %v", r.handlers)
		}
	})

	t.Run("构造失败时中断装配并带上队列名", func(t *testing.T) {
		want := errors.New("missing dependency")
		useConsumers(t,
			Consumer{Name: "ok_demo", Build: func() (Handler, error) {
				return func(_ context.Context, _ []byte) error { return nil }, nil
			}},
			Consumer{Name: "bad_demo", Build: func() (Handler, error) {
				return nil, want
			}},
		)
		r := &fakeRegistrar{handlers: make(map[string]Handler)}
		err := Setup(r)
		if !errors.Is(err, want) {
			t.Fatalf("期望透传构造错误，实际: %v", err)
		}
		if !strings.Contains(err.Error(), "bad_demo") {
			t.Fatalf("错误信息应包含队列名，实际: %v", err)
		}
	})

	t.Run("注册失败时返回错误", func(t *testing.T) {
		want := errors.New("duplicate registration")
		useConsumers(t, Consumer{Name: "dup_demo", Build: func() (Handler, error) {
			return func(_ context.Context, _ []byte) error { return nil }, nil
		}})
		r := &fakeRegistrar{handlers: make(map[string]Handler), err: want}
		if err := Setup(r); !errors.Is(err, want) {
			t.Fatalf("期望透传注册错误，实际: %v", err)
		}
	})
}

func TestSafeRecoversPanic(t *testing.T) {
	useConsumers(t, Consumer{Name: "panic_demo", Build: func() (Handler, error) {
		return func(_ context.Context, _ []byte) error {
			panic("处理时崩溃")
		}, nil
	}})
	r := &fakeRegistrar{handlers: make(map[string]Handler)}
	if err := Setup(r); err != nil {
		t.Fatalf("装配失败: %v", err)
	}
	// 处理器内的 panic 应被兜住并转为错误，交由驱动的重试策略处置
	err := r.handlers["panic_demo"](context.Background(), []byte("x"))
	if err == nil || !strings.Contains(err.Error(), "panic_demo") {
		t.Fatalf("期望返回带队列名的错误，实际: %v", err)
	}
}
