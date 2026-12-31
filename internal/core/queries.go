package core

import (
	"context"

	"github.com/sorokin-vladimir/tele/internal/core/project"
	"github.com/sorokin-vladimir/tele/internal/domain"
	"github.com/sorokin-vladimir/tele/internal/telerr"
	internaltg "github.com/sorokin-vladimir/tele/internal/tg"
)

// SearchContacts asks Telegram for users matching q. It is a query, not a
// projection: the result is a one-off answer nobody subscribes to. No chat ID
// is involved because the point is finding chats the owner may not hold.
//
// Every hit's address is kept, since a hit the user opens and writes to is
// named by id from then on and search is the only place its address came from.
// The client gets rows, which carry no address (#278).
func (o *Owner) SearchContacts(ctx context.Context, q string, limit int) ([]project.ChatRow, error) {
	chats, err := o.client.SearchContacts(ctx, q, limit)
	if err != nil {
		return nil, err
	}
	rows := make([]project.ChatRow, 0, len(chats))
	for _, c := range chats {
		o.state.RememberAddress(c.Peer)
		rows = append(rows, project.Row(c, o.state.Store().Topics(c.ID)))
	}
	return rows, nil
}

// Topics answers with every topic of a forum the owner knows, in the order the
// topic list shows them. Like Chats, it is for a modal - the forward picker
// choosing a topic - rather than a pane (#275).
func (o *Owner) Topics(_ context.Context, chatID int64) ([]project.TopicRow, error) {
	return project.TopicRows(o.reader(), chatID), nil
}

// Chats answers with every chat the owner holds, archived ones included, in
// the order the chat list shows them. It is a query for a modal - search, the
// forward picker - that looks at the whole list for a few seconds; a pane that
// stays on screen subscribes to a window instead.
func (o *Owner) Chats(_ context.Context) ([]project.ChatRow, error) {
	chats := o.state.Store().Chats()
	rows := make([]project.ChatRow, 0, len(chats))
	for _, c := range chats {
		rows = append(rows, project.Row(c, o.state.Store().Topics(c.ID)))
	}
	return rows, nil
}

// Chat answers with one chat the owner holds, and whether it holds it. A person
// the owner can only address - a search hit, a profile opened from a group - is
// not a chat until a dialog exists.
func (o *Owner) Chat(_ context.Context, chatID int64) (project.ChatRow, bool, error) {
	c, ok := o.state.Store().GetChat(chatID)
	if !ok {
		return project.ChatRow{}, false, nil
	}
	return project.Row(c, o.state.Store().Topics(c.ID)), true, nil
}

// FolderFilters answers with the folders the owner already holds. It does not
// go to Telegram: LoadFolderFilters is the refresh, and it runs once at start.
func (o *Owner) FolderFilters(_ context.Context) ([]domain.FolderFilter, error) {
	return o.state.Store().FolderFilters(), nil
}

// GetParticipants returns mention candidates for a group or channel.
func (o *Owner) GetParticipants(ctx context.Context, chatID int64) ([]domain.ChatMember, error) {
	peer, err := o.peer(chatID)
	if err != nil {
		return nil, err
	}
	members, err := o.client.GetParticipants(ctx, peer)
	if err != nil {
		return nil, err
	}
	// A member offered for a mention is named by id from here on, so the
	// address the list came with is kept: it is the only one the owner may
	// have for someone met in a group (#208).
	for _, m := range members {
		if m.AccessHash != 0 {
			o.state.RememberAddress(domain.Peer{ID: m.UserID, Type: domain.PeerUser, AccessHash: m.AccessHash})
		}
	}
	return members, nil
}

