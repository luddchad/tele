package ui

import (
	"context"
	"image"

	tea "charm.land/bubbletea/v2"

	"github.com/sorokin-vladimir/tele/internal/domain"
	"github.com/sorokin-vladimir/tele/internal/ui/components"
	"github.com/sorokin-vladimir/tele/internal/ui/media"
	"github.com/sorokin-vladimir/tele/internal/ui/theme"
)

// stickerPickerDataMsg carries the picker's left pane once the initial
// fetches (recent, favorites, every installed set) land. Sets carry only
// their info at this point; their stickers are fetched lazily, on first
// focus (messages.getStickerSet is one round trip per set, and a picker with
// dozens of sets must not pay for all of them up front).
type stickerPickerDataMsg struct {
	recent []domain.Sticker
	faved  []domain.Sticker
	sets   []domain.StickerSetInfo
}

type stickerPickerDataFailedMsg struct{ err error }

// stickerGroupLoadedMsg carries one set's stickers, fetched when the picker's
// cursor first lands on it (components.StickerGroupFocusedMsg).
type stickerGroupLoadedMsg struct {
	index    int
	stickers []domain.Sticker
	err      error
}

type stickerSendFailedMsg struct{ err error }

// stickerPreviewReadyMsg carries a decoded sticker image (its own static WEBP,
// or an animated sticker's static thumbnail), for the grid's cells.
type stickerPreviewReadyMsg struct {
	DocumentID int64
	Image      image.Image
}

// stickerGridKeyBase is the first of a contiguous run of stable KittyStore
// keys, one per grid cell (stickerPerPage of them): like photoPlayerKey and
// videoPlayerKey (root_photo.go, root_video.go) reuse one slot across
// whatever single item is open, each grid cell reuses its own slot across
// whatever sticker currently occupies that position as the grid pages.
const stickerGridKeyBase int64 = -2000

func stickerGridKey(cell int) int64 { return stickerGridKeyBase - int64(cell) }

const stickerPerPage = components.StickerGridCols * components.StickerGridRows

// openStickerPicker opens the sticker picker and asks for its left pane.
func (m RootModel) openStickerPicker() (RootModel, tea.Cmd) {
	if m.owner == nil {
		return m, nil
	}
	m.contextMenu = nil
	m.stickerPicker = components.NewStickerPicker(nil)
	return m, m.fetchStickerPickerDataCmd()
}

func (m RootModel) fetchStickerPickerDataCmd() tea.Cmd {
	ctx, owner := m.ctx, m.owner
	return func() tea.Msg {
		recent, err := owner.RecentStickers(ctx)
		if err != nil {
			return stickerPickerDataFailedMsg{err: err}
		}
		faved, err := owner.FavedStickers(ctx)
		if err != nil {
			return stickerPickerDataFailedMsg{err: err}
		}
		sets, err := owner.StickerSets(ctx)
		if err != nil {
			return stickerPickerDataFailedMsg{err: err}
		}
		return stickerPickerDataMsg{recent: recent, faved: faved, sets: sets}
	}
}

// stickerGroupsFrom builds the picker's left pane: the synthetic Recent and
// Favorites groups (already loaded) followed by every installed set (loaded
// lazily, on first focus).
func stickerGroupsFrom(msg stickerPickerDataMsg) []components.StickerGroup {
	groups := make([]components.StickerGroup, 0, len(msg.sets)+2)
	groups = append(groups,
		components.StickerGroup{Label: "Recent", Stickers: msg.recent, Loaded: true},
		components.StickerGroup{Label: "Favorites", Stickers: msg.faved, Loaded: true},
	)
	for _, s := range msg.sets {
		groups = append(groups, components.StickerGroup{Label: s.Title, Info: s})
	}
	return groups
}

// handleStickerPickerData fills the picker's left pane once the initial
// fetches land. A no-op if the picker closed meanwhile.
func (m RootModel) handleStickerPickerData(msg stickerPickerDataMsg) (RootModel, tea.Cmd) {
	if m.stickerPicker == nil {
		return m, nil
	}
	m.stickerPicker = components.NewStickerPicker(stickerGroupsFrom(msg))
	return m, m.updateStickerPreviewCmd()
}

