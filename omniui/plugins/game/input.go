package game

// ActionState describes a digital action since the last EndStep. A quick tap
// between simulation steps sets both edge flags while Down is false.
type ActionState struct {
	Down, JustPressed, JustReleased bool
}

type binding struct {
	action string
	down   bool
}

type digitalAction struct {
	ActionState
	held int
}

// InputMap maps host-specific digital sources to gameplay action names.
// Its zero value is ready to use. Access it on the game's owning goroutine.
type InputMap struct {
	sources map[string]binding
	actions map[string]*digitalAction
}

// Bind maps one source to one action. An empty action removes the binding.
// Rebinding a held source releases its old action and waits for fresh input.
func (m *InputMap) Bind(source, action string) {
	if source == "" || m.sources[source].action == action {
		return
	}
	m.Set(source, false)
	if action == "" {
		delete(m.sources, source)
		return
	}
	if m.sources == nil {
		m.sources = make(map[string]binding)
		m.actions = make(map[string]*digitalAction)
	}
	if m.actions[action] == nil {
		m.actions[action] = new(digitalAction)
	}
	m.sources[source] = binding{action: action}
}

// Set returns whether the source has a binding. Repeated down events have no
// effect. An action stays held until its last held source is released.
func (m *InputMap) Set(source string, down bool) bool {
	b, ok := m.sources[source]
	if !ok || b.down == down {
		return ok
	}
	b.down = down
	m.sources[source] = b
	a := m.actions[b.action]
	if down {
		a.held++
		if a.held == 1 {
			a.JustPressed = true
		}
	} else {
		a.held--
		if a.held == 0 {
			a.JustReleased = true
		}
	}
	a.Down = a.held != 0
	return true
}

func (m *InputMap) State(action string) ActionState {
	if a := m.actions[action]; a != nil {
		return a.ActionState
	}
	return ActionState{}
}

// EndStep clears edges after consumers have sampled one simulation step.
func (m *InputMap) EndStep() {
	for _, a := range m.actions {
		a.JustPressed = false
		a.JustReleased = false
	}
}

// Reset discards pending and held input while keeping configured bindings.
func (m *InputMap) Reset() {
	for k, b := range m.sources {
		b.down = false
		m.sources[k] = b
	}
	for _, a := range m.actions {
		*a = digitalAction{}
	}
}
