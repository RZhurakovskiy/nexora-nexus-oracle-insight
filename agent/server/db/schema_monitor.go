package db

const SchemaSQL = `
CREATE TABLE IF NOT EXISTS users (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    login TEXT NOT NULL UNIQUE,
    password_hash TEXT NOT NULL,
    role TEXT NOT NULL CHECK (role IN ('admin', 'viewer')),
    created_at DATETIME DEFAULT (datetime('now'))
);

CREATE TABLE IF NOT EXISTS spikes (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    detected_at DATETIME DEFAULT (datetime('now')),
    pid INTEGER NOT NULL,
    name TEXT NOT NULL,
    cpu_percent REAL,
    memory_rss INTEGER,
    memory_vms INTEGER,
    duration_sec INTEGER DEFAULT 0,
    reason TEXT NOT NULL      
);

CREATE INDEX IF NOT EXISTS idx_pid ON spikes(pid);
CREATE INDEX IF NOT EXISTS idx_detected_at ON spikes(detected_at);
CREATE INDEX IF NOT EXISTS idx_reason ON spikes(reason);

CREATE TABLE IF NOT EXISTS recording_sessions (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    started_at DATETIME DEFAULT (datetime('now')),
    ended_at DATETIME,
    cpu_threshold REAL NOT NULL,
    ram_threshold REAL NOT NULL,
    duration_sec INTEGER NOT NULL,
    status TEXT DEFAULT 'active'
);

CREATE TABLE IF NOT EXISTS recorded_processes (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    session_id INTEGER NOT NULL,
    recorded_at DATETIME DEFAULT (datetime('now')),
    pid INTEGER NOT NULL,
    name TEXT NOT NULL,
    cpu_percent REAL,
    memory_percent REAL,
    memory_rss INTEGER,
    exe TEXT,
    cmdline TEXT,
    username TEXT,
    FOREIGN KEY (session_id) REFERENCES recording_sessions(id)
);

CREATE INDEX IF NOT EXISTS idx_recorded_session ON recorded_processes(session_id);
CREATE INDEX IF NOT EXISTS idx_recorded_at ON recorded_processes(recorded_at);
CREATE INDEX IF NOT EXISTS idx_recorded_pid ON recorded_processes(pid);

CREATE TABLE IF NOT EXISTS metrics_history (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    timestamp DATETIME DEFAULT (datetime('now')),
    cpu_percent REAL NOT NULL,
    memory_percent REAL NOT NULL,
    memory_used_mb INTEGER NOT NULL,
    memory_total_mb INTEGER NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_metrics_timestamp ON metrics_history(timestamp);

CREATE TABLE IF NOT EXISTS alerts (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    created_at DATETIME DEFAULT (datetime('now')),
    type TEXT NOT NULL,
    threshold REAL NOT NULL,
    current_value REAL NOT NULL,
    message TEXT NOT NULL,
    acknowledged INTEGER DEFAULT 0
);

CREATE INDEX IF NOT EXISTS idx_alerts_created_at ON alerts(created_at);
CREATE INDEX IF NOT EXISTS idx_alerts_type ON alerts(type);

CREATE TABLE IF NOT EXISTS timeline_snapshots (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    taken_at TEXT NOT NULL,
    cpu_percent REAL NOT NULL,
    memory_percent REAL NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_timeline_snapshots_taken_at ON timeline_snapshots(taken_at);

CREATE TABLE IF NOT EXISTS timeline_processes (
    snapshot_id INTEGER NOT NULL,
    pid INTEGER NOT NULL,
    name TEXT NOT NULL,
    cpu_percent REAL NOT NULL,
    memory_percent REAL NOT NULL,
    memory_rss INTEGER NOT NULL,
    FOREIGN KEY (snapshot_id) REFERENCES timeline_snapshots(id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_timeline_processes_snapshot ON timeline_processes(snapshot_id);

CREATE TABLE IF NOT EXISTS timeline_events (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    at TEXT NOT NULL,
    kind TEXT NOT NULL CHECK (kind IN ('process_started', 'process_exited', 'port_opened', 'port_closed')),
    pid INTEGER NOT NULL DEFAULT 0,
    name TEXT NOT NULL DEFAULT '',
    port INTEGER NOT NULL DEFAULT 0,
    protocol TEXT NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS idx_timeline_events_at ON timeline_events(at);
`
