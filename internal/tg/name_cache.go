package tg

import lru "github.com/hashicorp/golang-lru/v2"

const nameCacheCap = 20000

// nameCache is a thread-safe bounded LRU userID -> display name cache. It
// bridges a gap in live updates: a supergroup UpdateNewChannelMessage sometimes
// omits the sender's User entity, leaving SenderName empty so the renderer
// falls back to "?" until the chat is refreshed (#161). Names observed in any
// update or in a history fetch are remembered here, so a later update missing
// the sender's entity can still resolve the author.
type nameCache struct {
	names *lru.Cache[int64, string]
}

func newNameCache() *nameCache {
	c, err := lru.New[int64, string](nameCacheCap)
	if err != nil {
		panic(err)
	}
	return &nameCache{names: c}
}

// put records id -> name. Zero id or empty name are ignored so a miss never
// overwrites a good entry with a blank.
func (c *nameCache) put(id int64, name string) {
	if id == 0 || name == "" {
		return
	}
	c.names.Add(id, name)
}

// get returns the cached name for id, or "" when unknown.
func (c *nameCache) get(id int64) string {
	v, _ := c.names.Get(id)
	return v
}
