package db

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

var ErrNotFound = errors.New("record not found")

func (s *Store) IsAdmin(ctx context.Context, userID int64) (bool, error) {
	var exists int
	err := s.db.QueryRowContext(ctx, `SELECT 1 FROM admins WHERE user_id = ?`, userID).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

func (s *Store) AddAdmin(ctx context.Context, userID, addedBy int64) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT OR IGNORE INTO admins (user_id, added_by) VALUES (?, ?)`,
		userID, addedBy,
	)
	return err
}

func (s *Store) RemoveAdmin(ctx context.Context, userID int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM admins WHERE user_id = ?`, userID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) ListAdmins(ctx context.Context) ([]Admin, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT user_id, added_by, added_at FROM admins ORDER BY added_at ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var admins []Admin
	for rows.Next() {
		var a Admin
		if err := rows.Scan(&a.UserID, &a.AddedBy, &a.AddedAt); err != nil {
			return nil, err
		}
		admins = append(admins, a)
	}
	return admins, rows.Err()
}

func (s *Store) UpsertUser(ctx context.Context, userID int64, username, firstName string) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO users (user_id, username, first_name, is_active, joined_at, last_active_at)
		VALUES (?, ?, ?, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
		ON CONFLICT(user_id) DO UPDATE SET
			username = excluded.username,
			first_name = excluded.first_name,
			is_active = 1,
			last_active_at = CURRENT_TIMESTAMP
	`, userID, username, firstName)
	return err
}

func (s *Store) MarkUserInactive(ctx context.Context, userID int64) error {
	_, err := s.db.ExecContext(ctx, `UPDATE users SET is_active = 0 WHERE user_id = ?`, userID)
	return err
}

func (s *Store) ListActiveUserIDs(ctx context.Context) ([]int64, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT user_id FROM users WHERE is_active = 1`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (s *Store) UpsertChannel(ctx context.Context, ch Channel) error {
	active := 0
	if ch.IsActive {
		active = 1
	}
	req := 0
	if ch.RequiresRequest {
		req = 1
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO channels (channel_id, title, invite_link, requires_request, is_active, added_by)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(channel_id) DO UPDATE SET
			title = excluded.title,
			invite_link = excluded.invite_link,
			requires_request = excluded.requires_request,
			is_active = excluded.is_active
	`, ch.ChannelID, ch.Title, ch.InviteLink, req, active, ch.AddedBy)
	return err
}

func (s *Store) ListChannels(ctx context.Context, onlyActive bool) ([]Channel, error) {
	query := `SELECT channel_id, title, invite_link, requires_request, is_active, added_by, added_at FROM channels`
	if onlyActive {
		query += ` WHERE is_active = 1`
	}
	query += ` ORDER BY added_at ASC`

	rows, err := s.db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var channels []Channel
	for rows.Next() {
		var c Channel
		var req, active int
		if err := rows.Scan(&c.ChannelID, &c.Title, &c.InviteLink, &req, &active, &c.AddedBy, &c.AddedAt); err != nil {
			return nil, err
		}
		c.RequiresRequest = req == 1
		c.IsActive = active == 1
		channels = append(channels, c)
	}
	return channels, rows.Err()
}

func (s *Store) GetChannel(ctx context.Context, channelID int64) (*Channel, error) {
	var c Channel
	var req, active int
	err := s.db.QueryRowContext(ctx,
		`SELECT channel_id, title, invite_link, requires_request, is_active, added_by, added_at FROM channels WHERE channel_id = ?`,
		channelID,
	).Scan(&c.ChannelID, &c.Title, &c.InviteLink, &req, &active, &c.AddedBy, &c.AddedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	c.RequiresRequest = req == 1
	c.IsActive = active == 1
	return &c, nil
}

func (s *Store) ToggleChannel(ctx context.Context, channelID int64) (bool, error) {
	_, err := s.db.ExecContext(ctx, `UPDATE channels SET is_active = 1 - is_active WHERE channel_id = ?`, channelID)
	if err != nil {
		return false, err
	}
	ch, err := s.GetChannel(ctx, channelID)
	if err != nil {
		return false, err
	}
	return ch.IsActive, nil
}

func (s *Store) DeleteChannel(ctx context.Context, channelID int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM channels WHERE channel_id = ?`, channelID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) CreateLink(ctx context.Context, link Link, items []LinkItem, channelIDs []int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	protect := 0
	if link.ProtectContent {
		protect = 1
	}
	active := 0
	if link.IsActive {
		active = 1
	}

	var exp any
	if link.ExpiresAt != nil {
		exp = link.ExpiresAt.UTC()
	}

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO links (code, title, protect_content, auto_delete_minutes, max_opens, expires_at, created_by, is_active)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
	`, link.Code, link.Title, protect, link.AutoDeleteMinutes, link.MaxOpens, exp, link.CreatedBy, active); err != nil {
		return err
	}

	itemStmt, err := tx.PrepareContext(ctx, `
		INSERT INTO link_items (link_code, position, message_type, file_id, text, caption, media_group_id)
		VALUES (?, ?, ?, ?, ?, ?, ?)
	`)
	if err != nil {
		return err
	}
	defer itemStmt.Close()

	for i, it := range items {
		if _, err := itemStmt.ExecContext(ctx, link.Code, i, it.MessageType, it.FileID, it.Text, it.Caption, it.MediaGroupID); err != nil {
			return err
		}
	}

	if len(channelIDs) > 0 {
		chStmt, err := tx.PrepareContext(ctx, `INSERT OR IGNORE INTO link_channels (link_code, channel_id) VALUES (?, ?)`)
		if err != nil {
			return err
		}
		defer chStmt.Close()

		for _, cid := range channelIDs {
			if _, err := chStmt.ExecContext(ctx, link.Code, cid); err != nil {
				return err
			}
		}
	}

	return tx.Commit()
}

func (s *Store) AppendLinkItems(ctx context.Context, code string, items []LinkItem) error {
	if len(items) == 0 {
		return nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var nextPos int
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(position), -1) + 1 FROM link_items WHERE link_code = ?`, code).Scan(&nextPos); err != nil {
		return err
	}

	stmt, err := tx.PrepareContext(ctx, `
		INSERT INTO link_items (link_code, position, message_type, file_id, text, caption, media_group_id)
		VALUES (?, ?, ?, ?, ?, ?, ?)
	`)
	if err != nil {
		return err
	}
	defer stmt.Close()

	for i, it := range items {
		if _, err := stmt.ExecContext(ctx, code, nextPos+i, it.MessageType, it.FileID, it.Text, it.Caption, it.MediaGroupID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) GetLink(ctx context.Context, code string) (*Link, error) {
	var l Link
	var protect, active int
	var exp sql.NullTime
	err := s.db.QueryRowContext(ctx, `
		SELECT l.code, l.title, l.protect_content, l.auto_delete_minutes, l.max_opens, l.expires_at, l.created_by, l.created_at, l.is_active, l.opens,
		       (SELECT COUNT(*) FROM link_items li WHERE li.link_code = l.code)
		FROM links l
		WHERE l.code = ?
	`, code).Scan(&l.Code, &l.Title, &protect, &l.AutoDeleteMinutes, &l.MaxOpens, &exp, &l.CreatedBy, &l.CreatedAt, &active, &l.Opens, &l.ItemCount)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	l.ProtectContent = protect == 1
	l.IsActive = active == 1
	if exp.Valid {
		t := exp.Time
		l.ExpiresAt = &t
	}
	return &l, nil
}

func (s *Store) GetLinkItems(ctx context.Context, code string) ([]LinkItem, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, link_code, position, message_type, file_id, text, caption, media_group_id
		FROM link_items
		WHERE link_code = ?
		ORDER BY position ASC
	`, code)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var items []LinkItem
	for rows.Next() {
		var it LinkItem
		if err := rows.Scan(&it.ID, &it.LinkCode, &it.Position, &it.MessageType, &it.FileID, &it.Text, &it.Caption, &it.MediaGroupID); err != nil {
			return nil, err
		}
		items = append(items, it)
	}
	return items, rows.Err()
}

func (s *Store) GetLinkChannels(ctx context.Context, code string) ([]Channel, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT c.channel_id, c.title, c.invite_link, c.requires_request, c.is_active, c.added_by, c.added_at
		FROM channels c
		INNER JOIN link_channels lc ON lc.channel_id = c.channel_id
		WHERE lc.link_code = ? AND c.is_active = 1
		ORDER BY c.added_at ASC
	`, code)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var channels []Channel
	for rows.Next() {
		var c Channel
		var req, active int
		if err := rows.Scan(&c.ChannelID, &c.Title, &c.InviteLink, &req, &active, &c.AddedBy, &c.AddedAt); err != nil {
			return nil, err
		}
		c.RequiresRequest = req == 1
		c.IsActive = active == 1
		channels = append(channels, c)
	}
	return channels, rows.Err()
}

func (s *Store) SaveJoinRequest(ctx context.Context, channelID, userID int64) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO join_requests (channel_id, user_id, requested_at)
		VALUES (?, ?, CURRENT_TIMESTAMP)
		ON CONFLICT(channel_id, user_id) DO UPDATE SET requested_at = CURRENT_TIMESTAMP
	`, channelID, userID)
	return err
}

func (s *Store) HasJoinRequest(ctx context.Context, channelID, userID int64) (bool, error) {
	var exists int
	err := s.db.QueryRowContext(ctx,
		`SELECT 1 FROM join_requests WHERE channel_id = ? AND user_id = ?`,
		channelID, userID,
	).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

func (s *Store) ListLinks(ctx context.Context, limit, offset int) ([]Link, int, error) {
	var total int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM links`).Scan(&total); err != nil {
		return nil, 0, err
	}

	rows, err := s.db.QueryContext(ctx, `
		SELECT l.code, l.title, l.protect_content, l.auto_delete_minutes, l.max_opens, l.expires_at, l.created_by, l.created_at, l.is_active, l.opens,
		       (SELECT COUNT(*) FROM link_items li WHERE li.link_code = l.code)
		FROM links l
		ORDER BY l.created_at DESC
		LIMIT ? OFFSET ?
	`, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var links []Link
	for rows.Next() {
		var l Link
		var protect, active int
		var exp sql.NullTime
		if err := rows.Scan(&l.Code, &l.Title, &protect, &l.AutoDeleteMinutes, &l.MaxOpens, &exp, &l.CreatedBy, &l.CreatedAt, &active, &l.Opens, &l.ItemCount); err != nil {
			return nil, 0, err
		}
		l.ProtectContent = protect == 1
		l.IsActive = active == 1
		if exp.Valid {
			t := exp.Time
			l.ExpiresAt = &t
		}
		links = append(links, l)
	}
	return links, total, rows.Err()
}

func (s *Store) UpdateLinkMaxOpens(ctx context.Context, code string, maxOpens int64) error {
	_, err := s.db.ExecContext(ctx, `UPDATE links SET max_opens = ? WHERE code = ?`, maxOpens, code)
	return err
}

func (s *Store) UpdateLinkExpiry(ctx context.Context, code string, expiresAt *time.Time) error {
	var exp any
	if expiresAt != nil {
		exp = expiresAt.UTC()
	}
	_, err := s.db.ExecContext(ctx, `UPDATE links SET expires_at = ? WHERE code = ?`, exp, code)
	return err
}

func (s *Store) IncrementLinkOpens(ctx context.Context, code string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE links SET opens = opens + 1 WHERE code = ?`, code)
	return err
}

func (s *Store) ToggleLinkProtect(ctx context.Context, code string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE links SET protect_content = 1 - protect_content WHERE code = ?`, code)
	return err
}

