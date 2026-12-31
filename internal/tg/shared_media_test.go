package tg

import (
	"testing"

	"github.com/gotd/td/tg"
	"github.com/stretchr/testify/assert"

	"github.com/sorokin-vladimir/tele/internal/domain"
)

func TestMediaFilterToTG(t *testing.T) {
	assert.IsType(t, &tg.InputMessagesFilterPhotos{}, mediaFilterToTG(domain.MediaFilterPhotos))
	assert.IsType(t, &tg.InputMessagesFilterVideo{}, mediaFilterToTG(domain.MediaFilterVideos))
	assert.IsType(t, &tg.InputMessagesFilterDocument{}, mediaFilterToTG(domain.MediaFilterFiles))
	assert.IsType(t, &tg.InputMessagesFilterURL{}, mediaFilterToTG(domain.MediaFilterLinks))
	assert.IsType(t, &tg.InputMessagesFilterVoice{}, mediaFilterToTG(domain.MediaFilterVoice))
}
