package plugin

import (
	"context"
	"errors"
	"fmt"
	"sync"
)

var (
	// ErrPluginNotFound indicates no plugin with the requested ID is registered.
	ErrPluginNotFound = errors.New("plugin not found")
	// ErrPluginExists indicates a plugin with the same ID is already registered.
	ErrPluginExists = errors.New("plugin already registered")
	// ErrInvalidPlugin indicates a nil plugin or empty plugin ID.
	ErrInvalidPlugin = errors.New("invalid plugin")
)

const kvEnabledKey = "enabled"

// Entry summarizes a registered plugin's metadata, enabled flag, status, config, and tools.
type Entry struct {
	Meta    Meta           `json:"meta"`
	Enabled bool           `json:"enabled"`
	Status  Status         `json:"status"`
	Schema  []Field        `json:"schema,omitempty"`
	Config  map[string]any `json:"config,omitempty"`
	Tools   []Tool         `json:"tools,omitempty"`
}

type regItem struct {
	plugin Plugin
	cancel func()
}

// Registry manages plugin registration, lifecycle, persisted enable flags, and status forwarding.
type Registry struct {
	mu      sync.RWMutex
	host    Host
	order   []string
	items   map[string]*regItem
	subSeq  int
	subs    map[int]func(pluginID string, st Status)
	stopped bool
}

// NewRegistry creates a plugin registry bound to the given host (which may be nil initially).
func NewRegistry(host Host) *Registry {
	return &Registry{
		host:  host,
		items: make(map[string]*regItem),
		subs:  make(map[int]func(pluginID string, st Status)),
	}
}

// SetHost updates the host used for starting plugins and emitting events.
func (r *Registry) SetHost(host Host) {
	r.mu.Lock()
	r.host = host
	r.mu.Unlock()
}

// Host returns the currently bound host.
func (r *Registry) Host() Host {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.host
}

// Register adds a plugin to the registry and subscribes to its status updates.
func (r *Registry) Register(p Plugin) error {
	if p == nil {
		return ErrInvalidPlugin
	}
	meta := p.Meta()
	if meta.ID == "" {
		return fmt.Errorf("%w: empty plugin id", ErrInvalidPlugin)
	}

	r.mu.Lock()
	if _, exists := r.items[meta.ID]; exists {
		r.mu.Unlock()
		return fmt.Errorf("%w: %s", ErrPluginExists, meta.ID)
	}
	cancel := p.Subscribe(func(st Status) {
		r.forwardStatus(meta.ID, st)
	})
	r.items[meta.ID] = &regItem{
		plugin: p,
		cancel: cancel,
	}
	r.order = append(r.order, meta.ID)
	r.stopped = false
	r.mu.Unlock()
	return nil
}

// Get returns the plugin registered under id.
func (r *Registry) Get(id string) (Plugin, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	item, ok := r.items[id]
	if !ok {
		return nil, false
	}
	return item.plugin, true
}

// List returns all registered plugins in registration order.
func (r *Registry) List() []Plugin {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]Plugin, 0, len(r.order))
	for _, id := range r.order {
		if item, ok := r.items[id]; ok {
			out = append(out, item.plugin)
		}
	}
	return out
}

// Metas returns metadata for all registered plugins in registration order.
func (r *Registry) Metas() []Meta {
	plugins := r.List()
	out := make([]Meta, 0, len(plugins))
	for _, p := range plugins {
		out = append(out, p.Meta())
	}
	return out
}

// AllTools returns tools exposed by all registered plugins in registration order.
func (r *Registry) AllTools() []Tool {
	plugins := r.List()
	var out []Tool
	for _, p := range plugins {
		out = append(out, p.Tools()...)
	}
	return out
}

// Snapshot returns UI-ready summaries of all registered plugins.
func (r *Registry) Snapshot(ctx context.Context) []Entry {
	plugins := r.List()
	out := make([]Entry, 0, len(plugins))
	for _, p := range plugins {
		meta := p.Meta()
		out = append(out, Entry{
			Meta:    meta,
			Enabled: r.IsEnabled(ctx, meta.ID),
			Status:  p.Status(),
			Schema:  p.Schema(),
			Config:  p.Config(),
			Tools:   p.Tools(),
		})
	}
	return out
}

