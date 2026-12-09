package omniweb

import (
	"encoding/json"
	"errors"
	"reflect"
	"sync"
)

// Events is a bounded, concurrent event broker. Register topics before exposing
// the HTTP endpoint. Payloads are serialized at publication, never retained by reference.
type Events struct {
	mu     sync.Mutex
	topics map[string]*eventTopic
	subs   map[*eventSubscription]bool
	closed bool
}
type eventTopic struct {
	permission string
	payload    reflect.Type
	listeners  map[*eventSubscription]bool
}

type eventSubscription struct {
	topics map[string]bool
	queue  chan eventFrame
	end    chan string
}
type eventFrame struct {
	Version int             `json:"v"`
	Kind    string          `json:"kind"`
	Topic   string          `json:"topic,omitempty"`
	Data    json.RawMessage `json:"data,omitempty"`
	Code    string          `json:"code,omitempty"`
}
type EventDelivery struct{ Delivered, Disconnected int }

func NewEvents() *Events {
	return &Events{topics: map[string]*eventTopic{}, subs: map[*eventSubscription]bool{}}
}
func (e *Events) Register(name, permission string) error {
	return e.register(name, permission, nil)
}

// RegisterEvent registers a named payload type and returns its typed publisher.
// Pass the broker to GenerateTypeScriptWithEvents to generate the SDK event map.
func RegisterEvent[T any](e *Events, name, permission string) (func(T) (EventDelivery, error), error) {
	if e == nil {
		return nil, ErrInvalidRequest
	}
	if err := e.register(name, permission, reflect.TypeFor[T]()); err != nil {
		return nil, err
	}
	return func(value T) (EventDelivery, error) { return e.Publish(name, value) }, nil
}

func (e *Events) register(name, permission string, payload reflect.Type) error {
	if !methodName.MatchString(name) {
		return ErrInvalidRequest
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed {
		return errors.New("omniweb: events closed")
	}
	if _, ok := e.topics[name]; ok {
		return errors.New("omniweb: duplicate event")
	}
	if e.topics == nil {
		e.topics = map[string]*eventTopic{}
	}
	e.topics[name] = &eventTopic{permission: permission, payload: payload}
	return nil
}
func (e *Events) Publish(name string, value any) (EventDelivery, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return EventDelivery{}, err
	}
	if len(raw) > 256<<10 {
		return EventDelivery{}, ErrTooLarge
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed {
		return EventDelivery{}, errors.New("omniweb: events closed")
	}
	topic, ok := e.topics[name]
	if !ok {
		return EventDelivery{}, ErrNotFound
	}
	if topic.payload != nil && !acceptsEvent(topic.payload, value) {
		return EventDelivery{}, ErrInvalidRequest
	}
	result := EventDelivery{}
	frame := eventFrame{Version: Version, Kind: "event", Topic: name, Data: raw}
	for sub := range topic.listeners {
		select {
		case sub.queue <- frame:
			result.Delivered++
		default:
			sub.end <- "overflow"
			e.remove(sub)
			result.Disconnected++
		}
	}
	return result, nil
}
func (e *Events) subscribe(names, grants []string) (*eventSubscription, func(), error) {
	if len(names) == 0 || len(names) > 32 {
		return nil, nil, ErrInvalidRequest
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed {
		return nil, nil, errors.New("omniweb: events closed")
	}
	if len(e.subs) >= 128 {
		return nil, nil, ErrBusy
	}
	allowed := map[string]bool{}
	for _, g := range grants {
		allowed[g] = true
	}
	topics := map[string]bool{}
	for _, name := range names {
		topic, exists := e.topics[name]
		if !exists {
			return nil, nil, ErrNotFound
		}
		if topic.permission != "" && !allowed[topic.permission] {
			return nil, nil, ErrForbidden
		}
		if topics[name] {
			return nil, nil, ErrInvalidRequest
		}
		topics[name] = true
	}
	sub := &eventSubscription{topics: topics, queue: make(chan eventFrame, 64), end: make(chan string, 1)}
	if e.subs == nil {
		e.subs = map[*eventSubscription]bool{}
	}
	e.subs[sub] = true
	for name := range topics {
		topic := e.topics[name]
		if topic.listeners == nil {
			topic.listeners = make(map[*eventSubscription]bool)
		}
		topic.listeners[sub] = true
	}
	return sub, func() { e.mu.Lock(); e.remove(sub); e.mu.Unlock() }, nil
}
func (e *Events) Close() {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed {
		return
	}
	e.closed = true
	for s := range e.subs {
		s.end <- "closed"
		e.remove(s)
	}
}

// remove runs under mu on unsubscribe, overflow, and close.
func (e *Events) remove(s *eventSubscription) {
	delete(e.subs, s)
	for name := range s.topics {
		delete(e.topics[name].listeners, s)
	}
}

func acceptsEvent(t reflect.Type, value any) bool {
	if value != nil {
		return reflect.TypeOf(value).AssignableTo(t)
	}
	switch t.Kind() {
	case reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		return true
	default:
		return false
	}
}