func (s *Store) ToggleLinkActive(ctx context.Context, code string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE links SET is_active = 1 - is_active WHERE code = ?`, code)
	return err
}

func (s *Store) UpdateLinkAutoDelete(ctx context.Context, code string, minutes int) error {
	_, err := s.db.ExecContext(ctx, `UPDATE links SET auto_delete_minutes = ? WHERE code = ?`, minutes, code)
	return err
}

func (s *Store) SetLinkChannels(ctx context.Context, code string, channelIDs []int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, `DELETE FROM link_channels WHERE link_code = ?`, code); err != nil {
		return err
	}
	if len(channelIDs) > 0 {
		stmt, err := tx.PrepareContext(ctx, `INSERT OR IGNORE INTO link_channels (link_code, channel_id) VALUES (?, ?)`)
		if err != nil {
			return err
		}
		defer stmt.Close()
		for _, cid := range channelIDs {
			if _, err := stmt.ExecContext(ctx, code, cid); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

func (s *Store) ToggleLinkChannel(ctx context.Context, code string, channelID int64) (bool, error) {
	var exists int
	err := s.db.QueryRowContext(ctx,
		`SELECT 1 FROM link_channels WHERE link_code = ? AND channel_id = ?`,
		code, channelID,
	).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		_, err = s.db.ExecContext(ctx,
			`INSERT INTO link_channels (link_code, channel_id) VALUES (?, ?)`,
			code, channelID,
		)
		return true, err
	}
	if err != nil {
		return false, err
	}
	_, err = s.db.ExecContext(ctx,
		`DELETE FROM link_channels WHERE link_code = ? AND channel_id = ?`,
		code, channelID,
	)
	return false, err
}

func (s *Store) DeleteLink(ctx context.Context, code string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM links WHERE code = ?`, code)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) AddScheduledDeletions(ctx context.Context, chatID int64, messageIDs []int64, deleteAt time.Time) error {
	if len(messageIDs) == 0 {
		return nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	stmt, err := tx.PrepareContext(ctx, `INSERT INTO scheduled_deletions (chat_id, message_id, delete_at) VALUES (?, ?, ?)`)
	if err != nil {
		return err
	}
	defer stmt.Close()

	ts := deleteAt.UTC()
	for _, msgID := range messageIDs {
		if _, err := stmt.ExecContext(ctx, chatID, msgID, ts); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) GetDueDeletions(ctx context.Context, now time.Time, limit int) ([]ScheduledDeletion, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, chat_id, message_id, delete_at
		FROM scheduled_deletions
		WHERE delete_at <= ?
		ORDER BY delete_at ASC
		LIMIT ?
	`, now.UTC(), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []ScheduledDeletion
	for rows.Next() {
		var d ScheduledDeletion
		if err := rows.Scan(&d.ID, &d.ChatID, &d.MessageID, &d.DeleteAt); err != nil {
			return nil, err
		}
		list = append(list, d)
	}
	return list, rows.Err()
}

func (s *Store) DeleteScheduledDeletions(ctx context.Context, ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	stmt, err := tx.PrepareContext(ctx, `DELETE FROM scheduled_deletions WHERE id = ?`)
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

func (s *Store) GetSetting(ctx context.Context, key string) (string, error) {
	var val string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, key).Scan(&val)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return val, err
}

func (s *Store) SetSetting(ctx context.Context, key, value string) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO settings (key, value) VALUES (?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value
	`, key, value)
	return err
}

func (s *Store) GetStats(ctx context.Context) (Stats, error) {
	var st Stats
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&st.TotalUsers); err != nil {
		return st, err
	}
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users WHERE is_active = 1`).Scan(&st.ActiveUsers); err != nil {
		return st, err
	}
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users WHERE last_active_at >= datetime('now', '-1 day')`).Scan(&st.ActiveToday); err != nil {
		return st, err
	}
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM links`).Scan(&st.TotalLinks); err != nil {
		return st, err
	}
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM channels`).Scan(&st.TotalChannels); err != nil {
		return st, err
	}
	if err := s.db.QueryRowContext(ctx, `SELECT COALESCE(SUM(opens), 0) FROM links`).Scan(&st.TotalUnlocks); err != nil {
		return st, err
	}
	return st, nil
}
