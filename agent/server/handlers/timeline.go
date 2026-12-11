/* Обработчики хронологии: график и разбор момента времени */
package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/RZhurakovskiy/agent/server/services"
)

/* Принимает локальное время сервера ("2006-01-02 15:04:05", "2006-01-02T15:04:05") или RFC3339 */
func parseTimelineTime(value string) (time.Time, bool) {
	for _, layout := range []string{services.TimelineTimeFormat, "2006-01-02T15:04:05", "2006-01-02T15:04"} {
		if t, err := time.ParseInLocation(layout, value, time.Local); err == nil {
			return t, true
		}
	}
	if t, err := time.Parse(time.RFC3339, value); err == nil {
		return t.In(time.Local), true
	}
	return time.Time{}, false
}

func timelineJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func timelineError(w http.ResponseWriter, status int, message string) {
	timelineJSON(w, status, map[string]string{"message": message})
}

/* GET /api/timeline?from=&to= : точки для графика (по умолчанию последние 6 часов) */
func GetTimeline(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Метод не разрешён. Используйте GET", http.StatusMethodNotAllowed)
		return
	}
	store := services.GetTimelineStore()
	if store == nil {
		timelineJSON(w, http.StatusOK, map[string]any{"enabled": false, "points": []services.TimelinePoint{}})
		return
	}

	to := time.Now()
	from := to.Add(-6 * time.Hour)
	if raw := r.URL.Query().Get("from"); raw != "" {
		t, ok := parseTimelineTime(raw)
		if !ok {
			timelineError(w, http.StatusBadRequest, "Некорректный формат даты 'from'")
			return
		}
		from = t
	}
	if raw := r.URL.Query().Get("to"); raw != "" {
		t, ok := parseTimelineTime(raw)
		if !ok {
			timelineError(w, http.StatusBadRequest, "Некорректный формат даты 'to'")
			return
		}
		to = t
	}
	if !from.Before(to) {
		timelineError(w, http.StatusBadRequest, "'from' должно быть раньше 'to'")
		return
	}

	points, err := store.Points(from, to)
	if err != nil {
		timelineError(w, http.StatusInternalServerError, "Не удалось прочитать хронологию")
		return
	}
	timelineJSON(w, http.StatusOK, map[string]any{"enabled": true, "points": points})
}

/* GET /api/timeline/moment?at=&before=&after= : разбор момента (окно событий в секундах, до 1 часа) */
func GetTimelineMoment(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Метод не разрешён. Используйте GET", http.StatusMethodNotAllowed)
		return
	}
	store := services.GetTimelineStore()
	if store == nil {
		timelineError(w, http.StatusNotFound, "Хронология выключена (NEXORA_TIMELINE_DAYS=0)")
		return
	}

	rawAt := r.URL.Query().Get("at")
	if rawAt == "" {
		timelineError(w, http.StatusBadRequest, "Укажите момент времени 'at'")
		return
	}
	at, ok := parseTimelineTime(rawAt)
	if !ok {
		timelineError(w, http.StatusBadRequest, "Некорректный формат даты 'at'")
		return
	}

	before := seconds(r.URL.Query().Get("before"), 120)
	after := seconds(r.URL.Query().Get("after"), 60)

	report, err := services.AnalyzeMoment(store, at, before, after)
	if errors.Is(err, services.ErrNoTimelineData) {
		timelineError(w, http.StatusNotFound, err.Error())
		return
	}
	if err != nil {
		timelineError(w, http.StatusInternalServerError, "Не удалось разобрать момент")
		return
	}
	timelineJSON(w, http.StatusOK, report)
}

/* Секунды из параметра с ограничением от 0 до 3600 */
func seconds(raw string, fallback int) time.Duration {
	value := fallback
	if raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed >= 0 {
			value = parsed
		}
	}
	if value > 3600 {
		value = 3600
	}
	return time.Duration(value) * time.Second
}
