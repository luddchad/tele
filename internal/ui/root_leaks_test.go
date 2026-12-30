package ui

import (
	"image"
	"os"
	"path/filepath"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sorokin-vladimir/tele/internal/domain"
	"github.com/sorokin-vladimir/tele/internal/store"
	"github.com/sorokin-vladimir/tele/internal/ui/components"
	"github.com/sorokin-vladimir/tele/internal/ui/media"
)

func TestCloseVideoPlayer_DeletesKittyPlacementsAndReleases(t *testing.T) {
	m := NewRootModel(false).WithImageMode(media.ModeKitty)
	front := m.kittyStore.IDFor(videoPlayerKey)
	back := m.kittyStore.BackIDFor(videoPlayerKey)
	released := false
	m.videoPlayer = &videoPlayer{
		docID:   5,
		release: func() { released = true },
	}

	m, cmd := m.closeVideoPlayer()
	assert.Nil(t, m.videoPlayer)
	assert.True(t, released)
	require.NotNil(t, cmd)
	raw, ok := cmd().(tea.RawMsg)
	require.True(t, ok)
	seq := raw.Msg.(string)
	assert.Contains(t, seq, media.DeleteSeq(front))
	assert.Contains(t, seq, media.DeleteSeq(back))
}

func TestReconcileKittyCmd_EvictionDeletesBackIDAndForgets(t *testing.T) {
	m := NewRootModel(false).WithImageMode(media.ModeKitty).WithScreen(ScreenMain)
	m.kittyCap = 1
	front := m.kittyStore.IDFor(10)
	back := m.kittyStore.BackIDFor(10)
	m.kittyLive[10] = true
	m.kittyLRU = []int64{10}
	m.kittyLive[20] = true
	m.kittyLRU = append(m.kittyLRU, 20)

	// Make 20 visible so 10 is evicted.
	m.chat.SetMessages([]domain.Message{{ID: 2, Photo: &domain.PhotoRef{ID: 20}}})
	cmd := (&m).reconcileKittyCmd()
	require.NotNil(t, cmd)
	var seqs string
	for _, msg := range unpackBatch(cmd) {
		if raw, ok := msg.(tea.RawMsg); ok {
			seqs += raw.Msg.(string)
		}
	}
	assert.Contains(t, seqs, media.DeleteSeq(front))
	assert.Contains(t, seqs, media.DeleteSeq(back))
	assert.False(t, m.kittyLive[10])
}

func TestEmptyChatListStopsLoadingSpinner(t *testing.T) {
	m := NewRootModel(false).WithScreen(ScreenMain)
	assert.True(t, m.chatList.IsLoadingChats(), "initial chat list is loading")
	m.chatList.SetWindow(0, 0, nil)
	assert.False(t, m.chatList.IsLoadingChats(), "empty chat list after SetWindow must stop spinning")
}

func TestLogoShouldTick_FalseWhenStaticOnLogin(t *testing.T) {
	m := NewRootModel(false).WithScreen(ScreenLogin)
	assert.True(t, m.logoShouldTick())
	m.logo.SetState(components.LogoStateStatic)
	assert.False(t, m.logoShouldTick())
}

func TestGifLoadFailed_StopsSpinner(t *testing.T) {
	m := NewRootModel(false)
	m.gifActiveID = 99
	nm, _ := m.Update(gifLoadFailedMsg{docID: 99})
	rm := nm.(RootModel)
	assert.Equal(t, int64(0), rm.gifActiveID)
}

func TestApplyVisibleChats_HidingActiveChatStopsGif(t *testing.T) {
	m := newRootInternal(store.NewMemory(), 50).WithScreen(ScreenMain)
	m.currentChatID = 1
	m.gifActiveID = 55
	m.gifFrames[55] = []image.Image{solidFrame(4, 4)}
	m.gifFramesOrder = []int64{55}

	m, _ = m.applyVisibleChats([]int64{2}, nil, false)
	assert.Equal(t, int64(0), m.currentChatID)
	assert.Equal(t, int64(0), m.gifActiveID)
	assert.Empty(t, m.gifFrames)
}

func TestMentionMembers_CapsCacheSize(t *testing.T) {
	m := NewRootModel(false)
	for id := int64(1); id <= mentionMembersCap+5; id++ {
		m, _ = m.handleParticipantsLoaded(participantsLoadedMsg{chatID: id})
	}
	assert.Len(t, m.mentionMembers, mentionMembersCap)
	assert.NotContains(t, m.mentionMembers, int64(1))
	assert.Contains(t, m.mentionMembers, int64(mentionMembersCap+5))
}

func TestStageTempAttachment_RemovesFileOnError(t *testing.T) {
	m := NewRootModel(false)
	path := filepath.Join(t.TempDir(), "missing.png")
	require.NoError(t, os.WriteFile(path, []byte("x"), 0600))
	// Fill queue to cap so staging fails and temp file must be removed.
	m.pendingAttachments = make([]pendingAttachment, maxStagedAttachments)
	m, _ = m.stageTempAttachmentFromPaths([]string{path})
	_, err := os.Stat(path)
	assert.True(t, os.IsNotExist(err), "rejected temp attachment must be removed")
}
