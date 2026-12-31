package accounts_test

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	_ "modernc.org/sqlite"

	"github.com/sorokin-vladimir/tele/internal/accounts"
)

func seedStateDB(t *testing.T, dir string, ownerID int64, ownerTitle, ownerUser string, unread int) {
	t.Helper()
	require.NoError(t, os.MkdirAll(dir, 0o700))
	dbPath := filepath.Join(dir, "state.db")
	db, err := sql.Open("sqlite", dbPath)
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	_, err = db.Exec(`
		CREATE TABLE metadata (key TEXT PRIMARY KEY, value TEXT NOT NULL DEFAULT '');
		CREATE TABLE chats (
			id INTEGER PRIMARY KEY,
			title TEXT NOT NULL DEFAULT '',
			unread_count INTEGER NOT NULL DEFAULT 0,
			is_archived INTEGER NOT NULL DEFAULT 0,
			username TEXT NOT NULL DEFAULT ''
		);
	`)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO metadata (key, value) VALUES ('owner_id', ?)`, ownerID)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO chats (id, title, unread_count, is_archived, username) VALUES (?, ?, ?, 0, ?)`,
		ownerID, ownerTitle, unread, ownerUser)
	require.NoError(t, err)
}

func TestDiscover_FindsMainAndAltReadOnly(t *testing.T) {
	tmp := t.TempDir()
	cfgDir := filepath.Join(tmp, "cfg")
	require.NoError(t, os.MkdirAll(cfgDir, 0o700))

	mainState := filepath.Join(tmp, "state-main")
	altState := filepath.Join(tmp, "state-alt")
	seedStateDB(t, mainState, 1001, "Alice Main", "alice", 5)
	seedStateDB(t, altState, 2002, "Alice Alt", "alice_alt", 2)

	mainCfg := filepath.Join(cfgDir, "config.yml")
	altCfg := filepath.Join(cfgDir, "alt.yml")
	require.NoError(t, os.WriteFile(mainCfg, []byte("state_dir: "+mainState+"\n"), 0o600))
	require.NoError(t, os.WriteFile(altCfg, []byte("state_dir: "+altState+"\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(cfgDir, ".hidden.yml"), []byte(""), 0o600))

	got := accounts.Discover(mainCfg, mainState)
	require.Len(t, got, 2)

	assert.Equal(t, "main", got[0].Name)
	assert.True(t, got[0].Active)
	assert.Equal(t, "@alice", got[0].UserLabel)
	assert.Equal(t, 5, got[0].Unread)

	assert.Equal(t, "alt", got[1].Name)
	assert.False(t, got[1].Active)
	assert.Equal(t, "@alice_alt", got[1].UserLabel)
	assert.Equal(t, 2, got[1].Unread)
}
