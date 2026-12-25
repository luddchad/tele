package ui

import (
	"fmt"
	"image"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/sorokin-vladimir/tele/internal/domain"
	"github.com/sorokin-vladimir/tele/internal/ui/components"
	"github.com/sorokin-vladimir/tele/internal/ui/layout"
	"github.com/sorokin-vladimir/tele/internal/ui/media"
	"github.com/sorokin-vladimir/tele/internal/ui/theme"
)

const (
	inlineDebounceDelay       = 150 * time.Millisecond
	inlineGridKeyBase   int64 = -2100
	inlineThumbMemCap         = 48
	inlineKnownBotsCap        = 256
)

func inlineGridKey(cell int) int64 { return inlineGridKeyBase - int64(cell) }

func inlineThumbCacheKey(qid int64, resultID string) string {
	return fmt.Sprintf("%d:%s", qid, resultID)
}

type inlineDebounceMsg struct {
	seq    int
	chatID int64
	bot    string
	query  string
}

type inlineResultsLoadedMsg struct {
	seq    int
	chatID int64
	bot    string
	query  string
	append bool
	res    domain.InlineBotResults
	err    error
}

type inlineThumbReadyMsg struct {
	queryID  int64
	resultID string
	img      image.Image
}

type inlineThumbEncodedMsg struct {
	cell     int
	queryID  int64
	resultID string
	seq      string
}

type inlineThumbTransmittedMsg struct {
	cell     int
	queryID  int64
	resultID string
}

type inlineSendFailedMsg struct{ err error }

func (m RootModel) inlineChatBoxWidth() int {
	if m.sidebarHidden {
		return m.width
	}
	if m.hasVisibleFolders() {
		_, _, chatW := layout.SplitThree(m.width, 18, 0.30)
		return chatW
	}
	_, rightW := layout.SplitHorizontal(m.width, m.height, 0.30)
	return rightW - 2*borderSize + 2
}

func (m RootModel) inlineGridColsForWidth() int {
	chatBoxW := m.inlineChatBoxWidth()
	if chatBoxW >= 64 {
		return 4
	}
	if chatBoxW >= 48 {
		return 3
	}
	return 2
}

func (m *RootModel) syncInlinePopup() tea.Cmd {
	if m.owner == nil || m.currentChatID == 0 {
		return m.closeInlinePopup()
	}
	bot, query, active := m.chat.ComposerInlineBotQuery()
	if !active {
		return m.closeInlinePopup()
	}
	botKey := strings.ToLower(bot)
	if known, ok := m.inlineKnownBots[botKey]; ok && !known {
		return m.closeInlinePopup()
	}
	if bot == m.inlineLastBot && query == m.inlineLastQuery {
		return nil
	}
	m.inlineLastBot = bot
	m.inlineLastQuery = query
	m.inlineQuerySeq++
	seq := m.inlineQuerySeq
	chatID := m.currentChatID

	var clearCmd tea.Cmd
	if known, ok := m.inlineKnownBots[botKey]; ok && known {
		if m.inlinePopup == nil {
			m.inlinePopup = components.NewInlinePopup(bot, query)
		} else {
			m.inlinePopup.SetLoading(bot, query)
		}
		clearCmd = m.clearInlinePreviews()
	}
	tick := tea.Tick(inlineDebounceDelay, func(time.Time) tea.Msg {
		return inlineDebounceMsg{seq: seq, chatID: chatID, bot: bot, query: query}
	})
	return tea.Batch(clearCmd, tick)
}

func (m *RootModel) closeInlinePopup() tea.Cmd {
	hadPopup := m.inlinePopup != nil
	m.inlinePopup = nil
	m.inlineLastBot = ""
	m.inlineLastQuery = ""
	m.inlineQuerySeq++
	if hadPopup {
		return m.clearInlinePreviews()
	}
	m.inlineThumbs = nil
	m.inlineThumbFetching = nil
	m.inlineTransmitted = nil
	return nil
}

