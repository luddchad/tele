package core

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	internaltg "github.com/sorokin-vladimir/tele/internal/tg"
)

func TestInlineBotCache_SweepsExpiredAndCapsSize(t *testing.T) {
	c := newInlineBotCache()
	now := time.Now()
	c.put("old", internaltg.InlineBotInfo{Username: "old"}, now)
	// Advance past TTL: put must sweep "old".
	later := now.Add(inlineBotCacheTTL + time.Second)
	c.put("fresh", internaltg.InlineBotInfo{Username: "fresh"}, later)
	c.mu.Lock()
	_, hasOld := c.entries["old"]
	c.mu.Unlock()
	assert.False(t, hasOld)

	for i := 0; i < inlineBotCacheCap+50; i++ {
		c.put(fmt.Sprintf("bot%d", i), internaltg.InlineBotInfo{}, later)
	}
	c.mu.Lock()
	n := len(c.entries)
	c.mu.Unlock()
	assert.LessOrEqual(t, n, inlineBotCacheCap)
}
