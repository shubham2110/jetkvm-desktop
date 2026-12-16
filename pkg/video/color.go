package video

import (
	"image"
	"image/color"
	"math"

	"github.com/bluenviron/mediacommon/v2/pkg/codecs/h264"
)

// The H.264 sequence header describes how the decoder's YCbCr planes are
// to be displayed. Keep it with the frame, including across stream changes.
type videoSignal struct {
	fullRange bool
	matrix    uint8
}

func (s *videoSignal) update(accessUnit []byte) {
	var nals h264.AnnexB
	if nals.Unmarshal(accessUnit) != nil {
		return
	}
	for _, nal := range nals {
		if len(nal) == 0 || h264.NALUType(nal[0]&31) != h264.NALUTypeSPS {
			continue
		}
		var seq h264.SPS
		if seq.Unmarshal(nal) != nil {
			continue
		}
		*s = videoSignal{}
		if vui := seq.VUI; vui != nil && vui.VideoSignalTypePresentFlag {
			s.fullRange = vui.VideoFullRangeFlag
			if vui.ColourDescriptionPresentFlag {
				s.matrix = vui.MatrixCoefficients
			}
		}
	}
}

type conversion struct{ offset, y, redCr, greenCb, greenCr, blueCb int }

func (s videoSignal) conversion(height int) conversion {
	// JetKVM uses BT.709 above 576 lines and BT.601 for SD when unspecified.
	kr, kb := 0.299, 0.114
	switch s.matrix {
	case 1:
		kr, kb = 0.2126, 0.0722
	case 5, 6: // BT.470BG / SMPTE 170M (BT.601 coefficients)
	case 9:
		kr, kb = 0.2627, 0.0593 // BT.2020 non-constant luminance
	default:
		if height > 576 {
			kr, kb = 0.2126, 0.0722
		}
	}
	offset := 16
	yGain, chromaGain := 255.0/219, 255.0/224
	if s.fullRange {
		offset = 0
		yGain, chromaGain = 1, 1
	}
	fixed := func(v float64) int { return int(math.Round(v * 16384)) }
	kg := 1 - kr - kb
	return conversion{offset: offset, y: fixed(yGain), redCr: fixed(chromaGain * 2 * (1 - kr)),
		greenCb: fixed(-chromaGain * 2 * kb * (1 - kb) / kg), greenCr: fixed(-chromaGain * 2 * kr * (1 - kr) / kg), blueCb: fixed(chromaGain * 2 * (1 - kb))}
}

func channel(v int) uint8 { return uint8(min(255, max(0, (v+8192)>>14))) }

func (m conversion) pixel(y, cb, cr byte) color.RGBA {
	luma := (int(y) - m.offset) * m.y
	u, v := int(cb)-128, int(cr)-128
	return color.RGBA{R: channel(luma + m.redCr*v), G: channel(luma + m.greenCb*u + m.greenCr*v), B: channel(luma + m.blueCb*u), A: 255}
}

// DecodedImage retains the original I420 planes until a viewer needs RGB.
type DecodedImage struct {
	planes *image.YCbCr
	matrix conversion
}

func (f *DecodedImage) Bounds() image.Rectangle { return f.planes.Rect }
func (*DecodedImage) ColorModel() color.Model   { return color.RGBAModel }
func (f *DecodedImage) At(x, y int) color.Color {
	if !(image.Point{X: x, Y: y}).In(f.Bounds()) {
		return color.RGBA{}
	}
	c := f.planes.YCbCrAt(x, y)
	return f.matrix.pixel(c.Y, c.Cb, c.Cr)
}

// RGBAImage converts a displayed frame, outside the RTP receive loop.
func (f *DecodedImage) RGBAImage() *image.RGBA {
	src := f.planes
	dst := image.NewRGBA(src.Rect)
	w := src.Rect.Dx()
	for y := 0; y < src.Rect.Dy(); y++ {
		// OpenH264 returns zero-origin I420 (one chroma sample per 2x2 luma samples).
		luma := src.Y[y*src.YStride:][:w]
		u, v := src.Cb[(y/2)*src.CStride:], src.Cr[(y/2)*src.CStride:]
		row := dst.Pix[y*dst.Stride:][:4*w]
		for x, yy := range luma {
			p := f.matrix.pixel(yy, u[x/2], v[x/2])
			out := row[x*4:][:4]
			out[0], out[1], out[2], out[3] = p.R, p.G, p.B, 255
		}
	}
	return dst
}
