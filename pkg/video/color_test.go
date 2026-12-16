package video

import (
	"bytes"
	"image"
	"image/color"
	"testing"
)

func TestVideoLevels(t *testing.T) {
	for _, tc := range []struct {
		name      string
		signal    videoSignal
		height    int
		y, cb, cr byte
		want      color.RGBA
	}{
		{"video black", videoSignal{}, 1080, 16, 128, 128, color.RGBA{0, 0, 0, 255}},
		{"video white", videoSignal{}, 1080, 235, 128, 128, color.RGBA{255, 255, 255, 255}},
		{"full shadow", videoSignal{fullRange: true}, 1080, 16, 128, 128, color.RGBA{16, 16, 16, 255}},
		{"full highlight", videoSignal{fullRange: true}, 1080, 235, 128, 128, color.RGBA{235, 235, 235, 255}},
		{"HD red", videoSignal{}, 1080, 63, 102, 240, color.RGBA{255, 1, 0, 255}},
		{"SD red", videoSignal{}, 480, 81, 90, 240, color.RGBA{254, 0, 0, 255}},
		{"explicit SD matrix on HD", videoSignal{matrix: 6}, 1080, 81, 90, 240, color.RGBA{254, 0, 0, 255}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			planes := image.NewYCbCr(image.Rect(0, 0, 3, 3), image.YCbCrSubsampleRatio420)
			for i := range planes.Y {
				planes.Y[i] = tc.y
			}
			for i := range planes.Cb {
				planes.Cb[i], planes.Cr[i] = tc.cb, tc.cr
			}
			f := DecodedImage{planes, tc.signal.conversion(tc.height)}
			if got := f.RGBAImage().RGBAAt(2, 2); got != tc.want {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestRangeFromSequenceHeader(t *testing.T) {
	// High-profile SPS with the VUI full-range flag set.
	accessUnit := []byte{0, 0, 0, 1, 0x67, 0x64, 0, 0x1f, 0xac, 0xd9, 0x40, 0x50, 0x05, 0xbb, 0x01, 0x6c, 0x80, 0, 0, 3, 0, 0x80, 0, 0, 0x1e, 0x07, 0x8c, 0x18, 0xcb}
	var signal videoSignal
	signal.update(accessUnit)
	signal.update([]byte{0, 0, 1, 0x61, 0x80})
	if !signal.fullRange {
		t.Fatal("full-range metadata lost")
	}
	limited := bytes.Clone(accessUnit)
	limited[15] &^= 4
	signal.update(limited)
	if signal.fullRange {
		t.Fatal("limited-range SPS did not replace full-range metadata")
	}
}
