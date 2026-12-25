package tg

import (
	"bytes"
	"context"

	"github.com/gotd/td/tg"
	"go.uber.org/zap"

	"github.com/sorokin-vladimir/tele/internal/domain"
)

// SendVote casts or retracts a vote in the poll message at (peer, msgID). Passing
// an empty options slice retracts a non-quiz vote. Returns the updated poll if
// Telegram included one in the response updates, or nil if it will arrive via
// the update stream.
func (c *GotdClient) SendVote(ctx context.Context, peer domain.Peer, msgID int, options [][]byte) (*domain.Poll, error) {
	api, err := c.acquireAPI()
	if err != nil {
		return nil, err
	}
	var updated *domain.Poll
	err = WithRetry(ctx, func() error {
		res, err := api.MessagesSendVote(ctx, &tg.MessagesSendVoteRequest{
			Peer:    peerToInput(peer),
			MsgID:   msgID,
			Options: options,
		})
		if err != nil {
			c.log.Error("send vote failed", zap.Int64("peer_id", peer.ID), zap.Int("msg_id", msgID), zap.Error(err))
			return err
		}
		updated = extractPollFromUpdates(res)
		return nil
	})
	return updated, err
}

func extractPollFromUpdates(res tg.UpdatesClass) *domain.Poll {
	var updates []tg.UpdateClass
	switch u := res.(type) {
	case *tg.Updates:
		updates = u.Updates
	case *tg.UpdatesCombined:
		updates = u.Updates
	case *tg.UpdateShort:
		updates = []tg.UpdateClass{u.Update}
	default:
		return nil
	}
	for _, upd := range updates {
		if mp, ok := upd.(*tg.UpdateMessagePoll); ok {
			_, poll := convertPollUpdate(mp)
			if poll != nil {
				return poll
			}
		}
	}
	return nil
}

func convertPoll(m *tg.MessageMediaPoll) *domain.Poll {
	if m == nil {
		return nil
	}
	return convertPollAndResults(&m.Poll, m.Results)
}

func convertPollUpdate(upd *tg.UpdateMessagePoll) (int64, *domain.Poll) {
	if upd == nil {
		return 0, nil
	}
	var poll *tg.Poll
	if p, ok := upd.GetPoll(); ok {
		poll = &p
	}
	dp := convertPollAndResults(poll, upd.Results)
	if dp != nil && dp.ID == 0 {
		dp.ID = upd.PollID
	}
	return upd.PollID, dp
}

func convertPollAndResults(p *tg.Poll, r tg.PollResults) *domain.Poll {
	dp := &domain.Poll{
		Min:         r.Min,
		TotalVoters: r.TotalVoters,
		Solution:    r.Solution,
	}
	if p != nil {
		dp.ID = p.ID
		dp.Question = p.Question.Text
		dp.Closed = p.Closed
		dp.PublicVoters = p.PublicVoters
		dp.MultipleChoice = p.MultipleChoice
		dp.Quiz = p.Quiz
		dp.Options = make([]domain.PollOption, 0, len(p.Answers))
		for _, ac := range p.Answers {
			a, ok := ac.(*tg.PollAnswer)
			if !ok {
				continue
			}
			opt := domain.PollOption{
				Text:   a.Text.Text,
				Option: append([]byte(nil), a.Option...),
			}
			for _, v := range r.Results {
				if bytes.Equal(v.Option, a.Option) {
					opt.Voters = v.Voters
					opt.Chosen = v.Chosen
					opt.Correct = v.Correct
					break
				}
			}
			dp.Options = append(dp.Options, opt)
		}
		return dp
	}
	// Results-only update (no Poll definition attached).
	dp.Options = make([]domain.PollOption, 0, len(r.Results))
	for _, v := range r.Results {
		dp.Options = append(dp.Options, domain.PollOption{
			Option:  append([]byte(nil), v.Option...),
			Voters:  v.Voters,
			Chosen:  v.Chosen,
			Correct: v.Correct,
		})
	}
	return dp
}
