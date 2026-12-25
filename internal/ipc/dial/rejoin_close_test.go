package dial

import (
	"context"
	"encoding/json"
	"net"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sorokin-vladimir/tele/internal/core/project"
	"github.com/sorokin-vladimir/tele/internal/ipc/wire"
)

func TestAttachment_ClosePreventsRejoinInstallingLink(t *testing.T) {
	c1, s1 := net.Pipe()
	c2, s2 := net.Pipe()
	defer func() { _ = s1.Close(); _ = s2.Close() }()

	a := &Attachment{
		hello:   wire.Hello{Binary: "test"},
		stream:  make(chan any, 8),
		closed:  make(chan struct{}),
		link:    newLink(c1),
		waiting: make(map[uint64]chan wire.Frame),
		subs:    make(map[project.SubID]project.Window),
	}
	require.NoError(t, a.Close())

	done := make(chan struct{})
	go func() {
		defer close(done)
		dec := wire.NewDecoder(s2)
		f, err := dec.Decode()
		if err != nil {
			return
		}
		raw, _ := json.Marshal(wire.Hello{Binary: "test"})
		_ = wire.NewEncoder(s2).Encode(wire.Reply(f.ID, raw))
	}()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	l, _, err := a.rejoin(ctx, c2)
	assert.Error(t, err)
	assert.Nil(t, l)
	<-done
	assert.Equal(t, c1, a.current().conn, "Close must prevent rejoin from replacing a.link")
	_, werr := c2.Write([]byte("x"))
	assert.Error(t, werr)
}
