// Package accounts discovers configured tele accounts alongside the active
// config file and reads cached identity and unread counts read-only.
package accounts

import (
	"database/sql"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	_ "modernc.org/sqlite"

	"github.com/sorokin-vladimir/tele/internal/config"
)

// AccountEntry describes one discovered tele account config.
type AccountEntry struct {
	Name       string
	ConfigPath string
	StateDir   string
	UserLabel  string
	Unread     int
	Active     bool
}

// NameForConfig returns a human-readable account label for a config path.
// config.yml / config.yaml is labeled "main"; everything else uses its stem.
func NameForConfig(path string) string {
	base := filepath.Base(path)
	stem := strings.TrimSuffix(base, filepath.Ext(base))
	if stem == "config" || stem == "" {
		return "main"
	}
	return stem
}

// Discover scans the directory containing activeCfgPath for sibling *.yml /
// *.yaml config files (skipping hidden dotfiles), ensures activeCfgPath is
// included, and enriches each entry with cached identity and unread count from
// its state.db opened read-only.
func Discover(activeCfgPath, defaultStateDir string) []AccountEntry {
	activeAbs := absPath(activeCfgPath)
	dir := filepath.Dir(activeAbs)

	seen := map[string]bool{}
	var paths []string
	if activeAbs != "" {
		seen[activeAbs] = true
		paths = append(paths, activeAbs)
	}
	if entries, err := os.ReadDir(dir); err == nil {
		for _, ent := range entries {
			if ent.IsDir() {
				continue
			}
			name := ent.Name()
			if strings.HasPrefix(name, ".") {
				continue
			}
			ext := strings.ToLower(filepath.Ext(name))
			if ext != ".yml" && ext != ".yaml" {
				continue
			}
			full := absPath(filepath.Join(dir, name))
			if !seen[full] {
				seen[full] = true
				paths = append(paths, full)
			}
		}
	}

	sort.Slice(paths, func(i, j int) bool {
		ni, nj := NameForConfig(paths[i]), NameForConfig(paths[j])
		if ni == "main" && nj != "main" {
			return true
		}
		if nj == "main" && ni != "main" {
			return false
		}
		return strings.ToLower(ni) < strings.ToLower(nj)
	})

	out := make([]AccountEntry, 0, len(paths))
	for _, p := range paths {
		entry := AccountEntry{
			Name:       NameForConfig(p),
			ConfigPath: p,
			StateDir:   defaultStateDir,
			Active:     p == activeAbs,
		}
		if cfg, err := config.Load(p, defaultStateDir); err == nil && cfg.StateDir != "" {
			entry.StateDir = cfg.StateDir
		}
		if entry.StateDir != "" {
			entry.UserLabel, entry.Unread = readCachedState(filepath.Join(entry.StateDir, "state.db"))
		}
		out = append(out, entry)
	}
	return out
}

func absPath(p string) string {
	p = config.ExpandTilde(p)
	if abs, err := filepath.Abs(p); err == nil {
		return abs
	}
	return p
}

func readCachedState(dbPath string) (userLabel string, unread int) {
	if _, err := os.Stat(dbPath); err != nil {
		return "", 0
	}
	dsn := "file:" + filepath.ToSlash(dbPath) + "?mode=ro&_pragma=busy_timeout(200)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return "", 0
	}
	defer func() { _ = db.Close() }()
	db.SetMaxOpenConns(1)

	_ = db.QueryRow(`SELECT COALESCE(SUM(unread_count), 0) FROM chats WHERE is_archived = 0`).Scan(&unread)

	var rawOwner string
	if err := db.QueryRow(`SELECT value FROM metadata WHERE key = 'owner_id'`).Scan(&rawOwner); err == nil {
		if uid, perr := strconv.ParseInt(strings.TrimSpace(rawOwner), 10, 64); perr == nil && uid > 0 {
			var title, username string
			if qerr := db.QueryRow(`SELECT title, username FROM chats WHERE id = ?`, uid).Scan(&title, &username); qerr == nil {
				if username != "" {
					userLabel = "@" + strings.TrimPrefix(username, "@")
				} else if title != "" {
					userLabel = title
				}
			}
		}
	}
	return userLabel, unread
}
