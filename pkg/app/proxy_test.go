package app

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync/atomic"
	"testing"
	"time"

	"github.com/lkarlslund/jetkvm-desktop/pkg/connectproxy"
	"github.com/lkarlslund/jetkvm-desktop/pkg/session"
)

func TestAutoProxyFallsBackToDirectRTC(t *testing.T) {
	srv, parent, stop := startAppEmulator(t)
	defer stop()
	target, _ := url.Parse(srv.BaseURL())
	var relayAttempts, wsAttempts, requests atomic.Int32
	forwarder := http.DefaultTransport.(*http.Transport).Clone()
	forwarder.Proxy = nil
	defer forwarder.CloseIdleConnections()
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "CONNECT" {
			if r.Host == "relay.invalid:3478" {
				relayAttempts.Add(1)
				http.Error(w, "relay unavailable", 502)
				return
			}
			if r.Host != target.Host {
				http.Error(w, "unexpected destination", 403)
				return
			}
			upstream, err := net.Dial("tcp", target.Host)
			if err != nil {
				http.Error(w, "device", 502)
				return
			}
			client, buf, err := w.(http.Hijacker).Hijack()
			if err != nil {
				upstream.Close()
				return
			}
			wsAttempts.Add(1)
			fmt.Fprint(buf, "HTTP/1.1 200 OK\r\n\r\n")
			buf.Flush()
			go func() { io.Copy(upstream, client); upstream.Close() }()
			io.Copy(client, upstream)
			client.Close()
			return
		}
		if r.URL.Host != target.Host {
			http.Error(w, "unexpected destination", 403)
			return
		}
		requests.Add(1)
		q := r.Clone(r.Context())
		q.RequestURI = ""
		resp, err := forwarder.RoundTrip(q)
		if err != nil {
			http.Error(w, "device", 502)
			return
		}
		defer resp.Body.Close()
		for k, v := range resp.Header {
			w.Header()[k] = v
		}
		w.WriteHeader(resp.StatusCode)
		io.Copy(w, resp.Body)
	}))
	defer proxy.Close()
	profile := connectproxy.Profile{Enabled: true, Auto: true, Endpoint: proxy.URL, TURN: "turn:relay.invalid:3478?transport=tcp", TURNUser: "test", TURNPassword: "test"}
	ctrl := session.New(session.Config{BaseURL: srv.BaseURL(), Password: "secret", Proxy: profile})
	ctx, cancel := context.WithTimeout(parent, 45*time.Second)
	defer cancel()
	ctrl.Start(ctx)
	defer ctrl.Stop()
	for ctx.Err() == nil {
		s := ctrl.Snapshot()
		if s.Phase == session.PhaseConnected && s.HIDReady && s.ProxyRoute == "Direct WebRTC" {
			if relayAttempts.Load() == 0 || requests.Load() == 0 || wsAttempts.Load() < 2 {
				t.Fatalf("relay %d, HTTP %d, WS %d", relayAttempts.Load(), requests.Load(), wsAttempts.Load())
			}
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("no working fallback: %s", ctrl.Snapshot().LastError)
}
