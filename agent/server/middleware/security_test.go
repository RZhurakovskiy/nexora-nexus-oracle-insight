package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

var testOptions = SecurityOptions{
	AllowedOrigins: []string{"http://localhost:5173"},
	AllowedHosts:   []string{"localhost", "127.0.0.1", "::1"},
}

func serve(handler http.Handler, method, target, host string, headers map[string]string, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	req.Host = host
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func okHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })
}

func TestHostCheck(t *testing.T) {
	h := Security(testOptions)(okHandler())
	for host, want := range map[string]int{
		"localhost:8080":  http.StatusOK,
		"127.0.0.1:8080":  http.StatusOK,
		"[::1]:8080":      http.StatusOK,
		"evil.example":    http.StatusForbidden,
		"evil.example:80": http.StatusForbidden,
	} {
		if got := serve(h, "GET", "/api/x", host, nil, "").Code; got != want {
			t.Errorf("Host %q: получили %d, ожидали %d", host, got, want)
		}
	}
}

func TestOriginCheckAndCORSHeaders(t *testing.T) {
	h := Security(testOptions)(okHandler())

	allowed := serve(h, "GET", "/api/x", "localhost:8080", map[string]string{"Origin": "http://localhost:5173"}, "")
	if allowed.Code != http.StatusOK || allowed.Header().Get("Access-Control-Allow-Origin") != "http://localhost:5173" {
		t.Errorf("разрешённый Origin: код %d, ACAO %q", allowed.Code, allowed.Header().Get("Access-Control-Allow-Origin"))
	}

	evil := serve(h, "GET", "/api/x", "localhost:8080", map[string]string{"Origin": "https://evil.example"}, "")
	if evil.Code != http.StatusForbidden || evil.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Errorf("чужой Origin: код %d, ACAO %q", evil.Code, evil.Header().Get("Access-Control-Allow-Origin"))
	}

	if serve(h, "GET", "/api/x", "localhost:8080", nil, "").Code != http.StatusOK {
		t.Error("запрос без Origin (не браузер) должен проходить к проверке авторизации")
	}
}

func TestPreflight(t *testing.T) {
	h := Security(testOptions)(okHandler())

	ok := serve(h, "OPTIONS", "/api/x", "localhost:8080", map[string]string{"Origin": "http://localhost:5173"}, "")
	if ok.Code != http.StatusNoContent || !strings.Contains(ok.Header().Get("Access-Control-Allow-Headers"), "Authorization") {
		t.Errorf("предзапрос разрешённого Origin: код %d, заголовки %q", ok.Code, ok.Header().Get("Access-Control-Allow-Headers"))
	}

	evil := serve(h, "OPTIONS", "/api/x", "localhost:8080", map[string]string{"Origin": "https://evil.example"}, "")
	if evil.Code != http.StatusForbidden {
		t.Errorf("предзапрос чужого Origin должен давать 403, получили %d", evil.Code)
	}
}

func TestPostRequiresJSON(t *testing.T) {
	h := Security(testOptions)(okHandler())

	if got := serve(h, "POST", "/api/x", "localhost:8080", map[string]string{"Content-Type": "text/plain"}, "{}").Code; got != http.StatusUnsupportedMediaType {
		t.Errorf("text/plain: ожидали 415, получили %d", got)
	}
	if got := serve(h, "POST", "/api/x", "localhost:8080", nil, "{}").Code; got != http.StatusUnsupportedMediaType {
		t.Errorf("без Content-Type: ожидали 415, получили %d", got)
	}
	if got := serve(h, "POST", "/api/x", "localhost:8080", map[string]string{"Content-Type": "application/json; charset=utf-8"}, "{}").Code; got != http.StatusOK {
		t.Errorf("application/json: ожидали 200, получили %d", got)
	}
}

func TestBodyIsLimited(t *testing.T) {
	var readErr error
	h := Security(testOptions)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		buf := make([]byte, maxBodyBytes+10)
		_, readErr = r.Body.Read(buf)
		for readErr == nil {
			_, readErr = r.Body.Read(buf)
		}
	}))
	big := strings.Repeat("a", maxBodyBytes+100)
	serve(h, "POST", "/api/x", "localhost:8080", map[string]string{"Content-Type": "application/json"}, big)
	if readErr == nil || readErr.Error() == "EOF" {
		t.Errorf("тело больше лимита должно обрываться ошибкой, получили %v", readErr)
	}
}

func TestOriginChecker(t *testing.T) {
	check := OriginChecker(testOptions)
	mk := func(origin string) *http.Request {
		r := httptest.NewRequest("GET", "/ws/cpu", nil)
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		return r
	}
	if !check(mk("")) || !check(mk("http://localhost:5173")) {
		t.Error("пустой и разрешённый Origin должны проходить")
	}
	if check(mk("https://evil.example")) {
		t.Error("чужой Origin для WebSocket должен отклоняться")
	}
}
