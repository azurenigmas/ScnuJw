package plugin

import (
	"context"
	"log/slog"
	"sync"
	"testing"
	"time"
)

type memVault struct {
	mu   sync.RWMutex
	data map[string][]byte
}

func newMemVault() *memVault { return &memVault{data: make(map[string][]byte)} }
func (v *memVault) Get(key string) ([]byte, error) {
	v.mu.RLock()
	defer v.mu.RUnlock()
	b, ok := v.data[key]
	if !ok {
		return nil, nil
	}
	return append([]byte(nil), b...), nil
}
func (v *memVault) Set(key string, value []byte) error {
	v.mu.Lock()
	v.data[key] = append([]byte(nil), value...)
	v.mu.Unlock()
	return nil
}
func (v *memVault) Delete(key string) error {
	v.mu.Lock()
	delete(v.data, key)
	v.mu.Unlock()
	return nil
}
func (v *memVault) Has(key string) bool {
	v.mu.RLock()
	defer v.mu.RUnlock()
	_, ok := v.data[key]
	return ok
}

type memKV struct {
	mu    sync.RWMutex
	kv    map[string]string
	audit []AuditEntry
}

func newMemKV() *memKV { return &memKV{kv: make(map[string]string)} }
func (m *memKV) GetPluginKV(_ context.Context, pluginID, key string) (string, bool, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	v, ok := m.kv[pluginID+":"+key]
	return v, ok, nil
}
func (m *memKV) SetPluginKV(_ context.Context, pluginID, key, value string) error {
	m.mu.Lock()
	m.kv[pluginID+":"+key] = value
	m.mu.Unlock()
	return nil
}
func (m *memKV) AppendAudit(_ context.Context, entry AuditEntry) error {
	m.mu.Lock()
	m.audit = append(m.audit, entry)
	m.mu.Unlock()
	return nil
}
func (m *memKV) ListAudit(_ context.Context, pluginID string, limit int) ([]AuditEntry, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var out []AuditEntry
	for _, e := range m.audit {
		if e.PluginID == pluginID {
			out = append(out, e)
		}
	}
	if limit > 0 && len(out) > limit {
		out = out[len(out)-limit:]
	}
	return out, nil
}
func (m *memKV) ClearAudit(_ context.Context, pluginID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	var kept []AuditEntry
	for _, e := range m.audit {
		if e.PluginID != pluginID {
			kept = append(kept, e)
		}
	}
	m.audit = kept
	return nil
}

type fakeHost struct {
	vault  *memVault
	kv     *memKV
	mu     sync.Mutex
	events []Event
}

func newFakeHost() *fakeHost {
	return &fakeHost{vault: newMemVault(), kv: newMemKV()}
}
func (h *fakeHost) Vault() Vault         { return h.vault }
func (h *fakeHost) KV() KVStore          { return h.kv }
func (h *fakeHost) Paths() Paths         { return Paths{} }
func (h *fakeHost) Notify(NotifyRequest) {}
func (h *fakeHost) Toast(string)         {}
func (h *fakeHost) Log() *slog.Logger    { return slog.Default() }
func (h *fakeHost) Emit(ev Event) {
	h.mu.Lock()
	h.events = append(h.events, ev)
	h.mu.Unlock()
}

type fakePlugin struct {
	meta    Meta
	mu      sync.Mutex
	status  Status
	started bool
	stopped bool
	cfg     map[string]any
	subs    []func(Status)
	tools   []Tool
}

