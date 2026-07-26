package wasm

import (
	"context"
	"sync"

	"github.com/tetratelabs/wazero"
)

type compiledCache struct {
	mu      sync.RWMutex
	modules map[string]wazero.CompiledModule
}

func newCompiledCache() *compiledCache {
	return &compiledCache{modules: make(map[string]wazero.CompiledModule)}
}

func (c *compiledCache) get(key string) (wazero.CompiledModule, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	module, ok := c.modules[key]
	return module, ok
}

func (c *compiledCache) putIfAbsent(key string, module wazero.CompiledModule) wazero.CompiledModule {
	c.mu.Lock()
	defer c.mu.Unlock()
	if existing, ok := c.modules[key]; ok {
		return existing
	}
	c.modules[key] = module
	return module
}

func (c *compiledCache) remove(ctx context.Context, key string) error {
	c.mu.Lock()
	module, ok := c.modules[key]
	if ok {
		delete(c.modules, key)
	}
	c.mu.Unlock()
	if ok {
		return module.Close(ctx)
	}
	return nil
}

func (c *compiledCache) close(ctx context.Context) error {
	c.mu.Lock()
	modules := c.modules
	c.modules = make(map[string]wazero.CompiledModule)
	c.mu.Unlock()
	var first error
	for _, module := range modules {
		if err := module.Close(ctx); err != nil && first == nil {
			first = err
		}
	}
	return first
}
