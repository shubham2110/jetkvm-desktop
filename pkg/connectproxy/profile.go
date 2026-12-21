package connectproxy

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/pquerna/otp/totp"
	"golang.org/x/net/proxy"
)

// Profile is stored in the OS credential vault. User-supplied secrets must never be logged.
type Profile struct {
	Enabled, DirectRTC, Auto           bool
	TURN, TURNUser, TURNPassword       string
	Endpoint, Username, Password, Seed string
}

func (p Profile) URL(now time.Time) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(p.Endpoint))
	if err != nil || u.Hostname() == "" || u.User != nil || u.Path != "" && u.Path != "/" || u.RawQuery != "" || u.Fragment != "" {
		return nil, errors.New("enter a proxy URL with scheme and host; enter credentials separately")
	}
	var defaultPort string
	switch u.Scheme {
	case "http":
		defaultPort = "80"
	case "https":
		defaultPort = "443"
	case "socks", "socks5", "socks5h":
		defaultPort = "1080"
		u.Scheme = "socks5"
	case "socks4", "socks4a":
		defaultPort = "1080"
	default:
		return nil, errors.New("use http, https, socks4, socks4a, socks5 or socks5h")
	}
	port := u.Port()
	if port == "" {
		port = defaultPort
	}
	n, err := strconv.Atoi(port)
	if err != nil || n < 1 || n > 65535 {
		return nil, errors.New("invalid proxy port")
	}
	u.Host = net.JoinHostPort(u.Hostname(), port)
	u.Path = ""
	password := p.Password
	if p.Username == "" && (p.Password != "" || p.Seed != "") {
		return nil, errors.New("enter a proxy username")
	}
	if strings.HasPrefix(u.Scheme, "socks4") && (p.Password != "" || p.Seed != "" || strings.ContainsRune(p.Username, 0)) {
		return nil, errors.New("SOCKS4 supports a user ID only")
	}
	if p.Seed != "" {
		seed := strings.ToUpper(strings.Join(strings.Fields(p.Seed), ""))
		code, err := totp.GenerateCode(seed, now)
		if err != nil {
			return nil, errors.New("invalid Base32 TOTP key")
		}
		password += code
	}
	if u.Scheme == "socks5" && (len(p.Username) > 255 || len(password) > 255) {
		return nil, errors.New("SOCKS5 credentials exceed 255 bytes")
	}
	if p.Username != "" {
		u.User = url.UserPassword(p.Username, password)
	}
	return u, nil
}

func (p Profile) ConfigureHTTP(t *http.Transport) {
	// HTTP forward proxies support plain HTTP requests as well as CONNECT for TLS.
	scheme, _, _ := strings.Cut(strings.ToLower(strings.TrimSpace(p.Endpoint)), ":")
	if scheme == "http" || scheme == "https" {
		t.Proxy = func(*http.Request) (*url.URL, error) { return p.URL(time.Now()) }
		return
	}
	t.Proxy = nil
	t.DialContext = p.DialContext
}

func (p Profile) Dial(network, address string) (net.Conn, error) {
	return p.DialContext(context.Background(), network, address)
}
func (p Profile) DialContext(parent context.Context, network, address string) (net.Conn, error) {
	ctx, cancel := context.WithTimeout(parent, 15*time.Second)
	defer cancel()
	u, err := p.URL(time.Now())
	if err != nil {
		return nil, err
	}
	d := &net.Dialer{}
	if u.Scheme == "socks5" {
		var auth *proxy.Auth
		if u.User != nil {
			pw, _ := u.User.Password()
			auth = &proxy.Auth{User: u.User.Username(), Password: pw}
		}
		dialer, err := proxy.SOCKS5("tcp", u.Host, auth, d)
		if err != nil {
			return nil, err
		}
		return dialer.(proxy.ContextDialer).DialContext(ctx, network, address)
	}
	conn, err := d.DialContext(ctx, "tcp", u.Host)
	if err != nil {
		return nil, err
	}
	raw := conn
	stop := context.AfterFunc(ctx, func() { raw.Close() })
	defer stop()
	deadline, _ := ctx.Deadline()
	conn.SetDeadline(deadline)
	if u.Scheme == "https" {
		secure := tls.Client(conn, &tls.Config{ServerName: u.Hostname(), MinVersion: tls.VersionTLS12})
		if err = secure.HandshakeContext(ctx); err != nil {
			conn.Close()
			return nil, err
		}
		conn = secure
	}
	if strings.HasPrefix(u.Scheme, "socks4") {
		err = p.connect4(ctx, conn, address, u.Scheme == "socks4a")
	} else {
		req := &http.Request{Method: "CONNECT", URL: &url.URL{Opaque: address}, Host: address, Header: make(http.Header)}
		if u.User != nil {
			pw, _ := u.User.Password()
			req.Header.Set("Proxy-Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(u.User.Username()+":"+pw)))
		}
		if err = req.Write(conn); err == nil {
			reader := bufio.NewReader(conn)
			var resp *http.Response
			resp, err = http.ReadResponse(reader, req)
			if err == nil && resp.StatusCode != 200 {
				err = fmt.Errorf("proxy CONNECT returned HTTP %d", resp.StatusCode)
			}
			if err == nil && reader.Buffered() > 0 {
				conn = &bufferedConn{conn, reader}
			}
		}
	}
	if err != nil {
		conn.Close()
		return nil, err
	}
	if !stop() {
		conn.Close()
		return nil, ctx.Err()
	}
	if err = conn.SetDeadline(time.Time{}); err != nil {
		conn.Close()
		return nil, err
	}
	return conn, nil
}

type bufferedConn struct {
	net.Conn
	r *bufio.Reader
}

func (c *bufferedConn) Read(b []byte) (int, error) { return c.r.Read(b) }
func (p Profile) connect4(ctx context.Context, c net.Conn, address string, remoteDNS bool) error {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return err
	}
	n, err := strconv.ParseUint(port, 10, 16)
	if err != nil {
		return err
	}
	ip := net.ParseIP(host)
	if ip == nil && !remoteDNS {
		ips, err := net.DefaultResolver.LookupIP(ctx, "ip4", host)
		if err != nil {
			return err
		}
		if len(ips) == 0 {
			return errors.New("no IPv4 address for SOCKS4 target")
		}
		ip = ips[0]
	}
	useName := ip == nil
	if useName {
		ip = net.IPv4(0, 0, 0, 1)
	}
	if ip.To4() == nil {
		return errors.New("SOCKS4 requires an IPv4 destination")
	}
	var msg bytes.Buffer
	msg.Write([]byte{4, 1})
	binary.Write(&msg, binary.BigEndian, uint16(n))
	msg.Write(ip.To4())
	msg.WriteString(p.Username)
	msg.WriteByte(0)
	if useName {
		msg.WriteString(host)
		msg.WriteByte(0)
	}
	if _, err = c.Write(msg.Bytes()); err != nil {
		return err
	}
	var reply [8]byte
	if _, err = io.ReadFull(c, reply[:]); err != nil {
		return err
	}
	if reply[0] != 0 || reply[1] != 90 {
		return fmt.Errorf("SOCKS4 CONNECT rejected (code %d)", reply[1])
	}
	return nil
}
