package visiblechats

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/sorokin-vladimir/tele/internal/core/project"
)

const fileName = "visible_chats.json"

type fileData struct {
	ChatIDs []int64 `json:"chat_ids"`
}

func filePath(stateDir string) string {
	return filepath.Join(stateDir, fileName)
}

// Load reads the persisted visible chat IDs from stateDir.
// Missing or empty files return nil, nil (meaning all chats are visible).
// Returned IDs are deduplicated and sorted ascending.
func Load(stateDir string) ([]int64, error) {
	if stateDir == "" {
		return nil, nil
	}
	raw, err := os.ReadFile(filePath(stateDir))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var data fileData
	if err := json.Unmarshal(raw, &data); err != nil {
		return nil, err
	}
	return normalizeIDs(data.ChatIDs), nil
}

// Save writes the visible chat IDs atomically to stateDir.
// An empty slice removes the file so all chats become visible again.
func Save(stateDir string, ids []int64) error {
	if stateDir == "" {
		return nil
	}
	path := filePath(stateDir)
	norm := normalizeIDs(ids)
	if len(norm) == 0 {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	if err := os.MkdirAll(stateDir, 0o700); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(fileData{ChatIDs: norm}, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')

	tmp, err := os.CreateTemp(stateDir, "."+fileName+".*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()

	if _, err := tmp.Write(raw); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// IsAllowed reports whether chatID is allowed by the persisted filter in stateDir.
// When the file is missing, empty, or unreadable, it returns true.
func IsAllowed(stateDir string, chatID int64) bool {
	ids, err := Load(stateDir)
	if err != nil || len(ids) == 0 {
		return true
	}
	return slices.Contains(ids, chatID)
}

// MatchQueries matches queries against chats by exact numeric ID, exact
// case-insensitive username (with or without leading @), or case-insensitive
// title substring. Returned IDs are deduplicated and ordered as in chats.
func MatchQueries(chats []project.ChatRow, queries []string) []int64 {
	var cleaned []string
	for _, q := range queries {
		q = strings.TrimSpace(q)
		if q != "" {
			cleaned = append(cleaned, q)
		}
	}
	if len(cleaned) == 0 {
		return nil
	}
	var out []int64
	seen := make(map[int64]bool)
	for _, c := range chats {
		if seen[c.ID] {
			continue
		}
		titleLower := strings.ToLower(c.Title)
		userLower := strings.ToLower(strings.TrimPrefix(c.Username, "@"))
		matched := false
		for _, q := range cleaned {
			if id, err := strconv.ParseInt(q, 10, 64); err == nil && c.ID == id {
				matched = true
				break
			}
			qNoAt := strings.ToLower(strings.TrimPrefix(q, "@"))
			if userLower != "" && qNoAt == userLower {
				matched = true
				break
			}
			if strings.Contains(titleLower, strings.ToLower(q)) {
				matched = true
				break
			}
		}
		if matched {
			seen[c.ID] = true
			out = append(out, c.ID)
		}
	}
	return out
}

func normalizeIDs(ids []int64) []int64 {
	if len(ids) == 0 {
		return nil
	}
	seen := make(map[int64]struct{}, len(ids))
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if id == 0 {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	if len(out) == 0 {
		return nil
	}
	slices.Sort(out)
	return out
}
