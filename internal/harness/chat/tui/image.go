// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package tui

import (
	"bytes"
	"image"
	"sync"

	tea "charm.land/bubbletea/v2"

	"code.feizaonet.com/ai/harness/internal/harness/chat"
	"code.feizaonet.com/ai/harness/internal/harness/chat/renderer"
	"code.feizaonet.com/ai/harness/internal/harness/store"
)

// imageRenderer owns the decoded-image cache and renders image messages into
// display lines. It is owned by the Model and shared with the MessageView via a
// setter so the view can render cached images while the Model drives fetches.
type imageRenderer struct {
	backend renderer.ImageBackend

	mu       sync.Mutex
	cache    map[string]*cachedImage // msgID → decoded image + rendered lines
	failed   map[string]bool         // msgID → download/decode permanently failed
	inFlight map[string]bool         // msgID → fetch already queued
}

type cachedImage struct {
	img   image.Image
	cellW int
	lines []string
}

func newImageRenderer() *imageRenderer {
	// Half-block ANSI is the image backend: it renders any decoded image as
	// true-colour U+2580 cells, works on every true-colour terminal, and slots
	// directly into the message view's line model (no terminal protocol, no
	// renderer changes).
	backend := renderer.NewHalfBlockBackend()
	return &imageRenderer{
		backend:  backend,
		cache:    make(map[string]*cachedImage),
		failed:   make(map[string]bool),
		inFlight: make(map[string]bool),
	}
}

// Render returns the display lines for an image message, or nil when not yet
// loaded (the caller renders a placeholder). Re-renders when the target width
// differs from the cached width (e.g. after a resize).
func (r *imageRenderer) Render(msgID string, cellW int) []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	c, ok := r.cache[msgID]
	if !ok || c.img == nil {
		return nil
	}
	if c.cellW != cellW || c.lines == nil {
		c.lines = r.backend.Render(c.img, cellW)
		c.cellW = cellW
	}
	return c.lines
}

// tryFetch atomically claims a fetch for msgID. Returns false if the image is
// already loaded, already failed, or already in flight.
func (r *imageRenderer) tryFetch(msgID string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, loaded := r.cache[msgID]; loaded {
		return false
	}
	if r.failed[msgID] || r.inFlight[msgID] {
		return false
	}
	r.inFlight[msgID] = true
	return true
}

func (r *imageRenderer) setLoaded(msgID string, img image.Image) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.inFlight, msgID)
	r.cache[msgID] = &cachedImage{img: img}
}

func (r *imageRenderer) setFailed(msgID string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.inFlight, msgID)
	r.failed[msgID] = true
}

// status reports the load state of an image message: "loaded", "failed",
// "loading" (download in flight), or "pending" (not yet attempted).
func (r *imageRenderer) status(msgID string) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	switch {
	case r.cache[msgID] != nil:
		return "loaded"
	case r.failed[msgID]:
		return "failed"
	case r.inFlight[msgID]:
		return "loading"
	default:
		return "pending"
	}
}

// imageLoadedMessage is delivered after an image download + decode completes.
type imageLoadedMessage struct {
	msgID string
	img   image.Image
}

// imageFailedMessage is delivered when an image download or decode fails.
type imageFailedMessage struct {
	msgID string
}

// fetchImageCmd returns a command that loads and decodes an image message. It
// first consults the local SQLite cache; on a miss it downloads from the server
// and persists the bytes back into the cache for future runs.
func fetchImageCmd(client *chat.Client, st *store.Store, msgID, convID, contentType string) tea.Cmd {
	return func() tea.Msg {
		data, err := loadImageBytes(client, st, msgID, convID, contentType)
		if err != nil {
			return imageFailedMessage{msgID: msgID}
		}
		img, _, err := image.Decode(bytes.NewReader(data))
		if err != nil {
			return imageFailedMessage{msgID: msgID}
		}
		return imageLoadedMessage{msgID: msgID, img: img}
	}
}

// fetchAssetImageCmd downloads an image stored by this service, by its asset
// id.
//
// It is the counterpart of fetchImageCmd for a picture that never passed
// through the IM backend — one the run drew, or one this client uploaded. The
// key is passed in rather than derived, so the decoded result lands in the same
// cache the view renders from, whether the id is an asset or a message.
func fetchAssetImageCmd(client *chat.Client, st *store.Store, key, convID, assetID string) tea.Cmd {
	return func() tea.Msg {
		data, err := loadAssetImageBytes(client, st, key, convID, assetID)
		if err != nil {
			return imageFailedMessage{msgID: key}
		}
		img, _, err := image.Decode(bytes.NewReader(data))
		if err != nil {
			return imageFailedMessage{msgID: key}
		}
		return imageLoadedMessage{msgID: key, img: img}
	}
}

// loadAssetImageBytes is loadImageBytes for an asset id: the local cache first,
// then the service's own read path.
func loadAssetImageBytes(client *chat.Client, st *store.Store, key, convID, assetID string) ([]byte, error) {
	if st != nil {
		if cached, err := st.GetImage(key); err == nil {
			return cached.Data, nil
		}
	}
	data, err := client.FetchAssetContent(assetID)
	if err != nil {
		return nil, err
	}
	if st != nil {
		_ = st.PutImage(key, convID, "image", data)
	}
	return data, nil
}

// loadImageBytes returns raw image bytes from the local cache when present,
// otherwise downloads them and writes the cache entry. It returns a non-nil
// error when no bytes are available.
func loadImageBytes(client *chat.Client, st *store.Store, msgID, convID, contentType string) ([]byte, error) {
	if st != nil {
		if cached, err := st.GetImage(msgID); err == nil {
			return cached.Data, nil
		}
	}
	data, err := client.FetchImage(msgID)
	if err != nil {
		return nil, err
	}
	if st != nil {
		_ = st.PutImage(msgID, convID, contentType, data)
	}
	return data, nil
}