// IsEnabled checks the persisted enable flag for id in Host.KV().
// If unset or KV is unavailable, builtin plugins default to enabled.
func (r *Registry) IsEnabled(ctx context.Context, id string) bool {
	r.mu.RLock()
	host := r.host
	item, ok := r.items[id]
	r.mu.RUnlock()
	if !ok {
		return false
	}
	defaultEnabled := item.plugin.Meta().Builtin
	if host == nil || host.KV() == nil {
		return defaultEnabled
	}
	val, found, err := host.KV().GetPluginKV(ctx, id, kvEnabledKey)
	if err != nil || !found {
		return defaultEnabled
	}
	switch val {
	case "true", "1", "yes", "on":
		return true
	case "false", "0", "no", "off":
		return false
	default:
		return defaultEnabled
	}
}

// SetEnabled persists the enabled state for id and immediately starts or stops the plugin.
func (r *Registry) SetEnabled(ctx context.Context, id string, enabled bool) error {
	r.mu.RLock()
	host := r.host
	_, ok := r.items[id]
	r.mu.RUnlock()
	if !ok {
		return fmt.Errorf("%w: %s", ErrPluginNotFound, id)
	}
	if host != nil && host.KV() != nil {
		val := "false"
		if enabled {
			val = "true"
		}
		if err := host.KV().SetPluginKV(ctx, id, kvEnabledKey, val); err != nil {
			return fmt.Errorf("persist enabled state for %s: %w", id, err)
		}
	}
	if enabled {
		return r.Start(ctx, id)
	}
	return r.Stop(ctx, id)
}

// Start starts a single registered plugin using the registry's bound host.
func (r *Registry) Start(ctx context.Context, id string) error {
	r.mu.RLock()
	host := r.host
	item, ok := r.items[id]
	r.mu.RUnlock()
	if !ok {
		return fmt.Errorf("%w: %s", ErrPluginNotFound, id)
	}
	return item.plugin.Start(ctx, host)
}

// Stop stops a single registered plugin.
func (r *Registry) Stop(ctx context.Context, id string) error {
	r.mu.RLock()
	item, ok := r.items[id]
	r.mu.RUnlock()
	if !ok {
		return fmt.Errorf("%w: %s", ErrPluginNotFound, id)
	}
	return item.plugin.Stop(ctx)
}

// StartEnabled starts every registered plugin whose persisted enabled flag is true.
func (r *Registry) StartEnabled(ctx context.Context) map[string]error {
	plugins := r.List()
	errs := make(map[string]error)
	for _, p := range plugins {
		id := p.Meta().ID
		if !r.IsEnabled(ctx, id) {
			continue
		}
		if err := r.Start(ctx, id); err != nil {
			errs[id] = err
		}
	}
	return errs
}

// StopAll stops every registered plugin. Subscriptions remain active until Close is called.
func (r *Registry) StopAll(ctx context.Context) map[string]error {
	plugins := r.List()
	errs := make(map[string]error)
	for _, p := range plugins {
		id := p.Meta().ID
		if err := p.Stop(ctx); err != nil {
			errs[id] = err
		}
	}
	return errs
}

// Close stops all plugins and cancels all plugin subscriptions.
func (r *Registry) Close(ctx context.Context) map[string]error {
	errs := r.StopAll(ctx)
	r.mu.Lock()
	for _, item := range r.items {
		if item.cancel != nil {
			item.cancel()
			item.cancel = nil
		}
	}
	r.stopped = true
	r.mu.Unlock()
	return errs
}

// SubscribeStatus registers a callback receiving status updates from all registered plugins.
func (r *Registry) SubscribeStatus(fn func(pluginID string, st Status)) (cancel func()) {
	if fn == nil {
		return func() {}
	}
	r.mu.Lock()
	r.subSeq++
	id := r.subSeq
	r.subs[id] = fn
	r.mu.Unlock()
	return func() {
		r.mu.Lock()
		delete(r.subs, id)
		r.mu.Unlock()
	}
}

func (r *Registry) forwardStatus(pluginID string, st Status) {
	r.mu.RLock()
	host := r.host
	subs := make([]func(string, Status), 0, len(r.subs))
	for _, fn := range r.subs {
		subs = append(subs, fn)
	}
	r.mu.RUnlock()

	if host != nil {
		host.Emit(Event{
			PluginID: pluginID,
			Kind:     "status",
			Payload:  st,
		})
	}
	for _, fn := range subs {
		fn(pluginID, st)
	}
}
