package hub

import (
	"sync"
	"sync/atomic"
	"time"
)

type Event struct {
	Kind string
	Data any
}

type ReleaseInfo struct {
	LatestVersion string
	ReleaseURL    string
	CheckedAt     time.Time
}

type Hub struct {
	mu             sync.RWMutex
	subscribers    map[chan Event]struct{}
	meetingActive  atomic.Bool
	meetingSummary string
	heartbeats     map[string]time.Time
	replyWaiters   map[int64]chan struct{}
	releaseCache   *ReleaseInfo
	updating       atomic.Bool
	webPassword    string
}

func New() *Hub {
	return &Hub{
		subscribers:  make(map[chan Event]struct{}),
		heartbeats:   make(map[string]time.Time),
		replyWaiters: make(map[int64]chan struct{}),
	}
}

func (h *Hub) Subscribe() (chan Event, func()) {
	ch := make(chan Event, 64)
	h.mu.Lock()
	h.subscribers[ch] = struct{}{}
	h.mu.Unlock()

	cancel := func() {
		h.mu.Lock()
		if _, ok := h.subscribers[ch]; ok {
			delete(h.subscribers, ch)
			close(ch)
		}
		h.mu.Unlock()
	}
	return ch, cancel
}

func (h *Hub) Emit(kind string, data any) {
	evt := Event{Kind: kind, Data: data}
	h.mu.RLock()
	defer h.mu.RUnlock()
	for ch := range h.subscribers {
		select {
		case ch <- evt:
		default:
		}
	}
}

func (h *Hub) IsMeetingActive() bool {
	return h.meetingActive.Load()
}

func (h *Hub) MeetingSummary() *string {
	h.mu.RLock()
	defer h.mu.RUnlock()
	if h.meetingSummary == "" {
		return nil
	}
	s := h.meetingSummary
	return &s
}

func (h *Hub) SetMeeting(active bool, summary *string) {
	h.meetingActive.Store(active)
	h.mu.Lock()
	if summary != nil {
		h.meetingSummary = *summary
	} else {
		h.meetingSummary = ""
	}
	h.mu.Unlock()
}

func (h *Hub) TouchAgentHeartbeat(slug string) {
	h.mu.Lock()
	h.heartbeats[slug] = time.Now()
	h.mu.Unlock()
}

func (h *Hub) IsAgentOnline(slug string) bool {
	h.mu.RLock()
	last, ok := h.heartbeats[slug]
	h.mu.RUnlock()
	return ok && time.Since(last) <= 35*time.Second
}

func (h *Hub) OnlineAgents() []string {
	now := time.Now()
	h.mu.RLock()
	out := make([]string, 0, len(h.heartbeats))
	for slug, last := range h.heartbeats {
		if now.Sub(last) <= 35*time.Second {
			out = append(out, slug)
		}
	}
	h.mu.RUnlock()
	return out
}

func (h *Hub) RegisterWaiter(msgID int64) chan struct{} {
	ch := make(chan struct{})
	h.mu.Lock()
	h.replyWaiters[msgID] = ch
	h.mu.Unlock()
	return ch
}

func (h *Hub) NotifyReply(msgID int64) {
	h.mu.Lock()
	if ch, ok := h.replyWaiters[msgID]; ok {
		close(ch)
		delete(h.replyWaiters, msgID)
	}
	h.mu.Unlock()
}

func (h *Hub) ClearWaiter(msgID int64) {
	h.mu.Lock()
	delete(h.replyWaiters, msgID)
	h.mu.Unlock()
}

func (h *Hub) CachedRelease() *ReleaseInfo {
	h.mu.RLock()
	defer h.mu.RUnlock()
	if h.releaseCache == nil || time.Since(h.releaseCache.CheckedAt) > 5*time.Minute {
		return nil
	}
	cp := *h.releaseCache
	return &cp
}

func (h *Hub) SetCachedRelease(latestVersion, releaseURL string) ReleaseInfo {
	info := ReleaseInfo{
		LatestVersion: latestVersion,
		ReleaseURL:    releaseURL,
		CheckedAt:     time.Now(),
	}
	h.mu.Lock()
	h.releaseCache = &info
	h.mu.Unlock()
	return info
}

func (h *Hub) ClearReleaseCache() {
	h.mu.Lock()
	h.releaseCache = nil
	h.mu.Unlock()
}

func (h *Hub) TryBeginUpdate() bool {
	return h.updating.CompareAndSwap(false, true)
}

func (h *Hub) EndUpdate() {
	h.updating.Store(false)
}

func (h *Hub) ActiveWebPassword(configured string) string {
	h.mu.RLock()
	ov := h.webPassword
	h.mu.RUnlock()
	if ov != "" {
		return ov
	}
	return configured
}

func (h *Hub) SetWebPassword(pw string) {
	h.mu.Lock()
	h.webPassword = pw
	h.mu.Unlock()
}