func newFakePlugin(id string, builtin bool) *fakePlugin {
	return &fakePlugin{
		meta:   Meta{ID: id, Name: id, Builtin: builtin},
		status: Status{State: Stopped, Detail: "stopped", Since: time.Now()},
		cfg:    make(map[string]any),
		tools:  []Tool{{Name: id + "_tool", Tier: 0, Available: true, Source: "wstoken"}},
	}
}
func (f *fakePlugin) Meta() Meta { return f.meta }
func (f *fakePlugin) Start(_ context.Context, _ Host) error {
	f.mu.Lock()
	f.started = true
	f.status = Status{State: Ready, Detail: "ready", Since: time.Now()}
	st := f.status
	subs := append(([]func(Status))(nil), f.subs...)
	f.mu.Unlock()
	for _, fn := range subs {
		if fn != nil {
			fn(st)
		}
	}
	return nil
}
func (f *fakePlugin) Stop(_ context.Context) error {
	f.mu.Lock()
	f.stopped = true
	f.status = Status{State: Stopped, Detail: "stopped", Since: time.Now()}
	st := f.status
	subs := append(([]func(Status))(nil), f.subs...)
	f.mu.Unlock()
	for _, fn := range subs {
		if fn != nil {
			fn(st)
		}
	}
	return nil
}
func (f *fakePlugin) Status() Status {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.status
}
func (f *fakePlugin) Subscribe(fn func(Status)) func() {
	f.mu.Lock()
	f.subs = append(f.subs, fn)
	idx := len(f.subs) - 1
	f.mu.Unlock()
	return func() {
		f.mu.Lock()
		f.subs[idx] = nil
		f.mu.Unlock()
	}
}
func (f *fakePlugin) Schema() []Field               { return nil }
func (f *fakePlugin) Config() map[string]any        { return f.cfg }
func (f *fakePlugin) Configure(patch map[string]any) error {
	for k, v := range patch {
		f.cfg[k] = v
	}
	return nil
}
func (f *fakePlugin) Tools() []Tool { return f.tools }

func TestRegistryLifecycleAndForwarding(t *testing.T) {
	ctx := context.Background()
	host := newFakeHost()
	reg := NewRegistry(host)

	if err := reg.Register(nil); err == nil {
		t.Fatal("expected error registering nil plugin")
	}

	p1 := newFakePlugin("alpha", true)
	p2 := newFakePlugin("beta", false)
	if err := reg.Register(p1); err != nil {
		t.Fatalf("register alpha: %v", err)
	}
	if err := reg.Register(p2); err != nil {
		t.Fatalf("register beta: %v", err)
	}
	if err := reg.Register(p1); err == nil {
		t.Fatal("expected duplicate registration error")
	}

	if got := len(reg.List()); got != 2 {
		t.Fatalf("expected 2 plugins, got %d", got)
	}
	if _, ok := reg.Get("alpha"); !ok {
		t.Fatal("expected to find alpha")
	}
	if got := len(reg.AllTools()); got != 2 {
		t.Fatalf("expected 2 tools total, got %d", got)
	}

	var forwarded []string
	cancel := reg.SubscribeStatus(func(pluginID string, st Status) {
		forwarded = append(forwarded, pluginID+":"+st.Detail)
	})
	defer cancel()

	// Builtin alpha defaults enabled; non-builtin beta defaults disabled.
	errs := reg.StartEnabled(ctx)
	if len(errs) != 0 {
		t.Fatalf("unexpected start errors: %v", errs)
	}
	if !p1.started || p2.started {
		t.Fatalf("expected only alpha started (alpha=%v beta=%v)", p1.started, p2.started)
	}

	// Enable beta via SetEnabled and verify persistence.
	if err := reg.SetEnabled(ctx, "beta", true); err != nil {
		t.Fatalf("enable beta: %v", err)
	}
	if !p2.started {
		t.Fatal("expected beta to start when enabled")
	}
	if !reg.IsEnabled(ctx, "beta") {
		t.Fatal("expected beta enabled persisted")
	}

	// Disable alpha.
	if err := reg.SetEnabled(ctx, "alpha", false); err != nil {
		t.Fatalf("disable alpha: %v", err)
	}
	if !p1.stopped || reg.IsEnabled(ctx, "alpha") {
		t.Fatal("expected alpha stopped and disabled")
	}

	if len(forwarded) < 3 {
		t.Fatalf("expected forwarded status events, got %v", forwarded)
	}
	host.mu.Lock()
	evCount := len(host.events)
	host.mu.Unlock()
	if evCount < 3 {
		t.Fatalf("expected host Emit status events, got %d", evCount)
	}

	if snap := reg.Snapshot(ctx); len(snap) != 2 || snap[0].Meta.ID != "alpha" || snap[1].Meta.ID != "beta" {
		t.Fatalf("unexpected snapshot: %+v", snap)
	}

	_ = reg.Close(ctx)
	if !p2.stopped {
		t.Fatal("expected beta stopped on Close")
	}
}