func (m RootModel) handleInlineDebounce(msg inlineDebounceMsg) (RootModel, tea.Cmd) {
	if m.owner == nil || msg.seq != m.inlineQuerySeq || msg.chatID != m.currentChatID {
		return m, nil
	}
	ctx, owner := m.ctx, m.owner
	return m, func() tea.Msg {
		res, err := owner.QueryInlineBot(ctx, msg.chatID, msg.bot, msg.query, "")
		return inlineResultsLoadedMsg{
			seq:    msg.seq,
			chatID: msg.chatID,
			bot:    msg.bot,
			query:  msg.query,
			res:    res,
			err:    err,
		}
	}
}

func (m RootModel) handleInlineLoadMore(msg components.InlineLoadMoreMsg) (RootModel, tea.Cmd) {
	if m.owner == nil || m.inlinePopup == nil || m.currentChatID == 0 {
		return m, nil
	}
	ctx, owner, chatID, seq := m.ctx, m.owner, m.currentChatID, m.inlineQuerySeq
	return m, func() tea.Msg {
		res, err := owner.QueryInlineBot(ctx, chatID, msg.BotUsername, msg.Query, msg.Offset)
		return inlineResultsLoadedMsg{
			seq:    seq,
			chatID: chatID,
			bot:    msg.BotUsername,
			query:  msg.Query,
			append: true,
			res:    res,
			err:    err,
		}
	}
}

func (m RootModel) handleInlineResultsLoaded(msg inlineResultsLoadedMsg) (RootModel, tea.Cmd) {
	if msg.seq != m.inlineQuerySeq || msg.chatID != m.currentChatID {
		return m, nil
	}
	if m.inlineKnownBots == nil {
		m.inlineKnownBots = make(map[string]bool)
	}
	botKey := strings.ToLower(msg.bot)
	rememberBot := func(known bool) {
		if _, exists := m.inlineKnownBots[botKey]; !exists && len(m.inlineKnownBots) >= inlineKnownBotsCap {
			for k := range m.inlineKnownBots {
				delete(m.inlineKnownBots, k)
				if len(m.inlineKnownBots) < inlineKnownBotsCap {
					break
				}
			}
		}
		m.inlineKnownBots[botKey] = known
	}
	if msg.err != nil {
		if m.inlinePopup != nil && !msg.append {
			m.inlinePopup.SetError(msg.err.Error())
		}
		return m, nil
	}
	if msg.res.NotInlineBot {
		rememberBot(false)
		return m, m.closeInlinePopup()
	}
	rememberBot(true)
	if m.inlinePopup == nil {
		m.inlinePopup = components.NewInlinePopup(msg.bot, msg.query)
	}
	if msg.append {
		m.inlinePopup.AppendResults(msg.res)
		m.inlinePopup.SetGridCols(m.inlineGridColsForWidth())
		return m, m.updateInlinePreviewsCmd()
	}
	clearCmd := m.clearInlinePreviews()
	m.inlinePopup.SetResults(msg.res)
	m.inlinePopup.SetGridCols(m.inlineGridColsForWidth())
	updateCmd := m.updateInlinePreviewsCmd()
	switch {
	case clearCmd != nil && updateCmd != nil:
		return m, tea.Sequence(clearCmd, updateCmd)
	case clearCmd != nil:
		return m, clearCmd
	default:
		return m, updateCmd
	}
}

func (m RootModel) handleInlineResultSelected(msg components.InlineResultSelectedMsg) (RootModel, tea.Cmd) {
	replyID := m.chat.ReplyToMsgID()
	topicID := m.currentTopicID
	chatID := m.currentChatID
	m.chat.ClearComposer()
	clearCmd := m.closeInlinePopup()
	if m.owner == nil || chatID == 0 {
		return m, clearCmd
	}
	ctx, owner := m.ctx, m.owner
	sendCmd := func() tea.Msg {
		if err := owner.SendInlineBotResult(ctx, chatID, msg.QueryID, msg.Result.ID, replyID, topicID); err != nil {
			return inlineSendFailedMsg{err: err}
		}
		return nil
	}
	return m, tea.Batch(clearCmd, sendCmd)
}

func (m RootModel) handleInlineSendFailed(msg inlineSendFailedMsg) (RootModel, tea.Cmd) {
	return m, func() tea.Msg { return errStatus("inline bot", msg.err) }
}

