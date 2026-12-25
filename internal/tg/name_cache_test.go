package tg

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestNameCache_BoundedLRU(t *testing.T) {
	c := newNameCache()
	for i := 1; i <= nameCacheCap+50; i++ {
		c.put(int64(i), fmt.Sprintf("user-%d", i))
	}
	assert.LessOrEqual(t, c.names.Len(), nameCacheCap)
	assert.Equal(t, "", c.get(1), "oldest entry should be evicted")
	assert.Equal(t, fmt.Sprintf("user-%d", nameCacheCap+50), c.get(int64(nameCacheCap+50)))
}