// GetChatInfo stub is in chat_info.go; GetMessageDetails fetches who reacted
// to msgID and (for small groups/supergroups) who read it, enriching missing
// read-receipt names from local state and one participant list fallback.
func (o *Owner) GetMessageDetails(ctx context.Context, chatID int64, msgID int) (domain.MessageDetails, error) {
	chat, ok := o.state.Store().GetChat(chatID)
	if !ok {
		return domain.MessageDetails{}, &telerr.Error{Kind: telerr.PeerNotFound, Op: "message details"}
	}
	isOut := false
	for _, m := range o.state.Store().Messages(domain.HistoryKey{ChatID: chatID}) {
		if m.ID == msgID {
			isOut = m.IsOut
			break
		}
	}
	details, err := o.client.GetMessageDetails(ctx, chat.Peer, msgID, isOut)
	if err != nil {
		return domain.MessageDetails{}, err
	}
	details.ChatID = chatID
	details.MsgID = msgID

	needLookup := false
	for i := range details.ReadBy {
		if details.ReadBy[i].Name != "" && details.ReadBy[i].Username != "" {
			continue
		}
		if u, ok := o.knownUser(details.ReadBy[i].UserID); ok {
			if details.ReadBy[i].Name == "" {
				details.ReadBy[i].Name = u.DisplayName()
			}
			if details.ReadBy[i].Username == "" {
				details.ReadBy[i].Username = u.Username
			}
		}
		if details.ReadBy[i].Name == "" {
			needLookup = true
		}
	}
	if needLookup && chat.Peer.IsGroup() {
		if members, merr := o.client.GetParticipants(ctx, chat.Peer); merr == nil {
			byID := make(map[int64]domain.ChatMember, len(members))
			for _, m := range members {
				if m.AccessHash != 0 {
					o.state.RememberAddress(domain.Peer{ID: m.UserID, Type: domain.PeerUser, AccessHash: m.AccessHash})
				}
				byID[m.UserID] = m
			}
			for i := range details.ReadBy {
				if mem, ok := byID[details.ReadBy[i].UserID]; ok {
					if details.ReadBy[i].Name == "" && mem.DisplayName != "" {
						details.ReadBy[i].Name = mem.DisplayName
					}
					if details.ReadBy[i].Username == "" {
						details.ReadBy[i].Username = mem.Username
					}
				}
			}
		}
	}
	return details, nil
}

func (s *seat) GetMessageDetails(ctx context.Context, chatID int64, msgID int) (domain.MessageDetails, error) {
	return s.Owner.GetMessageDetails(ctx, chatID, msgID)
}

// KnownUser answers who a user is from what the owner already holds, with no
// round trip to Telegram. It is lossy on purpose: a client opens a profile on
// this and lets GetUser complete it, so the name already on screen does not
// blink out (#222). It is a query like the others rather than a synchronous
// call, because in v2 even what the owner holds is a round trip away (#278).
func (o *Owner) KnownUser(_ context.Context, userID int64) (domain.User, bool, error) {
	user, ok := o.knownUser(userID)
	return user, ok, nil
}

func (o *Owner) knownUser(userID int64) (domain.User, bool) {
	st := o.state.Store()
	if chat, ok := st.GetChat(userID); ok && chat.Peer.IsUser() {
		return domain.User{
			ID: userID,
			// The dialog knows one combined name, not two fields. It goes in
			// FirstName whole rather than being split on a space, which would
			// invent a surname; getFullUser replaces both.
			FirstName: chat.Title,
			Online:    chat.Online,
			IsBot:     chat.IsBot,
			IsContact: chat.IsContact,
		}, true
	}
	if _, msg, ok := o.findMessageFrom(userID); ok {
		return domain.User{ID: userID, FirstName: msg.SenderName}, true
	}
	return domain.User{}, false
}

// GetUser fetches a user's full profile. Addressing is the owner's business:
// the client passes an id and never a hash, because for the entry point that
// matters most — the author of a message in a group — it holds no hash to pass
// (#222, ADR 0006).
func (o *Owner) GetUser(ctx context.Context, userID int64) (domain.User, error) {
	addr, err := o.userAddress(userID)
	if err != nil {
		return domain.User{}, err
	}
	full, err := o.client.GetUser(ctx, addr)
	if err != nil {
		return domain.User{}, err
	}
	// A profile opened from a group is the other way to find someone the
	// account has no dialog with, and a first message to them needs this.
	o.state.RememberAddress(full.Peer)
	user := full.User
	// A response that carried no short user has no name in it. Rather than
	// hand back a nameless profile, keep the one already on screen.
	if user.FirstName == "" && user.LastName == "" {
		if known, ok := o.knownUser(userID); ok {
			user.FirstName, user.LastName = known.FirstName, known.LastName
		}
	}
	return user, nil
}

// FetchAvatar downloads the person's avatar into the owner's cache if it is not
// there already, and returns the path. Like FetchMedia, the client decodes the
// file and the bytes never cross the owner boundary (#196).
//
// avatarID is the id the client was handed in domain.User. Passing it back is
// what keeps a changed picture from being served forever: a new avatar is a new
// id and therefore a different cache entry. Addressing stays here — the client
// holds no access hash for someone met in a group (ADR 0006).
func (o *Owner) FetchAvatar(ctx context.Context, userID, avatarID int64) (string, error) {
	addr, err := o.userAddress(userID)
	if err != nil {
		return "", err
	}
	return o.avatars.Fetch(ctx, addr, avatarID)
}

// InvalidateAvatar drops a cached avatar a client could not decode, so the next
// fetch downloads it again rather than handing back the same broken entry.
func (o *Owner) InvalidateAvatar(userID, avatarID int64) {
	o.avatars.Invalidate(userID, avatarID)
}

