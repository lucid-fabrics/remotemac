package rfb

import (
	"bytes"
	"strings"
	"testing"
)

// A rectangle held for a resize is dropped when the resize arrives: it was
// encoded against the pre-resize decoder state, and replaying it after the
// reset would decode it against cleared baselines and garble the frame. The
// server redraws the new geometry.
func TestMVSDeferredDroppedOnResize(t *testing.T) {
	client := smallClient(concat(
		mvsRectangle(24, 0, mvsFullRefine(false, 3)),
		resize32,
		mvsRectangle(24, 0, mvsFullRefine(false, 3)),
	))
	if _, err := client.receiveRectangles(2); err != nil {
		t.Fatal(err)
	}
	if len(client.decoders.deferred) != 0 || client.decoders.deferredBytes != 0 {
		t.Fatal("the held rectangle was not dropped on resize")
	}
	if !bytes.Equal(pixelAt(client, 24, 0), make([]byte, 4)) {
		t.Fatal("the held rectangle was drawn despite the drop")
	}
	if _, err := client.receiveRectangles(1); err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(pixelAt(client, 24, 0), make([]byte, 4)) {
		t.Fatal("the fresh rectangle after the resize was never drawn")
	}
}

// A rectangle held across an update boundary is still dropped when the
// resize arrives in a later update.
func TestMVSDeferredDroppedOnLaterResize(t *testing.T) {
	client := smallClient(concat(
		mvsRectangle(24, 0, mvsFullRefine(false, 3)),
		rectangleBytes(0, 0, 1, 1, EncodingRaw, 1, 2, 3, 255),
		resize32,
	))
	if _, err := client.receiveRectangles(2); err != nil {
		t.Fatalf("first update: %v", err)
	}
	if len(client.decoders.deferred) != 1 {
		t.Fatalf("%d rectangles wait, want 1", len(client.decoders.deferred))
	}
	if _, err := client.receiveRectangles(1); err != nil {
		t.Fatalf("second update: %v", err)
	}
	if len(client.decoders.deferred) != 0 || client.decoders.deferredBytes != 0 {
		t.Fatal("the held rectangle was not dropped on resize")
	}
	if !bytes.Equal(pixelAt(client, 24, 0), make([]byte, 4)) {
		t.Fatal("the held rectangle was drawn despite the drop")
	}
}

// With no fitting resize the session fails after the update limit, and the
// error says what was waiting.
func TestMVSHeldFailsAfterUpdateLimit(t *testing.T) {
	var data []byte
	data = append(data, mvsRectangle(24, 0, mvsFullRefine(false, 3))...)
	for i := 0; i < 3; i++ {
		data = append(data, rectangleBytes(0, 0, 1, 1, EncodingRaw, 1, 2, 3, 255)...)
	}
	client := smallClient(data)
	client.decoders.deferredUpdateLimit = 2
	for i := 0; i < 2; i++ {
		count := 1
		if i == 0 {
			count = 2
		}
		if _, err := client.receiveRectangles(count); err != nil {
			t.Fatalf("update %d: %v", i+1, err)
		}
	}
	_, err := client.receiveRectangles(1)
	if err == nil || !strings.Contains(err.Error(), "8x8 at 24,0") || !strings.Contains(err.Error(), "no resize that fits") {
		t.Fatalf("error %v, want the waiting rectangle named and no resize reported", err)
	}
	if len(client.decoders.deferred) != 0 || client.decoders.deferredBytes != 0 {
		t.Fatal("the queue was not dropped after the failure")
	}
}
