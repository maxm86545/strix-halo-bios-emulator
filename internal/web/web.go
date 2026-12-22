package web

import (
	"context"
	_ "embed"
	"encoding/json/v2"
	"io"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
)

//go:embed index.html
var page []byte

type Mouse interface {
	MoveMouse(dx, dy int) error
	MouseButton(name string, down bool) error
}

// Handler: the screen has no password, so only pages of this very server may connect.
func Handler(name, socket, novnc string, mouse Mouse) http.Handler {
	proxy := &httputil.ReverseProxy{
		Rewrite: func(r *httputil.ProxyRequest) {
			r.SetURL(&url.URL{Scheme: "http", Host: "qemu"})
			r.Out.URL.Path = "/"
			r.Out.Header.Set("Sec-WebSocket-Protocol", "binary") // QEMU insists on it, noVNC does not send it
		},
		ModifyResponse: func(r *http.Response) error {
			r.Header.Del("Sec-WebSocket-Protocol")
			return nil
		},
		Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "unix", socket)
		}},
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(page) })
	mux.Handle("GET /novnc/", http.StripPrefix("/novnc/", http.FileServer(http.Dir(novnc))))
	mux.HandleFunc("/name", func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, name) })
	mux.Handle("/screen", ownPage(proxy))
	mux.Handle("POST /mouse", ownPage(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var e struct {
			Button string `json:"button"`
			DX     int    `json:"dx"`
			DY     int    `json:"dy"`
			Down   bool   `json:"down"`
		}
		if err := json.UnmarshalRead(r.Body, &e); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		var err error
		if e.Button != "" {
			err = mouse.MouseButton(e.Button, e.Down)
		} else {
			err = mouse.MoveMouse(e.DX, e.DY)
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
		}
	})))
	return mux
}

func ownPage(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if o, err := url.Parse(r.Header.Get("Origin")); err != nil || o.Host != r.Host || !local(r.Host) {
			http.Error(w, "foreign origin", http.StatusForbidden)
			return
		}
		h.ServeHTTP(w, r)
	})
}

// local rejects domain names that somebody pointed at this address (DNS rebinding).
func local(host string) bool {
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.Trim(host, "[]")
	return host == "localhost" || net.ParseIP(host) != nil
}
