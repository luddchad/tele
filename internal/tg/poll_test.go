package tg

import (
	"testing"

	"github.com/gotd/td/tg"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sorokin-vladimir/tele/internal/domain"
)

func TestConvertMessage_PollAndQuiz(t *testing.T) {
	media := &tg.MessageMediaPoll{
		Poll: tg.Poll{
			ID:       999,
			Quiz:     true,
			Question: tg.TextWithEntities{Text: "2 + 2 = ?"},
			Answers: []tg.PollAnswerClass{
				&tg.PollAnswer{Text: tg.TextWithEntities{Text: "3"}, Option: []byte("0")},
				&tg.PollAnswer{Text: tg.TextWithEntities{Text: "4"}, Option: []byte("1")},
			},
		},
		Results: tg.PollResults{
			TotalVoters: 10,
			Solution:    "Basic arithmetic",
			Results: []tg.PollAnswerVoters{
				{Option: []byte("0"), Voters: 2, Chosen: true},
				{Option: []byte("1"), Voters: 8, Correct: true},
			},
		},
	}
	msg, ok := convertMessage(&tg.Message{ID: 7, Media: media}, 42)
	require.True(t, ok)
	require.NotNil(t, msg.Media)
	assert.Equal(t, domain.MediaPoll, msg.Media.Kind)
	require.NotNil(t, msg.Poll)
	assert.Equal(t, int64(999), msg.Poll.ID)
	assert.True(t, msg.Poll.Quiz)
	assert.Equal(t, "2 + 2 = ?", msg.Poll.Question)
	assert.Equal(t, 10, msg.Poll.TotalVoters)
	assert.Equal(t, "Basic arithmetic", msg.Poll.Solution)
	require.Len(t, msg.Poll.Options, 2)
	assert.True(t, msg.Poll.Options[0].Chosen)
	assert.Equal(t, 2, msg.Poll.Options[0].Voters)
	assert.True(t, msg.Poll.Options[1].Correct)
	assert.Equal(t, 8, msg.Poll.Options[1].Voters)
}

func TestConvertPollUpdate_ResultsOnlyMin(t *testing.T) {
	upd := &tg.UpdateMessagePoll{
		PollID: 555,
		Results: tg.PollResults{
			Min:         true,
			TotalVoters: 5,
			Results: []tg.PollAnswerVoters{
				{Option: []byte("a"), Voters: 5},
			},
		},
	}
	id, poll := convertPollUpdate(upd)
	assert.Equal(t, int64(555), id)
	require.NotNil(t, poll)
	assert.True(t, poll.Min)
	assert.Equal(t, int64(555), poll.ID)
	assert.Equal(t, 5, poll.TotalVoters)
	require.Len(t, poll.Options, 1)
	assert.Equal(t, []byte("a"), poll.Options[0].Option)
}
