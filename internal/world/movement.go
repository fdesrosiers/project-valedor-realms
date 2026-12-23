package world

// Player movement: numbered inputs.
//
// The client sends one input per simulation step while a key is held: "input
// 7: go right". The server applies them in order and reports the number of the
// last one it has dealt with (InputSeq in PlayerState). That number is what
// makes client-side prediction possible: the client knows which of its inputs
// are already included in the position it receives, and replays the others.
//
// For that to work, ONE input must always mean ONE step of the same length.
// So an input moves the player for exactly one tick, then it is used up. No
// input waiting means no movement: there is no "stop" message.
//
// How many inputs may a player use per tick? Two simple answers are wrong:
//   - "All that arrived": a cheater sends 100 per tick and runs 100x faster.
//   - "Exactly one": after a network hiccup, 4 inputs arrive together. At one
//     in, one out, those 4 wait in line forever: 200 ms of extra lag for good.
//
// So we use a TOKEN BUCKET. Each tick gives one move credit, each input costs
// one, and unused credits are kept, up to MaxInputBurst. After a hiccup the
// saved credits absorb the late inputs at once, but over time nobody averages
// more than one input per tick.

// MaxInputBurst is both the most credits a player can save and the most inputs
// that can wait. Having one limit for both means a full queue can always be
// emptied by a full bucket. At 20 ticks/s, 5 covers a hiccup of 250 ms.
const MaxInputBurst = 5

// moveInput is one step of movement the player asked for.
type moveInput struct {
	seq uint64
	dir Vec2 // length <= 1
}

// QueueInput records that a player wants to move one step in a direction. The
// client sends intent, never positions: the server decides where they end up.
//
// seq must grow with each input; an old or repeated number is ignored.
func (w *World) QueueInput(id EntityID, seq uint64, dir Vec2) bool {
	p, ok := w.players[id]
	if !ok {
		return false
	}
	if seq <= p.queuedSeq {
		return true
	}
	p.queuedSeq = seq
	if len(p.inputs) >= MaxInputBurst {
		// Too many waiting: drop the OLDEST, the player cares most about what
		// they press now. Its number is skipped, so once a later input is
		// processed the client knows this one will never move it.
		p.inputs = p.inputs[1:]
	}
	p.inputs = append(p.inputs, moveInput{seq: seq, dir: dir.ClampLen()})
	return true
}

// movePlayer applies the inputs a player can afford this tick.
func (w *World) movePlayer(p *Player, dt float64) {
	p.moveCredits = min(p.moveCredits+1, MaxInputBurst)

	factor := p.speedFactor() // slowed or stunned players move less
	n := min(p.moveCredits, len(p.inputs))
	for _, in := range p.inputs[:n] {
		// A stunned player's inputs are used up without moving. Keeping them
		// for later would make the character walk by itself after the stun.
		p.Pos = w.step(p.Pos, in.dir.Scale(w.speed*factor*dt))
		p.inputSeq = in.seq
	}
	p.inputs = p.inputs[n:]
	p.moveCredits -= n
}

// step moves a hitbox by delta. Each axis is resolved separately so players
// slide along walls. The client copies this rule to predict its own moves: X
// first, then Y. Change one, change both.
func (w *World) step(pos, delta Vec2) Vec2 {
	pos = w.moveX(pos, delta.X)
	return w.moveY(pos, delta.Y)
}
