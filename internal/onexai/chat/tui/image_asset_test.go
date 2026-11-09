// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package tui

import (
	"testing"

	"github.com/onexstack/onexai/pkg/media"
)

// TestPayloadAssetID pins that a message frame's images are read from the first
// reference, and that a frame with none answers empty rather than an index into
// nothing.
func TestPayloadAssetID(t *testing.T) {
	if got := payloadAssetID(nil); got != "" {
		t.Errorf("payloadAssetID(nil) = %q, want empty", got)
	}
	refs := []media.Ref{{AssetID: "img_a"}, {AssetID: "img_b"}}
	if got := payloadAssetID(refs); got != "img_a" {
		t.Errorf("payloadAssetID = %q, want the first ref's asset id", got)
	}
}

// TestMaybeFetchImageRoutesBySource pins the decision that makes a drawn picture
// visible: an asset id means the bytes are read from this service, and a message
// id alone means they come from the IM backend. Neither queueing on the other's
// path would work — the backend has no message for a drawing, and a stored
// image is not a message.
func TestMaybeFetchImageRoutesBySource(t *testing.T) {
	newModel := func() *Model {
		return &Model{imgs: newImageRenderer(), client: nil}
	}

	cases := []struct {
		name        string
		msgID       string
		contentType string
		assetID     string
		wantQueued  bool
	}{
		{name: "a stored image is queued from its asset id", msgID: "asset:img_a", contentType: "image", assetID: "img_a", wantQueued: true},
		{name: "a backend image is queued from its message id", msgID: "om_1", contentType: "image", wantQueued: true},
		{name: "an asset id is enough without the content type", msgID: "asset:img_a", assetID: "img_a", wantQueued: true},
		{name: "plain text is not queued", msgID: "om_1", contentType: "text"},
		{name: "a message with no id is not queued", contentType: "image"},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			m := newModel()
			cmd := m.maybeFetchImage(tt.msgID, "conv", tt.contentType, tt.assetID)
			if got := cmd != nil; got != tt.wantQueued {
				t.Errorf("maybeFetchImage(%q, %q, %q) queued = %v, want %v",
					tt.msgID, tt.contentType, tt.assetID, got, tt.wantQueued)
			}
		})
	}
}
