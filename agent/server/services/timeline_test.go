package services

import (
	"errors"
	"fmt"
	"testing"
	"time"
)

type fakeTimelineStore struct {
	snapshots []TimelineSnapshot
	events    []TimelineEvent
	pruned    []time.Time
}

func (f *fakeTimelineStore) SaveSnapshot(s TimelineSnapshot) error {
	f.snapshots = append(f.snapshots, s)
	return nil
}
func (f *fakeTimelineStore) SaveEvents(e []TimelineEvent) error {
	f.events = append(f.events, e...)
	return nil
}
func (f *fakeTimelineStore) Prune(before time.Time) error {
	f.pruned = append(f.pruned, before)
	return nil
}
func (f *fakeTimelineStore) Points(from, to time.Time) ([]TimelinePoint, error) { return nil, nil }
func (f *fakeTimelineStore) SnapshotNear(at time.Time, window time.Duration) (*TimelineSnapshot, error) {
	var best *TimelineSnapshot
	for i := range f.snapshots {
		d := f.snapshots[i].At.Sub(at)
		if d < 0 {
			d = -d
		}
		if d <= window && (best == nil || d < absDur(best.At.Sub(at))) {
			best = &f.snapshots[i]
		}
	}
	return best, nil
}
func (f *fakeTimelineStore) SnapshotBefore(at time.Time) (*TimelineSnapshot, error) {
	var best *TimelineSnapshot
	for i := range f.snapshots {
		if f.snapshots[i].At.Before(at) && (best == nil || f.snapshots[i].At.After(best.At)) {
			best = &f.snapshots[i]
		}
	}
	return best, nil
}
func (f *fakeTimelineStore) Events(from, to time.Time) ([]TimelineEvent, error) {
	var out []TimelineEvent
	for _, e := range f.events {
		if !e.At.Before(from) && !e.At.After(to) {
			out = append(out, e)
		}
	}
	return out, nil
}

func absDur(d time.Duration) time.Duration {
	if d < 0 {
		return -d
	}
	return d
}

type testClock struct{ t time.Time }

func (c *testClock) now() time.Time          { return c.t }
func (c *testClock) advance(d time.Duration) { c.t = c.t.Add(d) }

func newTestRecorder() (*TimelineRecorder, *fakeTimelineStore, *testClock) {
	store := &fakeTimelineStore{}
	clock := &testClock{t: time.Date(2026, 12, 11, 3, 0, 0, 0, time.Local)}
	rec := NewTimelineRecorder(store, 7)
	rec.now = clock.now
	return rec, store, clock
}

func proc(pid int32, name string) ProcObs {
	return ProcObs{PID: pid, CreateTime: int64(pid) * 1000, Name: name}
}

func countKind(events []TimelineEvent, kind EventKind) int {
	n := 0
	for _, e := range events {
		if e.Kind == kind {
			n++
		}
	}
	return n
}

func TestFirstObservationIsBaselineOnly(t *testing.T) {
	rec, store, _ := newTestRecorder()
	if err := rec.Observe(10, 20, []ProcObs{proc(1, "a"), proc(2, "b")}, []PortObs{{Port: 80, PID: 1, Process: "a"}}); err != nil {
		t.Fatal(err)
	}
	if len(store.events) != 0 {
		t.Errorf("первое наблюдение не должно создавать события, получили %d", len(store.events))
	}
	if len(store.snapshots) != 1 {
		t.Errorf("первое наблюдение должно сохранить снимок, получили %d", len(store.snapshots))
	}
}

func TestProcessAndPortEvents(t *testing.T) {
	rec, store, clock := newTestRecorder()
	rec.Observe(10, 20, []ProcObs{proc(1, "a"), proc(2, "b")}, []PortObs{{Port: 80, PID: 1, Process: "a"}})

	clock.advance(5 * time.Second)
	rec.Observe(10, 20, []ProcObs{proc(1, "a"), proc(3, "c")}, []PortObs{{Port: 8080, PID: 3, Process: "c"}})

	if countKind(store.events, EventProcessStarted) != 1 || countKind(store.events, EventProcessExited) != 1 {
		t.Errorf("ожидали по одному запуску и завершению: %+v", store.events)
	}
	if countKind(store.events, EventPortOpened) != 1 || countKind(store.events, EventPortClosed) != 1 {
		t.Errorf("ожидали открытие и закрытие порта: %+v", store.events)
	}
	for _, e := range store.events {
		if e.Kind == EventPortOpened && (e.Port != 8080 || e.Name != "c" || e.PID != 3) {
			t.Errorf("неверное событие порта: %+v", e)
		}
		if e.Kind == EventProcessStarted && (e.PID != 3 || e.Name != "c") {
			t.Errorf("неверное событие запуска: %+v", e)
		}
	}
}

