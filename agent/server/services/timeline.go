/* Хронология системы: снимки CPU/памяти с топом процессов и события (запуск и завершение процессов, открытие и закрытие портов) */
package services

import (
	"errors"
	"sort"
	"sync"
	"time"
)

/* Формат времени в базе и в API: локальное время сервера, как в остальной истории */
const TimelineTimeFormat = "2006-01-02 15:04:05"

const (
	/* Как часто писать снимок с топом процессов */
	timelineSnapshotEvery = 30 * time.Second
	/* Если наблюдений не было дольше этого времени (мониторинг выключали), сравнение начинается заново, иначе все процессы выглядели бы новыми */
	timelineGapReset = 20 * time.Second
	/* Сколько процессов сохранять в снимке по каждому показателю */
	timelineTopN = 8
	/* Потолок событий за одно наблюдение: защита от лавины при массовом запуске */
	timelineMaxEventsPerObservation = 40
	timelinePruneEvery              = time.Hour
)

type EventKind string

const (
	EventProcessStarted EventKind = "process_started"
	EventProcessExited  EventKind = "process_exited"
	EventPortOpened     EventKind = "port_opened"
	EventPortClosed     EventKind = "port_closed"
)

/* Процесс в снимке. Командная строка намеренно не сохраняется: в ней бывают пароли и токены */
type TimelineProcess struct {
	PID           int32   `json:"pid"`
	Name          string  `json:"name"`
	CPUPercent    float64 `json:"cpuPercent"`
	MemoryPercent float64 `json:"memoryPercent"`
	MemoryRSS     uint64  `json:"memoryRss"`
}

type TimelineSnapshot struct {
	At            time.Time         `json:"-"`
	CPUPercent    float64           `json:"cpuPercent"`
	MemoryPercent float64           `json:"memoryPercent"`
	Processes     []TimelineProcess `json:"processes"`
}

type TimelineEvent struct {
	At       time.Time `json:"-"`
	Kind     EventKind `json:"kind"`
	PID      int32     `json:"pid"`
	Name     string    `json:"name"`
	Port     uint32    `json:"port"`
	Protocol string    `json:"protocol"`
}

/* Точка для графика хронологии */
type TimelinePoint struct {
	At            string  `json:"at"`
	CPUPercent    float64 `json:"cpuPercent"`
	MemoryPercent float64 `json:"memoryPercent"`
}

/* Хранилище хронологии. Интерфейс нужен, чтобы проверять логику тестами без базы */
type TimelineStore interface {
	SaveSnapshot(snapshot TimelineSnapshot) error
	SaveEvents(events []TimelineEvent) error
	Prune(before time.Time) error
	Points(from, to time.Time) ([]TimelinePoint, error)
	/* Ближайший к моменту снимок в пределах окна, nil если снимков нет */
	SnapshotNear(at time.Time, window time.Duration) (*TimelineSnapshot, error)
	/* Последний снимок строго раньше указанного момента */
	SnapshotBefore(at time.Time) (*TimelineSnapshot, error)
	Events(from, to time.Time) ([]TimelineEvent, error)
}

/* Входные данные наблюдения: процесс */
type ProcObs struct {
	PID           int32
	CreateTime    int64
	Name          string
	CPUPercent    float64
	MemoryPercent float64
	MemoryRSS     uint64
}

/* Входные данные наблюдения: слушающий порт */
type PortObs struct {
	Port    uint32
	PID     int32
	Process string
}

type procKey struct {
	pid        int32
	createTime int64
}

/* Собирает хронологию: сравнивает соседние наблюдения и пишет события и снимки */
type TimelineRecorder struct {
	store TimelineStore
	now   func() time.Time

	mu           sync.Mutex
	haveBaseline bool
	lastObserve  time.Time
	lastSnapshot time.Time
	lastPrune    time.Time
	retention    time.Duration
	procs        map[procKey]string
	ports        map[uint32]string
}

func NewTimelineRecorder(store TimelineStore, retentionDays int) *TimelineRecorder {
	return &TimelineRecorder{
		store:     store,
		now:       time.Now,
		retention: time.Duration(retentionDays) * 24 * time.Hour,
	}
}

