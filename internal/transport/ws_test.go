package transport

import (
	"context"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"realm/internal/game"
	"realm/internal/protocol"
	"realm/internal/storage"
	"realm/internal/world"

	"github.com/coder/websocket"
)

// dialJoin opens a real WebSocket and sends a join, like the Godot client.
func dialJoin(t *testing.T, ctx context.Context, url, data string) *websocket.Conn {
	t.Helper()
	ws, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(url, "http"), nil)
	if err != nil {
		t.Fatal(err)
	}
	ws.SetReadLimit(1 << 20) // welcome carries the whole map
	t.Cleanup(func() { ws.CloseNow() })
	if err := ws.Write(ctx, websocket.MessageText, []byte(`{"type":"join","data":`+data+`}`)); err != nil {
		t.Fatal(err)
	}
	return ws
}

func TestJoin_Refused_ClosesWithReason(t *testing.T) {
	// Arrange: a full server with Papa already online
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	store, err := storage.NewFiles(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	g := game.New(world.New(world.DefaultZone(), world.DefaultSpawn), 20)
	g.UseStore(store)
	go g.Run(ctx)
	srv := httptest.NewServer(Handler(g))
	t.Cleanup(func() {
		cancel()
		srv.Close()
		<-g.Done()
	})
	first := dialJoin(t, ctx, srv.URL, `{"name":"Papa"}`)
	if _, _, err := first.Read(ctx); err != nil { // welcome: the join is done
		t.Fatal(err)
	}

	cases := map[string]string{
		`{"name":"papa"}`:                    protocol.JoinAlreadyOnline,
		`{"name":"Fiston","class":"wizard"}`: protocol.JoinUnknownClass,
		`{"class":"wizard"}`:                 protocol.JoinUnknownClass,
	}
	for data, want := range cases {
		t.Run(data, func(t *testing.T) {
			// Act
			_, _, err := dialJoin(t, ctx, srv.URL, data).Read(ctx)

			// Assert
			var closed websocket.CloseError
			if !errors.As(err, &closed) || closed.Reason != want {
				t.Errorf("err = %v, want close reason %q", err, want)
			}
		})
	}
}