func TestReusedPIDCountsAsNewProcess(t *testing.T) {
	rec, store, clock := newTestRecorder()
	rec.Observe(0, 0, []ProcObs{{PID: 5, CreateTime: 100, Name: "old"}}, nil)
	clock.advance(5 * time.Second)
	rec.Observe(0, 0, []ProcObs{{PID: 5, CreateTime: 999, Name: "new"}}, nil)
	if countKind(store.events, EventProcessStarted) != 1 || countKind(store.events, EventProcessExited) != 1 {
		t.Errorf("тот же PID с новым временем создания это новый процесс: %+v", store.events)
	}
}

func TestGapResetsBaseline(t *testing.T) {
	rec, store, clock := newTestRecorder()
	rec.Observe(0, 0, []ProcObs{proc(1, "a")}, nil)
	clock.advance(10 * time.Minute) /* мониторинг был выключен */
	rec.Observe(0, 0, []ProcObs{proc(1, "a"), proc(2, "b"), proc(3, "c")}, nil)
	if len(store.events) != 0 {
		t.Errorf("после перерыва события не создаются, получили %+v", store.events)
	}
}

func TestSnapshotEvery30Seconds(t *testing.T) {
	rec, store, clock := newTestRecorder()
	for i := 0; i < 13; i++ { /* 60 секунд по 5 секунд */
		rec.Observe(1, 1, []ProcObs{proc(1, "a")}, nil)
		clock.advance(5 * time.Second)
	}
	if len(store.snapshots) != 3 {
		t.Errorf("за 60 секунд ожидали 3 снимка (0, 30, 60), получили %d", len(store.snapshots))
	}
}

func TestEventsAreCappedAndPortsKept(t *testing.T) {
	rec, store, clock := newTestRecorder()
	rec.Observe(0, 0, nil, nil)
	clock.advance(5 * time.Second)

	var procs []ProcObs
	for i := 1; i <= 100; i++ {
		procs = append(procs, proc(int32(i), fmt.Sprintf("p%d", i)))
	}
	rec.Observe(0, 0, procs, []PortObs{{Port: 9000, PID: 1, Process: "p1"}})

	if len(store.events) != timelineMaxEventsPerObservation {
		t.Errorf("событий должно быть не больше %d, получили %d", timelineMaxEventsPerObservation, len(store.events))
	}
	if countKind(store.events, EventPortOpened) != 1 {
		t.Error("событие порта важнее шума процессов и должно сохраниться при переполнении")
	}
}

func TestTopProcessesUnionWithoutDuplicates(t *testing.T) {
	var procs []ProcObs
	for i := 1; i <= 20; i++ {
		procs = append(procs, ProcObs{PID: int32(i), Name: fmt.Sprintf("p%d", i), CPUPercent: float64(i), MemoryRSS: uint64(i * 100)})
	}
	/* Верх по CPU и по памяти совпадает: дублей быть не должно */
	top := topProcesses(procs)
	if len(top) != timelineTopN {
		t.Fatalf("ожидали %d процессов, получили %d", timelineTopN, len(top))
	}
	seen := map[int32]bool{}
	for _, p := range top {
		if seen[p.PID] {
			t.Errorf("повтор процесса %d", p.PID)
		}
		seen[p.PID] = true
	}
	if top[0].PID != 20 {
		t.Errorf("первым должен быть самый нагруженный по CPU, получили %d", top[0].PID)
	}
}

func TestPruneRunsHourly(t *testing.T) {
	rec, store, clock := newTestRecorder()
	rec.Observe(0, 0, nil, nil)
	if len(store.pruned) != 1 {
		t.Fatalf("первая очистка должна случиться сразу, получили %d", len(store.pruned))
	}
	want := clock.t.Add(-7 * 24 * time.Hour)
	if !store.pruned[0].Equal(want) {
		t.Errorf("граница очистки %v, ожидали %v", store.pruned[0], want)
	}
	clock.advance(5 * time.Second)
	rec.Observe(0, 0, nil, nil)
	if len(store.pruned) != 1 {
		t.Error("очистка не должна идти чаще раза в час")
	}
}

