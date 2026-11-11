package shell

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"code.feizaonet.com/ai/harness/internal/harness/store"
)

// History stores a ring buffer of commands with optional persistence. When a
// store is attached, commands are appended to the SQLite shell_history table
// and loaded back from it (with a one-time migration from the legacy plain-text
// file). When no store is attached, it falls back to the legacy file behavior.
type History struct {
	mu       sync.Mutex
	entries  []string
	position int // -1 = not navigating; 0..size-1 = navigating
	head     int
	size     int
	maxSize  int
	filePath string // legacy plain-text path, read once for migration / fallback
	store    *store.Store
}

func NewHistory(maxSize int, st *store.Store) *History {
	if maxSize <= 0 {
		maxSize = 1000
	}
	h := &History{
		entries:  make([]string, maxSize),
		position: -1,
		maxSize:  maxSize,
		store:    st,
	}
	// Carry the legacy plain-text path only for the one-time migration when a
	// store is attached; without a store, history is in-memory only.
	if st != nil {
		h.filePath = DefaultHistoryPath()
	}
	_ = h.Load()
	return h
}

func DefaultHistoryPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".onexstack", ".shell_history")
}

func (h *History) Add(cmd string) {
	cmd = strings.TrimSpace(cmd)
	if cmd == "" {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()

	if h.size > 0 {
		lastIdx := (h.head - 1 + h.maxSize) % h.maxSize
		if h.entries[lastIdx] == cmd {
			h.position = -1
			return
		}
	}
	h.entries[h.head] = cmd
	h.head = (h.head + 1) % h.maxSize
	if h.size < h.maxSize {
		h.size++
	}
	h.position = -1

	if h.store != nil {
		_ = h.store.AddShellCommand(cmd)
	}
}

// Prev returns older history entries. Call repeatedly - first call returns
// the most recent entry. Returns "" when past the oldest.
func (h *History) Prev() string {
	h.mu.Lock()
	defer h.mu.Unlock()

	if h.size == 0 {
		return ""
	}
	if h.position < 0 {
		h.position = 0
	} else {
		h.position++
		if h.position >= h.size {
			h.position = h.size
			return ""
		}
	}
	idx := (h.head - 1 - h.position + h.maxSize*h.maxSize) % h.maxSize
	return h.entries[idx]
}

// Next returns newer history entries. Returns "" when past the most recent.
func (h *History) Next() string {
	h.mu.Lock()
	defer h.mu.Unlock()

	if h.size == 0 || h.position < 0 {
		return ""
	}
	h.position--
	if h.position < 0 {
		return ""
	}
	idx := (h.head - 1 - h.position + h.maxSize*h.maxSize) % h.maxSize
	return h.entries[idx]
}

func (h *History) Reset() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.position = -1
}

// Save persists history. With a store, entries are already persisted
// incrementally on Add, so this is a no-op; without one, it writes the legacy
// plain-text file.
func (h *History) Save() error {
	if h.store != nil {
		return nil
	}
	return h.saveLegacy()
}

// Load fills the ring buffer from the store (or legacy file as a fallback /
// one-time migration source).
func (h *History) Load() error {
	if h.store != nil {
		cmds, err := h.store.ListShellCommands(h.maxSize)
		if err == nil && len(cmds) > 0 {
			h.mu.Lock()
			defer h.mu.Unlock()
			for _, c := range cmds {
				h.appendLocked(c)
			}
			return nil
		}
		// Migrate any legacy file into the store on first load.
		if legacy := h.loadLegacy(); len(legacy) > 0 {
			h.mu.Lock()
			defer h.mu.Unlock()
			for _, c := range legacy {
				h.appendLocked(c)
				_ = h.store.AddShellCommand(c)
			}
		}
		return nil
	}

	// No store: fall back to the legacy file.
	for _, c := range h.loadLegacy() {
		h.mu.Lock()
		h.appendLocked(c)
		h.mu.Unlock()
	}
	return nil
}

// appendLocked appends a command to the ring buffer (caller holds mu).
func (h *History) appendLocked(cmd string) {
	cmd = strings.TrimSpace(cmd)
	if cmd == "" {
		return
	}
	if h.size > 0 {
		lastIdx := (h.head - 1 + h.maxSize) % h.maxSize
		if h.entries[lastIdx] == cmd {
			return
		}
	}
	h.entries[h.head] = cmd
	h.head = (h.head + 1) % h.maxSize
	if h.size < h.maxSize {
		h.size++
	}
}

// loadLegacy reads the legacy plain-text history file (if any).
func (h *History) loadLegacy() []string {
	if h.filePath == "" {
		return nil
	}
	f, err := os.Open(h.filePath)
	if err != nil {
		return nil
	}
	defer f.Close()

	var out []string
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		out = append(out, line)
	}
	return out
}

// saveLegacy writes the ring buffer to the legacy plain-text file.
func (h *History) saveLegacy() error {
	if h.filePath == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(h.filePath), 0o755); err != nil {
		return err
	}
	f, err := os.Create(h.filePath)
	if err != nil {
		return err
	}
	defer f.Close()

	for i := 0; i < h.size; i++ {
		idx := (h.head - h.size + i + h.maxSize*h.maxSize) % h.maxSize
		if _, err := f.WriteString(h.entries[idx] + "\n"); err != nil {
			return err
		}
	}
	return nil
}
