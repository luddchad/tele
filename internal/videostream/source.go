// Package videostream provides private, short-lived video byte streams.
package videostream

import (
	"context"
	"errors"
	"io"
	"sync"

	"github.com/hashicorp/golang-lru/v2"
)

// ChunkSize respects upload.getFile's precise alignment: a multiple of 4 KiB
// dividing 1 MiB, with no request crossing a 1 MiB boundary.
const ChunkSize = 512 << 10

const cacheChunks = 16

const prefetchAhead = 2

// ChunkFunc reads one aligned chunk. Only the final chunk may be short.
type ChunkFunc func(context.Context, int64, []byte) (int, error)

type chunkCall struct {
	done chan struct{}
	data []byte
	err  error
}

// source deduplicates concurrent cache misses per offset and performs bounded
// read-ahead on sequential playback. The cache is scoped to one immutable
// document, so offset uniquely names data.
type source struct {
	size  int64
	chunk ChunkFunc
	cache *lru.Cache[int64, []byte]

	mu          sync.Mutex
	inflight    map[int64]*chunkCall
	lastOff     int64
	prefetchCtx context.Context
	prefetchSem chan struct{}
	prefetchWG  sync.WaitGroup
}

func newSource(size int64, chunk ChunkFunc) *source {
	return newSourceWithPrefetch(nil, size, chunk)
}

func newSourceWithPrefetch(prefetchCtx context.Context, size int64, chunk ChunkFunc) *source {
	cache, _ := lru.New[int64, []byte](cacheChunks)
	return &source{
		size:        size,
		chunk:       chunk,
		cache:       cache,
		inflight:    make(map[int64]*chunkCall),
		lastOff:     -1,
		prefetchCtx: prefetchCtx,
		prefetchSem: make(chan struct{}, prefetchAhead),
	}
}

func (s *source) waitPrefetch() {
	s.prefetchWG.Wait()
}

func (s *source) readAt(ctx context.Context, p []byte, off int64) (int, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	if off < 0 {
		return 0, errors.New("negative video offset")
	}
	if len(p) == 0 {
		return 0, nil
	}
	if off >= s.size {
		return 0, io.EOF
	}
	n := 0
	for len(p) > 0 && off < s.size {
		start := off / ChunkSize * ChunkSize
		b, err := s.load(ctx, start)
		if err != nil {
			return n, err
		}
		copied := copy(p, b[off-start:])
		n += copied
		off += int64(copied)
		p = p[copied:]
	}
	if len(p) > 0 {
		return n, io.EOF
	}
	return n, nil
}

func (s *source) load(ctx context.Context, off int64) ([]byte, error) {
	retried := false
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		s.mu.Lock()
		sequential := off > 0 && s.lastOff >= 0 && off == s.lastOff+ChunkSize
		s.lastOff = off
		if b, ok := s.cache.Get(off); ok {
			s.mu.Unlock()
			if sequential {
				s.maybePrefetch(off)
			}
			return b, nil
		}
		if call, ok := s.inflight[off]; ok {
			s.mu.Unlock()
			select {
			case <-call.done:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
			if call.err != nil {
				// Another caller's cancelled context must not fail this live waiter.
				if !retried && ctx.Err() == nil && errors.Is(call.err, context.Canceled) {
					retried = true
					continue
				}
				return nil, call.err
			}
			if sequential {
				s.maybePrefetch(off)
			}
			return call.data, nil
		}
		call := &chunkCall{done: make(chan struct{})}
		s.inflight[off] = call
		s.mu.Unlock()

		if sequential {
			s.maybePrefetch(off)
		}

		b, err := s.fetchChunk(ctx, off)
		s.mu.Lock()
		delete(s.inflight, off)
		if err == nil {
			s.cache.Add(off, b)
		}
		call.data, call.err = b, err
		close(call.done)
		s.mu.Unlock()
		return b, err
	}
}

func (s *source) fetchChunk(ctx context.Context, off int64) ([]byte, error) {
	b := make([]byte, ChunkSize)
	n, err := s.chunk(ctx, off, b)
	want := int(min(int64(ChunkSize), s.size-off))
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	if n != want {
		return nil, io.ErrUnexpectedEOF
	}
	return b[:n], nil
}

func (s *source) maybePrefetch(curOff int64) {
	if s.prefetchCtx == nil || s.prefetchCtx.Err() != nil {
		return
	}
	for step := int64(1); step <= prefetchAhead; step++ {
		next := curOff + step*ChunkSize
		if next >= s.size {
			break
		}
		s.mu.Lock()
		skip := s.cache.Contains(next) || s.inflight[next] != nil
		s.mu.Unlock()
		if skip {
			continue
		}
		select {
		case s.prefetchSem <- struct{}{}:
		default:
			return
		}
		s.mu.Lock()
		if s.prefetchCtx.Err() != nil || s.cache.Contains(next) || s.inflight[next] != nil {
			s.mu.Unlock()
			<-s.prefetchSem
			continue
		}
		call := &chunkCall{done: make(chan struct{})}
		s.inflight[next] = call
		s.prefetchWG.Add(1)
		s.mu.Unlock()

		go func(off int64, c *chunkCall) {
			defer s.prefetchWG.Done()
			defer func() { <-s.prefetchSem }()
			b, err := s.fetchChunk(s.prefetchCtx, off)
			s.mu.Lock()
			delete(s.inflight, off)
			if err == nil {
				s.cache.Add(off, b)
			}
			c.data, c.err = b, err
			close(c.done)
			s.mu.Unlock()
		}(next, call)
	}
}

type requestReader struct {
	ctx context.Context
	s   *source
}

func (r requestReader) ReadAt(p []byte, off int64) (int, error) {
	return r.s.readAt(r.ctx, p, off)
}
