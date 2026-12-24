package discordgo

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
)

// SnowflakeTimestamp returns the creation time of a Snowflake ID relative to the creation of Discord.
func SnowflakeTimestamp(ID string) (t time.Time, err error) {
	i, err := strconv.ParseInt(ID, 10, 64)
	if err != nil {
		return
	}
	timestamp := (i >> 22) + 1420070400000
	t = time.Unix(0, timestamp*1000000)
	return
}

// MultipartBodyWithJSON returns the contentType and body for a discord request
// data  : The object to encode for payload_json in the multipart request
// files : Files to include in the request
func MultipartBodyWithJSON(data interface{}, files []*File) (requestContentType string, requestBody []byte, err error) {
	payload, err := Marshal(data)
	if err != nil {
		return
	}

	var rnd [30]byte
	if _, err = rand.Read(rnd[:]); err != nil {
		return
	}
	var boundary [60]byte
	hex.Encode(boundary[:], rnd[:])

	var body bytes.Buffer
	// Pre-size the buffer once for known-size attachments so we avoid repeated
	// doubling and copying of large payloads.
	const maxReserve = 8 << 20
	size := len(payload) + 256
	if len(files) > 0 {
		for _, file := range files {
			if file == nil {
				continue
			}
			length := 0
			switch reader := file.Reader.(type) {
			case *bytes.Reader:
				if reader != nil {
					length = reader.Len()
				}
			case *bytes.Buffer:
				if reader != nil {
					length = reader.Len()
				}
			}
			if length <= maxReserve-size-512 {
				size += length + 512
			}
		}
	}
	if size <= maxReserve {
		body.Grow(size)
	}

	// payload_json part
	body.WriteString("--")
	body.Write(boundary[:])
	body.WriteString("\r\nContent-Disposition: form-data; name=\"payload_json\"\r\nContent-Type: application/json\r\n\r\n")
	body.Write(payload)

	var idxBuf [20]byte
	for i, file := range files {
		// Guard against nil files/readers: dereferencing them here would
		// panic the caller (e.g. GuildStickerCreate with a nil file).
		if file == nil || file.Reader == nil {
			err = fmt.Errorf("multipart file %d is nil or has no Reader", i)
			return
		}

		contentType := file.ContentType
		if contentType == "" {
			contentType = "application/octet-stream"
		}

		body.WriteString("\r\n--")
		body.Write(boundary[:])
		body.WriteString("\r\nContent-Disposition: form-data; name=\"files[")
		body.Write(strconv.AppendInt(idxBuf[:0], int64(i), 10))
		body.WriteString("]\"; filename=\"")
		writeEscapedQuoted(&body, file.Name)
		body.WriteString("\"\r\nContent-Type: ")
		body.WriteString(contentType)
		body.WriteString("\r\n\r\n")

		switch reader := file.Reader.(type) {
		case *bytes.Buffer:
			body.Write(reader.Bytes())
		case *bytes.Reader:
			if _, err = reader.WriteTo(&body); err != nil {
				return
			}
		default:
			if _, err = io.Copy(&body, reader); err != nil {
				return
			}
		}
	}

	body.WriteString("\r\n--")
	body.Write(boundary[:])
	body.WriteString("--\r\n")

	return "multipart/form-data; boundary=" + string(boundary[:]), body.Bytes(), nil
}

// writeEscapedQuoted writes s to b escaping '\' and '"' (same rules as
// mime/multipart's quoteEscaper) without allocating when no escaping is needed.
func writeEscapedQuoted(b *bytes.Buffer, s string) {
	if !strings.ContainsAny(s, `\"`) {
		b.WriteString(s)
		return
	}
	b.WriteString(quoteEscaper.Replace(s))
}

func avatarURL(avatarHash, defaultAvatarURL, staticAvatarURL, animatedAvatarURL, size string) string {
	var URL string
	if avatarHash == "" {
		URL = defaultAvatarURL
	} else if strings.HasPrefix(avatarHash, "a_") {
		URL = animatedAvatarURL
	} else {
		URL = staticAvatarURL
	}

	if size != "" {
		return URL + "?size=" + size
	}
	return URL
}

func bannerURL(bannerHash, staticBannerURL, animatedBannerURL, size string) string {
	var URL string
	if bannerHash == "" {
		return ""
	} else if strings.HasPrefix(bannerHash, "a_") {
		URL = animatedBannerURL
	} else {
		URL = staticBannerURL
	}

	if size != "" {
		return URL + "?size=" + size
	}
	return URL
}

func iconURL(iconHash, staticIconURL, animatedIconURL, size string) string {
	var URL string
	if iconHash == "" {
		return ""
	} else if strings.HasPrefix(iconHash, "a_") {
		URL = animatedIconURL
	} else {
		URL = staticIconURL
	}

	if size != "" {
		return URL + "?size=" + size
	}
	return URL
}
