package terminaltoken

import (
	"slices"
	"sync"
)

type Index struct {
	lock       sync.Mutex
	terminalOf map[string]int
	tokenOf    map[int]string
	resetHooks []func(terminalID int)
}

func NewIndex() *Index {
	return &Index{terminalOf: map[string]int{}, tokenOf: map[int]string{}}
}

func (index *Index) Register(terminalID int, token string) {
	index.replace(terminalID, token)
	index.reset(terminalID)
}

func (index *Index) Adopt(terminalID int, token string) {
	index.replace(terminalID, token)
}

func (index *Index) Unregister(terminalID int) {
	index.lock.Lock()
	index.retire(terminalID)
	index.lock.Unlock()
	index.reset(terminalID)
}

func (index *Index) Resolve(token string) (terminalID int, found bool) {
	index.lock.Lock()
	defer index.lock.Unlock()
	terminalID, found = index.terminalOf[token]
	return terminalID, found
}

func (index *Index) OnReset(hook func(terminalID int)) {
	index.lock.Lock()
	defer index.lock.Unlock()
	index.resetHooks = append(index.resetHooks, hook)
}

func (index *Index) replace(terminalID int, token string) {
	index.lock.Lock()
	defer index.lock.Unlock()
	index.retire(terminalID)
	index.terminalOf[token] = terminalID
	index.tokenOf[terminalID] = token
}

func (index *Index) retire(terminalID int) {
	if previous, held := index.tokenOf[terminalID]; held {
		delete(index.terminalOf, previous)
		delete(index.tokenOf, terminalID)
	}
}

func (index *Index) reset(terminalID int) {
	index.lock.Lock()
	hooks := slices.Clone(index.resetHooks)
	index.lock.Unlock()
	for _, hook := range hooks {
		hook(terminalID)
	}
}