/*
Observe вызывается при каждом обновлении списка процессов, пока включён мониторинг.
Первое наблюдение (и первое после перерыва) только запоминается: иначе всё, что уже работает, выглядело бы только что запущенным.
*/
func (r *TimelineRecorder) Observe(cpu, memory float64, procs []ProcObs, ports []PortObs) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	now := r.now()
	if r.haveBaseline && now.Sub(r.lastObserve) > timelineGapReset {
		r.haveBaseline = false
	}

	curProcs := make(map[procKey]string, len(procs))
	for _, p := range procs {
		curProcs[procKey{p.PID, p.CreateTime}] = p.Name
	}
	curPorts := make(map[uint32]string, len(ports))
	portPID := make(map[uint32]int32, len(ports))
	for _, p := range ports {
		curPorts[p.Port] = p.Process
		portPID[p.Port] = p.PID
	}

	var firstErr error
	if r.haveBaseline {
		events := diffEvents(now, r.procs, curProcs, r.ports, curPorts, portPID)
		if len(events) > 0 {
			if err := r.store.SaveEvents(events); err != nil {
				firstErr = err
			}
		}
	}
	r.procs, r.ports = curProcs, curPorts
	r.haveBaseline = true
	r.lastObserve = now

	if r.lastSnapshot.IsZero() || now.Sub(r.lastSnapshot) >= timelineSnapshotEvery {
		snapshot := TimelineSnapshot{At: now, CPUPercent: cpu, MemoryPercent: memory, Processes: topProcesses(procs)}
		if err := r.store.SaveSnapshot(snapshot); err != nil && firstErr == nil {
			firstErr = err
		}
		r.lastSnapshot = now
	}

	if r.retention > 0 && now.Sub(r.lastPrune) >= timelinePruneEvery {
		if err := r.store.Prune(now.Add(-r.retention)); err != nil && firstErr == nil {
			firstErr = err
		}
		r.lastPrune = now
	}
	return firstErr
}

func diffEvents(now time.Time, prevProcs, curProcs map[procKey]string, prevPorts, curPorts map[uint32]string, portPID map[uint32]int32) []TimelineEvent {
	var events []TimelineEvent
	for key, name := range curProcs {
		if _, ok := prevProcs[key]; !ok {
			events = append(events, TimelineEvent{At: now, Kind: EventProcessStarted, PID: key.pid, Name: name})
		}
	}
	for key, name := range prevProcs {
		if _, ok := curProcs[key]; !ok {
			events = append(events, TimelineEvent{At: now, Kind: EventProcessExited, PID: key.pid, Name: name})
		}
	}
	for port, name := range curPorts {
		if _, ok := prevPorts[port]; !ok {
			events = append(events, TimelineEvent{At: now, Kind: EventPortOpened, PID: portPID[port], Name: name, Port: port, Protocol: "tcp"})
		}
	}
	for port, name := range prevPorts {
		if _, ok := curPorts[port]; !ok {
			events = append(events, TimelineEvent{At: now, Kind: EventPortClosed, Name: name, Port: port, Protocol: "tcp"})
		}
	}

	/* Порядок событий не должен зависеть от порядка обхода map */
	sort.Slice(events, func(i, j int) bool {
		a, b := events[i], events[j]
		if a.Kind != b.Kind {
			return a.Kind < b.Kind
		}
		if a.Port != b.Port {
			return a.Port < b.Port
		}
		if a.Name != b.Name {
			return a.Name < b.Name
		}
		return a.PID < b.PID
	})
	/* Порты важнее шума от короткоживущих процессов: при переполнении оставляем начало списка после перестановки */
	if len(events) > timelineMaxEventsPerObservation {
		sort.SliceStable(events, func(i, j int) bool { return eventPriority(events[i].Kind) < eventPriority(events[j].Kind) })
		events = events[:timelineMaxEventsPerObservation]
	}
	return events
}

func eventPriority(kind EventKind) int {
	switch kind {
	case EventPortOpened, EventPortClosed:
		return 0
	default:
		return 1
	}
}

/* Топ процессов по CPU и по памяти без повторов */
func topProcesses(procs []ProcObs) []TimelineProcess {
	byCPU := append([]ProcObs(nil), procs...)
	sort.Slice(byCPU, func(i, j int) bool { return byCPU[i].CPUPercent > byCPU[j].CPUPercent })
	byMem := append([]ProcObs(nil), procs...)
	sort.Slice(byMem, func(i, j int) bool { return byMem[i].MemoryRSS > byMem[j].MemoryRSS })

	seen := make(map[int32]bool)
	var result []TimelineProcess
	add := func(list []ProcObs) {
		for i := 0; i < len(list) && i < timelineTopN; i++ {
			p := list[i]
			if seen[p.PID] {
				continue
			}
			seen[p.PID] = true
			result = append(result, TimelineProcess{PID: p.PID, Name: p.Name, CPUPercent: p.CPUPercent, MemoryPercent: p.MemoryPercent, MemoryRSS: p.MemoryRSS})
		}
	}
	add(byCPU)
	add(byMem)
	return result
}

