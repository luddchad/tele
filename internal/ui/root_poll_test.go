package ui

import (
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sorokin-vladimir/tele/internal/core/project"
	"github.com/sorokin-vladimir/tele/internal/domain"
	"github.com/sorokin-vladimir/tele/internal/store"
	"github.com/sorokin-vladimir/tele/internal/ui/components"
)

func TestStore_UpdatePoll_MinPreservesChosen(t *testing.T) {
	st := store.NewMemory()
	st.SetChat(domain.Chat{ID: 1, Title: "Group"})
	st.AppendMessage(domain.Message{
		ID: 10, ChatID: 1, Date: time.Unix(1, 0),
		Media: &domain.MediaRef{Kind: domain.MediaPoll},
		Poll: &domain.Poll{
			ID: 77, Question: "Coffee?",
			Options: []domain.PollOption{
				{Text: "Yes", Option: []byte("y"), Voters: 1, Chosen: true},
				{Text: "No", Option: []byte("n"), Voters: 0},
			},
			TotalVoters: 1,
		},
	})
	chatID, msgID, ok := st.UpdatePoll(77, &domain.Poll{
		ID: 77, Min: true, TotalVoters: 3,
		Options: []domain.PollOption{
			{Option: []byte("y"), Voters: 2},
			{Option: []byte("n"), Voters: 1},
		},
	})
	require.True(t, ok)
	assert.Equal(t, int64(1), chatID)
	assert.Equal(t, 10, msgID)
	got, ok := st.Message(1, 10)
	require.True(t, ok)
	assert.Equal(t, 3, got.Poll.TotalVoters)
	assert.True(t, got.Poll.Options[0].Chosen, "min update must preserve Chosen")
	assert.Equal(t, 2, got.Poll.Options[0].Voters)
	assert.Equal(t, 1, got.Poll.Options[1].Voters)
}

func TestPollModal_SingleMultiAndRetract(t *testing.T) {
	// Single choice vote.
	single := &domain.Poll{
		ID: 1, Question: "Color?",
		Options: []domain.PollOption{
			{Text: "Red", Option: []byte("r")},
			{Text: "Blue", Option: []byte("b")},
		},
	}
	pm := components.NewPollModal(1, 10, single, 80, 24)
	pm, res := pm.Update(tea.KeyPressMsg{Code: 'j', Text: "j"})
	assert.True(t, res.Open)
	_, res = pm.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	assert.False(t, res.Open)
	assert.True(t, res.Submit)
	assert.Equal(t, [][]byte{[]byte("b")}, res.Options)

	// Multi choice toggle + submit.
	multi := &domain.Poll{
		ID: 2, Question: "Days?", MultipleChoice: true,
		Options: []domain.PollOption{
			{Text: "Mon", Option: []byte("m")},
			{Text: "Tue", Option: []byte("t")},
		},
	}
	pm2 := components.NewPollModal(1, 11, multi, 80, 24)
	pm2, _ = pm2.Update(tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
	pm2, _ = pm2.Update(tea.KeyPressMsg{Code: '2', Text: "2"})
	pm2, _ = pm2.Update(tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
	_, res = pm2.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	assert.False(t, res.Open)
	assert.True(t, res.Submit)
	assert.Equal(t, [][]byte{[]byte("m"), []byte("t")}, res.Options)

	// Retract on already-voted non-quiz poll.
	voted := &domain.Poll{
		ID: 3, Question: "Voted?",
		Options: []domain.PollOption{
			{Text: "Yes", Option: []byte("y"), Chosen: true, Voters: 1},
		},
		TotalVoters: 1,
	}
	pm3 := components.NewPollModal(1, 12, voted, 80, 24)
	_, res = pm3.Update(tea.KeyPressMsg{Code: 'r', Text: "r"})
	assert.False(t, res.Open)
	assert.True(t, res.Retract)
	assert.Contains(t, pm3.View(), "100%")
}

func TestRoot_PollModalOpensAndUpdatesLive(t *testing.T) {
	poll := &domain.Poll{
		ID: 44, Question: "Lunch?",
		Options: []domain.PollOption{
			{Text: "Pizza", Option: []byte("p"), Voters: 1},
			{Text: "Tacos", Option: []byte("t"), Voters: 0},
		},
		TotalVoters: 1,
	}
	_, m := openTestChat(t, project.HistoryContents{
		IsGroup: true,
		Messages: []domain.Message{
			{
				ID: 9, ChatID: 1, Date: time.Unix(1, 0),
				Media: &domain.MediaRef{Kind: domain.MediaPoll},
				Poll:  poll,
			},
		},
	})
	m, _ = m.openPollModal()
	require.NotNil(t, m.pollModal)
	assert.Contains(t, m.pollModal.View(), "Lunch?")

	updated := *poll
	updated.TotalVoters = 2
	updated.Options = []domain.PollOption{
		{Text: "Pizza", Option: []byte("p"), Voters: 1, Chosen: true},
		{Text: "Tacos", Option: []byte("t"), Voters: 1},
	}
	m, _ = m.handleChatDelta(&project.HistoryDelta{
		Kind: project.HistoryUpdate,
		Message: domain.Message{
			ID: 9, ChatID: 1, Date: time.Unix(1, 0),
			Media: &domain.MediaRef{Kind: domain.MediaPoll},
			Poll:  &updated,
		},
	})
	assert.Contains(t, m.pollModal.View(), "2 votes")
	assert.Contains(t, m.pollModal.View(), "50%")
}
