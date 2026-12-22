CREATE TABLE IF NOT EXISTS reports (
    submission_id TEXT PRIMARY KEY,
    success INTEGER NOT NULL,
    checks_json TEXT NOT NULL,
    analyzed_at TEXT NOT NULL
);
