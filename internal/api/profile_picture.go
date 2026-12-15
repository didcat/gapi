package api

import (
	"bytes"
	"errors"
	"image"
	"image/jpeg"
	"image/png"

	"did.cat/gapi/internal/storage"
)

const (
	maxPictureBytes = storage.MaxPictureBytes
	maxPictureEdge  = 4096
	maxPictureArea  = 4 << 20
)

var (
	errProfilePicture  = errors.New("invalid profile picture")
	errProfileTooLarge = errors.New("profile exceeds size limit")
)

func encodePicture(data []byte) ([]byte, string, error) {
	if len(data) > maxPictureBytes {
		return nil, "", errProfileTooLarge
	}

	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || (format != "jpeg" && format != "png") || cfg.Width < 1 || cfg.Height < 1 ||
		cfg.Width > maxPictureEdge || cfg.Height > maxPictureEdge || cfg.Width*cfg.Height > maxPictureArea {
		return nil, "", errProfilePicture
	}

	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, "", errProfilePicture
	}

	var out pictureBuffer
	if format == "jpeg" {
		err = jpeg.Encode(&out, img, &jpeg.Options{Quality: 90})
	} else {
		err = png.Encode(&out, img)
	}

	if err != nil {
		return nil, "", err
	}

	return out.buf.Bytes(), "image/" + format, nil
}

type pictureBuffer struct {
	buf bytes.Buffer
}

func (b *pictureBuffer) Write(data []byte) (int, error) {
	if len(data) > maxPictureBytes-b.buf.Len() {
		return 0, errProfileTooLarge
	}

	return b.buf.Write(data)
}
