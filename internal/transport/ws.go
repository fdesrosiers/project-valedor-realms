// Package transport connects WebSocket clients to the game loop.
package transport

import (
	"context"
	"errors"
	"log"
	"net/http"
	"time"

	"realm/internal/game"
	"realm/internal/protocol"
	"realm/internal/world"

	"github.com/coder/websocket"
)

var (
	pingInterval = 10 * time.Second
	pingTimeout  = 5 * time.Second
)

// sendBuffer is how many outgoing messages a slow client can lag behind
// before new ones are dropped (at 20 ticks/s, 64 is ~3 seconds).
const sendBuffer = 64

type conn struct {
	out chan []byte
}

func (c *conn) Send(msg []byte) bool {
	select {
	case c.out <- msg:
		return true
	default:
		return false
	}
}

// Handler upgrades HTTP requests to WebSocket and runs one player session.
func Handler(g *game.Game) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{
			// Dev only: accept any Origin. Native Godot clients send none anyway;
			// restrict with OriginPatterns before exposing a web build.
			InsecureSkipVerify: true,
		})
		if err != nil {
			log.Printf("accept: %v", err)
			return
		}
		defer ws.CloseNow()

		ctx, cancel := context.WithCancel(r.Context())
		defer cancel()

		// The first message must be a join.
		_, raw, err := ws.Read(ctx)
		if err != nil {
			return
		}
		msg, err := protocol.DecodeClient(raw)
		join, ok := msg.(*protocol.Join)
		if err != nil || !ok {
			ws.Close(websocket.StatusPolicyViolation, "expected join")
			return
		}
		c := &conn{out: make(chan []byte, sendBuffer)}
		id, err := g.Join(join.Name, join.Class, c)
		if err != nil {
			log.Printf("join: %v", err)
			ws.Close(joinRefusal(err))
			return
		}
		defer g.Leave(id)

		go writeLoop(ctx, ws, c.out)

		for {
			_, raw, err := ws.Read(ctx)
			if err != nil {
				return // disconnected
			}
			msg, err := protocol.DecodeClient(raw)
			if err != nil {
				log.Printf("%s: %v", id, err)
				continue // a bad message is not a reason to kick the player
			}
			switch m := msg.(type) {
			case *protocol.Input:
				g.Input(id, m.Seq, m.DX, m.DY)
			case *protocol.Attack:
				g.Attack(id, world.EntityID(m.Target))
			case *protocol.Cast:
				g.Cast(id, m.Ability, world.EntityID(m.Target))
			case *protocol.PartyInvite:
				g.PartyInvite(id, world.EntityID(m.Target))
			case *protocol.PartyAccept:
				g.PartyAccept(id)
			case *protocol.PartyDecline:
				g.PartyDecline(id)
			case *protocol.PartyLeave:
				g.PartyLeave(id)
			case *protocol.Pickup:
				g.Pickup(id, world.EntityID(m.Loot))
			case *protocol.UseItem:
				g.UseItem(id, m.Index)
			case *protocol.Unequip:
				g.Unequip(id, m.Slot)
			case *protocol.QuestAccept:
				g.QuestAccept(id, m.Quest)
			case *protocol.QuestComplete:
				g.QuestComplete(id, m.Quest)
			case *protocol.QuestAbandon:
				g.QuestAbandon(id, m.Quest)
			default:
				log.Printf("%s: unexpected message %T", id, m)
			}
		}
	}
}

// joinRefusal picks the close code and reason telling the client why it could
// not join.
func joinRefusal(err error) (websocket.StatusCode, string) {
	switch {
	case errors.Is(err, world.ErrUnknownClass):
		return websocket.StatusPolicyViolation, protocol.JoinUnknownClass
	case errors.Is(err, game.ErrAlreadyOnline):
		return websocket.StatusPolicyViolation, protocol.JoinAlreadyOnline
	case errors.Is(err, game.ErrLoadFailed):
		return websocket.StatusInternalError, protocol.JoinLoadFailed
	default:
		return websocket.StatusTryAgainLater, protocol.JoinUnavailable
	}
}

func writeLoop(ctx context.Context, ws *websocket.Conn, out <-chan []byte) {
	ticker := time.NewTicker(pingInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case msg := <-out:
			if err := ws.Write(ctx, websocket.MessageText, msg); err != nil {
				ws.CloseNow() // unblocks the read loop, which then cleans up
				return
			}
		case <-ticker.C:
			pingCtx, cancel := context.WithTimeout(ctx, pingTimeout)
			err := ws.Ping(pingCtx)
			cancel()
			if err != nil {
				log.Printf("ping failed: %v", err)
				ws.CloseNow()
				return
			}
		}
	}
}