func (m RootModel) handleStickerPickerDataFailed(msg stickerPickerDataFailedMsg) (RootModel, tea.Cmd) {
	m.stickerPicker = nil
	m, clearCmd := m.clearStickerPreview()
	return m, tea.Batch(clearCmd, func() tea.Msg { return errStatus("stickers", msg.err) })
}

// handleStickerGroupFocused fetches one set's stickers when the picker's
// cursor first lands on it.
func (m RootModel) handleStickerGroupFocused(msg components.StickerGroupFocusedMsg) (RootModel, tea.Cmd) {
	if m.stickerPicker == nil || m.owner == nil {
		return m, nil
	}
	g, ok := m.stickerPicker.Group(msg.Index)
	if !ok {
		return m, nil
	}
	ctx, owner, index, set := m.ctx, m.owner, msg.Index, g.Info
	return m, func() tea.Msg {
		stickers, err := owner.StickerSetStickers(ctx, set)
		return stickerGroupLoadedMsg{index: index, stickers: stickers, err: err}
	}
}

// handleStickerGroupLoaded fills the group a lazy fetch answered for. A no-op
// if the picker closed, or the cursor moved off it, in the meantime.
func (m RootModel) handleStickerGroupLoaded(msg stickerGroupLoadedMsg) (RootModel, tea.Cmd) {
	if m.stickerPicker == nil {
		return m, nil
	}
	if msg.err != nil {
		return m, func() tea.Msg { return errStatus("sticker set", msg.err) }
	}
	m.stickerPicker.SetGroupStickers(msg.index, msg.stickers)
	return m, m.updateStickerPreviewCmd()
}

// handleStickerPicked sends the chosen sticker into the open chat and closes
// the picker.
func (m RootModel) handleStickerPicked(msg components.StickerPickedMsg) (RootModel, tea.Cmd) {
	m.stickerPicker = nil
	m, clearCmd := m.clearStickerPreview()
	if m.owner == nil || m.currentChatID == 0 {
		return m, clearCmd
	}
	// Sent as a fresh message, not a reply: the picker is opened over the
	// chat rather than over a composer reply-in-progress, so there is no
	// reply target to carry (unlike text/media sends, which read one off the
	// composer's own state).
	ctx, owner, chatID, topicID, docID := m.ctx, m.owner, m.currentChatID, m.currentTopicID, msg.DocumentID
	sendCmd := func() tea.Msg {
		if err := owner.SendSticker(ctx, chatID, docID, 0, topicID); err != nil {
			return stickerSendFailedMsg{err: err}
		}
		return nil
	}
	return m, tea.Batch(clearCmd, sendCmd)
}

func (m RootModel) handleStickerSendFailed(msg stickerSendFailedMsg) (RootModel, tea.Cmd) {
	return m, func() tea.Msg { return errStatus("send sticker", msg.err) }
}

// closeStickerPicker handles Esc: clears the picker and its Kitty placements.
func (m RootModel) closeStickerPicker() (RootModel, tea.Cmd) {
	m.stickerPicker = nil
	return m.clearStickerPreview()
}

// clearStickerPreview deletes every grid cell's Kitty placement. Issued
// unconditionally for all stickerPerPage cells rather than tracking which
// ones were actually ever shown: deleting an id nothing was ever placed under
// is a defined no-op for the protocol, and that is far simpler than having
// every fetch/transmit path also maintain a "did this slot ever get used"
// flag purely so close can skip it.
func (m RootModel) clearStickerPreview() (RootModel, tea.Cmd) {
	if m.imageMode != media.ModeKitty {
		return m, nil
	}
	cmds := make([]tea.Cmd, 0, stickerPerPage)
	for cell := range stickerPerPage {
		id := m.kittyStore.IDFor(stickerGridKey(cell))
		cmds = append(cmds, func() tea.Msg { return tea.Raw(media.DeleteSeq(id))() })
	}
	return m, tea.Batch(cmds...)
}

