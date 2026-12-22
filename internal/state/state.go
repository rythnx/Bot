package state

import (
	"sync"
	"time"
)

type Step int

const (
	StepNone Step = iota

	StepCreateCollect
	StepCreateTitle
	StepCreateCustomCode
	StepCreateRestrict
	StepCreateAutoDeleteChoice
	StepCreateAutoDeleteMinutes
	StepCreateMaxOpens
	StepCreateExpiry
	StepCreateChannelsMenu
	StepCreateChannelsAddNew
	StepCreateChannelsAddJoinType
	StepCreateChannelsAddInvite

	StepAddChannel
	StepAddChannelJoinType
	StepAddChannelInvite

	StepAddAdmin

	StepBroadcastContent
	StepBroadcastConfirm

	StepSettingsForceSubPrompt

	StepEditLinkAutoDelete
	StepEditLinkAddItems
	StepEditLinkMaxOpens
	StepEditLinkExpiry
)

type DraftItem struct {
	MessageType  string
	FileID       string
	Text         string
	Caption      string
	MediaGroupID string
}

type CreateLinkDraft struct {
	Items                 []DraftItem
	Title                 string
	CustomCode            string
	ProtectContent        bool
	AutoDeleteMinutes     int
	MaxOpens              int64
	ExpiryHours           int
	ChannelIDs            map[int64]bool
	PendingChannelID      int64
	PendingChannelTitle   string
	PendingChannelInvite  string
	PendingChannelRequest bool
}

type BroadcastDraft struct {
	FromChatID int64
	MessageID  int64
}

type AdminSession struct {
	Step                  Step
	CreateDraft           *CreateLinkDraft
	BroadcastDraft        *BroadcastDraft
	PendingChannelID      int64
	PendingChannelTitle   string
	PendingChannelInvite  string
	PendingChannelRequest bool
	EditingLinkCode       string
	EditItems             []DraftItem
	UpdatedAt             time.Time
}

type Manager struct {
	mu        sync.RWMutex
	sessions  map[int64]*AdminSession
	cooldowns map[int64]time.Time
}

func NewManager() *Manager {
	return &Manager{
		sessions:  make(map[int64]*AdminSession),
		cooldowns: make(map[int64]time.Time),
	}
}

func (m *Manager) Get(userID int64) *AdminSession {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if s, ok := m.sessions[userID]; ok {
		return s
	}
	return &AdminSession{Step: StepNone}
}

func (m *Manager) Set(userID int64, session *AdminSession) {
	m.mu.Lock()
	defer m.mu.Unlock()
	session.UpdatedAt = time.Now()
	m.sessions[userID] = session
}

func (m *Manager) Update(userID int64, fn func(s *AdminSession)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.sessions[userID]
	if !ok {
		s = &AdminSession{Step: StepNone}
		m.sessions[userID] = s
	}
	fn(s)
	s.UpdatedAt = time.Now()
}

func (m *Manager) Clear(userID int64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.sessions, userID)
}

func (m *Manager) CheckAndSetCooldown(userID int64, window time.Duration) (bool, time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now()
	if last, ok := m.cooldowns[userID]; ok {
		elapsed := now.Sub(last)
		if elapsed < window {
			return false, window - elapsed
		}
	}
	m.cooldowns[userID] = now
	return true, 0
}
