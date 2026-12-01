package world

type DamageDealt struct {
	Source EntityID
	Target EntityID
	Amount int
	Killed bool
}

func (w *World) DrainEvents() []any {
	events := w.events
	w.events = nil
	return events
}
