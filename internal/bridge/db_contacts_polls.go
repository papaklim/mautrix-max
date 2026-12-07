package bridge

import (
	"database/sql"
	"time"

	"maunium.net/go/mautrix/id"
)

// ----------------- Contact Profile Methods -----------------

func (d *Database) SaveContact(userID int64, name, avatarURL string) error {
	return d.SaveContactFull(userID, name, avatarURL, "")
}

func (d *Database) SaveContactFull(userID int64, name, avatarURL, avatarMXC string) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	var query string
	if d.dialect == "postgres" {
		query = `
		INSERT INTO contacts (user_id, display_name, avatar_url, avatar_mxc, updated_at)
		VALUES ($1, $2, $3, $4, CURRENT_TIMESTAMP)
		ON CONFLICT (user_id) DO UPDATE SET
			display_name = CASE WHEN EXCLUDED.display_name != '' THEN EXCLUDED.display_name ELSE contacts.display_name END,
			avatar_url = CASE WHEN EXCLUDED.avatar_url != '' THEN EXCLUDED.avatar_url ELSE contacts.avatar_url END,
			avatar_mxc = CASE WHEN EXCLUDED.avatar_mxc != '' THEN EXCLUDED.avatar_mxc ELSE contacts.avatar_mxc END,
			updated_at = CURRENT_TIMESTAMP;`
		_, err := d.db.Exec(query, userID, name, avatarURL, avatarMXC)
		return err
	} else {
		query = `
		INSERT INTO contacts (user_id, display_name, avatar_url, avatar_mxc, updated_at)
		VALUES (?, ?, ?, ?, CURRENT_TIMESTAMP)
		ON CONFLICT (user_id) DO UPDATE SET
			display_name = CASE WHEN excluded.display_name != '' THEN excluded.display_name ELSE contacts.display_name END,
			avatar_url = CASE WHEN excluded.avatar_url != '' THEN excluded.avatar_url ELSE contacts.avatar_url END,
			avatar_mxc = CASE WHEN excluded.avatar_mxc != '' THEN excluded.avatar_mxc ELSE contacts.avatar_mxc END,
			updated_at = CURRENT_TIMESTAMP;`
		_, err := d.db.Exec(query, userID, name, avatarURL, avatarMXC)
		return err
	}
}

func (d *Database) SaveContactAvatarMXC(userID int64, avatarMXC string) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	var query string
	if d.dialect == "postgres" {
		query = `
		INSERT INTO contacts (user_id, avatar_mxc, updated_at)
		VALUES ($1, $2, CURRENT_TIMESTAMP)
		ON CONFLICT (user_id) DO UPDATE SET
			avatar_mxc = EXCLUDED.avatar_mxc,
			updated_at = CURRENT_TIMESTAMP;`
		_, err := d.db.Exec(query, userID, avatarMXC)
		return err
	} else {
		query = `
		INSERT INTO contacts (user_id, avatar_mxc, updated_at)
		VALUES (?, ?, CURRENT_TIMESTAMP)
		ON CONFLICT (user_id) DO UPDATE SET
			avatar_mxc = excluded.avatar_mxc,
			updated_at = CURRENT_TIMESTAMP;`
		_, err := d.db.Exec(query, userID, avatarMXC)
		return err
	}
}

func (d *Database) GetContact(userID int64) (string, string, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()

	query := `SELECT display_name, avatar_url FROM contacts WHERE user_id = $1`
	if d.dialect == "sqlite3" {
		query = `SELECT display_name, avatar_url FROM contacts WHERE user_id = ?`
	}

	var name, avatar string
	err := d.db.QueryRow(query, userID).Scan(&name, &avatar)
	if err == sql.ErrNoRows {
		return "", "", nil
	}
	return name, avatar, err
}

func (d *Database) GetContactAvatarMXC(userID int64) (string, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()

	query := `SELECT COALESCE(avatar_mxc, '') FROM contacts WHERE user_id = $1`
	if d.dialect == "sqlite3" {
		query = `SELECT COALESCE(avatar_mxc, '') FROM contacts WHERE user_id = ?`
	}

	var avatarMXC string
	err := d.db.QueryRow(query, userID).Scan(&avatarMXC)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return avatarMXC, err
}

type ContactEntry struct {
	UserID            int64
	DisplayName       string
	AvatarURL         string
	AvatarMXC         string
	PresenceStatus    int64
	LastSeen          time.Time
	PresenceUpdatedAt time.Time
}

func (d *Database) GetAllContacts() (map[int64]ContactEntry, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()

	query := `SELECT user_id, display_name, avatar_url, COALESCE(avatar_mxc, ''), COALESCE(presence_status, 0), last_seen, presence_updated_at FROM contacts`
	rows, err := d.db.Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	res := make(map[int64]ContactEntry)
	for rows.Next() {
		var c ContactEntry
		var rawSeen, rawUpdated sql.NullTime
		if err := rows.Scan(&c.UserID, &c.DisplayName, &c.AvatarURL, &c.AvatarMXC, &c.PresenceStatus, &rawSeen, &rawUpdated); err == nil {
			if rawSeen.Valid {
				c.LastSeen = rawSeen.Time
			}
			if rawUpdated.Valid {
				c.PresenceUpdatedAt = rawUpdated.Time
			}
			res[c.UserID] = c
		}
	}
	return res, rows.Err()
}

