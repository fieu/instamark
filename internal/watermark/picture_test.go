package watermark

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/png"
	"testing"

	"instamark/internal/mediatest"
)

func TestPictureOrientation(t *testing.T) {
	plain := mediatest.Encoded(t, "jpg", mediatest.Halves(80, 40, mediatest.Blue))
	// Where the red half is once upright: left, top, right or bottom.
	for o, want := range map[int]string{0: "left", 1: "left", 2: "right", 3: "right", 4: "left", 5: "top", 6: "top", 7: "bottom", 8: "bottom", 9: "left"} {
		for _, order := range []binary.AppendByteOrder{binary.BigEndian, binary.LittleEndian} {
			exif := []byte("Exif\x00\x00MM\x00\x2a")
			if order == binary.AppendByteOrder(binary.LittleEndian) {
				exif = []byte("Exif\x00\x00II\x2a\x00")
			}
			exif = order.AppendUint32(exif, 8)
			exif = order.AppendUint16(exif, 1)
			exif = order.AppendUint16(exif, 0x0112)
			exif = order.AppendUint16(exif, 3)
			exif = order.AppendUint32(exif, 1)
			exif = order.AppendUint16(exif, uint16(o))
			exif = append(exif, 0, 0)
			data := append([]byte{0xff, 0xd8, 0xff, 0xe1}, binary.BigEndian.AppendUint16(nil, uint16(len(exif)+2))...)
			data = append(append(data, exif...), plain[2:]...)
			wm, err := fromPicture(data)
			if err != nil {
				t.Fatal(err)
			}
			w, h := int(wm.W), int(wm.H)
			at := map[string]image.Point{"left": {w / 8, h / 2}, "right": {w * 7 / 8, h / 2}, "top": {w / 2, h / 8}, "bottom": {w / 2, h * 7 / 8}}[want]
			if got := wm.picture.At(at.X, at.Y); !mediatest.Near(got, mediatest.Red, 25) || (w > h) != (want == "left" || want == "right") {
				t.Errorf("orientation %d: %v by %v, %v at the %s", o, w, h, got, want)
			}
			// Cut short, it is an error or a picture, never a crash.
			for n := range len(exif) + 10 {
				orientation(data[:n])
			}
		}
	}
}

func TestPictureSizes(t *testing.T) {
	wm, err := fromPicture(mediatest.Encoded(t, "png", image.NewGray(image.Rect(0, 0, 8000, 1000))))
	if err != nil || wm.W != maxPicture || wm.H != maxPicture/8 {
		t.Errorf("%+v, %v", wm, err)
	}
	// A small file that claims to be huge.
	bomb := mediatest.Encoded(t, "png", image.NewGray(image.Rect(0, 0, 1, 1)))
	binary.BigEndian.PutUint32(bomb[16:], 1<<20)
	binary.BigEndian.PutUint32(bomb[20:], 1<<20)
	binary.BigEndian.PutUint32(bomb[29:], crc32.ChecksumIEEE(bomb[12:29]))
	if _, err := FromImage(bomb); err != ErrTooLarge {
		t.Errorf("huge picture: %v", err)
	}
	if _, err := FromImage(bomb[:40]); err == nil {
		t.Error("a cut file is a logo")
	}
}

func BenchmarkPicture(b *testing.B) {
	var data bytes.Buffer
	png.Encode(&data, image.NewGray(image.Rect(0, 0, 4000, 3000)))
	wm, err := fromPicture(data.Bytes())
	if err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for i := range b.N {
		wm.draw(image.Pt(600+i%2, 450), 70)
	}
}
