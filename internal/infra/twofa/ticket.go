package twofa

import (
	"errors"
	"sync"
	"time"

	"github.com/google/uuid"
)

// TicketTTLLimit 预登录票据有效期：仅覆盖「扫码 → 填码确认」的绑定流程
const TicketTTLLimit = 5 * time.Minute

// MaxTicketAttempts 票据允许的最大验证次数，防止 6 位验证码在线暴力碰撞
const MaxTicketAttempts = 5

// ErrTicketInvalid 票据不存在、已过期或已被消费
var ErrTicketInvalid = errors.New("binding ticket is invalid or expired, please log in again")

// ErrTicketExhausted 验证次数用尽，需重新登录发起绑定
var ErrTicketExhausted = errors.New("too many verification failures, please log in again")

// Ticket 首次绑定 Google 验证器期间的预登录票据，确认成功或次数用尽后作废
type Ticket struct {
	ID        string // 票据标识，由 Put 签发后回填
	AdminID   uint
	Secret    string    // 待确认的 TOTP 密钥，确认成功才落库
	Remember  bool      // 登录时的「记住我」选择，确认成功后沿用
	Attempt   int       // 已失败验证次数
	ExpiredAt time.Time // 用时间判过期，删除仅作内存回收
}

// Store 票据内存存储。单进程模型，服务重启后未完成的绑定自然失效，
// 用户重新走一次登录即可，无需持久化
type Store interface {
	Put(ticket *Ticket) string
	Get(id string) (*Ticket, bool)
	Take(id string) (*Ticket, bool)
	Delete(id string)
}

type memStore struct {
	mu      sync.Mutex
	tickets map[string]*Ticket
}

var (
	storeOnce  sync.Once
	storeInst  Store
	reaperOnce sync.Once
)

// StoreInstance 全局票据存储单例，并懒启动过期清扫协程
func StoreInstance() Store {
	storeOnce.Do(func() {
		storeInst = &memStore{tickets: make(map[string]*Ticket)}
		reaperOnce.Do(startReaper)
	})
	return storeInst
}

func (s *memStore) Put(ticket *Ticket) string {
	if ticket.ExpiredAt.IsZero() {
		ticket.ExpiredAt = time.Now().Add(TicketTTLLimit)
	}
	if ticket.ID == "" {
		ticket.ID = uuid.Must(uuid.NewV7()).String()
	}

	s.mu.Lock()
	s.tickets[ticket.ID] = ticket
	s.mu.Unlock()
	return ticket.ID
}

func (s *memStore) Get(id string) (*Ticket, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.get(id)
}

// Take 取出并作废票据（确认成功时调用）；验证失败重试请用 Get + Put 回写次数
func (s *memStore) Take(id string) (*Ticket, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ticket, ok := s.get(id)
	if !ok {
		return nil, false
	}
	delete(s.tickets, id)
	return ticket, true
}

func (s *memStore) Delete(id string) {
	s.mu.Lock()
	delete(s.tickets, id)
	s.mu.Unlock()
}

// get 读取未过期票据，发现已过期时顺手删除；调用方必须持有锁
func (s *memStore) get(id string) (*Ticket, bool) {
	if id == "" {
		return nil, false
	}
	ticket, ok := s.tickets[id]
	if !ok {
		return nil, false
	}
	if time.Now().After(ticket.ExpiredAt) {
		delete(s.tickets, id)
		return nil, false
	}
	return ticket, true
}

// startReaper 定期回收过期票据，避免长期未消费的残留在内存中
func startReaper() {
	go func() {
		ticker := time.NewTicker(TicketTTLLimit)
		defer ticker.Stop()
		for range ticker.C {
			s := storeInst.(*memStore)
			now := time.Now()

			s.mu.Lock()
			for id, ticket := range s.tickets {
				if now.After(ticket.ExpiredAt) {
					delete(s.tickets, id)
				}
			}
			s.mu.Unlock()
		}
	}()
}
