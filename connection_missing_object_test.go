package playwright

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
)

func dispatchCreate(conn *connection, parentGUID, objectType, guid string, initializer map[string]any) {
	conn.Dispatch(&message{
		GUID:   parentGUID,
		Method: "__create__",
		Params: map[string]any{"type": objectType, "guid": guid, "initializer": initializer},
	})
}

// createContextAndFrame builds, through __create__ messages as the driver sends
// them, the objects a Page initializer refers to: a BrowserContext (with the
// Tracing and APIRequestContext it needs) and a Frame.
func createContextAndFrame(conn *connection) {
	newBoundOwner(conn, "root-parent@1", "Playwright")
	dispatchCreate(conn, "root-parent@1", "Tracing", "tracing@1", map[string]any{})
	dispatchCreate(conn, "root-parent@1", "APIRequestContext", "request-context@1", map[string]any{})
	dispatchCreate(conn, "root-parent@1", "BrowserContext", "browser-context@1", map[string]any{
		"tracing":        map[string]any{"guid": "tracing@1"},
		"requestContext": map[string]any{"guid": "request-context@1"},
	})
	dispatchCreate(conn, "browser-context@1", "Frame", "frame@1", map[string]any{
		"name": "",
		"url":  "about:blank",
	})
}

// A __create__ whose parent guid names no bound object is corrupted protocol
// state: the connection must close with a clear error instead of building the
// child against a nil parent.
func TestDispatchCreateWithUnknownParentClosesConnection(t *testing.T) {
	conn := newConnection(inertTransport{})
	createContextAndFrame(conn)
	require.NoError(t, conn.closedError.Get())

	dispatchCreate(conn, "browser-context@missing", "Page", "page@1", map[string]any{
		"mainFrame": map[string]any{"guid": "frame@1"},
	})

	err := conn.closedError.Get()
	require.Error(t, err)
	require.True(t, errors.Is(err, ErrTargetClosed))
	require.Contains(t, err.Error(), "cannot find parent object browser-context@missing to create page@1")
	_, found := conn.objects.Load("page@1")
	require.False(t, found, "no page may be registered under a missing parent")
	select {
	case <-conn.abort:
	default:
		t.Fatal("connection abort channel must be closed")
	}

	// Another connection is independent and keeps working.
	other := newConnection(inertTransport{})
	createContextAndFrame(other)
	dispatchCreate(other, "browser-context@1", "Page", "page@1", map[string]any{
		"mainFrame": map[string]any{"guid": "frame@1"},
	})
	require.NoError(t, other.closedError.Get())
	owner, found := other.objects.Load("page@1")
	require.True(t, found)
	page, ok := owner.channel.object.(*pageImpl)
	require.True(t, ok)
	context, found := other.objects.Load("browser-context@1")
	require.True(t, found)
	require.Same(t, context.channel.object, page.browserContext)
}

// An opener guid that names no bound object stays a raw map in the initializer.
// Opener() must report "no opener" rather than panic on the unresolved value.
func TestPageOpenerNotBoundReturnsNil(t *testing.T) {
	conn := newConnection(inertTransport{})
	createContextAndFrame(conn)
	dispatchCreate(conn, "browser-context@1", "Page", "page@1", map[string]any{
		"mainFrame": map[string]any{"guid": "frame@1"},
		"opener":    map[string]any{"guid": "page@2"},
	})
	require.NoError(t, conn.closedError.Get())
	owner, found := conn.objects.Load("page@1")
	require.True(t, found)
	page := owner.channel.object.(*pageImpl)

	opener, err := page.Opener()
	require.NoError(t, err)
	require.Nil(t, opener)
}
