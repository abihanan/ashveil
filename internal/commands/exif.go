package commands

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"image"
)

const (
	webpExifFlag = 0x08
)

type riffChunk struct {
	fourcc string
	data   []byte
}

// ApplyExif menyisipkan metadata stiker (packname/author) ke buffer WebP.
// Tanpa packname dan author, buffer dikembalikan apa adanya.
func ApplyExif(webpData []byte, packname, author string) ([]byte, error) {
	if packname == "" && author == "" {
		return webpData, nil
	}
	if len(webpData) < 12 || string(webpData[0:4]) != "RIFF" || string(webpData[8:12]) != "WEBP" {
		return nil, errors.New("bukan webp")
	}

	var chunks []riffChunk
	pos := 12
	for pos+8 <= len(webpData) {
		fourcc := string(webpData[pos : pos+4])
		size := int(binary.LittleEndian.Uint32(webpData[pos+4 : pos+8]))
		start := pos + 8
		end := start + size
		if end > len(webpData) {
			return nil, errors.New("chunk webp rusak")
		}
		if fourcc != "EXIF" {
			chunks = append(chunks, riffChunk{fourcc: fourcc, data: webpData[start:end]})
		}
		pos = end
		if size%2 == 1 {
			pos++
		}
	}

	hasVP8X := len(chunks) > 0 && chunks[0].fourcc == "VP8X"
	if hasVP8X {
		if len(chunks[0].data) < 10 {
			return nil, errors.New("vp8x webp rusak")
		}
		chunks[0].data = append([]byte(nil), chunks[0].data...)
		chunks[0].data[0] |= webpExifFlag
	} else {
		cfg, _, err := image.DecodeConfig(bytes.NewReader(webpData))
		if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
			return nil, errors.New("ukuran webp tidak terbaca")
		}
		vp8x := make([]byte, 10)
		vp8x[0] = webpExifFlag
		w := uint32(cfg.Width - 1)
		h := uint32(cfg.Height - 1)
		vp8x[4], vp8x[5], vp8x[6] = byte(w), byte(w>>8), byte(w>>16)
		vp8x[7], vp8x[8], vp8x[9] = byte(h), byte(h>>8), byte(h>>16)
		chunks = append([]riffChunk{{fourcc: "VP8X", data: vp8x}}, chunks...)
	}

	meta := map[string]any{
		"sticker-pack-id":        "ashveil",
		"sticker-pack-name":      packname,
		"sticker-pack-publisher": author,
		"emojis":                 []string{""},
	}
	jsonBuf, err := json.Marshal(meta)
	if err != nil {
		return nil, err
	}
	exif := []byte{
		0x49, 0x49, 0x2a, 0x00, 0x08, 0x00, 0x00, 0x00, 0x01, 0x00, 0x41, 0x57,
		0x07, 0x00, 0x00, 0x00, 0x00, 0x00, 0x16, 0x00, 0x00, 0x00,
	}
	binary.LittleEndian.PutUint32(exif[14:18], uint32(len(jsonBuf)))
	exif = append(exif, jsonBuf...)
	chunks = append(chunks, riffChunk{fourcc: "EXIF", data: exif})

	var body bytes.Buffer
	body.WriteString("WEBP")
	for _, c := range chunks {
		body.WriteString(c.fourcc)
		var sz [4]byte
		binary.LittleEndian.PutUint32(sz[:], uint32(len(c.data)))
		body.Write(sz[:])
		body.Write(c.data)
		if len(c.data)%2 == 1 {
			body.WriteByte(0)
		}
	}
	out := bytes.NewBuffer(make([]byte, 0, 8+body.Len()))
	out.WriteString("RIFF")
	var total [4]byte
	binary.LittleEndian.PutUint32(total[:], uint32(body.Len()))
	out.Write(total[:])
	out.Write(body.Bytes())
	return out.Bytes(), nil
}
