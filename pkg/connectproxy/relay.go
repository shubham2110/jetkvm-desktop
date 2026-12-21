package connectproxy

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"time"

	"github.com/pion/ice/v4"
	"github.com/pion/stun/v3"
	"github.com/pion/webrtc/v4"
)

func (p Profile) Validate() error {
	if _, err := p.URL(time.Now()); err != nil {
		return err
	}
	if p.DirectRTC || (p.Auto && p.TURN == "") {
		return nil
	}
	_, err := p.relay()
	return err
}
func (p Profile) relay() (*stun.URI, error) {
	u, err := stun.ParseURI(p.TURN)
	if err != nil || (u.Scheme != stun.SchemeTypeTURN && u.Scheme != stun.SchemeTypeTURNS) || u.Proto != stun.ProtoTypeTCP {
		return nil, errors.New("enter a TCP TURN URL, e.g. turn:relay.lan:3478?transport=tcp")
	}
	if p.TURNUser == "" || p.TURNPassword == "" {
		return nil, errors.New("enter TURN username and password")
	}
	return u, nil
}

type relayDialer struct {
	profile Profile
	uri     *stun.URI
	ctx     context.Context
}

func (d relayDialer) Dial(_, addr string) (net.Conn, error) {
	c, err := d.profile.DialContext(d.ctx, "tcp", addr)
	if err != nil || d.uri.Scheme != stun.SchemeTypeTURNS {
		return c, err
	}
	// Pion wraps its proxy connection in TURN framing; the dialer supplies TLS for turns:.
	secure := tls.Client(c, &tls.Config{ServerName: d.uri.Host, MinVersion: tls.VersionTLS12})
	ctx, cancel := context.WithTimeout(d.ctx, 15*time.Second)
	defer cancel()
	if err := secure.HandshakeContext(ctx); err != nil {
		c.Close()
		return nil, err
	}
	return secure, nil
}
func (p Profile) Peer(ctx context.Context) (*webrtc.PeerConnection, error) {
	if !p.Enabled || p.DirectRTC {
		return webrtc.NewPeerConnection(webrtc.Configuration{})
	}
	u, err := p.relay()
	if err != nil {
		return nil, err
	}
	var settings webrtc.SettingEngine
	settings.SetNetworkTypes([]webrtc.NetworkType{webrtc.NetworkTypeTCP4, webrtc.NetworkTypeUDP4})
	settings.SetICEMulticastDNSMode(ice.MulticastDNSModeDisabled)
	settings.SetICEProxyDialer(relayDialer{p, u, ctx})
	return webrtc.NewAPI(webrtc.WithSettingEngine(settings)).NewPeerConnection(webrtc.Configuration{
		ICETransportPolicy: webrtc.ICETransportPolicyRelay,
		ICEServers:         []webrtc.ICEServer{{URLs: []string{p.TURN}, Username: p.TURNUser, Credential: p.TURNPassword}},
	})
}