// fetchStickerPreviewCmd downloads and decodes one sticker's preview image:
// its own bytes for a static WEBP, or its static thumbnail for an animated
// one (.tgs/.webm have no decoder here, but the document's ordinary PhotoSize
// thumbnail decodes like any other image).
func fetchStickerPreviewCmd(ctx context.Context, o Owner, docID int64, thumb bool) tea.Cmd {
	return func() tea.Msg {
		var path string
		var err error
		if thumb {
			path, err = o.FetchStickerDocumentThumb(ctx, docID)
		} else {
			path, err = o.FetchStickerDocument(ctx, docID)
		}
		if err != nil {
			return errStatusBackground("sticker preview", err)
		}
		img, derr := decodeImageFile(path)
		if derr != nil {
			return nil
		}
		return stickerPreviewReadyMsg{DocumentID: docID, Image: img}
	}
}

// updateStickerPreviewCmd reacts to the grid's visible page having changed
// (navigation, or a group's stickers just having loaded): for every visible
// cell, it either re-transmits an already-decoded image at once, or fetches
// one that is not cached yet. Nothing to do in block-art mode, where stickers
// render as emoji-only like elsewhere in the app.
func (m RootModel) updateStickerPreviewCmd() tea.Cmd {
	if m.stickerPicker == nil || m.owner == nil || m.imageMode != media.ModeKitty {
		return nil
	}
	g, ok := m.stickerPicker.ActiveGroup()
	if !ok {
		return nil
	}
	start, end := m.stickerPicker.VisibleRange()
	var cmds []tea.Cmd
	for cell, idx := 0, start; idx < end; cell, idx = cell+1, idx+1 {
		doc := g.Stickers[idx].Document
		if img, cached := m.imageCache.Get(doc.ID); cached {
			cmds = append(cmds, m.transmitStickerCellCmd(cell, doc.ID, img))
			continue
		}
		switch {
		case doc.MimeType == "image/webp":
			cmds = append(cmds, fetchStickerPreviewCmd(m.ctx, m.owner, doc.ID, false))
		case doc.ThumbSize != "":
			cmds = append(cmds, fetchStickerPreviewCmd(m.ctx, m.owner, doc.ID, true))
		}
		// Neither: an animated sticker with no thumbnail at all. The cell
		// stays blank but for its emoji label; nothing to fetch.
	}
	return tea.Batch(cmds...)
}

type stickerCellEncodedMsg struct {
	cell  int
	docID int64
	seq   string
}

func (m RootModel) handleStickerCellEncoded(msg stickerCellEncodedMsg) (RootModel, tea.Cmd) {
	if m.imageMode != media.ModeKitty || m.stickerPicker == nil {
		return m, nil
	}
	g, ok := m.stickerPicker.ActiveGroup()
	if !ok {
		return m, nil
	}
	start, end := m.stickerPicker.VisibleRange()
	idx := start + msg.cell
	if idx < start || idx >= end || g.Stickers[idx].Document.ID != msg.docID {
		return m, nil
	}
	seq := msg.seq
	return m, func() tea.Msg { return tea.Raw(seq)() }
}

// handleStickerPreviewReady caches the decoded image and, if its sticker is
// still in the visible page, transmits it into that cell.
func (m RootModel) handleStickerPreviewReady(msg stickerPreviewReadyMsg) (RootModel, tea.Cmd) {
	if m.stickerPicker == nil {
		return m, nil
	}
	m.imageCache.Add(msg.DocumentID, msg.Image)
	g, ok := m.stickerPicker.ActiveGroup()
	if !ok {
		return m, nil
	}
	start, end := m.stickerPicker.VisibleRange()
	for cell, idx := 0, start; idx < end; cell, idx = cell+1, idx+1 {
		if g.Stickers[idx].Document.ID == msg.DocumentID {
			return m, m.transmitStickerCellCmd(cell, msg.DocumentID, msg.Image)
		}
	}
	return m, nil // the page turned while this was in flight
}