func (m RootModel) handleCloseInlinePopup() (RootModel, tea.Cmd) {
	return m, m.closeInlinePopup()
}

func (m *RootModel) clearInlinePreviews() tea.Cmd {
	m.inlineThumbs = nil
	m.inlineThumbFetching = nil
	m.inlineTransmitted = nil
	if m.imageMode != media.ModeKitty {
		return nil
	}
	var delSeq strings.Builder
	for cell := range components.InlineMaxGridCells {
		id := m.kittyStore.IDFor(inlineGridKey(cell))
		delSeq.WriteString(media.DeleteSeq(id))
	}
	if delSeq.Len() == 0 {
		return nil
	}
	seq := delSeq.String()
	return func() tea.Msg { return tea.Raw(seq)() }
}

func sequenceOrBatch(delSeq string, cmds []tea.Cmd) tea.Cmd {
	body := tea.Batch(cmds...)
	if delSeq == "" {
		return body
	}
	del := func() tea.Msg { return tea.Raw(delSeq)() }
	if body == nil {
		return del
	}
	return tea.Sequence(del, body)
}

func (m RootModel) inlineCellMatches(cell int, queryID int64, resultID string) bool {
	if m.inlinePopup == nil || m.inlinePopup.QueryID() != queryID {
		return false
	}
	if m.inlinePopup.IsGallery() {
		if cell < 0 || cell >= components.InlineMaxGridCells {
			return false
		}
		start, end := m.inlinePopup.VisibleRange()
		idx := start + cell
		if idx >= end {
			return false
		}
		r, ok := m.inlinePopup.Result(idx)
		return ok && r.ID == resultID
	}
	if cell != 0 {
		return false
	}
	cur, ok := m.inlinePopup.Selected()
	return ok && cur.ID == resultID
}

func (m RootModel) encodeInlineCellCmd(cell int, queryID int64, resultID string, img image.Image, maxCols, maxRows int) tea.Cmd {
	if img == nil {
		return nil
	}
	b := img.Bounds()
	cols, rows := boundedImageBox(b.Dx(), b.Dy(), maxCols, maxRows)
	if cols <= 0 || rows <= 0 {
		return nil
	}
	id := m.kittyStore.IDFor(inlineGridKey(cell))
	return func() tea.Msg {
		seq, err := media.TransmitFrameSeq(id, img, cols, rows)
		if err != nil {
			return nil
		}
		return inlineThumbEncodedMsg{
			cell:     cell,
			queryID:  queryID,
			resultID: resultID,
			seq:      seq,
		}
	}
}

func (m RootModel) handleInlineThumbEncoded(msg inlineThumbEncodedMsg) (RootModel, tea.Cmd) {
	if m.imageMode != media.ModeKitty || !m.inlineCellMatches(msg.cell, msg.queryID, msg.resultID) {
		return m, nil
	}
	seq := msg.seq
	done := inlineThumbTransmittedMsg{
		cell:     msg.cell,
		queryID:  msg.queryID,
		resultID: msg.resultID,
	}
	return m, tea.Sequence(
		func() tea.Msg { return tea.Raw(seq)() },
		func() tea.Msg { return done },
	)
}

func (m RootModel) handleInlineThumbTransmitted(msg inlineThumbTransmittedMsg) (RootModel, tea.Cmd) {
	if !m.inlineCellMatches(msg.cell, msg.queryID, msg.resultID) {
		return m, nil
	}
	if m.inlineTransmitted == nil {
		m.inlineTransmitted = make(map[int]string)
	}
	m.inlineTransmitted[msg.cell] = inlineThumbCacheKey(msg.queryID, msg.resultID)
	return m, nil
}

