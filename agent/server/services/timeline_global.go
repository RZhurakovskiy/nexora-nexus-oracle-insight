package services

import (
	"database/sql"
	"sync"
)

var (
	timelineMu       sync.RWMutex
	timelineRecorder *TimelineRecorder
	timelineStore    TimelineStore
)

/* Включает хронологию. retentionDays <= 0 оставляет её выключенной */
func InitTimeline(db *sql.DB, retentionDays int) {
	timelineMu.Lock()
	defer timelineMu.Unlock()
	if db == nil || retentionDays <= 0 {
		timelineRecorder, timelineStore = nil, nil
		return
	}
	store := NewSQLTimelineStore(db)
	timelineStore = store
	timelineRecorder = NewTimelineRecorder(store, retentionDays)
}

/* Передаёт наблюдение сборщику, если хронология включена */
func ObserveTimeline(cpu, memory float64, procs []ProcObs, ports []PortObs) error {
	timelineMu.RLock()
	recorder := timelineRecorder
	timelineMu.RUnlock()
	if recorder == nil {
		return nil
	}
	return recorder.Observe(cpu, memory, procs, ports)
}

/* Хранилище для чтения. nil, если хронология выключена */
func GetTimelineStore() TimelineStore {
	timelineMu.RLock()
	defer timelineMu.RUnlock()
	return timelineStore
}
