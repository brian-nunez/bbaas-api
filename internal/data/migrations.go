package data

import (
	"context"
	"database/sql"
	"fmt"
)

var schemaMigrations = []string{
	`CREATE TABLE IF NOT EXISTS users (
		id TEXT PRIMARY KEY,
		email TEXT NOT NULL UNIQUE,
		password_hash TEXT NOT NULL,
		role TEXT NOT NULL DEFAULT 'user',
		created_at TIMESTAMP NOT NULL,
		updated_at TIMESTAMP NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS sessions (
		id TEXT PRIMARY KEY,
		user_id TEXT NOT NULL,
		token_hash TEXT NOT NULL UNIQUE,
		expires_at TIMESTAMP NOT NULL,
		created_at TIMESTAMP NOT NULL,
		FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
	)`,
	`CREATE TABLE IF NOT EXISTS applications (
		id TEXT PRIMARY KEY,
		owner_user_id TEXT NOT NULL,
		name TEXT NOT NULL,
		description TEXT NOT NULL,
		github_link TEXT NOT NULL,
		domain TEXT NOT NULL,
		created_at TIMESTAMP NOT NULL,
		updated_at TIMESTAMP NOT NULL,
		FOREIGN KEY (owner_user_id) REFERENCES users(id) ON DELETE CASCADE
	)`,
	`CREATE TABLE IF NOT EXISTS api_keys (
		id TEXT PRIMARY KEY,
		application_id TEXT NOT NULL,
		name TEXT NOT NULL,
		key_prefix TEXT NOT NULL,
		key_hash TEXT NOT NULL UNIQUE,
		can_read INTEGER NOT NULL,
		can_write INTEGER NOT NULL,
		can_delete INTEGER NOT NULL,
		created_at TIMESTAMP NOT NULL,
		last_used_at TIMESTAMP,
		revoked_at TIMESTAMP,
		FOREIGN KEY (application_id) REFERENCES applications(id) ON DELETE CASCADE
	)`,
	`CREATE TABLE IF NOT EXISTS browser_sessions (
		id TEXT PRIMARY KEY,
		application_id TEXT NOT NULL,
		external_browser_id TEXT NOT NULL UNIQUE,
		status TEXT NOT NULL,
		cdp_url TEXT NOT NULL,
		cdp_http_url TEXT NOT NULL,
		headless INTEGER NOT NULL,
		spawn_task_process_id TEXT,
		spawned_by_worker_id INTEGER,
		created_at TIMESTAMP NOT NULL,
		last_active_at TIMESTAMP NOT NULL,
		idle_timeout_seconds INTEGER NOT NULL,
		expires_at TIMESTAMP NOT NULL,
		closed_at TIMESTAMP,
		FOREIGN KEY (application_id) REFERENCES applications(id) ON DELETE CASCADE,
		CHECK(status IN ('RUNNING', 'COMPLETED'))
	)`,
	`CREATE TABLE IF NOT EXISTS browser_recordings (
		id TEXT PRIMARY KEY,
		application_id TEXT NOT NULL,
		external_browser_id TEXT NOT NULL,
		recording_id TEXT NOT NULL,
		status TEXT NOT NULL,
		action_count INTEGER NOT NULL DEFAULT 0,
		created_at TIMESTAMP NOT NULL,
		started_at TIMESTAMP NOT NULL,
		stopped_at TIMESTAMP,
		updated_at TIMESTAMP NOT NULL,
		FOREIGN KEY (application_id) REFERENCES applications(id) ON DELETE CASCADE,
		FOREIGN KEY (external_browser_id) REFERENCES browser_sessions(external_browser_id) ON DELETE CASCADE,
		UNIQUE(application_id, external_browser_id, recording_id),
		CHECK(status IN ('recording', 'stopped'))
	)`,
	`CREATE TABLE IF NOT EXISTS browser_live_sessions (
		id TEXT PRIMARY KEY,
		session_id TEXT NOT NULL UNIQUE,
		application_id TEXT NOT NULL,
		external_browser_id TEXT NOT NULL,
		start_url TEXT,
		redirect_url TEXT NOT NULL,
		recording_id TEXT,
		status TEXT NOT NULL,
		redaction_mode TEXT NOT NULL,
		include_scroll INTEGER NOT NULL,
		include_keys INTEGER NOT NULL,
		created_at TIMESTAMP NOT NULL,
		decision_at TIMESTAMP NOT NULL,
		expires_at TIMESTAMP NOT NULL,
		started_at TIMESTAMP,
		submitted_at TIMESTAMP,
		completed_at TIMESTAMP,
		replay_executed_actions INTEGER,
		replay_failed_actions INTEGER,
		replay_error TEXT,
		last_error TEXT,
		FOREIGN KEY (application_id) REFERENCES applications(id) ON DELETE CASCADE,
		FOREIGN KEY (external_browser_id) REFERENCES browser_sessions(external_browser_id) ON DELETE CASCADE,
		CHECK(status IN ('pending', 'recording', 'submitted', 'accepted', 'declined', 'expired'))
	)`,
	`CREATE INDEX IF NOT EXISTS idx_sessions_user_id ON sessions(user_id)`,
	`CREATE INDEX IF NOT EXISTS idx_sessions_token_hash ON sessions(token_hash)`,
	`CREATE INDEX IF NOT EXISTS idx_applications_owner_user_id ON applications(owner_user_id)`,
	`CREATE INDEX IF NOT EXISTS idx_api_keys_application_id ON api_keys(application_id)`,
	`CREATE INDEX IF NOT EXISTS idx_api_keys_key_hash ON api_keys(key_hash)`,
	`CREATE INDEX IF NOT EXISTS idx_browser_sessions_application_id ON browser_sessions(application_id)`,
	`CREATE INDEX IF NOT EXISTS idx_browser_sessions_status ON browser_sessions(status)`,
	`CREATE INDEX IF NOT EXISTS idx_browser_recordings_application_browser ON browser_recordings(application_id, external_browser_id)`,
	`CREATE INDEX IF NOT EXISTS idx_browser_recordings_recording_id ON browser_recordings(recording_id)`,
	`CREATE INDEX IF NOT EXISTS idx_browser_live_sessions_application_id ON browser_live_sessions(application_id)`,
	`CREATE INDEX IF NOT EXISTS idx_browser_live_sessions_external_browser_id ON browser_live_sessions(external_browser_id)`,
	`CREATE INDEX IF NOT EXISTS idx_browser_live_sessions_session_id ON browser_live_sessions(session_id)`,
}

func RunMigrations(ctx context.Context, db *sql.DB) error {
	for migrationIndex, statement := range schemaMigrations {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("execute migration %d: %w", migrationIndex+1, err)
		}
	}

	return nil
}
