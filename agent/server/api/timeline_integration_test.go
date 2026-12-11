//go:build cgo

package api

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/RZhurakovskiy/agent/server/db"
	"github.com/RZhurakovskiy/agent/server/services"
	_ "github.com/mattn/go-sqlite3"
)

func enableTimeline(t *testing.T) services.TimelineStore {
	t.Helper()
	conn, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	conn.SetMaxOpenConns(1)
	if _, err := conn.Exec(db.SchemaSQL); err != nil {
		t.Fatal(err)
	}
	services.InitTimeline(conn, 7)
	t.Cleanup(func() {
		services.InitTimeline(nil, 0)
		conn.Close()
	})
	return services.GetTimelineStore()
}

func TestTimelineRequiresLoginAndWorksForViewer(t *testing.T) {
	s := newTestServer(t)
	admin := s.setupAdmin(t)
	enableTimeline(t)

	for _, path := range []string{"/api/timeline", "/api/timeline/moment?at=2026-12-11T03:14:00"} {
		if got := s.do("GET", path, "", "", nil).Code; got != http.StatusUnauthorized {
			t.Errorf("%s без входа: ожидали 401, получили %d", path, got)
		}
	}

	s.do("POST", "/api/users", admin, `{"login":"viewer1","password":"another-long-password","role":"viewer"}`, nil)
	var login struct{ Token string }
	json.Unmarshal(s.do("POST", "/api/auth/login", "", `{"login":"viewer1","password":"another-long-password"}`, nil).Body.Bytes(), &login)

	if got := s.do("GET", "/api/timeline", login.Token, "", nil).Code; got != http.StatusOK {
		t.Errorf("viewer должен видеть хронологию, получили %d", got)
	}
}

func TestTimelineEndpoints(t *testing.T) {
	s := newTestServer(t)
	admin := s.setupAdmin(t)
	store := enableTimeline(t)

	at := time.Now().Add(-10 * time.Minute).Truncate(time.Second)
	store.SaveSnapshot(services.TimelineSnapshot{At: at.Add(-30 * time.Second), CPUPercent: 11, MemoryPercent: 40})
	store.SaveSnapshot(services.TimelineSnapshot{At: at, CPUPercent: 95, MemoryPercent: 41, Processes: []services.TimelineProcess{
		{PID: 7, Name: "culprit.exe", CPUPercent: 90, MemoryRSS: 1 << 20},
	}})
	store.SaveEvents([]services.TimelineEvent{{At: at.Add(-5 * time.Second), Kind: services.EventPortOpened, PID: 7, Name: "culprit.exe", Port: 4444, Protocol: "tcp"}})

	/* График за последние 6 часов */
	rec := s.do("GET", "/api/timeline", admin, "", nil)
	var tl struct {
		Enabled bool
		Points  []services.TimelinePoint
	}
	json.Unmarshal(rec.Body.Bytes(), &tl)
	if rec.Code != http.StatusOK || !tl.Enabled || len(tl.Points) != 2 {
		t.Fatalf("график: код %d, тело %s", rec.Code, rec.Body.String())
	}

	/* Разбор момента */
	rec = s.do("GET", "/api/timeline/moment?at="+url.QueryEscape(at.Format(services.TimelineTimeFormat)), admin, "", nil)
	var report services.MomentReport
	json.Unmarshal(rec.Body.Bytes(), &report)
	if rec.Code != http.StatusOK {
		t.Fatalf("разбор: код %d, тело %s", rec.Code, rec.Body.String())
	}
	if report.Suspect == nil || report.Suspect.Name != "culprit.exe" || report.CPUBefore == nil || *report.CPUBefore != 11 {
		t.Errorf("отчёт неверен: %s", rec.Body.String())
	}
	if len(report.Events) != 1 || report.Events[0].Port != 4444 {
		t.Errorf("событие порта должно быть в отчёте: %+v", report.Events)
	}
	if strings.Contains(rec.Body.String(), "cmdline") {
		t.Error("командная строка не должна попадать в ответ")
	}

	/* Ошибки ввода */
	for name, tc := range map[string]struct {
		path string
		want int
	}{
		"нет at":          {"/api/timeline/moment", http.StatusBadRequest},
		"плохой at":       {"/api/timeline/moment?at=вчера", http.StatusBadRequest},
		"нет данных":      {"/api/timeline/moment?at=2001-01-01T00:00:00", http.StatusNotFound},
		"плохой from":     {"/api/timeline?from=abc", http.StatusBadRequest},
		"from позже to":   {"/api/timeline?from=2030-01-01T00:00:00&to=2029-01-01T00:00:00", http.StatusBadRequest},
		"запись без JSON": {"/api/timeline", http.StatusMethodNotAllowed},
	} {
		method := "GET"
		if name == "запись без JSON" {
			method = "POST"
		}
		body := ""
		if method == "POST" {
			body = "{}"
		}
		if got := s.do(method, tc.path, admin, body, nil).Code; got != tc.want {
			t.Errorf("%s: ожидали %d, получили %d", name, tc.want, got)
		}
	}
}

func TestTimelineDisabled(t *testing.T) {
	s := newTestServer(t)
	admin := s.setupAdmin(t)
	services.InitTimeline(nil, 0)

	rec := s.do("GET", "/api/timeline", admin, "", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"enabled":false`) {
		t.Errorf("при выключенной хронологии график отвечает enabled=false: %d %s", rec.Code, rec.Body.String())
	}
	if got := s.do("GET", "/api/timeline/moment?at=2026-12-11T03:14:00", admin, "", nil).Code; got != http.StatusNotFound {
		t.Errorf("разбор при выключенной хронологии: ожидали 404, получили %d", got)
	}
}
