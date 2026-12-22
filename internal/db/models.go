package db

import "time"

type Admin struct {
	UserID  int64
	AddedBy int64
	AddedAt time.Time
}

type User struct {
	UserID       int64
	Username     string
	FirstName    string
	IsActive     bool
	JoinedAt     time.Time
	LastActiveAt time.Time
}

type Channel struct {
	ChannelID       int64
	Title           string
	InviteLink      string
	RequiresRequest bool
	IsActive        bool
	AddedBy         int64
	AddedAt         time.Time
}

type Link struct {
	Code              string
	ProtectContent    bool
	AutoDeleteMinutes int
	CreatedBy         int64
	CreatedAt         time.Time
	IsActive          bool
	Opens             int64
	ItemCount         int
}

type LinkItem struct {
	ID          int64
	LinkCode    string
	Position    int
	MessageType string
	FileID      string
	Text        string
	Caption     string
}

type ScheduledDeletion struct {
	ID        int64
	ChatID    int64
	MessageID int64
	DeleteAt  time.Time
}

type Stats struct {
	TotalUsers    int64
	ActiveUsers   int64
	ActiveToday   int64
	TotalLinks    int64
	TotalChannels int64
	TotalUnlocks  int64
}
