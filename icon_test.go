package main

import (
	"bytes"
	"encoding/binary"
	"image/png"
	"os"
	"testing"
)

// TestIcon produces the source Windows icon only when explicitly requested.
// Regenerate with ICON=1 go test -run TestIcon -count=1 .
func TestIcon(t *testing.T) {
	if os.Getenv("ICON") != "1" {
		t.Skip("icon generation not requested")
	}
	sizes := []int{16, 24, 32, 48, 64, 128, 256}
	var head, body bytes.Buffer
	write := func(v any) {
		if err := binary.Write(&head, binary.LittleEndian, v); err != nil {
			t.Fatal(err)
		}
	}
	write([3]uint16{0, 1, uint16(len(sizes))})
	for _, size := range sizes {
		icon := newCanvas(64, 64, float64(size)/64)
		icon.box(0, 0, 64, 64, 14, bg)
		icon.gem(7, 7, 50)
		start := body.Len()
		if err := png.Encode(&body, icon); err != nil {
			t.Fatal(err)
		}
		write([4]byte{byte(size), byte(size), 0, 0})
		write([2]uint16{1, 32})
		write([2]uint32{uint32(body.Len() - start), uint32(6 + len(sizes)*16 + start)})
	}
	if err := os.WriteFile("assets/divine.ico", append(head.Bytes(), body.Bytes()...), 0644); err != nil {
		t.Fatal(err)
	}
}
