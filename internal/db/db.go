package db

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	_ "modernc.org/sqlite"
)

const DefaultForceSubPrompt = "Please join the channels given below to unlock your premium content"
const SettingForceSubPrompt = "force_sub_prompt"

type Store struct {
	db *sql.DB
}

func Open(path string) (*Store, error) {
	dsn := fmt.Sprintf("%s?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(ON)", path)
	sqlDB, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}

	sqlDB.SetMaxOpenConns(1)

	if err := sqlDB.Ping(); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("ping sqlite: %w", err)
	}

	s := &Store{db: sqlDB}
	if err := s.migrate(); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("migrate sqlite: %w", err)
	}
	return s, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) migrate() error {
	const schema = `
CREATE TABLE IF NOT EXISTS admins (
	user_id INTEGER PRIMARY KEY,
	added_by INTEGER NOT NULL,
	added_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS users (
	user_id INTEGER PRIMARY KEY,
	username TEXT NOT NULL DEFAULT '',
	first_name TEXT NOT NULL DEFAULT '',
	is_active INTEGER NOT NULL DEFAULT 1,
	joined_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
	last_active_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS channels (
	channel_id INTEGER PRIMARY KEY,
	title TEXT NOT NULL,
	invite_link TEXT NOT NULL,
	requires_request INTEGER NOT NULL DEFAULT 0,
	is_active INTEGER NOT NULL DEFAULT 1,
	added_by INTEGER NOT NULL,
	added_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS join_requests (
	channel_id INTEGER NOT NULL,
	user_id INTEGER NOT NULL,
	requested_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
	PRIMARY KEY (channel_id, user_id)
);

CREATE TABLE IF NOT EXISTS links (
	code TEXT PRIMARY KEY,
	title TEXT NOT NULL DEFAULT '',
	protect_content INTEGER NOT NULL DEFAULT 0,
	auto_delete_minutes INTEGER NOT NULL DEFAULT 0,
	max_opens INTEGER NOT NULL DEFAULT 0,
	expires_at DATETIME,
	created_by INTEGER NOT NULL,
	created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
	is_active INTEGER NOT NULL DEFAULT 1,
	opens INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS link_items (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	link_code TEXT NOT NULL REFERENCES links(code) ON DELETE CASCADE,
	position INTEGER NOT NULL,
	message_type TEXT NOT NULL,
	file_id TEXT NOT NULL DEFAULT '',
	text TEXT NOT NULL DEFAULT '',
	caption TEXT NOT NULL DEFAULT '',
	media_group_id TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS link_channels (
	link_code TEXT NOT NULL REFERENCES links(code) ON DELETE CASCADE,
	channel_id INTEGER NOT NULL REFERENCES channels(channel_id) ON DELETE CASCADE,
	PRIMARY KEY (link_code, channel_id)
);

CREATE TABLE IF NOT EXISTS scheduled_deletions (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	chat_id INTEGER NOT NULL,
	message_id INTEGER NOT NULL,
	delete_at DATETIME NOT NULL
);

CREATE TABLE IF NOT EXISTS settings (
	key TEXT PRIMARY KEY,
	value TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_link_items_code_pos ON link_items(link_code, position);
CREATE INDEX IF NOT EXISTS idx_scheduled_deletions_due ON scheduled_deletions(delete_at);
CREATE INDEX IF NOT EXISTS idx_users_last_active ON users(last_active_at);
`
	if _, err := s.db.Exec(schema); err != nil {
		return err
	}

	alters := []string{
		`ALTER TABLE channels ADD COLUMN requires_request INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE links ADD COLUMN title TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE links ADD COLUMN max_opens INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE links ADD COLUMN expires_at DATETIME`,
		`ALTER TABLE link_items ADD COLUMN media_group_id TEXT NOT NULL DEFAULT ''`,
	}
	for _, stmt := range alters {
		if _, err := s.db.Exec(stmt); err != nil {
			if !strings.Contains(strings.ToLower(err.Error()), "duplicate column name") {
				return err
			}
		}
	}

	_, err := s.db.Exec(
		`INSERT OR IGNORE INTO settings (key, value) VALUES (?, ?)`,
		SettingForceSubPrompt, DefaultForceSubPrompt,
	)
	return err
}

func (s *Store) SeedSuperAdmins(ctx context.Context, ids []int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	stmt, err := tx.PrepareContext(ctx, `INSERT OR IGNORE INTO admins (user_id, added_by) VALUES (?, 0)`)
	if err != nil {
		return err
	}
	defer stmt.Close()

	for _, id := range ids {
		if _, err := stmt.ExecContext(ctx, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}
