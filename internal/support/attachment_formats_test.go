package support

import "testing"

func TestVoiceAttachmentFormats(t *testing.T) {
	cases := []struct {
		name, media string
		data        []byte
	}{
		{"voice.webm", "audio/webm", []byte{0x1a, 0x45, 0xdf, 0xa3, 0x9f, 0x42, 0x86, 0x81, 0x01}},
		{"voice.ogg", "audio/ogg", []byte("OggS\x00\x02\x00\x00\x00\x00\x00\x00\x00\x00")},
		{"voice.m4a", "audio/mp4", []byte("\x00\x00\x00\x18ftypM4A \x00\x00\x00\x00mp42isom")},
		{"voice.mp3", "audio/mpeg", []byte("ID3\x04\x00\x00\x00\x00\x00\x00\xff\xfb\x90\x64")},
		{"voice.mp3", "audio/mpeg", []byte{0xff, 0xfb, 0x90, 0x64, 0x00, 0x00, 0x00, 0x00}},
		{"voice.mp3", "audio/mpeg", []byte{0xff, 0xf3, 0x48, 0xc4, 0x00, 0x00, 0x00, 0x00}},
		{"voice.wav", "audio/wav", []byte("RIFF\x24\x00\x00\x00WAVEfmt \x10\x00\x00\x00")},
		{"voice.aac", "audio/aac", []byte{0xff, 0xf1, 0x50, 0x80, 0x02, 0x1f, 0xfc, 0x00}},
		{"voice.aac", "audio/aac", []byte{0xff, 0xf9, 0x50, 0x80, 0x02, 0x1f, 0xfc, 0x00}},
	}
	for _, c := range cases {
		meta, err := attachmentDetails(c.name, "voice", c.data)
		if err != nil || meta.MediaType != c.media || meta.Kind != "voice" {
			t.Fatalf("%s % x: got %+v, %v; want %s", c.name, c.data[:4], meta, err, c.media)
		}
	}
	for _, data := range [][]byte{
		[]byte("plain text is not audio"),
		[]byte("%PDF-1.7\n"),
		{0xff, 0xd8, 0xff, 0xe0, 0x00, 0x10, 'J', 'F', 'I', 'F'},
		{0xff, 0xe0, 0x00, 0x00},
		[]byte("RIFF\x24\x00\x00\x00AVI LIST"),
	} {
		if _, err := attachmentDetails("voice.bin", "voice", data); err != ErrInvalid {
			t.Fatalf("% x: got %v, want ErrInvalid", data[:4], err)
		}
	}
	meta, err := attachmentDetails("song.mp3", "file", []byte("ID3\x04\x00"))
	if err != nil || meta.MediaType != "application/octet-stream" {
		t.Fatalf("file attachments keep the opaque media type: %+v, %v", meta, err)
	}
}
