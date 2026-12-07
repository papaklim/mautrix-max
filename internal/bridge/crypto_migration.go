package bridge

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"os"
	"strings"

	_ "github.com/mattn/go-sqlite3"
)

type cryptoTableDef struct {
	name string
	cols []string
}

// migrateCryptoSQLiteToPostgres переносит все E2EE криптосессии и ключи из SQLite crypto.db в PostgreSQL.
// Если в PostgreSQL уже есть аккаунт или файл crypto.db отсутствует, миграция безопасно пропускается.
func migrateCryptoSQLiteToPostgres(ctx context.Context, sqlitePath string, pgDB *sql.DB) error {
	if _, err := os.Stat(sqlitePath); os.IsNotExist(err) {
		return nil
	}

	// Проверяем, есть ли уже аккаунт в PostgreSQL
	var accCount int
	err := pgDB.QueryRowContext(ctx, "SELECT count(*) FROM crypto_account").Scan(&accCount)
	if err == nil && accCount > 0 {
		log.Printf("[Crypto Migration] PostgreSQL already contains %d crypto account(s). Skipping crypto.db migration.", accCount)
		return nil
	}

	log.Printf("[Crypto Migration] Found legacy %s. Starting migration to PostgreSQL...", sqlitePath)

	sqliteDB, err := sql.Open("sqlite3", sqlitePath+"?_foreign_keys=off")
	if err != nil {
		return fmt.Errorf("failed to open sqlite crypto.db: %w", err)
	}
	defer sqliteDB.Close()

	tables := []cryptoTableDef{
		{"crypto_version", []string{"version", "compat"}},
		{"crypto_account", []string{"account_id", "device_id", "shared", "sync_token", "account", "key_backup_version"}},
		{"crypto_olm_message_hash", []string{"account_id", "received_at", "message_hash"}},
		{"crypto_olm_session", []string{"account_id", "session_id", "sender_key", "session", "created_at", "last_decrypted", "last_encrypted"}},
		{"crypto_message_index", []string{"session_id", "\"index\"", "event_id", "timestamp"}},
		{"crypto_tracked_user", []string{"user_id", "devices_outdated"}},
		{"crypto_device", []string{"user_id", "device_id", "identity_key", "signing_key", "trust", "deleted", "name"}},
		{"crypto_megolm_inbound_session", []string{"account_id", "session_id", "sender_key", "signing_key", "room_id", "session", "forwarding_chains", "withheld_code", "withheld_reason", "ratchet_safety", "received_at", "max_age", "max_messages", "is_scheduled", "key_backup_version", "key_source"}},
		{"crypto_megolm_outbound_session", []string{"account_id", "room_id", "session_id", "session", "shared", "max_messages", "message_count", "max_age", "created_at", "last_used"}},
		{"crypto_megolm_outbound_session_shared", []string{"user_id", "identity_key", "session_id"}},
		{"crypto_cross_signing_keys", []string{"user_id", "usage", "key", "first_seen_key"}},
		{"crypto_cross_signing_signatures", []string{"signed_user_id", "signed_key", "signer_user_id", "signer_key", "signature"}},
		{"crypto_secrets", []string{"account_id", "name", "secret"}},
	}

	tx, err := pgDB.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("failed to begin postgres tx: %w", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	totalMigrated := 0
	for _, td := range tables {
		var tableExists int
		_ = sqliteDB.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_master WHERE type='table' AND name=?", td.name).Scan(&tableExists)
		if tableExists == 0 {
			continue
		}

		count, err := copyCryptoTable(ctx, sqliteDB, tx, td.name, td.cols)
		if err != nil {
			return fmt.Errorf("migration of table %s failed: %w", td.name, err)
		}
		if count > 0 {
			log.Printf("[Crypto Migration] Copied %d row(s) into %s", count, td.name)
		}
		totalMigrated += count
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("failed to commit postgres migration tx: %w", err)
	}

	log.Printf("[Crypto Migration] Successfully migrated %d total records from %s to PostgreSQL.", totalMigrated, sqlitePath)

	_ = sqliteDB.Close()
	_ = os.Rename(sqlitePath, sqlitePath+".bak")
	if _, err := os.Stat(sqlitePath + "-wal"); err == nil {
		_ = os.Rename(sqlitePath+"-wal", sqlitePath+"-wal.bak")
	}
	if _, err := os.Stat(sqlitePath + "-shm"); err == nil {
		_ = os.Rename(sqlitePath+"-shm", sqlitePath+"-shm.bak")
	}

	return nil
}

func copyCryptoTable(ctx context.Context, sqliteDB *sql.DB, tx *sql.Tx, tableName string, cols []string) (int, error) {
	colList := strings.Join(cols, ", ")
	query := fmt.Sprintf("SELECT %s FROM %s", colList, tableName)
	rows, err := sqliteDB.QueryContext(ctx, query)
	if err != nil {
		return 0, err
	}
	defer rows.Close()

	placeholders := make([]string, len(cols))
	for i := range placeholders {
		placeholders[i] = fmt.Sprintf("$%d", i+1)
	}
	insertQuery := fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s) ON CONFLICT DO NOTHING",
		tableName, colList, strings.Join(placeholders, ", "))

	stmt, err := tx.PrepareContext(ctx, insertQuery)
	if err != nil {
		return 0, fmt.Errorf("prepare %s: %w", tableName, err)
	}
	defer stmt.Close()

	count := 0
	for rows.Next() {
		vals := make([]interface{}, len(cols))
		ptrs := make([]interface{}, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return count, fmt.Errorf("scan %s: %w", tableName, err)
		}
		if _, err := stmt.ExecContext(ctx, vals...); err != nil {
			return count, fmt.Errorf("insert %s: %w", tableName, err)
		}
		count++
	}

	return count, rows.Err()
}