var ErrNoTimelineData = errors.New("нет данных хронологии на это время")

/* Разбор момента времени */
type MomentReport struct {
	At            string            `json:"at"`
	SnapshotAt    string            `json:"snapshotAt"`
	CPUPercent    float64           `json:"cpuPercent"`
	MemoryPercent float64           `json:"memoryPercent"`
	CPUBefore     *float64          `json:"cpuBefore"`
	MemoryBefore  *float64          `json:"memoryBefore"`
	BeforeAt      string            `json:"beforeAt,omitempty"`
	TopCPU        []TimelineProcess `json:"topCpu"`
	TopMemory     []TimelineProcess `json:"topMemory"`
	Events        []MomentEvent     `json:"events"`
	/* Главный подозреваемый: самый прожорливый процесс, если нагрузка действительно высокая */
	Suspect       *TimelineProcess `json:"suspect"`
	SuspectReason string           `json:"suspectReason,omitempty"`
}

type MomentEvent struct {
	At string `json:"at"`
	TimelineEvent
}

/* Пороги, с которых процесс считается «виновником» */
const (
	suspectCPUThreshold    = 50.0
	suspectMemoryThreshold = 85.0
)

/*
AnalyzeMoment собирает картину на момент at: снимок, сравнение с предыдущим, топ процессов и события вокруг.
before и after задают окно событий.
*/
func AnalyzeMoment(store TimelineStore, at time.Time, before, after time.Duration) (*MomentReport, error) {
	snap, err := store.SnapshotNear(at, 2*timelineSnapshotEvery)
	if err != nil {
		return nil, err
	}
	if snap == nil {
		return nil, ErrNoTimelineData
	}

	report := &MomentReport{
		At:            at.Format(TimelineTimeFormat),
		SnapshotAt:    snap.At.Format(TimelineTimeFormat),
		CPUPercent:    snap.CPUPercent,
		MemoryPercent: snap.MemoryPercent,
		TopCPU:        sortedBy(snap.Processes, func(p TimelineProcess) float64 { return p.CPUPercent }),
		TopMemory:     sortedBy(snap.Processes, func(p TimelineProcess) float64 { return float64(p.MemoryRSS) }),
		Events:        []MomentEvent{},
	}
	if len(report.TopCPU) > timelineTopN {
		report.TopCPU = report.TopCPU[:timelineTopN]
	}
	if len(report.TopMemory) > timelineTopN {
		report.TopMemory = report.TopMemory[:timelineTopN]
	}

	prev, err := store.SnapshotBefore(snap.At)
	if err != nil {
		return nil, err
	}
	if prev != nil && snap.At.Sub(prev.At) <= 5*time.Minute {
		cpu, mem := prev.CPUPercent, prev.MemoryPercent
		report.CPUBefore, report.MemoryBefore = &cpu, &mem
		report.BeforeAt = prev.At.Format(TimelineTimeFormat)
	}

	events, err := store.Events(snap.At.Add(-before), snap.At.Add(after))
	if err != nil {
		return nil, err
	}
	for _, e := range events {
		report.Events = append(report.Events, MomentEvent{At: e.At.Format(TimelineTimeFormat), TimelineEvent: e})
	}

	if snap.CPUPercent >= suspectCPUThreshold && len(report.TopCPU) > 0 {
		report.Suspect, report.SuspectReason = &report.TopCPU[0], "cpu"
	} else if snap.MemoryPercent >= suspectMemoryThreshold && len(report.TopMemory) > 0 {
		report.Suspect, report.SuspectReason = &report.TopMemory[0], "memory"
	}
	return report, nil
}

func sortedBy(list []TimelineProcess, key func(TimelineProcess) float64) []TimelineProcess {
	out := append([]TimelineProcess(nil), list...)
	sort.SliceStable(out, func(i, j int) bool { return key(out[i]) > key(out[j]) })
	return out
}
