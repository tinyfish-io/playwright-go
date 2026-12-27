package playwright

import (
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// feedTransport delivers only the messages the test feeds it, so a call stays
// pending until the connection closes.
type feedTransport struct {
	initializing chan struct{}
	feed         chan *message
	closed       chan struct{}
	closeOnce    sync.Once
}

func (t *feedTransport) Send(msg map[string]any) error {
	if msg["method"] == "initialize" {
		close(t.initializing)
	}
	return nil
}

func (t *feedTransport) Poll() (*message, error) {
	select {
	case msg := <-t.feed:
		return msg, nil
	case <-t.closed:
		return nil, ErrTargetClosed
	}
}

func (t *feedTransport) Close() error {
	t.closeOnce.Do(func() { close(t.closed) })
	return nil
}

// A message that makes dispatch panic (here a Page without its mainFrame) must
// close the connection and fail its pending calls, not end the process.
func TestDispatchPanicClosesConnection(t *testing.T) {
	tr := &feedTransport{
		initializing: make(chan struct{}),
		feed:         make(chan *message),
		closed:       make(chan struct{}),
	}
	conn := newConnection(tr)
	createContextAndFrame(conn)
	pending := make(chan error, 1)
	go func() {
		_, err := conn.Start()
		pending <- err
	}()
	<-tr.initializing

	tr.feed <- &message{
		GUID:   "browser-context@1",
		Method: "__create__",
		Params: map[string]any{"type": "Page", "guid": "page@1", "initializer": map[string]any{}},
	}

	select {
	case err := <-pending:
		require.Error(t, err)
	case <-time.After(5 * time.Second):
		t.Fatal("the pending call did not return")
	}
	require.ErrorIs(t, conn.closedError.Get(), ErrTargetClosed)
	require.ErrorContains(t, conn.closedError.Get(), "panic while dispatching a message: fromChannel")
	select {
	case <-tr.closed:
	case <-time.After(5 * time.Second):
		t.Fatal("the transport was left open")
	}
}