// transmitStickerCellCmd encodes img for cell and sends it through Update so
// closing the picker or paging mid-encode drops the stale placement.
func (m RootModel) transmitStickerCellCmd(cell int, docID int64, img image.Image) tea.Cmd {
	b := img.Bounds()
	cols, rows := boundedImageBox(b.Dx(), b.Dy(), stickerCellColsMax, stickerCellImgRows)
	id := m.kittyStore.IDFor(stickerGridKey(cell))
	return func() tea.Msg {
		seq, err := media.TransmitFrameSeq(id, img, cols, rows)
		if err != nil {
			return nil
		}
		return stickerCellEncodedMsg{cell: cell, docID: docID, seq: seq}
	}
}

// stickerCellColsMax and stickerCellImgRows size one grid cell's image area,
// in cells; stickerCellRows adds the one row below it reserved for the
// emoji/selection label.
const (
	stickerCellColsMax = 8
	stickerCellImgRows = 3
	stickerCellRows    = stickerCellImgRows + 1
)

// boundedImageBox sizes an imgW×imgH image into a maxCols×maxRows budget,
// preserving aspect ratio and never upscaling past the image's native pixel
// size when the terminal reports its cell pixel size — the same rule
// modalImageBox applies to the photo/video modal (#177).
func boundedImageBox(imgW, imgH, maxCols, maxRows int) (cols, rows int) {
	if imgW <= 0 || imgH <= 0 {
		return 0, 0
	}
	aspect := media.CellAspect()
	if cellW, cellH := media.CellPx(); cellW > 0 && cellH > 0 {
		if c := int(float64(imgW) / cellW); c > 0 && c < maxCols {
			maxCols = c
		}
		if r := int(float64(imgH) / cellH); r > 0 && r < maxRows {
			maxRows = r
		}
	}
	cols = maxCols
	rows = media.PhotoRows(imgW, imgH, cols, aspect)
	if rows > maxRows {
		cols = cols * maxRows / rows
		if cols < 1 {
			cols = 1
		}
		rows = media.PhotoRows(imgW, imgH, cols, aspect)
		if rows > maxRows {
			rows = maxRows
		}
	}
	return cols, rows
}

// blankCellLines is n lines of blank, picker-background-tinted cells,
// stickerCellColsMax wide.
func blankCellLines(n int) []string {
	out := make([]string, n)
	blank := theme.S().PickerBg.Render(theme.Pad(stickerCellColsMax))
	for i := range out {
		out[i] = blank
	}
	return out
}

// centerKittyBlock centers rows×cols of Kitty placeholder lines within a
// totalW×totalH text block. It pads with plain spaces computed from the known
// cols/totalW, never by measuring a placeholder line's width: a placeholder
// cell's combining diacritics read as zero-width to ordinary width logic,
// which is exactly why nothing here measures one (#177's fix to
// modalImageBox hit the same rule).
func centerKittyBlock(lines []string, cols, rows, totalW, totalH int) []string {
	leftPad := (totalW - cols) / 2
	if leftPad < 0 {
		leftPad = 0
	}
	rightPad := totalW - cols - leftPad
	if rightPad < 0 {
		rightPad = 0
	}
	out := make([]string, 0, totalH)
	top := (totalH - rows) / 2
	if top < 0 {
		top = 0
	}
	for i := 0; i < top; i++ {
		out = append(out, theme.S().PickerBg.Render(theme.Pad(totalW)))
	}
	for _, l := range lines {
		out = append(out, theme.Pad(leftPad)+l+theme.Pad(rightPad))
	}
	for len(out) < totalH {
		out = append(out, theme.S().PickerBg.Render(theme.Pad(totalW)))
	}
	return out[:totalH]
}