func (d *Database) SaveContactPresence(userID int64, status int64, seen, updatedAt time.Time) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	var seenVal, updatedVal interface{}
	if !seen.IsZero() {
		seenVal = seen
	}
	if !updatedAt.IsZero() {
		updatedVal = updatedAt
	} else {
		updatedVal = time.Now()
	}

	if d.dialect == "postgres" {
		query := `
		INSERT INTO contacts (user_id, presence_status, last_seen, presence_updated_at, updated_at)
		VALUES ($1, $2, $3, $4, CURRENT_TIMESTAMP)
		ON CONFLICT (user_id) DO UPDATE SET
			presence_status = EXCLUDED.presence_status,
			last_seen = COALESCE(EXCLUDED.last_seen, contacts.last_seen),
			presence_updated_at = EXCLUDED.presence_updated_at,
			updated_at = CURRENT_TIMESTAMP;`
		_, err := d.db.Exec(query, userID, status, seenVal, updatedVal)
		return err
	} else {
		query := `
		INSERT INTO contacts (user_id, presence_status, last_seen, presence_updated_at, updated_at)
		VALUES (?, ?, ?, ?, CURRENT_TIMESTAMP)
		ON CONFLICT (user_id) DO UPDATE SET
			presence_status = excluded.presence_status,
			last_seen = COALESCE(excluded.last_seen, contacts.last_seen),
			presence_updated_at = excluded.presence_updated_at,
			updated_at = CURRENT_TIMESTAMP;`
		_, err := d.db.Exec(query, userID, status, seenVal, updatedVal)
		return err
	}
}

func (d *Database) GetContactPresence(userID int64) (status int64, seen time.Time, updatedAt time.Time, err error) {
	d.mu.RLock()
	defer d.mu.RUnlock()

	query := `SELECT COALESCE(presence_status, 0), last_seen, presence_updated_at FROM contacts WHERE user_id = $1`
	if d.dialect == "sqlite3" {
		query = `SELECT COALESCE(presence_status, 0), last_seen, presence_updated_at FROM contacts WHERE user_id = ?`
	}

	var rawSeen, rawUpdated sql.NullTime
	err = d.db.QueryRow(query, userID).Scan(&status, &rawSeen, &rawUpdated)
	if err == sql.ErrNoRows {
		return 0, time.Time{}, time.Time{}, nil
	}
	if err != nil {
		return 0, time.Time{}, time.Time{}, err
	}
	if rawSeen.Valid {
		seen = rawSeen.Time
	}
	if rawUpdated.Valid {
		updatedAt = rawUpdated.Time
	}
	return status, seen, updatedAt, nil
}

// ----------------- Active Polls Methods -----------------

func (d *Database) SaveActivePoll(item ActivePollItem) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	lastSeen := item.LastSeen
	if lastSeen.IsZero() {
		lastSeen = time.Now()
	}

	var query string
	if d.dialect == "postgres" {
		query = `
		INSERT INTO active_polls (message_id, chat_id, poll_id, sender_id, matrix_event_id, last_seen)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (message_id) DO UPDATE SET
			chat_id = EXCLUDED.chat_id,
			poll_id = EXCLUDED.poll_id,
			sender_id = EXCLUDED.sender_id,
			matrix_event_id = CASE WHEN EXCLUDED.matrix_event_id != '' THEN EXCLUDED.matrix_event_id ELSE active_polls.matrix_event_id END,
			last_seen = EXCLUDED.last_seen;`
	} else {
		query = `
		INSERT INTO active_polls (message_id, chat_id, poll_id, sender_id, matrix_event_id, last_seen)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (message_id) DO UPDATE SET
			chat_id = excluded.chat_id,
			poll_id = excluded.poll_id,
			sender_id = excluded.sender_id,
			matrix_event_id = CASE WHEN excluded.matrix_event_id != '' THEN excluded.matrix_event_id ELSE active_polls.matrix_event_id END,
			last_seen = excluded.last_seen;`
	}
	_, err := d.db.Exec(query, item.MessageID, item.ChatID, item.PollID, item.SenderID, string(item.EventID), lastSeen)
	return err
}

func (d *Database) DeleteActivePoll(messageID int64) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	query := `DELETE FROM active_polls WHERE message_id = $1`
	if d.dialect == "sqlite3" {
		query = `DELETE FROM active_polls WHERE message_id = ?`
	}
	_, err := d.db.Exec(query, messageID)
	return err
}

func (d *Database) GetAllActivePolls() ([]ActivePollItem, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()

	query := `SELECT message_id, chat_id, poll_id, sender_id, matrix_event_id, last_seen FROM active_polls`
	rows, err := d.db.Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []ActivePollItem
	for rows.Next() {
		var item ActivePollItem
		var evtID string
		if err := rows.Scan(&item.MessageID, &item.ChatID, &item.PollID, &item.SenderID, &evtID, &item.LastSeen); err != nil {
			continue
		}
		item.EventID = id.EventID(evtID)
		list = append(list, item)
	}
	return list, rows.Err()
}
