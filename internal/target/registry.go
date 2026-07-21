package target

import (
	"context"
	"sync"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Registry lazily opens and caches one pgxpool.Pool per target id. It obtains
// target rows and decrypts passwords through injected functions so it does not
// import the store or crypto packages (avoiding an import cycle).
type Registry struct {
	mu    sync.Mutex
	pools map[int64]*pgxpool.Pool

	load    func(ctx context.Context, id int64) (Target, error)
	decrypt func(enc string) (string, error)
	opts    PoolOptions
}

// New returns a Registry that loads targets with load, decrypts stored
// passwords with decrypt, and opens every target pool under opts.
func New(load func(ctx context.Context, id int64) (Target, error), decrypt func(enc string) (string, error), opts PoolOptions) *Registry {
	return &Registry{
		pools:   make(map[int64]*pgxpool.Pool),
		load:    load,
		decrypt: decrypt,
		opts:    opts,
	}
}

// Get returns the cached pool for the target id, opening one on first use.
// It loads the target, decrypts its password, builds the DSN, and opens a pool
// bounded by the registry's PoolOptions. The pool is cached only on success.
func (r *Registry) Get(ctx context.Context, id int64) (*pgxpool.Pool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if p, ok := r.pools[id]; ok {
		return p, nil
	}

	t, err := r.load(ctx, id)
	if err != nil {
		return nil, err
	}
	password, err := r.decrypt(t.PasswordEnc)
	if err != nil {
		return nil, err
	}

	cfg, err := poolConfig(DSN(t.Host, t.Port, t.DBName, t.Username, password, t.SSLMode), r.opts)
	if err != nil {
		return nil, err
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}
	r.pools[id] = pool
	return pool, nil
}

// Invalidate closes and removes the cached pool for id, if any. Safe to call
// for ids that were never opened.
func (r *Registry) Invalidate(id int64) {
	r.mu.Lock()
	pool, ok := r.pools[id]
	if ok {
		delete(r.pools, id)
	}
	r.mu.Unlock()

	if ok {
		pool.Close()
	}
}

// CloseAll closes every cached pool and empties the registry.
func (r *Registry) CloseAll() {
	r.mu.Lock()
	pools := r.pools
	r.pools = make(map[int64]*pgxpool.Pool)
	r.mu.Unlock()

	for _, p := range pools {
		p.Close()
	}
}
