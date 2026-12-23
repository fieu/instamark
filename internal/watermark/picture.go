package watermark

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/draw"
	_ "image/jpeg"
	_ "image/png"

	_ "golang.org/x/image/bmp"
	xdraw "golang.org/x/image/draw"
)

// ImageTypes are the extensions of the files a watermark can come from.
var ImageTypes = []string{"svg", "png", "jpg", "jpeg", "bmp"}

const (
	maxPicture       = 4000      // pixels along a side, more than a 4K video shows
	maxPicturePixels = 100 << 20 // that a file may unpack to
)

// ErrTooLarge is the error of a picture too large to read.
var ErrTooLarge = errors.New("it has too many pixels")

// fromPicture reads a PNG, JPG or BMP. The error is image.ErrFormat for
// anything else.
func fromPicture(data []byte) (*Watermark, error) {
	config, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if config.Width <= 0 || config.Height <= 0 {
		return nil, errors.New("it has no size")
	}
	if config.Width > maxPicturePixels/config.Height {
		return nil, ErrTooLarge
	}
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	size := src.Bounds().Size()
	img := image.NewRGBA(image.Rectangle{Max: size})
	draw.Draw(img, img.Rect, src, src.Bounds().Min, draw.Src)
	if k := maxPicture / float64(max(size.X, size.Y)); k < 1 {
		img = shrink(img, k)
	}
	if format == "jpeg" {
		img = upright(img, orientation(data))
	}
	wm := &Watermark{W: float64(img.Rect.Dx()), H: float64(img.Rect.Dy()), picture: img}
	for max(img.Rect.Dx(), img.Rect.Dy()) > 500 {
		img = shrink(img, 0.5)
		wm.smaller = append(wm.smaller, img)
	}
	return wm, nil
}

func shrink(img *image.RGBA, k float64) *image.RGBA {
	size := img.Rect.Size()
	small := image.NewRGBA(image.Rect(0, 0, max(1, int(float64(size.X)*k)), max(1, int(float64(size.Y)*k))))
	xdraw.BiLinear.Scale(small, small.Rect, img, img.Rect, draw.Src, nil)
	return small
}

// orientation is how a JPEG's camera was held, from 1 to 8 as Exif has it, or 1
// when it does not say.
func orientation(data []byte) int {
	for i := 2; i+4 <= len(data) && data[i] == 0xff && data[i+1] != 0xda; { // until the pixels
		marker, end := data[i+1], i+2+int(binary.BigEndian.Uint16(data[i+2:]))
		if end > len(data) || end < i+4 {
			return 1
		}
		tiff, ok := bytes.CutPrefix(data[i+4:end], []byte("Exif\x00\x00"))
		i = end
		if marker != 0xe1 || !ok || len(tiff) < 8 {
			continue
		}
		var order binary.ByteOrder = binary.BigEndian
		if tiff[0] == 'I' {
			order = binary.LittleEndian
		}
		at := uint64(order.Uint32(tiff[4:]))
		if at+2 > uint64(len(tiff)) {
			return 1
		}
		entries := tiff[at+2:]
		for range order.Uint16(tiff[at:]) {
			if len(entries) < 12 {
				return 1
			}
			if order.Uint16(entries) == 0x0112 {
				if o := int(order.Uint16(entries[8:])); o >= 1 && o <= 8 {
					return o
				}
				return 1
			}
			entries = entries[12:]
		}
	}
	return 1
}

// upright turns and flips a picture that was taken in an orientation.
func upright(src *image.RGBA, orientation int) *image.RGBA {
	if orientation == 1 {
		return src
	}
	w, h := src.Rect.Dx(), src.Rect.Dy()
	size := image.Pt(w, h)
	if orientation >= 5 {
		size = image.Pt(h, w)
	}
	out := image.NewRGBA(image.Rectangle{Max: size})
	for y := range h {
		for x := range w {
			var to image.Point
			switch orientation {
			case 2:
				to = image.Pt(w-1-x, y)
			case 3:
				to = image.Pt(w-1-x, h-1-y)
			case 4:
				to = image.Pt(x, h-1-y)
			case 5:
				to = image.Pt(y, x)
			case 6:
				to = image.Pt(h-1-y, x)
			case 7:
				to = image.Pt(h-1-y, w-1-x)
			case 8:
				to = image.Pt(y, w-1-x)
			}
			copy(out.Pix[out.PixOffset(to.X, to.Y):][:4], src.Pix[src.PixOffset(x, y):][:4])
		}
	}
	return out
}
