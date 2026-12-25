package core

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestAttachment_DetachPreventsLateJoin(t *testing.T) {
	o := &Owner{
		clients: make(map[clientID]*seat),
		focus:   newFocusRegistry(),
	}
	a := NewAttachment()
	a.Detach()
	a.Join(o)

	o.clientsMu.Lock()
	defer o.clientsMu.Unlock()
	assert.Empty(t, o.clients, "detached attachment must not seat on a new owner")
	assert.Nil(t, a.seat)
}
