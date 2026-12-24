package visiblechats

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sorokin-vladimir/tele/internal/core/project"
)

func TestLoadSaveAndIsAllowed(t *testing.T) {
	dir := t.TempDir()

	// Missing file means all chats allowed.
	ids, err := Load(dir)
	require.NoError(t, err)
	assert.Nil(t, ids)
	assert.True(t, IsAllowed(dir, 123))

	// Save deduplicates and sorts IDs.
	require.NoError(t, Save(dir, []int64{42, -100, 42, 0, 7}))
	ids, err = Load(dir)
	require.NoError(t, err)
	assert.Equal(t, []int64{-100, 7, 42}, ids)

	assert.True(t, IsAllowed(dir, 42))
	assert.True(t, IsAllowed(dir, -100))
	assert.False(t, IsAllowed(dir, 999))

	// Empty save removes the file and allows all chats again.
	require.NoError(t, Save(dir, nil))
	_, err = os.Stat(filepath.Join(dir, fileName))
	assert.True(t, os.IsNotExist(err))
	assert.True(t, IsAllowed(dir, 999))

	// Corrupt file fails Load but IsAllowed fails open.
	require.NoError(t, os.WriteFile(filepath.Join(dir, fileName), []byte("{bad"), 0o600))
	_, err = Load(dir)
	assert.Error(t, err)
	assert.True(t, IsAllowed(dir, 999))
}

func TestMatchQueries(t *testing.T) {
	chats := []project.ChatRow{
		{ID: 1, Title: "Steffi", Username: "steffi_x"},
		{ID: 2, Title: "Work Group", Username: "workgroup"},
		{ID: -1003, Title: "News Channel"},
		{ID: 4, Title: "Mom", Username: ""},
	}

	assert.Nil(t, MatchQueries(chats, nil))
	assert.Nil(t, MatchQueries(chats, []string{"  ", ""}))
	assert.Equal(t, []int64{1}, MatchQueries(chats, []string{"steffi"}))
	assert.Equal(t, []int64{1}, MatchQueries(chats, []string{"@STEFFI_X"}))
	assert.Equal(t, []int64{-1003}, MatchQueries(chats, []string{"-1003"}))
	// Deduplicates and preserves chat order.
	assert.Equal(t, []int64{1, 2}, MatchQueries(chats, []string{"work", "1", "@steffi_x"}))
	assert.Nil(t, MatchQueries(chats, []string{"nonexistent"}))
}
