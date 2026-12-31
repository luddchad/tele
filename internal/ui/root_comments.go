package ui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/sorokin-vladimir/tele/internal/domain"
	"github.com/sorokin-vladimir/tele/internal/ui/components"
)

const commentsPageLimit = 30

type discussionLoadedMsg struct {
	seq           int
	channelChatID int64
	postMsgID     int
	thread        domain.DiscussionThread
	err           error
}

type discussionOlderMsg struct {
	seq      int
	comments []domain.Message
	hasMore  bool
	err      error
}

type discussionSentMsg struct {
	seq int
	msg domain.Message
	err error
}

func (m RootModel) openComments(channelChatID int64, postMsgID int) (RootModel, tea.Cmd) {
	if channelChatID == 0 || postMsgID == 0 || m.owner == nil {
		return m, nil
	}
	m.contextMenu = nil
	m.chatMenu = nil
	m.comments = components.NewCommentsModal(channelChatID, postMsgID, m.width, m.height)
	m.commentsSeq++
	seq, ctx, owner := m.commentsSeq, m.ctx, m.owner
	return m, func() tea.Msg {
		th, err := owner.GetDiscussion(ctx, channelChatID, postMsgID, commentsPageLimit)
		return discussionLoadedMsg{seq: seq, channelChatID: channelChatID, postMsgID: postMsgID, thread: th, err: err}
	}
}

func (m RootModel) handleDiscussionLoaded(msg discussionLoadedMsg) (RootModel, tea.Cmd) {
	if msg.seq != m.commentsSeq || m.comments == nil {
		return m, nil
	}
	if msg.err != nil {
		text, _, ok := errText("comments", msg.err)
		if !ok {
			text = msg.err.Error()
		}
		m.comments.SetError(text)
		return m, nil
	}
	m.comments.SetThread(msg.thread)
	return m, nil
}

func (m RootModel) handleDiscussionOlder(msg discussionOlderMsg) (RootModel, tea.Cmd) {
	if msg.seq != m.commentsSeq || m.comments == nil {
		return m, nil
	}
	if msg.err != nil {
		m.comments.PrependOlder(nil, false)
		return m, func() tea.Msg { return errStatus("comments", msg.err) }
	}
	m.comments.PrependOlder(msg.comments, msg.hasMore)
	return m, nil
}

func (m RootModel) handleDiscussionSent(msg discussionSentMsg) (RootModel, tea.Cmd) {
	if msg.seq != m.commentsSeq || m.comments == nil {
		return m, nil
	}
	if msg.err != nil {
		m.comments.SetError(msg.err.Error())
		return m, func() tea.Msg { return errStatus("comment", msg.err) }
	}
	m.comments.AppendSent(msg.msg)
	return m, nil
}

func (m RootModel) handleCommentsResult(res components.CommentsResult) (RootModel, tea.Cmd) {
	if !res.Open {
		m.comments = nil
		return m, nil
	}
	seq, ctx, owner := m.commentsSeq, m.ctx, m.owner
	if res.LoadOlder && owner != nil {
		discID, rootID, offID := res.DiscussionChatID, res.RootMsgID, res.OffsetID
		return m, func() tea.Msg {
			msgs, err := owner.GetDiscussionComments(ctx, discID, rootID, offID, commentsPageLimit)
			return discussionOlderMsg{seq: seq, comments: msgs, hasMore: len(msgs) >= commentsPageLimit, err: err}
		}
	}
	if res.Send && owner != nil {
		discID, rootID, replyID, text, ents := res.DiscussionChatID, res.RootMsgID, res.ReplyToMsgID, res.Text, res.Entities
		return m, func() tea.Msg {
			sent, err := owner.SendDiscussionComment(ctx, discID, rootID, replyID, text, ents)
			return discussionSentMsg{seq: seq, msg: sent, err: err}
		}
	}
	return m, nil
}
