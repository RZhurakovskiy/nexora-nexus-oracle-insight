//go:build cgo

package services

import (
	"database/sql"
	"testing"
	"time"

	"github.com/RZhurakovskiy/agent/server/db"
	_ "github.com/mattn/go-sqlite3"
)

func newMemoryDB(t *testing.T) *sql.DB {
	t.Helper()
	conn, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	conn.SetMaxOpenConns(1) /* у каждой новой связи со ":memory:" была бы своя пустая база */
	if _, err := conn.Exec(db.SchemaSQL); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn
}

func TestSQLStoreSnapshotsRoundTrip(t *testing.T) {
	store := NewSQLTimelineStore(newMemoryDB(t))
	base := time.Date(2026, 12, 11, 3, 14, 0, 0, time.Local)

	for i, cpu := range []float64{10, 20, 90} {
		err := store.SaveSnapshot(TimelineSnapshot{
			At: base.Add(time.Duration(i) * 30 * time.Second), CPUPercent: cpu, MemoryPercent: 50,
			Processes: []TimelineProcess{{PID: int32(i + 1), Name: "p", CPUPercent: cpu, MemoryRSS: 1000}},
		})
		if err != nil {
			t.Fatal(err)
		}
	}

	near, err := store.SnapshotNear(base.Add(35*time.Second), 45*time.Second)
	if err != nil || near == nil {
		t.Fatalf("снимок не найден: %v", err)
	}
	if near.CPUPercent != 20 || len(near.Processes) != 1 || near.Processes[0].PID != 2 {
		t.Errorf("ближайший к 35с должен быть второй снимок (30с): %+v", near)
	}
	if !near.At.Equal(base.Add(30 * time.Second)) {
		t.Errorf("время снимка прочитано неверно: %v", near.At)
	}

	before, _ := store.SnapshotBefore(base.Add(60 * time.Second))
	if before == nil || before.CPUPercent != 20 {
		t.Errorf("снимок строго до 60с это второй: %+v", before)
	}
	if none, _ := store.SnapshotNear(base.Add(time.Hour), time.Minute); none != nil {
		t.Error("далеко от всех снимков ничего не должно находиться")
	}

	points, err := store.Points(base.Add(-time.Minute), base.Add(5*time.Minute))
	if err != nil || len(points) != 3 || points[2].CPUPercent != 90 {
		t.Errorf("точки: %+v, %v", points, err)
	}
}

func TestSQLStoreEventsAndPrune(t *testing.T) {
	conn := newMemoryDB(t)
	store := NewSQLTimelineStore(conn)
	base := time.Date(2026, 12, 11, 3, 14, 0, 0, time.Local)
	old := base.Add(-10 * 24 * time.Hour)

	store.SaveSnapshot(TimelineSnapshot{At: old, Processes: []TimelineProcess{{PID: 1, Name: "old"}}})
	store.SaveSnapshot(TimelineSnapshot{At: base, Processes: []TimelineProcess{{PID: 2, Name: "new"}}})
	store.SaveEvents([]TimelineEvent{
		{At: old, Kind: EventProcessStarted, PID: 1, Name: "old"},
		{At: base, Kind: EventPortOpened, PID: 2, Name: "new", Port: 8080, Protocol: "tcp"},
	})

	events, err := store.Events(base.Add(-time.Minute), base.Add(time.Minute))
	if err != nil || len(events) != 1 || events[0].Port != 8080 || events[0].Kind != EventPortOpened {
		t.Fatalf("события: %+v, %v", events, err)
	}

	if err := store.Prune(base.Add(-7 * 24 * time.Hour)); err != nil {
		t.Fatal(err)
	}
	var snaps, procs, evs int
	conn.QueryRow("SELECT COUNT(*) FROM timeline_snapshots").Scan(&snaps)
	conn.QueryRow("SELECT COUNT(*) FROM timeline_processes").Scan(&procs)
	conn.QueryRow("SELECT COUNT(*) FROM timeline_events").Scan(&evs)
	if snaps != 1 || procs != 1 || evs != 1 {
		t.Errorf("после очистки должны остаться по одной записи, получили снимков %d, процессов %d, событий %d", snaps, procs, evs)
	}
}

func TestDownsampleKeepsEndsAndLimit(t *testing.T) {
	var points []TimelinePoint
	for i := 0; i < 5000; i++ {
		points = append(points, TimelinePoint{At: time.Unix(int64(i), 0).Format(TimelineTimeFormat), CPUPercent: float64(i)})
	}
	out := downsample(points, 720)
	if len(out) != 720 {
		t.Fatalf("ожидали 720 точек, получили %d", len(out))
	}
	if out[0].CPUPercent != 0 || out[len(out)-1].CPUPercent != 4999 {
		t.Errorf("первая и последняя точки должны сохраняться: %v .. %v", out[0].CPUPercent, out[len(out)-1].CPUPercent)
	}
}
