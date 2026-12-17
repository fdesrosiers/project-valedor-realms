package world

// Parties: small groups of players who share XP.
//
//	p1 invites p2 --> pending invite (expires after InviteTTL)
//	p2 accepts -----> p1's party (created on the spot if p1 had none) gains p2
//	p2 declines ----> invite dropped, p1 is told
//	anyone leaves --> removed; a party of 1 disbands; a leaving leader hands
//	                  leadership to the next member
//
// Every membership change emits one PartyUpdate PER AFFECTED PLAYER, holding
// that player's view of their party (empty when they have none). The game
// loop sends each update only to its player. That is simpler and more robust
// for the client than "diff" events like "p3 left": the client just replaces
// what it shows.

import (
	"errors"
	"slices"
)

const (
	MaxPartySize = 5
	InviteTTL    = 60.0 // seconds before an unanswered invite expires
	PartyXPRange = 30.0 // tiles: party members this close to a kill share its XP
)

var (
	ErrAlreadyInParty = errors.New("world: already in a party")
	ErrPartyFull      = errors.New("world: party is full")
	ErrNoInvite       = errors.New("world: no pending invite")
	ErrNotInParty     = errors.New("world: not in a party")
)

// Party is a group of players. Members[0] is not special; Leader is.
type Party struct {
	Leader  EntityID
	Members []EntityID // in join order
}

type invite struct {
	from      EntityID
	expiresAt float64
}

// PartyInvited is recorded when a player receives an invite.
type PartyInvited struct {
	From     EntityID
	FromName string
	To       EntityID
}

// PartyDeclined is recorded when an invite is refused, to tell the inviter.
type PartyDeclined struct {
	From   EntityID // who sent the invite
	By     EntityID
	ByName string
}

// PartyUpdate tells one player what their party now looks like.
// Members is empty when the player is not in a party.
type PartyUpdate struct {
	Player  EntityID
	Leader  EntityID
	Members []EntityID
}

// Invite sends a party invite from one player to another.
func (w *World) Invite(fromID, toID EntityID) error {
	from, ok := w.players[fromID]
	if !ok {
		return ErrAttackerNotFound
	}
	to, ok := w.players[toID]
	if !ok || toID == fromID {
		return ErrTargetNotFound
	}
	if to.party != nil {
		return ErrAlreadyInParty
	}
	if from.party != nil && len(from.party.Members) >= MaxPartySize {
		return ErrPartyFull
	}
	w.invites[toID] = invite{from: fromID, expiresAt: w.now + InviteTTL} // a newer invite replaces an older one
	w.events = append(w.events, PartyInvited{From: fromID, FromName: from.Name, To: toID})
	return nil
}

// AcceptInvite makes a player join the party of whoever invited them.
func (w *World) AcceptInvite(id EntityID) error {
	p, ok := w.players[id]
	if !ok {
		return ErrAttackerNotFound
	}
	inv, ok := w.invites[id]
	delete(w.invites, id) // used or invalid: either way it is gone
	if !ok || w.now >= inv.expiresAt {
		return ErrNoInvite
	}
	inviter, ok := w.players[inv.from]
	if !ok {
		return ErrNoInvite
	}
	if p.party != nil {
		return ErrAlreadyInParty
	}
	if inviter.party == nil {
		inviter.party = &Party{Leader: inviter.ID, Members: []EntityID{inviter.ID}}
	}
	party := inviter.party
	if len(party.Members) >= MaxPartySize {
		return ErrPartyFull
	}
	party.Members = append(party.Members, id)
	p.party = party
	w.announceParty(party, party.Members...)
	return nil
}

// DeclineInvite refuses a pending invite.
func (w *World) DeclineInvite(id EntityID) error {
	p, ok := w.players[id]
	if !ok {
		return ErrAttackerNotFound
	}
	inv, ok := w.invites[id]
	if !ok {
		return ErrNoInvite
	}
	delete(w.invites, id)
	w.events = append(w.events, PartyDeclined{From: inv.from, By: id, ByName: p.Name})
	return nil
}

// LeaveParty removes a player from their party.
func (w *World) LeaveParty(id EntityID) error {
	p, ok := w.players[id]
	if !ok {
		return ErrAttackerNotFound
	}
	if p.party == nil {
		return ErrNotInParty
	}
	w.leaveParty(id)
	return nil
}

// leaveParty does the work of LeaveParty; it is a no-op without a party, so
// Leave (disconnect) can call it blindly.
func (w *World) leaveParty(id EntityID) {
	p, ok := w.players[id]
	if !ok || p.party == nil {
		return
	}
	party := p.party
	p.party = nil
	party.Members = slices.DeleteFunc(party.Members, func(m EntityID) bool { return m == id })
	w.events = append(w.events, PartyUpdate{Player: id}) // "you have no party"

	if len(party.Members) == 1 {
		// A party of one is no party: disband.
		last := w.players[party.Members[0]]
		last.party = nil
		w.events = append(w.events, PartyUpdate{Player: last.ID})
		return
	}
	if party.Leader == id {
		party.Leader = party.Members[0] // longest-standing member takes over
	}
	w.announceParty(party, party.Members...)
}

// announceParty records one PartyUpdate for each listed player.
func (w *World) announceParty(party *Party, to ...EntityID) {
	for _, id := range to {
		w.events = append(w.events, PartyUpdate{
			Player:  id,
			Leader:  party.Leader,
			Members: slices.Clone(party.Members), // a copy: events must not change later
		})
	}
}

// dropInvites forgets invites to or from a player who leaves the game.
func (w *World) dropInvites(id EntityID) {
	for to, inv := range w.invites {
		if to == id || inv.from == id {
			delete(w.invites, to)
		}
	}
}

func (w *World) expireInvites() {
	for to, inv := range w.invites {
		if w.now >= inv.expiresAt {
			delete(w.invites, to)
		}
	}
}

// PartyOf returns the members of a player's party (nil if none).
func (w *World) PartyOf(id EntityID) (leader EntityID, members []EntityID) {
	p, ok := w.players[id]
	if !ok || p.party == nil {
		return "", nil
	}
	return p.party.Leader, slices.Clone(p.party.Members)
}
