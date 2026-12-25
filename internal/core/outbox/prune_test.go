package outbox

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStore_PrunesExpiredSentRefsAtRuntime(t *testing.T) {
	s, err := NewStore(openDB(t, filepath.Join(t.TempDir(), "q.db")))
	require.NoError(t, err)

	e1 := textEntry("old-ref", 10, "old")
	e1.SentMsgIDs = []int{1}
	oldAt := time.Now().Add(-SentRemembered - time.Hour)
	s.lastPruned = oldAt.Add(-sentPruneInterval - time.Minute)
	require.NoError(t, s.Sent(e1, oldAt))

	e2 := textEntry("new-ref", 10, "new")
	e2.SentMsgIDs = []int{2}
	now := time.Now()
	s.lastPruned = now.Add(-sentPruneInterval - time.Minute)
	require.NoError(t, s.Sent(e2, now))

	_, hasOld := s.SentRef("old-ref")
	assert.False(t, hasOld, "expired sent ref must be pruned")
	_, hasNew := s.SentRef("new-ref")
	assert.True(t, hasNew)
}
