package client

import (
	"bytes"
	"net"
	"testing"
	"time"

	"github.com/pion/webrtc/v4"
	"github.com/pion/webrtc/v4/pkg/media"
)

func TestDesktopAudioRoundTrip(t *testing.T) {
	newPeer := func() *webrtc.PeerConnection {
		var settings webrtc.SettingEngine
		settings.SetIncludeLoopbackCandidate(true)
		settings.SetIPFilter(func(ip net.IP) bool { return ip.IsLoopback() })
		pc, err := webrtc.NewAPI(webrtc.WithSettingEngine(settings)).NewPeerConnection(webrtc.Configuration{})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { pc.Close() })
		return pc
	}
	local, remote := newPeer(), newPeer()
	var audio sessionAudio
	if err := audio.negotiate(local); err != nil {
		t.Fatal(err)
	}
	codec := webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypePCMU, ClockRate: 8000}
	playback, err := webrtc.NewTrackLocalStaticSample(codec, "audio", "kvm")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = remote.AddTrack(playback); err != nil {
		t.Fatal(err)
	}
	payload := bytes.Repeat([]byte{0x7f}, 160)
	received := make(chan string, 2)
	for label, peer := range map[string]*webrtc.PeerConnection{"playback": local, "microphone": remote} {
		peer.OnTrack(func(track *webrtc.TrackRemote, _ *webrtc.RTPReceiver) {
			pkt, _, err := track.ReadRTP()
			if err == nil && track.Codec().MimeType == webrtc.MimeTypePCMU && bytes.Equal(pkt.Payload, payload) {
				received <- label
			}
		})
	}
	exchange := func(sender, receiver *webrtc.PeerConnection, desc webrtc.SessionDescription) {
		done := webrtc.GatheringCompletePromise(sender)
		if err := sender.SetLocalDescription(desc); err != nil {
			t.Fatal(err)
		}
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Fatal("ICE gathering timed out")
		}
		if err := receiver.SetRemoteDescription(*sender.LocalDescription()); err != nil {
			t.Fatal(err)
		}
	}
	offer, err := local.CreateOffer(nil)
	if err != nil {
		t.Fatal(err)
	}
	exchange(local, remote, offer)
	answer, err := remote.CreateAnswer(nil)
	if err != nil {
		t.Fatal(err)
	}
	exchange(remote, local, answer)
	timer := time.NewTimer(10 * time.Second)
	defer timer.Stop()
	ticker := time.NewTicker(20 * time.Millisecond)
	defer ticker.Stop()
	seen := map[string]bool{}
	for len(seen) < 2 {
		select {
		case label := <-received:
			seen[label] = true
		case <-timer.C:
			t.Fatalf("audio timed out, received %v", seen)
		case <-ticker.C:
			for _, track := range []*webrtc.TrackLocalStaticSample{audio.track, playback} {
				if err := track.WriteSample(media.Sample{Data: payload, Duration: 20 * time.Millisecond}); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
}
