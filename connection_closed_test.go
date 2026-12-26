package playwright

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// A browser reached through the local driver, as ConnectOverCDP's is, must stop
// reporting itself connected when the driver's transport closes.
func TestClosedConnectionIsNotConnected(t *testing.T) {
	tr := &feedTransport{
		initializing: make(chan struct{}),
		feed:         make(chan *message),
		closed:       make(chan struct{}),
	}
	conn := newConnection(tr)
	dispatchCreate(conn, "", "BrowserType", "browser-type@1", map[string]any{"name": "chromium"})
	dispatchCreate(conn, "browser-type@1", "Browser", "browser@1", map[string]any{"name": "chromium", "version": "1"})
	browserType := map[string]any{"guid": "browser-type@1"}
	dispatchCreate(conn, "", "Playwright", "playwright@1", map[string]any{
		"chromium": browserType, "firefox": browserType, "webkit": browserType,
	})
	require.NoError(t, conn.closedError.Get())
	owner, found := conn.objects.Load("browser@1")
	require.True(t, found)
	browser := owner.channel.object.(Browser)

	pending := make(chan error, 1)
	go func() {
		_, err := conn.Start()
		pending <- err
	}()
	<-tr.initializing
	require.True(t, browser.IsConnected())

	require.NoError(t, tr.Close())
	select {
	case err := <-pending:
		require.Error(t, err)
	case <-time.After(5 * time.Second):
		t.Fatal("the pending call did not return")
	}
	require.False(t, browser.IsConnected(), "browser still connected on a closed connection")
}
