package client

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gen2brain/malgo"
	"github.com/pion/webrtc/v4"
	"github.com/pion/webrtc/v4/pkg/media"
	"github.com/zaf/g711"
)

// PCMU is a bidirectional codec supported by JetKVM firmware.
type sessionAudio struct {
	mu                 sync.Mutex
	closed             bool
	playing, recording atomic.Bool
	track              *webrtc.TrackLocalStaticSample
	output, input      *soundDevice
	pcmMu              sync.Mutex
	pcm                []byte
}

type soundDevice struct {
	ctx *malgo.AllocatedContext
	dev *malgo.Device
}

func openSound(kind malgo.DeviceType, cb malgo.DataProc) (*soundDevice, error) {
	ctx, err := malgo.InitContext(nil, malgo.ContextConfig{}, nil)
	if err != nil {
		return nil, err
	}
	cfg := malgo.DefaultDeviceConfig(kind)
	cfg.SampleRate = 8000
	cfg.PeriodSizeInFrames = 160
	cfg.Capture.Format = malgo.FormatS16
	cfg.Playback.Format = malgo.FormatS16
	cfg.Capture.Channels = 1
	cfg.Playback.Channels = 1
	d, err := malgo.InitDevice(ctx.Context, cfg, malgo.DeviceCallbacks{Data: cb})
	if err == nil {
		err = d.Start()
	}
	if err != nil {
		if d != nil {
			d.Uninit()
		}
		_ = ctx.Uninit()
		ctx.Free()
		return nil, err
	}
	return &soundDevice{ctx, d}, nil
}
func (d *soundDevice) close() {
	if d != nil {
		d.dev.Uninit()
		_ = d.ctx.Uninit()
		d.ctx.Free()
	}
}

func (a *sessionAudio) negotiate(pc *webrtc.PeerConnection) error {
	codec := webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypePCMU, ClockRate: 8000}
	track, err := webrtc.NewTrackLocalStaticSample(codec, "microphone", "desktop")
	if err != nil {
		return err
	}
	tr, err := pc.AddTransceiverFromTrack(track, webrtc.RTPTransceiverInit{Direction: webrtc.RTPTransceiverDirectionSendrecv})
	if err != nil {
		return err
	}
	if err = tr.SetCodecPreferences([]webrtc.RTPCodecParameters{{RTPCodecCapability: codec, PayloadType: 0}}); err != nil {
		return err
	}
	a.mu.Lock()
	a.track = track
	a.mu.Unlock()
	go func() {
		buf := make([]byte, 1500)
		for {
			if _, _, err := tr.Sender().Read(buf); err != nil {
				return
			}
		}
	}()
	return nil
}

func (a *sessionAudio) receive(track *webrtc.TrackRemote) {
	for {
		pkt, _, err := track.ReadRTP()
		if err != nil {
			return
		}
		a.mu.Lock()
		if a.output != nil {
			data := g711.DecodeUlaw(pkt.Payload)
			a.pcmMu.Lock()
			a.pcm = append(a.pcm, data...)
			// Bound queued audio to 200ms so an old burst cannot build up latency.
			if len(a.pcm) > 3200 {
				a.pcm = a.pcm[len(a.pcm)-3200:]
			}
			a.pcmMu.Unlock()
		}
		a.mu.Unlock()
	}
}
func (a *sessionAudio) close() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.closed = true
	a.recording.Store(false)
	a.playing.Store(false)
	a.input.close()
	a.input = nil
	a.output.close()
	a.output = nil
}
func (c *Client) AudioActive(mic bool) bool {
	if mic {
		return c.audio.recording.Load()
	}
	return c.audio.playing.Load()
}
func (c *Client) SetAudio(ctx context.Context, mic, on bool) error {
	a := &c.audio
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.closed || a.track == nil {
		return errors.New("audio session is unavailable")
	}
	if mic {
		if !on {
			a.recording.Store(false)
			a.input.close()
			a.input = nil
			return nil
		}
		if a.input != nil {
			return nil
		}
		var st struct{ Active bool }
		if err := c.Call(ctx, "getMicrophoneState", nil, &st); err != nil {
			return fmt.Errorf("microphone support: %w", err)
		}
		if !st.Active {
			return errors.New("enable the Microphone USB device in Settings first")
		}
		track := a.track
		dev, err := openSound(malgo.Capture, func(_, in []byte, frames uint32) {
			if len(in) > 0 {
				_ = track.WriteSample(media.Sample{Data: g711.EncodeUlaw(in), Duration: time.Duration(frames) * time.Second / 8000})
			}
		})
		if err != nil {
			return err
		}
		a.recording.Store(true)
		a.input = dev
		return nil
	}
	if !on {
		a.playing.Store(false)
		a.output.close()
		a.output = nil
		a.pcmMu.Lock()
		a.pcm = nil
		a.pcmMu.Unlock()
		return nil
	}
	if a.output != nil {
		return nil
	}
	devices, err := c.GetUSBDevices(ctx)
	if err != nil {
		return err
	}
	if !devices.Audio {
		return errors.New("enable the Audio USB device in Settings first")
	}
	dev, err := openSound(malgo.Playback, func(out, _ []byte, _ uint32) {
		a.pcmMu.Lock()
		n := copy(out, a.pcm)
		a.pcm = a.pcm[n:]
		a.pcmMu.Unlock()
		clear(out[n:])
	})
	if err != nil {
		return err
	}
	if err = c.Call(ctx, "setAudioConfig", map[string]any{"params": map[string]bool{"enabled": true}}, nil); err != nil {
		dev.close()
		return err
	}
	a.playing.Store(true)
	a.output = dev
	return nil
}