func (m *RootModel) updateInlinePreviewsCmd() tea.Cmd {
	if m.inlinePopup == nil || m.owner == nil {
		return nil
	}
	if m.inlineThumbs == nil {
		m.inlineThumbs = make(map[string]image.Image)
	}
	if m.inlineThumbFetching == nil {
		m.inlineThumbFetching = make(map[string]bool)
	}
	if m.inlineTransmitted == nil {
		m.inlineTransmitted = make(map[int]string)
	}
	qid := m.inlinePopup.QueryID()
	var cmds []tea.Cmd
	var delSeq strings.Builder

	deleteCell := func(cell int) {
		if m.imageMode != media.ModeKitty || m.inlineTransmitted[cell] == "" {
			return
		}
		id := m.kittyStore.IDFor(inlineGridKey(cell))
		delSeq.WriteString(media.DeleteSeq(id))
		delete(m.inlineTransmitted, cell)
	}

	startFetch := func(rid string) {
		key := inlineThumbCacheKey(qid, rid)
		if m.inlineThumbFetching[key] {
			return
		}
		m.inlineThumbFetching[key] = true
		ctx, owner := m.ctx, m.owner
		cmds = append(cmds, func() tea.Msg {
			path, err := owner.FetchInlineResultThumb(ctx, qid, rid)
			if err != nil {
				return inlineThumbReadyMsg{queryID: qid, resultID: rid}
			}
			img, derr := decodeImageFile(path)
			if derr != nil {
				return inlineThumbReadyMsg{queryID: qid, resultID: rid}
			}
			return inlineThumbReadyMsg{queryID: qid, resultID: rid, img: img}
		})
	}

	if m.inlinePopup.IsGallery() {
		m.inlinePopup.SetGridCols(m.inlineGridColsForWidth())
		start, end := m.inlinePopup.VisibleRange()
		usedCells := 0
		for cell, idx := 0, start; idx < end && cell < components.InlineMaxGridCells; cell, idx = cell+1, idx+1 {
			usedCells = cell + 1
			res, ok := m.inlinePopup.Result(idx)
			if !ok || !res.HasThumb {
				deleteCell(cell)
				continue
			}
			key := inlineThumbCacheKey(qid, res.ID)
			if img, cached := m.inlineThumbs[key]; cached && img != nil {
				if m.imageMode == media.ModeKitty && m.inlineTransmitted[cell] != key {
					deleteCell(cell)
					if c := m.encodeInlineCellCmd(cell, qid, res.ID, img, components.InlineCellCols, components.InlineCellImgRows); c != nil {
						cmds = append(cmds, c)
					}
				}
			} else {
				deleteCell(cell)
				startFetch(res.ID)
			}
		}
		for cell := usedCells; cell < components.InlineMaxGridCells; cell++ {
			deleteCell(cell)
		}
		// Prefetch the next gallery page's thumbnails into memory without
		// transmitting them to Kitty so paging feels instant.
		if pageSize := end - start; pageSize > 0 {
			for idx := end; idx < end+pageSize; idx++ {
				res, ok := m.inlinePopup.Result(idx)
				if !ok {
					break
				}
				if !res.HasThumb {
					continue
				}
				key := inlineThumbCacheKey(qid, res.ID)
				if _, cached := m.inlineThumbs[key]; !cached {
					startFetch(res.ID)
				}
			}
		}
		return sequenceOrBatch(delSeq.String(), cmds)
	}

	// Non-gallery list mode: preview the single selected result in cell 0.
	if m.imageMode != media.ModeKitty {
		return nil
	}
	res, ok := m.inlinePopup.Selected()
	if !ok || !res.HasThumb {
		deleteCell(0)
		return sequenceOrBatch(delSeq.String(), nil)
	}
	key := inlineThumbCacheKey(qid, res.ID)
	if img, cached := m.inlineThumbs[key]; cached && img != nil {
		if m.inlineTransmitted[0] == key {
			return nil
		}
		deleteCell(0)
		if c := m.encodeInlineCellCmd(0, qid, res.ID, img, components.InlinePreviewCols, components.InlinePreviewRows); c != nil {
			cmds = append(cmds, c)
		}
		return sequenceOrBatch(delSeq.String(), cmds)
	}
	deleteCell(0)
	startFetch(res.ID)
	return sequenceOrBatch(delSeq.String(), cmds)
}

