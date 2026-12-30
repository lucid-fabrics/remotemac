package rfb

import (
	"bytes"
	"encoding/binary"
	"testing"

	"github.com/nekohasekai/open-screen-sharing/internal/bgra"
)

// A partial update whose rectangle does not start on an 8-pixel boundary
// copies from the neighbouring tile's pixels (at y-8), not from the
// framebuffer-aligned tile grid. Deriving the source from the tile index
// read 8-(y%8) pixels too high and smeared every copy-above tile.
func TestMVSCopyAboveUnalignedRectangle(t *testing.T) {
	var primary bitWriter
	primary.bits(0, 1)                              // skipped by decodePartial
	for _, tileType := range []uint32{0, 1, 2, 2} { // white, copy left, copy above, copy above
		primary.bits(tileType, 3)
		primary.bits(0, 1) // repeat count 1
	}
	primary.bits(0x6d, 8)
	var secondary bitWriter
	secondary.bits(0x6d, 8)
	payload := []byte{0, 15, 25, 0, 0, 0}
	secondaryOffset := 6 + len(primary.bytes())
	payload[3] = byte(secondaryOffset >> 16)
	payload[4] = byte(secondaryOffset >> 8)
	payload[5] = byte(secondaryOffset)
	payload = append(payload, primary.bytes()...)
	payload = append(payload, secondary.bytes()...)
	body := binary.BigEndian.AppendUint32(nil, uint32(len(payload)))
	data := rectangleBytes(0, 37, 16, 16, EncodingMVS, append(body, payload...)...)
	client := newTestClient(data, &bytes.Buffer{})
	client.framebuffer = bgra.New(16, 64)
	client.width, client.height = 16, 64
	if _, err := client.receiveRectangles(1); err != nil {
		t.Fatal(err)
	}
	for _, at := range [][2]int{{0, 37}, {8, 37}, {0, 45}, {8, 45}} {
		got := pixelAt(client, at[0], at[1])
		if !bytes.Equal(got, []byte{255, 255, 255, 255}) {
			t.Fatalf("pixel at %d,%d = %v, want white", at[0], at[1], got)
		}
	}
}
