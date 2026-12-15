-- LinkFlow server schema. Times are stored as UTC text "YYYY-MM-DD HH:MM:SS"
-- (the same shape the old WordPress plugin returned, so the app sees no change).

CREATE TABLE users (
	id            INTEGER PRIMARY KEY AUTOINCREMENT,
	google_sub    TEXT UNIQUE,
	email         TEXT NOT NULL UNIQUE COLLATE NOCASE,
	display_name  TEXT NOT NULL DEFAULT '',
	avatar_url    TEXT NOT NULL DEFAULT '',
	created_at    TEXT NOT NULL,
	last_login_at TEXT
);

-- Desktop device tokens: only the SHA-256 hash of the raw token is kept.
CREATE TABLE devices (
	id           INTEGER PRIMARY KEY AUTOINCREMENT,
	user_id      INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	label        TEXT NOT NULL,
	token_hash   TEXT NOT NULL UNIQUE,
	created_at   TEXT NOT NULL,
	last_used_at TEXT NOT NULL,
	expires_at   TEXT
);
CREATE INDEX devices_user ON devices(user_id);

-- Browser sign-ins for the online version (cookie holds the raw token, this table its hash).
CREATE TABLE web_sessions (
	token_hash TEXT PRIMARY KEY,
	user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	csrf       TEXT NOT NULL,
	created_at TEXT NOT NULL,
	expires_at TEXT NOT NULL
);
CREATE INDEX web_sessions_user ON web_sessions(user_id);

CREATE TABLE workspaces (
	user_id    INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
	workspace  TEXT NOT NULL,
	version    INTEGER NOT NULL DEFAULT 1,
	updated_at TEXT NOT NULL
);

CREATE TABLE workspace_revisions (
	id         INTEGER PRIMARY KEY AUTOINCREMENT,
	user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	version    INTEGER NOT NULL,
	workspace  TEXT NOT NULL,
	created_at TEXT NOT NULL
);
CREATE INDEX workspace_revisions_user_version ON workspace_revisions(user_id, version);