func (m RootModel) handleInlineThumbReady(msg inlineThumbReadyMsg) (RootModel, tea.Cmd) {
	key := inlineThumbCacheKey(msg.queryID, msg.resultID)
	delete(m.inlineThumbFetching, key)
	if m.inlinePopup == nil || m.inlinePopup.QueryID() != msg.queryID || msg.img == nil {
		return m, nil
	}
	if m.inlineThumbs == nil {
		m.inlineThumbs = make(map[string]image.Image)
	}
	m.inlineThumbs[key] = msg.img
	m.pruneInlineThumbs(key)
	if m.imageMode != media.ModeKitty {
		return m, nil
	}
	if m.inlinePopup.IsGallery() {
		start, end := m.inlinePopup.VisibleRange()
		for cell, idx := 0, start; idx < end && cell < components.InlineMaxGridCells; cell, idx = cell+1, idx+1 {
			if r, ok := m.inlinePopup.Result(idx); ok && r.ID == msg.resultID {
				return m, m.encodeInlineCellCmd(cell, msg.queryID, msg.resultID, msg.img, components.InlineCellCols, components.InlineCellImgRows)
			}
		}
		return m, nil
	}
	cur, ok := m.inlinePopup.Selected()
	if !ok || cur.ID != msg.resultID {
		return m, nil
	}
	return m, m.encodeInlineCellCmd(0, msg.queryID, msg.resultID, msg.img, components.InlinePreviewCols, components.InlinePreviewRows)
}

func (m *RootModel) pruneInlineThumbs(keepKey string) {
	if len(m.inlineThumbs) <= inlineThumbMemCap {
		return
	}
	keep := map[string]struct{}{keepKey: {}}
	if m.inlinePopup != nil {
		qid := m.inlinePopup.QueryID()
		if m.inlinePopup.IsGallery() {
			start, end := m.inlinePopup.VisibleRange()
			limit := end
			if pageSize := end - start; pageSize > 0 {
				limit = end + pageSize
			}
			for idx := start; idx < limit; idx++ {
				res, ok := m.inlinePopup.Result(idx)
				if !ok {
					break
				}
				keep[inlineThumbCacheKey(qid, res.ID)] = struct{}{}
			}
		} else if cur, ok := m.inlinePopup.Selected(); ok {
			keep[inlineThumbCacheKey(qid, cur.ID)] = struct{}{}
		}
	}
	for k := range m.inlineThumbs {
		if len(m.inlineThumbs) <= inlineThumbMemCap {
			break
		}
		if _, ok := keep[k]; !ok {
			delete(m.inlineThumbs, k)
		}
	}
}

func (m RootModel) inlineGalleryCellLines(cell, idx int, r domain.InlineBotResult, selected bool) []string {
	bg := theme.S().PickerBg
	var imgLines []string
	key := inlineThumbCacheKey(m.inlinePopup.QueryID(), r.ID)
	if img, ok := m.inlineThumbs[key]; ok && img != nil {
		if m.imageMode == media.ModeKitty {
			if m.inlineTransmitted[cell] == key {
				b := img.Bounds()
				cols, rows := boundedImageBox(b.Dx(), b.Dy(), components.InlineCellCols, components.InlineCellImgRows)
				if cols > 0 && rows > 0 {
					id := m.kittyStore.IDFor(inlineGridKey(cell))
					imgLines = centerKittyBlock(
						media.PlaceholderLines(id, cols, rows),
						cols, rows,
						components.InlineCellCols, components.InlineCellImgRows,
					)
				}
			}
		} else {
			raw := media.RenderBlockArt(img, components.InlineCellCols)
			for i := 0; i < components.InlineCellImgRows; i++ {
				if i < len(raw) {
					imgLines = append(imgLines, raw[i])
				} else {
					imgLines = append(imgLines, bg.Render(theme.Pad(components.InlineCellCols)))
				}
			}
		}
	}
	if len(imgLines) == 0 {
		imgLines = make([]string, components.InlineCellImgRows)
		blank := bg.Render(theme.Pad(components.InlineCellCols))
		mid := components.InlineCellImgRows / 2
		for i := range imgLines {
			if i == mid {
				imgLines[i] = theme.S().MentionStatus.Render(components.FixedWidthLine("      …", components.InlineCellCols))
			} else {
				imgLines[i] = blank
			}
		}
	}
	footer := components.InlineCellFooter(idx, r, selected, components.InlineCellCols)
	return append(imgLines, footer)
}

