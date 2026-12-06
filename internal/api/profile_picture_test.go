package api

import (
	"bytes"
	"errors"
	"image"
	"image/jpeg"
	"image/png"
	"testing"
)

func pictureData(t *testing.T, dimensions image.Rectangle, format string) []byte {
	t.Helper()

	var data bytes.Buffer
	img := image.NewGray(dimensions)

	var err error
	if format == "jpeg" {
		err = jpeg.Encode(&data, img, nil)
	} else {
		err = png.Encode(&data, img)
	}

	if err != nil {
		t.Fatal(err)
	}

	return data.Bytes()
}

func TestEncodePicture(t *testing.T) {
	for _, format := range []string{"png", "jpeg"} {
		input := pictureData(t, image.Rect(0, 0, 3, 2), format)
		input = append(input, "extra metadata"...)

		output, media, err := encodePicture(input)
		if err != nil {
			t.Fatal(err)
		}

		cfg, got, err := image.DecodeConfig(bytes.NewReader(output))
		if err != nil || got != format || cfg.Width != 3 || cfg.Height != 2 || media != "image/"+format ||
			bytes.Contains(output, []byte("extra metadata")) {
			t.Fatal("expected a re-encoded picture of the same format and dimensions")
		}
	}

	for _, rect := range []image.Rectangle{image.Rect(0, 0, 4097, 1), image.Rect(0, 0, 2049, 2048)} {
		if _, _, err := encodePicture(pictureData(t, rect, "png")); !errors.Is(err, errProfilePicture) {
			t.Fatal("expected picture dimensions to be rejected")
		}
	}

	var out pictureBuffer
	if _, err := out.Write(make([]byte, maxPictureBytes)); err != nil {
		t.Fatal(err)
	}

	if _, err := out.Write([]byte{1}); !errors.Is(err, errProfileTooLarge) || out.buf.Len() != maxPictureBytes {
		t.Fatal("re-encoded picture exceeded the byte limit")
	}
}
