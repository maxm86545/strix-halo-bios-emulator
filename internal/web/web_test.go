package web_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/maxm86545/strix-halo-bios-emulator/internal/web"
)

const self = "127.0.0.1:6080"

type mouse struct{ moved, pressed string }

func (m *mouse) MoveMouse(dx, dy int) error {
	m.moved = strings.Repeat("x", dx) + strings.Repeat("y", dy)
	return nil
}

func (m *mouse) MouseButton(name string, _ bool) error {
	m.pressed = name
	return nil
}

func request(t *testing.T, h http.Handler, method, path, host, origin, body string) int {
	t.Helper()
	r := httptest.NewRequestWithContext(t.Context(), method, path, strings.NewReader(body))
	r.Host = host
	r.Header.Set("Origin", origin)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w.Code
}

func TestScreenRejectsForeignPages(t *testing.T) {
	h := web.Handler("x", "/nonexistent", t.TempDir(), new(mouse))
	screen := func(host, origin string) int { return request(t, h, http.MethodGet, "/screen", host, origin, "") }
	assert.Equal(t, http.StatusForbidden, screen(self, "http://evil.example"))
	assert.Equal(t, http.StatusForbidden, screen(self, ""))
	assert.Equal(t, http.StatusForbidden, screen("evil.example:6080", "http://evil.example:6080"), "DNS rebinding")
	assert.Equal(t, http.StatusBadGateway, screen(self, "http://"+self), "allowed, but there is no QEMU")
	assert.Equal(t, http.StatusBadGateway, screen("localhost:6080", "http://localhost:6080"))
}

func TestMouse(t *testing.T) {
	m := new(mouse)
	h := web.Handler("x", "/nonexistent", t.TempDir(), m)
	post := func(origin, body string) int { return request(t, h, http.MethodPost, "/mouse", self, origin, body) }
	assert.Equal(t, http.StatusForbidden, post("http://evil.example", `{"dx":1,"dy":1}`))
	assert.Empty(t, m.moved)
	assert.Equal(t, http.StatusOK, post("http://"+self, `{"dx":2,"dy":1}`))
	assert.Equal(t, "xxy", m.moved)
	assert.Equal(t, http.StatusOK, post("http://"+self, `{"button":"left","down":true}`))
	assert.Equal(t, "left", m.pressed)
	assert.Equal(t, http.StatusBadRequest, post("http://"+self, `nonsense`))
}