func (m RootModel) inlinePopupView(base string, chatPanelLeft, chatBoxW int) string {
	p := m.inlinePopup
	if p == nil {
		return base
	}
	if p.IsGallery() {
		gridCols := 2
		if chatBoxW >= 64 {
			gridCols = 4
		} else if chatBoxW >= 48 {
			gridCols = 3
		}
		p.SetGridCols(gridCols)
		const gap = " "
		gridW := gridCols*components.InlineCellCols + (gridCols - 1)
		start, end := p.VisibleRange()
		selIdx, _ := p.SelectedIndex()
		bg := theme.S().PickerBg

		blankCell := make([]string, components.InlineCellRows)
		blankLine := bg.Render(theme.Pad(components.InlineCellCols))
		for i := range blankCell {
			blankCell[i] = blankLine
		}

		var content []string
		for r := 0; r < components.InlineGridRows; r++ {
			cells := make([][]string, gridCols)
			for c := 0; c < gridCols; c++ {
				cell := r*gridCols + c
				idx := start + cell
				if idx < end {
					res, _ := p.Result(idx)
					cells[c] = m.inlineGalleryCellLines(cell, idx, res, idx == selIdx)
				} else {
					cells[c] = blankCell
				}
			}
			for line := 0; line < components.InlineCellRows; line++ {
				var row string
				for c := 0; c < gridCols; c++ {
					if c > 0 {
						row += bg.Render(gap)
					}
					row += cells[c][line]
				}
				content = append(content, row)
			}
		}

		box := modalBoxLines(content, gridW, p.Title(), p.Hint(), "")
		boxW := gridW + 2
		top := m.height - 1 - m.chat.ComposerHeight() - len(box)
		if top < 0 {
			top = 0
		}
		left := chatPanelLeft + 1
		return stampBoxOverlay(base, box, top, left, boxW, m.height)
	}

	availInner := chatBoxW - 4
	if availInner < 20 {
		availInner = 20
	}
	showPreview := m.imageMode == media.ModeKitty && chatBoxW >= 54
	listW := availInner
	if showPreview {
		listW = availInner - components.InlinePreviewCols - 1
		if listW < 24 {
			showPreview = false
			listW = availInner
		}
	}
	leftLines := p.LeftPaneLines(listW)
	content := leftLines
	innerW := listW
	if showPreview {
		var rightLines []string
		cur, ok := p.Selected()
		var img image.Image
		var key string
		if ok {
			key = inlineThumbCacheKey(p.QueryID(), cur.ID)
			img = m.inlineThumbs[key]
		}
		if img != nil && m.inlineTransmitted[0] == key {
			b := img.Bounds()
			cols, rows := boundedImageBox(b.Dx(), b.Dy(), components.InlinePreviewCols, components.InlinePreviewRows)
			if cols > 0 && rows > 0 {
				id := m.kittyStore.IDFor(inlineGridKey(0))
				rightLines = centerKittyBlock(
					media.PlaceholderLines(id, cols, rows),
					cols, rows,
					components.InlinePreviewCols, components.InlinePreviewRows,
				)
			}
		}
		if len(rightLines) == 0 {
			bg := theme.S().PickerBg
			rightLines = make([]string, components.InlinePreviewRows)
			blank := bg.Render(theme.Pad(components.InlinePreviewCols))
			for i := range rightLines {
				rightLines[i] = blank
			}
		}
		sep := theme.S().PickerBg.Render(" ")
		content = make([]string, components.InlinePopupMaxRows)
		for i := range content {
			content[i] = leftLines[i] + sep + rightLines[i]
		}
		innerW = listW + 1 + components.InlinePreviewCols
	}

	box := modalBoxLines(content, innerW, p.Title(), p.Hint(), "")
	boxW := innerW + 2
	top := m.height - 1 - m.chat.ComposerHeight() - len(box)
	if top < 0 {
		top = 0
	}
	left := chatPanelLeft + 1
	return stampBoxOverlay(base, box, top, left, boxW, m.height)
}
