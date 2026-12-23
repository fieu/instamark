package video

import (
	"fmt"
	"image"
	"image/color"
	"math"
)

// The transfer functions of HDR videos, as ffmpeg names them.
const (
	hlg = "arib-std-b67" // of phones and broadcasts
	pq  = "smpte2084"    // of HDR10 and films
)

// How bright ordinary white is in an HDR video, by BT.2408, and the brightest
// that the pictures made from one tell apart, in nits.
const (
	whiteNits = 203
	peakNits  = 1000
)

// toSDR is the filter that turns HDR frames into ordinary ones, for the
// preview and for small files. It takes only filters that every ffmpeg has:
// Homebrew's lacks zscale. The curves work on each color alone, first to light
// from 0 to peakNits, and at last to BT.709 with the highlights rolled off.
func toSDR(transfer string) string {
	const (
		v     = "(val/maxval)"
		light = "if(lte(" + v + ",0.5)," + v + "*" + v + "/3,(exp((" + v + "-0.55991073)/0.17883277)+0.28466892)/12)"
		root  = "pow(" + v + ",1/78.84375)"
	)
	curve := "pow(" + light + ",1.2)"
	if transfer == pq {
		curve = fmt.Sprintf("min(1,%d*pow(max(%s-0.8359375,0)/(18.8515625-18.6875*%s),1/0.1593017578125))", 10000/peakNits, root, root)
	}
	x := fmt.Sprintf("(%s*%d/%d)", v, peakNits, whiteNits)
	sdr := fmt.Sprintf("pow(if(lte(%s,0.7),%s,0.7+0.3*(1-exp((0.7-%s)/0.3))),1/2.2)", x, x, x)
	each := func(curve string) string {
		return fmt.Sprintf("lutrgb='r=maxval*%[1]s:g=maxval*%[1]s:b=maxval*%[1]s'", curve)
	}
	return "scale=in_color_matrix=bt2020:in_range=tv,format=gbrp16le," + each(curve) +
		",colorchannelmixer=1.6605:-0.5876:-0.0728:0:-0.1246:1.1329:-0.0083:0:-0.0182:-0.1006:1.1187:0," + each(sdr) +
		",setparams=color_primaries=bt709:color_trc=bt709"
}

// toHDR gives a picture the colors that look the same in an HDR video.
func toHDR(img *image.RGBA, transfer string) *image.NRGBA64 {
	var linear [256]float64 // nits
	for i := range linear {
		linear[i] = whiteNits * math.Pow(float64(i)/255, 2.2)
	}
	convert := func(c color.NRGBA) color.NRGBA64 {
		r, g, b := linear[c.R], linear[c.G], linear[c.B]
		r, g, b = 0.6274*r+0.3293*g+0.0433*b, 0.0691*r+0.9195*g+0.0114*b, 0.0164*r+0.0880*g+0.8956*b
		curve := func(nits float64) float64 {
			y := math.Pow(nits/10000, 0.1593017578125)
			return math.Pow((0.8359375+18.8515625*y)/(1+18.6875*y), 78.84375)
		}
		if transfer == hlg {
			// A screen raises the brightness, by all three colors, to 1.2.
			scene := math.Pow(max(1e-9, (0.2627*r+0.6780*g+0.0593*b)/peakNits), (1-1.2)/1.2) / peakNits
			curve = func(nits float64) float64 {
				if e := nits * scene; e > 1.0/12 {
					return 0.17883277*math.Log(12*e-0.28466892) + 0.55991073
				} else {
					return math.Sqrt(3 * e)
				}
			}
		}
		to16 := func(nits float64) uint16 { return uint16(math.Round(65535 * min(1, max(0, curve(nits))))) }
		return color.NRGBA64{to16(r), to16(g), to16(b), uint16(c.A) * 0x101}
	}
	out := image.NewNRGBA64(img.Rect)
	var last color.NRGBA
	var converted color.NRGBA64 // the one of last, as most pixels are like their neighbor
	for y := img.Rect.Min.Y; y < img.Rect.Max.Y; y++ {
		for x := img.Rect.Min.X; x < img.Rect.Max.X; x++ {
			c := img.RGBAAt(x, y)
			if c.A == 0 {
				continue
			}
			if n := color.NRGBAModel.Convert(c).(color.NRGBA); n != last {
				last, converted = n, convert(n)
			}
			out.SetNRGBA64(x, y, converted)
		}
	}
	return out
}