// StickerSets answers with every sticker set installed on the account, for the
// picker's left pane. It is a query like Chats/SearchContacts: a one-off
// answer for a modal that stays open a few seconds, not a projection.
func (o *Owner) StickerSets(ctx context.Context) ([]domain.StickerSetInfo, error) {
	return o.client.GetAllStickers(ctx)
}

// StickerSetStickers answers with every sticker belonging to one set, for the
// picker's right pane once a set is selected. Every sticker's document is
// remembered server-side (rememberStickerDocs) so a later SendSticker can
// resolve it by id alone.
func (o *Owner) StickerSetStickers(ctx context.Context, set domain.StickerSetInfo) ([]domain.Sticker, error) {
	stickers, err := o.client.GetStickerSet(ctx, set)
	o.rememberStickerDocs(stickers)
	return stickers, err
}

// RecentStickers answers with the account's recently-used stickers, shown in
// the picker's synthetic "Recent" group.
func (o *Owner) RecentStickers(ctx context.Context) ([]domain.Sticker, error) {
	stickers, err := o.client.GetRecentStickers(ctx)
	o.rememberStickerDocs(stickers)
	return stickers, err
}

// FavedStickers answers with the account's favorited stickers, shown in the
// picker's synthetic "Favorites" group.
func (o *Owner) FavedStickers(ctx context.Context) ([]domain.Sticker, error) {
	stickers, err := o.client.GetFavedStickers(ctx)
	o.rememberStickerDocs(stickers)
	return stickers, err
}

// SendSticker sends an existing sticker into chatID, addressed by the id a
// client already holds from a StickerSetStickers/RecentStickers/FavedStickers
// answer. Like Forward, it bypasses the upload outbox: the sticker is already
// on Telegram's servers, so there is no local file to persist or retry.
//
// It takes an id rather than the sticker's own domain.DocumentRef because a
// client never holds the Telegram address (AccessHash/FileReference) a send
// needs: those are stripped from everything that crosses to a client (#209,
// protocol.StripAddresses), so the only thing a client can hand back is the
// id, and the owner resolves the rest from what it remembered fetching it.
func (o *Owner) SendSticker(ctx context.Context, chatID int64, docID int64, replyToMsgID, topicID int) error {
	peer, err := o.peer(chatID)
	if err != nil {
		return err
	}
	doc, ok := o.stickerDoc(docID)
	if !ok {
		return &telerr.Error{Kind: telerr.NotFound, Op: "send sticker", Detail: "sticker not found; reopen the picker"}
	}
	_, err = o.client.SendSticker(ctx, peer, doc, replyToMsgID, topicID)
	return err
}

// userAddress works out how a user can be named to Telegram: by the access hash
// of their dialog when one exists, then by one Telegram handed out earlier, and
// otherwise through a message they wrote, which is the only address left for
// someone met in a group.
func (o *Owner) userAddress(userID int64) (internaltg.UserAddress, error) {
	if userID == 0 {
		return internaltg.UserAddress{}, &telerr.Error{Kind: telerr.PeerNotFound, Op: "get user"}
	}
	st := o.state.Store()
	if chat, ok := st.GetChat(userID); ok && chat.Peer.IsUser() && chat.Peer.AccessHash != 0 {
		return internaltg.UserAddress{UserID: userID, AccessHash: chat.Peer.AccessHash}, nil
	}
	if p, ok := st.Address(userID); ok && p.IsUser() {
		return internaltg.UserAddress{UserID: userID, AccessHash: p.AccessHash}, nil
	}
	if peer, msg, ok := o.findMessageFrom(userID); ok {
		return internaltg.UserAddress{UserID: userID, FromChat: peer, FromMsgID: msg.ID}, nil
	}
	return internaltg.UserAddress{}, &telerr.Error{Kind: telerr.PeerNotFound, Op: "get user"}
}

// findMessageFrom looks for any message the user wrote in a chat the owner
// holds. It scans the recent tail the store keeps in memory, newest chats
// first, and stops at the first hit — a profile is opened rarely, and the chat
// the person was seen in is usually the open one.
func (o *Owner) findMessageFrom(userID int64) (domain.Peer, domain.Message, bool) {
	st := o.state.Store()
	for _, chat := range st.Chats() {
		msgs := st.Messages(domain.HistoryKey{ChatID: chat.ID})
		for i := len(msgs) - 1; i >= 0; i-- {
			if msgs[i].SenderID == userID && msgs[i].ID != 0 {
				return chat.Peer, msgs[i], true
			}
		}
	}
	return domain.Peer{}, domain.Message{}, false
}
