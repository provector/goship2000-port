package controllers

// Keep ownership until the action button releases, even when its modifier
// releases first. A re-pressed modifier cannot resurrect a finished chord.
type chordClaim struct {
	owner            string
	action, modifier Control
	ended            bool
}

func (l *Live) digitalBindings(p Profile, state State, reset bool, eligible func(string) bool) func(string, *Control) bool {
	previous := l.pressed
	current := make(map[Control]bool)
	sample := func(c Control) {
		down := c.Active(state, l.Config.ButtonThreshold(), previous[c])
		if down {
			current[c] = true
			if reset {
				l.blocked[c] = true
			}
		} else {
			delete(l.blocked, c)
		}
	}
	visit := func(b Binding) {
		for _, c := range b.Uses() {
			sample(c.action())
			if c.Modifier != nil {
				sample(*c.Modifier)
			}
		}
	}
	for _, b := range p.Bindings {
		visit(b)
	}
	for _, b := range p.AxisButtons {
		visit(b)
	}
	if reset {
		clear(l.claims)
	}
	for key, claim := range l.claims {
		if !signalDown(current, claim.action) {
			delete(l.claims, key)
		} else if !current[claim.modifier] || !current[claim.action] {
			claim.ended = true
			l.claims[key] = claim
		}
	}
	// Snapshots supply no press order within one poll. Require an earlier
	// modifier observation. Among eligible held modifiers the lowest action ID wins.
	consider := func(id string, c *Control) {
		if c == nil || c.Modifier == nil {
			return
		}
		a, m := c.action(), *c.Modifier
		if !current[a] || signalDown(previous, a) || !current[m] || !previous[m] || l.blocked[a] || l.blocked[m] {
			return
		}
		id = LogicalID(id)
		if eligible != nil && !eligible(id) {
			return
		}
		key := a.signal()
		if old, ok := l.claims[key]; ok && (previous[old.action] || old.owner <= id) {
			return
		}
		if l.claims == nil {
			l.claims = make(map[Control]chordClaim)
		}
		l.claims[key] = chordClaim{owner: id, action: a, modifier: m}
	}
	for id, b := range p.Bindings {
		consider(id, b.Control)
	}
	for _, d := range AxisDirections {
		b, _ := EffectiveBinding(p, d.ID)
		consider(d.ID, b.Control)
	}
	l.pressed = current
	return func(id string, c *Control) bool {
		if c == nil || !current[c.action()] || l.blocked[c.action()] {
			return false
		}
		claim, owned := l.claims[c.signal()]
		if c.Modifier == nil {
			return !owned
		}
		return owned && claim.owner == id && !claim.ended && claim.action == c.action() && claim.modifier == *c.Modifier
	}
}

// A legacy endpoint and a calibrated trigger can release at different levels.
// Keep the action stroke claimed until all readings of that direction release.
func signalDown(sample map[Control]bool, c Control) bool {
	if sample[c] {
		return true
	}
	if c.Sign != 0 {
		for active := range sample {
			if active.signal() == c.signal() {
				return true
			}
		}
	}
	return false
}
