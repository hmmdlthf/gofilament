package sorter

import (
	"context"
	"sync"
	"time"

	"github.com/hmmdlthf/golaravel/pkg/sorting"
)

// job is one proposal. An AI can take minutes, longer than a request may.
type job struct {
	started time.Time
	done    bool
	got     sorting.Proposal
	err     error
}

type jobs struct {
	ctx context.Context
	mu  sync.Mutex
	m   map[string]*job
}

// start runs work for the scope unless one is running, and reports whether
// it did.
func (j *jobs) start(scope string, timeout time.Duration, work func(ctx context.Context) (sorting.Proposal, error)) bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	if old := j.m[scope]; old != nil && !old.done {
		return false
	}
	for k, old := range j.m { // nobody came back for these
		if old.done && time.Since(old.started) > 24*time.Hour {
			delete(j.m, k)
		}
	}
	mine := &job{started: time.Now()}
	j.m[scope] = mine
	go func() {
		ctx, cancel := context.WithTimeout(j.ctx, timeout)
		defer cancel()
		got, err := func() (got sorting.Proposal, err error) {
			defer func() {
				if r := recover(); r != nil {
					err = panicked{r}
				}
			}()
			return work(ctx)
		}()
		j.mu.Lock()
		defer j.mu.Unlock()
		mine.done, mine.got, mine.err = true, got, err
	}()
	return true
}

// peek returns the scope's job as it is now.
func (j *jobs) peek(scope string) (job, bool) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if mine := j.m[scope]; mine != nil {
		return *mine, true
	}
	return job{}, false
}

// drop forgets a finished job, once its result is saved.
func (j *jobs) drop(scope string) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if mine := j.m[scope]; mine != nil && mine.done {
		delete(j.m, scope)
	}
}
