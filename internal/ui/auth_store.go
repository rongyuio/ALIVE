package ui

import (
	"sync"
	"sync/atomic"

	"alive/internal/live"
)

// authStore 把各平台的登录态聚合在 state.json 的 auth 表里，实现 live 的
// SessionStore。
//
// 写口（扫码成功、续期、退出、导入）多在后台 goroutine 上，map 用锁保护；
// dirty 用原子位，主线程 tickShell 看到就排一次合并落盘。
type authStore struct {
	mu       sync.Mutex
	sessions map[live.Platform]live.AuthSession
	dirty    atomic.Bool
}

func newAuthStore() *authStore {
	return &authStore{sessions: map[live.Platform]live.AuthSession{}}
}

func (s *authStore) LoadAuthSession(p live.Platform) (live.AuthSession, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sess, ok := s.sessions[p]
	return sess, ok
}

func (s *authStore) SaveAuthSession(p live.Platform, sess live.AuthSession) {
	s.mu.Lock()
	s.sessions[p] = sess
	s.mu.Unlock()
	s.dirty.Store(true)
}

func (s *authStore) DeleteAuthSession(p live.Platform) {
	s.mu.Lock()
	delete(s.sessions, p)
	s.mu.Unlock()
	s.dirty.Store(true)
}

// snapshot 拷一份当前登录态表，给 state.json 和数据同步导出用。
func (s *authStore) snapshot() map[string]live.AuthSession {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make(map[string]live.AuthSession, len(s.sessions))
	for p, sess := range s.sessions {
		out[string(p)] = sess
	}
	return out
}

// restore 把 state.json 读到的登录态灌回来。只认认识的平台和非空会话：
// 手改过的文件可能多出空 cookie 的条目或陌生平台名。
func (s *authStore) restore(in map[string]live.AuthSession) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, sess := range in {
		if !validPlatformID(id) || sess.Cookies == "" {
			continue
		}
		s.sessions[live.Platform(id)] = sess
	}
}

// takeDirty 取走 dirty 位：调用方要把这一份写出去。
func (s *authStore) takeDirty() bool { return s.dirty.Swap(false) }