// stickerCellLines renders one grid cell: stickerCellImgRows lines of image
// (or blank), followed by one label line (a selection marker and the
// sticker's emoji). Exactly stickerCellRows lines, each exactly
// stickerCellColsMax cells wide. cell is this cell's position in the grid
// (0..stickerPerPage-1), which is what names its stable Kitty placement.
func (m RootModel) stickerCellLines(cell int, s domain.Sticker, selected bool) []string {
	var imgLines []string
	if img, cached := m.imageCache.Get(s.Document.ID); cached {
		b := img.Bounds()
		cols, rows := boundedImageBox(b.Dx(), b.Dy(), stickerCellColsMax, stickerCellImgRows)
		id := m.kittyStore.IDFor(stickerGridKey(cell))
		imgLines = centerKittyBlock(media.PlaceholderLines(id, cols, rows), cols, rows, stickerCellColsMax, stickerCellImgRows)
	} else {
		imgLines = blankCellLines(stickerCellImgRows)
	}
	emoji := s.Emoji
	if emoji == "" {
		emoji = "?"
	}
	marker := " "
	if selected {
		marker = "▶"
	}
	label := components.FixedWidthLine(marker+emoji, stickerCellColsMax)
	if selected {
		label = theme.S().PickerSelected.Render(label)
	} else {
		label = theme.S().PickerBg.Render(label)
	}
	return append(imgLines, label)
}

// stickerGridContent renders the picker's right pane: exactly
// components.StickerPickerRows lines, each exactly the grid's fixed width
// (components.StickerGridCols cells of stickerCellColsMax, one space apart).
func (m RootModel) stickerGridContent() []string {
	const gap = " "
	gridW := components.StickerGridCols*stickerCellColsMax + (components.StickerGridCols - 1)
	p := m.stickerPicker
	g, ok := p.ActiveGroup()
	blankRow := theme.S().PickerBg.Render(theme.Pad(gridW))

	gridRows := make([]string, 0, components.StickerGridRows*stickerCellRows)
	switch {
	case !ok || (!g.Loaded && len(g.Stickers) == 0):
		gridRows = append(gridRows, theme.S().PickerBg.Render(components.FixedWidthLine(" loading…", gridW)))
	case g.Loaded && len(g.Stickers) == 0:
		gridRows = append(gridRows, theme.S().PickerBg.Render(components.FixedWidthLine(" no stickers in this set", gridW)))
	default:
		start, end := p.VisibleRange()
		selIdx, _ := p.SelectedIndex()
		cellLines := make([][]string, components.StickerGridCols*components.StickerGridRows)
		for cell := range cellLines {
			idx := start + cell
			if idx < end {
				cellLines[cell] = m.stickerCellLines(cell, g.Stickers[idx], idx == selIdx)
			} else {
				cellLines[cell] = blankCellLines(stickerCellRows)
			}
		}
		for r := 0; r < components.StickerGridRows; r++ {
			for line := 0; line < stickerCellRows; line++ {
				row := ""
				for c := 0; c < components.StickerGridCols; c++ {
					if c > 0 {
						row += theme.S().PickerBg.Render(gap)
					}
					row += cellLines[r*components.StickerGridCols+c][line]
				}
				gridRows = append(gridRows, row)
			}
		}
	}
	for len(gridRows) < components.StickerPickerRows {
		gridRows = append(gridRows, blankRow)
	}
	return gridRows[:components.StickerPickerRows]
}

// stickerPickerView composites the picker over base using integer stamping,
// never lipgloss measurement, exactly like photoViewerView/videoPlayerView:
// the grid carries Kitty Unicode placeholder cells, which lipgloss width
// logic reads wrong (#177).
func (m RootModel) stickerPickerView(base string) string {
	p := m.stickerPicker
	if p == nil {
		return base
	}
	left := p.LeftPaneLines()
	right := m.stickerGridContent()
	sep := theme.S().PickerBg.Render(" ")
	content := make([]string, components.StickerPickerRows)
	gridW := components.StickerGridCols*stickerCellColsMax + (components.StickerGridCols - 1)
	for i := range content {
		content[i] = left[i] + sep + right[i]
	}
	innerW := components.StickerSetsPaneW + 1 + gridW
	box := modalBoxLines(content, innerW, "Stickers", p.Hint(), "")

	boxW := innerW + 2
	left0 := (m.width - boxW) / 2
	if left0 < 0 {
		left0 = 0
	}
	top := (m.height - len(box)) / 2
	if top < 0 {
		top = 0
	}
	return stampBoxOverlay(base, box, top, left0, boxW, m.height)
}
