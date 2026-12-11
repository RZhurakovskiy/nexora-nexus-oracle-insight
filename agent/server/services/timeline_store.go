package services

import (
	"database/sql"
	"fmt"
	"time"
)

/* Хранилище хронологии в SQLite */
type SQLTimelineStore struct {
	db *sql.DB
}

func NewSQLTimelineStore(db *sql.DB) *SQLTimelineStore {
	return &SQLTimelineStore{db: db}
}

func (s *SQLTimelineStore) SaveSnapshot(snapshot TimelineSnapshot) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	res, err := tx.Exec(
		"INSERT INTO timeline_snapshots (taken_at, cpu_percent, memory_percent) VALUES (?, ?, ?)",
		snapshot.At.Format(TimelineTimeFormat), snapshot.CPUPercent, snapshot.MemoryPercent,
	)
	if err != nil {
		return err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return err
	}
	for _, p := range snapshot.Processes {
		if _, err := tx.Exec(
			"INSERT INTO timeline_processes (snapshot_id, pid, name, cpu_percent, memory_percent, memory_rss) VALUES (?, ?, ?, ?, ?, ?)",
			id, p.PID, p.Name, p.CPUPercent, p.MemoryPercent, p.MemoryRSS,
		); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *SQLTimelineStore) SaveEvents(events []TimelineEvent) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	for _, e := range events {
		if _, err := tx.Exec(
			"INSERT INTO timeline_events (at, kind, pid, name, port, protocol) VALUES (?, ?, ?, ?, ?, ?)",
			e.At.Format(TimelineTimeFormat), string(e.Kind), e.PID, e.Name, e.Port, e.Protocol,
		); err != nil {
			return err
		}
	}
	return tx.Commit()
}

/* Внешние ключи в SQLite по умолчанию выключены, поэтому дочерние строки удаляются явно */
func (s *SQLTimelineStore) Prune(before time.Time) error {
	cutoff := before.Format(TimelineTimeFormat)
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	stmts := []string{
		"DELETE FROM timeline_processes WHERE snapshot_id IN (SELECT id FROM timeline_snapshots WHERE taken_at < ?)",
		"DELETE FROM timeline_snapshots WHERE taken_at < ?",
		"DELETE FROM timeline_events WHERE at < ?",
	}
	for _, q := range stmts {
		if _, err := tx.Exec(q, cutoff); err != nil {
			return err
		}
	}
	return tx.Commit()
}

/* Точки для графика. Если их слишком много, остаётся равномерная выборка */
const maxTimelinePoints = 720

func (s *SQLTimelineStore) Points(from, to time.Time) ([]TimelinePoint, error) {
	rows, err := s.db.Query(
		"SELECT taken_at, cpu_percent, memory_percent FROM timeline_snapshots WHERE taken_at >= ? AND taken_at <= ? ORDER BY taken_at ASC",
		from.Format(TimelineTimeFormat), to.Format(TimelineTimeFormat),
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	points := []TimelinePoint{}
	for rows.Next() {
		var p TimelinePoint
		if err := rows.Scan(&p.At, &p.CPUPercent, &p.MemoryPercent); err != nil {
			return nil, err
		}
		points = append(points, p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return downsample(points, maxTimelinePoints), nil
}

func downsample(points []TimelinePoint, limit int) []TimelinePoint {
	if len(points) <= limit {
		return points
	}
	out := make([]TimelinePoint, 0, limit)
	step := float64(len(points)-1) / float64(limit-1)
	for i := 0; i < limit; i++ {
		out = append(out, points[int(float64(i)*step+0.5)])
	}
	return out
}

func (s *SQLTimelineStore) SnapshotNear(at time.Time, window time.Duration) (*TimelineSnapshot, error) {
	row := s.db.QueryRow(
		`SELECT id, taken_at, cpu_percent, memory_percent FROM timeline_snapshots
		 WHERE taken_at >= ? AND taken_at <= ?
		 ORDER BY ABS(strftime('%s', taken_at) - strftime('%s', ?)) LIMIT 1`,
		at.Add(-window).Format(TimelineTimeFormat), at.Add(window).Format(TimelineTimeFormat), at.Format(TimelineTimeFormat),
	)
	return s.scanSnapshot(row)
}

func (s *SQLTimelineStore) SnapshotBefore(at time.Time) (*TimelineSnapshot, error) {
	row := s.db.QueryRow(
		`SELECT id, taken_at, cpu_percent, memory_percent FROM timeline_snapshots
		 WHERE taken_at < ? ORDER BY taken_at DESC LIMIT 1`,
		at.Format(TimelineTimeFormat),
	)
	return s.scanSnapshot(row)
}

func (s *SQLTimelineStore) scanSnapshot(row *sql.Row) (*TimelineSnapshot, error) {
	var (
		id    int64
		taken string
		snap  TimelineSnapshot
	)
	if err := row.Scan(&id, &taken, &snap.CPUPercent, &snap.MemoryPercent); err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	at, err := time.ParseInLocation(TimelineTimeFormat, taken, time.Local)
	if err != nil {
		return nil, fmt.Errorf("неверное время снимка %q: %w", taken, err)
	}
	snap.At = at

	rows, err := s.db.Query(
		"SELECT pid, name, cpu_percent, memory_percent, memory_rss FROM timeline_processes WHERE snapshot_id = ?", id,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var p TimelineProcess
		if err := rows.Scan(&p.PID, &p.Name, &p.CPUPercent, &p.MemoryPercent, &p.MemoryRSS); err != nil {
			return nil, err
		}
		snap.Processes = append(snap.Processes, p)
	}
	return &snap, rows.Err()
}

const maxEventsInReport = 200

func (s *SQLTimelineStore) Events(from, to time.Time) ([]TimelineEvent, error) {
	rows, err := s.db.Query(
		"SELECT at, kind, pid, name, port, protocol FROM timeline_events WHERE at >= ? AND at <= ? ORDER BY at ASC, id ASC LIMIT ?",
		from.Format(TimelineTimeFormat), to.Format(TimelineTimeFormat), maxEventsInReport,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var events []TimelineEvent
	for rows.Next() {
		var (
			e    TimelineEvent
			at   string
			kind string
		)
		if err := rows.Scan(&at, &kind, &e.PID, &e.Name, &e.Port, &e.Protocol); err != nil {
			return nil, err
		}
		parsed, err := time.ParseInLocation(TimelineTimeFormat, at, time.Local)
		if err != nil {
			return nil, err
		}
		e.At, e.Kind = parsed, EventKind(kind)
		events = append(events, e)
	}
	return events, rows.Err()
}