func TestAnalyzeMomentSuspectAndDelta(t *testing.T) {
	store := &fakeTimelineStore{}
	base := time.Date(2026, 12, 11, 3, 14, 0, 0, time.Local)
	store.snapshots = []TimelineSnapshot{
		{At: base.Add(-30 * time.Second), CPUPercent: 12, MemoryPercent: 40},
		{At: base, CPUPercent: 93, MemoryPercent: 41, Processes: []TimelineProcess{
			{PID: 1, Name: "small", CPUPercent: 3, MemoryRSS: 10},
			{PID: 2, Name: "culprit", CPUPercent: 88, MemoryRSS: 50},
		}},
	}
	store.events = []TimelineEvent{
		{At: base.Add(-20 * time.Second), Kind: EventProcessStarted, PID: 2, Name: "culprit"},
		{At: base.Add(-time.Hour), Kind: EventProcessStarted, PID: 9, Name: "давнее"},
	}

	report, err := AnalyzeMoment(store, base.Add(5*time.Second), 120*time.Second, 60*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if report.Suspect == nil || report.Suspect.Name != "culprit" || report.SuspectReason != "cpu" {
		t.Errorf("подозреваемый должен быть culprit по CPU: %+v", report.Suspect)
	}
	if report.CPUBefore == nil || *report.CPUBefore != 12 {
		t.Errorf("CPU до: %v", report.CPUBefore)
	}
	if len(report.Events) != 1 || report.Events[0].Name != "culprit" {
		t.Errorf("в окно должно попасть одно событие: %+v", report.Events)
	}
	if report.TopCPU[0].Name != "culprit" || report.TopMemory[0].Name != "culprit" {
		t.Errorf("сортировка топов неверна: %+v / %+v", report.TopCPU, report.TopMemory)
	}
}

func TestAnalyzeMomentNoSuspectWhenCalmAndNoData(t *testing.T) {
	store := &fakeTimelineStore{}
	base := time.Date(2026, 12, 11, 3, 14, 0, 0, time.Local)

	if _, err := AnalyzeMoment(store, base, time.Minute, time.Minute); !errors.Is(err, ErrNoTimelineData) {
		t.Errorf("без снимков ожидали ErrNoTimelineData, получили %v", err)
	}

	store.snapshots = []TimelineSnapshot{{At: base, CPUPercent: 10, MemoryPercent: 30, Processes: []TimelineProcess{{PID: 1, Name: "a", CPUPercent: 9}}}}
	report, err := AnalyzeMoment(store, base, time.Minute, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if report.Suspect != nil {
		t.Errorf("при спокойной системе подозреваемого быть не должно: %+v", report.Suspect)
	}
	if report.CPUBefore != nil {
		t.Error("без предыдущего снимка сравнения быть не должно")
	}

	/* Снимок далеко от запрошенного момента не подходит */
	if _, err := AnalyzeMoment(store, base.Add(10*time.Minute), time.Minute, time.Minute); !errors.Is(err, ErrNoTimelineData) {
		t.Errorf("далёкий момент: ожидали ErrNoTimelineData, получили %v", err)
	}
}

func TestMemorySuspect(t *testing.T) {
	store := &fakeTimelineStore{}
	base := time.Date(2026, 12, 11, 3, 14, 0, 0, time.Local)
	store.snapshots = []TimelineSnapshot{{At: base, CPUPercent: 10, MemoryPercent: 95, Processes: []TimelineProcess{
		{PID: 1, Name: "hog", CPUPercent: 1, MemoryRSS: 9000},
		{PID: 2, Name: "tiny", CPUPercent: 2, MemoryRSS: 10},
	}}}
	report, _ := AnalyzeMoment(store, base, time.Minute, time.Minute)
	if report.Suspect == nil || report.Suspect.Name != "hog" || report.SuspectReason != "memory" {
		t.Errorf("при нехватке памяти подозреваемый hog: %+v", report.Suspect)
	}
}
