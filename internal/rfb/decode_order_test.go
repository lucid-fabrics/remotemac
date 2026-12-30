package rfb

import (
	"bytes"
	"testing"
)

var resize32 = rectangleBytes(0, 0, 32, 32, EncodingDesktopSize)

func concat(parts ...[]byte) []byte {
	return bytes.Join(parts, nil)
}

func drawn(t *testing.T, client *Client, x, y int) []byte {
	t.Helper()
	pixel := pixelAt(client, x, y)
	if bytes.Equal(pixel, make([]byte, 4)) {
		t.Fatalf("nothing was drawn at %d,%d", x, y)
	}
	return pixel
}

// A resize drops every held image rectangle, including in-bounds ones that
// were only waiting behind an out-of-bounds one. Fresh rectangles after the
// resize decode normally, with the cache numbering starting again.
func TestMVSInBoundsBehindHeldRectangle(t *testing.T) {
	client := smallClient(concat(
		mvsRectangle(24, 0, mvsFullRefine(false, 3)),
		mvsRectangle(0, 0, mvsFullRefine(true, 3)),
		resize32,
		mvsRectangle(24, 0, mvsFullRefine(false, 3)),
		mvsRectangle(0, 8, mvsFullCache(1)),
	))
	if _, err := client.receiveRectangles(3); err != nil {
		t.Fatal(err)
	}
	if len(client.decoders.deferred) != 0 || client.decoders.deferredBytes != 0 {
		t.Fatal("the held rectangles were not dropped on resize")
	}
	if _, err := client.receiveRectangles(2); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(pixelAt(client, 0, 0), make([]byte, 4)) {
		t.Fatal("the queued rectangle was drawn despite the resize drop")
	}
	first := drawn(t, client, 24, 0)
	if got := drawn(t, client, 0, 8); !bytes.Equal(got, first) {
		t.Fatalf("cache entry 1 drew %v, want the fresh tile %v", got, first)
	}
}

// A quantisation update behind a waiting rectangle applies in stream order:
// the frame after the resize decodes with the new tables.
func TestMVSQuantizationBehindHeldRectangle(t *testing.T) {
	refine := mvsRectangle(0, 8, mvsFullRefine(false, 3))
	plain := smallClient(concat(resize32, refine))
	if _, err := plain.receiveRectangles(2); err != nil {
		t.Fatal(err)
	}
	reference := smallClient(concat(resize32, mvsRectangle(0, 0, mvsQuantization(120)), refine))
	if _, err := reference.receiveRectangles(3); err != nil {
		t.Fatal(err)
	}
	want := pixelAt(reference, 0, 8)
	if bytes.Equal(want, pixelAt(plain, 0, 8)) {
		t.Fatal("the quantisation update changes nothing, the test cannot tell the order")
	}
	client := smallClient(concat(
		mvsRectangle(24, 0, mvsFullRefine(false, 3)),
		mvsRectangle(0, 0, mvsQuantization(120)),
		resize32,
		refine,
	))
	if _, err := client.receiveRectangles(4); err != nil {
		t.Fatal(err)
	}
	if got := pixelAt(client, 0, 8); !bytes.Equal(got, want) {
		t.Fatalf("frame after the resize drew %v, want %v with the new tables", got, want)
	}
}

// LastRect ends the update early. The resize still drops the waiting
// rectangle, and the bytes after LastRect are never read.
func TestMVSHeldEndsWithLastRect(t *testing.T) {
	client := smallClient(concat(
		mvsRectangle(24, 0, mvsFullRefine(false, 3)),
		resize32,
		rectangleBytes(0, 0, 0, 0, EncodingLastRect),
		[]byte("never read"),
	))
	if _, err := client.receiveRectangles(4); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(pixelAt(client, 24, 0), make([]byte, 4)) {
		t.Fatal("the held rectangle was drawn despite the resize drop")
	}
	if len(client.decoders.deferred) != 0 {
		t.Fatal("a rectangle still waits")
	}
}
