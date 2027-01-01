package bridge

import (
	"database/sql"

	"maunium.net/go/mautrix/id"
)

func (d *Database) SaveMessageMapping(maxMsgID int64, roomID id.RoomID, matrixEventID id.EventID, chatID int64, senderMXID id.UserID) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	var query string
	if d.dialect == "postgres" {
		query = `
		INSERT INTO message_mappings (max_msg_id, room_id, matrix_event_id, chat_id, sender_mxid)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (max_msg_id, room_id) DO UPDATE SET
			matrix_event_id = EXCLUDED.matrix_event_id,
			chat_id = EXCLUDED.chat_id,
			sender_mxid = EXCLUDED.sender_mxid;`
		_, err := d.db.Exec(query, maxMsgID, string(roomID), string(matrixEventID), chatID, string(senderMXID))
		return err
	} else {
		query = `
		INSERT INTO message_mappings (max_msg_id, room_id, matrix_event_id, chat_id, sender_mxid)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (max_msg_id, room_id) DO UPDATE SET
			matrix_event_id = excluded.matrix_event_id,
			chat_id = excluded.chat_id,
			sender_mxid = excluded.sender_mxid;`
		_, err := d.db.Exec(query, maxMsgID, string(roomID), string(matrixEventID), chatID, string(senderMXID))
		return err
	}
}

func (d *Database) GetEventIDForMaxMsgID(maxMsgID int64, roomID id.RoomID) (id.EventID, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()

	var query string
	var err error
	var evtID string
	if roomID != "" {
		query = `SELECT matrix_event_id FROM message_mappings WHERE max_msg_id = $1 AND room_id = $2 LIMIT 1`
		if d.dialect == "sqlite3" {
			query = `SELECT matrix_event_id FROM message_mappings WHERE max_msg_id = ? AND room_id = ? LIMIT 1`
		}
		err = d.db.QueryRow(query, maxMsgID, string(roomID)).Scan(&evtID)
	} else {
		query = `SELECT matrix_event_id FROM message_mappings WHERE max_msg_id = $1 ORDER BY created_at DESC LIMIT 1`
		if d.dialect == "sqlite3" {
			query = `SELECT matrix_event_id FROM message_mappings WHERE max_msg_id = ? ORDER BY created_at DESC LIMIT 1`
		}
		err = d.db.QueryRow(query, maxMsgID).Scan(&evtID)
	}
	if err == sql.ErrNoRows {
		return "", nil
	} else if err != nil {
		return "", err
	}
	return id.EventID(evtID), nil
}

func (d *Database) GetRoomIDForMaxMsgID(maxMsgID int64) (id.RoomID, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()

	query := `SELECT room_id FROM message_mappings WHERE max_msg_id = $1 ORDER BY created_at DESC LIMIT 1`
	if d.dialect == "sqlite3" {
		query = `SELECT room_id FROM message_mappings WHERE max_msg_id = ? ORDER BY created_at DESC LIMIT 1`
	}
	var rID string
	err := d.db.QueryRow(query, maxMsgID).Scan(&rID)
	if err == sql.ErrNoRows {
		return "", nil
	} else if err != nil {
		return "", err
	}
	return id.RoomID(rID), nil
}

func (d *Database) GetMaxMsgIDForEventID(matrixEventID id.EventID) (int64, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()

	query := `SELECT max_msg_id FROM message_mappings WHERE matrix_event_id = $1 LIMIT 1`
	if d.dialect == "sqlite3" {
		query = `SELECT max_msg_id FROM message_mappings WHERE matrix_event_id = ? LIMIT 1`
	}

	var maxMsgID int64
	err := d.db.QueryRow(query, string(matrixEventID)).Scan(&maxMsgID)
	if err == sql.ErrNoRows {
		return 0, nil
	} else if err != nil {
		return 0, err
	}
	return maxMsgID, nil
}

// GetRecentMaxMsgIDsForRoom returns up to limit most recent MAX message IDs mapped to roomID.
func (d *Database) GetRecentMaxMsgIDsForRoom(roomID id.RoomID, limit int) ([]int64, error) {
	if roomID == "" || limit <= 0 {
		return nil, nil
	}
	d.mu.RLock()
	defer d.mu.RUnlock()

	query := `SELECT max_msg_id FROM message_mappings WHERE room_id = $1 ORDER BY max_msg_id DESC LIMIT $2`
	if d.dialect == "sqlite3" {
		query = `SELECT max_msg_id FROM message_mappings WHERE room_id = ? ORDER BY max_msg_id DESC LIMIT ?`
	}

	rows, err := d.db.Query(query, string(roomID), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var ids []int64
	for rows.Next() {
		var mid int64
		if scanErr := rows.Scan(&mid); scanErr == nil && mid > 0 {
			ids = append(ids, mid)
		}
	}
	return ids, rows.Err()
}
