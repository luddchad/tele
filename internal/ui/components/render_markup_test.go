package components_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sorokin-vladimir/tele/internal/markup"
	"github.com/sorokin-vladimir/tele/internal/ui/components"
)

// The seam between the two halves of the feature: what the composer parses must
// be what the chat view styles. Guards against an offset convention drifting
// between markup.Parse and RenderEntities (#152 AC 4).
func TestComposedMarkupRendersStyled(t *testing.T) {
	text, ents := markup.Parse("привет **важно**")
	out := components.RenderEntities(text, ents)
	assert.NotEqual(t, text, out, "expected styling escapes to be applied")
	assert.Contains(t, out, "важно")
	assert.Contains(t, out, "\x1b[1m", "expected SGR 1 (bold)")
}

func TestComposedMarkupWithEmojiRendersStyled(t *testing.T) {
	// Surrogate pairs are where an offset mismatch between the two sides would
	// show up first.
	text, ents := markup.Parse("**жирный 😀** хвост")
	out := components.RenderEntities(text, ents)
	assert.Contains(t, out, "жирный 😀")
	assert.True(t, strings.Contains(out, "хвост"))
}

func TestSpoilerMasksAndReveals(t *testing.T) {
	text, ents := markup.Parse("hey ||secret|| end")
	masked := components.RenderEntitiesWithOptions(text, ents, false)
	assert.NotContains(t, masked, "secret")
	assert.Contains(t, masked, "░░░░░░")

	revealed := components.RenderEntitiesWithOptions(text, ents, true)
	assert.Contains(t, revealed, "secret")
	assert.NotContains(t, revealed, "░░░░░░")
}

func TestBlockquoteRendersStyled(t *testing.T) {
	text, ents := markup.Parse("> wise words")
	out := components.RenderEntities(text, ents)
	assert.Contains(t, out, "wise words")
	assert.True(t, strings.Contains(out, "\x1b[3m") || strings.Contains(out, "\x1b[3;"), "expected SGR 3 (italic), got %q", out)
}

func TestContextMenu_SpoilerToggle(t *testing.T) {
	cm := components.NewContextMenu(42, false, 0, 0, 0, false, true, nil, defaultKM())
	cm.SetSpoiler(true, false)
	assert.Contains(t, strip(cm.View()), "Reveal Spoiler")
	_, cmd := cm.Update(keyMsg('S'))
	require.NotNil(t, cmd)
	req, ok := cmd().(components.ToggleSpoilerRequest)
	require.True(t, ok)
	assert.Equal(t, 42, req.MsgID)

	cm2 := components.NewContextMenu(42, false, 0, 0, 0, false, true, nil, defaultKM())
	cm2.SetSpoiler(true, true)
	assert.Contains(t, strip(cm2.View()), "Hide Spoiler")
}
