package connectproxy

import (
	"bufio"
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pion/turn/v4"
	"github.com/pion/webrtc/v4"
	"github.com/pquerna/otp/totp"
)

const vectorSeed = "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"

func TestProxyPasswordRotation(t *testing.T) {
	p := Profile{Endpoint: "https://proxy.example", Username: "tester", Password: "prefix", Seed: vectorSeed}
	for _, v := range []struct {
		at   int64
		want string
	}{{59, "prefix287082"}, {1111111109, "prefix081804"}} {
		u, err := p.URL(time.Unix(v.at, 0))
		if err != nil {
			t.Fatal(err)
		}
		pw, _ := u.User.Password()
		if pw != v.want {
			t.Fatal("incorrect password suffix")
		}
	}
	p.Endpoint = "socks4a://proxy.example"
	if _, err := p.URL(time.Now()); err == nil {
		t.Fatal("unexpected SOCKS4 password support")
	}
}
func TestWholeSessionTURNThroughProxy(t *testing.T) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv, err := turn.NewServer(turn.ServerConfig{Realm: "test", AuthHandler: func(user, realm string, _ net.Addr) ([]byte, bool) {
		return turn.GenerateAuthKey(user, realm, "relay-test"), user == "test"
	}, ListenerConfigs: []turn.ListenerConfig{{Listener: listener, RelayAddressGenerator: &turn.RelayAddressGeneratorStatic{RelayAddress: net.IPv4(127, 0, 0, 1), Address: "127.0.0.1"}}}})
	if err != nil {
		listener.Close()
		t.Fatal(err)
	}
	defer srv.Close()
	var tunnels atomic.Int32
	proxyServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "CONNECT" || r.Host != listener.Addr().String() {
			http.Error(w, "unexpected destination", 403)
			return
		}
		code, _ := totp.GenerateCode(vectorSeed, time.Now())
		auth := "Basic " + base64.StdEncoding.EncodeToString([]byte("test:prefix"+code))
		if r.Header.Get("Proxy-Authorization") != auth {
			http.Error(w, "auth", 407)
			return
		}
		upstream, err := net.Dial("tcp", r.Host)
		if err != nil {
			http.Error(w, "relay", 502)
			return
		}
		downstream, buf, err := w.(http.Hijacker).Hijack()
		if err != nil {
			upstream.Close()
			return
		}
		tunnels.Add(1)
		fmt.Fprint(buf, "HTTP/1.1 200 OK\r\n\r\n")
		buf.Flush()
		go func() { io.Copy(upstream, downstream); upstream.Close() }()
		io.Copy(downstream, upstream)
		downstream.Close()
	}))
	defer proxyServer.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	p := Profile{Enabled: true, Endpoint: proxyServer.URL, Username: "test", Password: "prefix", Seed: vectorSeed, TURN: "turn:" + listener.Addr().String() + "?transport=tcp", TURNUser: "test", TURNPassword: "relay-test"}
	a, err := p.Peer(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	var se webrtc.SettingEngine
	se.SetIncludeLoopbackCandidate(true)
	b, err := webrtc.NewAPI(webrtc.WithSettingEngine(se)).NewPeerConnection(webrtc.Configuration{})
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	got := make(chan string, 1)
	b.OnDataChannel(func(dc *webrtc.DataChannel) {
		dc.OnMessage(func(m webrtc.DataChannelMessage) { got <- string(m.Data) })
	})
	dc, err := a.CreateDataChannel("route", nil)
	if err != nil {
		t.Fatal(err)
	}
	dc.OnOpen(func() { dc.SendText("ok") })
	exchange := func(from, to *webrtc.PeerConnection, desc webrtc.SessionDescription) {
		t.Helper()
		gather := webrtc.GatheringCompletePromise(from)
		if err := from.SetLocalDescription(desc); err != nil {
			t.Fatal(err)
		}
		select {
		case <-gather:
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
		sdp := from.LocalDescription()
		if from == a && (!strings.Contains(sdp.SDP, " typ relay") || strings.Contains(sdp.SDP, " typ host")) {
			t.Fatal("expected only relay candidates")
		}
		if err := to.SetRemoteDescription(*sdp); err != nil {
			t.Fatal(err)
		}
	}
	offer, err := a.CreateOffer(nil)
	if err != nil {
		t.Fatal(err)
	}
	exchange(a, b, offer)
	answer, err := b.CreateAnswer(nil)
	if err != nil {
		t.Fatal(err)
	}
	exchange(b, a, answer)
	select {
	case msg := <-got:
		if msg != "ok" || tunnels.Load() == 0 {
			t.Fatal("no tunneled data")
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
}
func TestSOCKSHandshake(t *testing.T) {
	for _, scheme := range []string{"socks4", "socks4a", "socks5h"} {
		t.Run(scheme, func(t *testing.T) {
			l, err := net.Listen("tcp4", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer l.Close()
			done := make(chan error, 1)
			go func() {
				c, err := l.Accept()
				if err != nil {
					done <- err
					return
				}
				defer c.Close()
				c.SetDeadline(time.Now().Add(3 * time.Second))
				r := bufio.NewReader(c)
				if scheme == "socks5h" {
					head := make([]byte, 2)
					io.ReadFull(r, head)
					r.Discard(int(head[1]))
					c.Write([]byte{5, 2})
					io.ReadFull(r, head)
					user := make([]byte, head[1])
					io.ReadFull(r, user)
					n, _ := r.ReadByte()
					pw := make([]byte, n)
					io.ReadFull(r, pw)
					if string(user) != "user" || string(pw) != "pw" {
						done <- fmt.Errorf("bad SOCKS auth")
						return
					}
					c.Write([]byte{1, 0})
					req := make([]byte, 5)
					io.ReadFull(r, req)
					if req[3] != 3 {
						done <- fmt.Errorf("expected proxied DNS")
						return
					}
					r.Discard(int(req[4]) + 2)
					c.Write([]byte{5, 0, 0, 1, 127, 0, 0, 1, 0, 1})
				} else {
					head := make([]byte, 8)
					io.ReadFull(r, head)
					user, _ := r.ReadString(0)
					if head[0] != 4 || user != "user\x00" {
						done <- fmt.Errorf("bad SOCKS4 user")
						return
					}
					if scheme == "socks4a" {
						host, _ := r.ReadString(0)
						if host != "target.test\x00" {
							done <- fmt.Errorf("bad remote hostname")
							return
						}
					}
					c.Write([]byte{0, 90, 0, 0, 0, 0, 0, 0})
				}
				done <- nil
			}()
			p := Profile{Endpoint: scheme + "://" + l.Addr().String(), Username: "user"}
			dest := "target.test:80"
			if scheme == "socks4" {
				dest = "127.0.0.1:80"
			}
			if scheme == "socks5h" {
				p.Password = "pw"
			}
			c, err := p.Dial("tcp", dest)
			if err != nil {
				t.Fatal(err)
			}
			c.Close()
			if err := <-done; err != nil {
				t.Fatal(err)
			}
		})
	}
}
