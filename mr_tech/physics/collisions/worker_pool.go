package collisions

import (
	"runtime"
	"sync"
	"sync/atomic"
)

// maxPoolHelpers limits the number of helper workers created by the parallel worker pool.
const maxPoolHelpers = 7

// SharedWorkerPool provides a reusable worker pool for coordinating parallel work across callers.
var SharedWorkerPool ParallelWorkerPool

// ParallelWorkerPool coordinates reusable helper goroutines to process indexed work ranges in parallel when beneficial.
type ParallelWorkerPool struct {
	mu     sync.Mutex
	init   sync.Once
	notify []chan struct{}
	wg     sync.WaitGroup
	n      int64
	chunk  int64
	cursor atomic.Int64
	fn     func(workerID, start, end int)
}

// WorkerCount returns the maximum number of workers the pool can use, including the caller.
func (p *ParallelWorkerPool) WorkerCount() int {
	return min(maxPoolHelpers+1, max(1, runtime.GOMAXPROCS(0)))
}

// Dispatch runs fn over the range [0, n), using helper workers when work size and availability allow.
func (p *ParallelWorkerPool) Dispatch(n, minPerWorker, chunk int, fn func(workerID, start, end int)) {
	if n <= 0 {
		return
	}
	procs := runtime.GOMAXPROCS(0)
	if procs <= 1 || n < minPerWorker*2 || !p.mu.TryLock() {
		fn(0, 0, n)
		return
	}
	p.ensureInit()
	helpersAvail := min(len(p.notify), procs-1)
	wantHelpers := (n+minPerWorker-1)/minPerWorker - 1
	activeHelpers := min(helpersAvail, max(0, wantHelpers))
	if activeHelpers == 0 {
		p.mu.Unlock()
		fn(0, 0, n)
		return
	}
	p.n = int64(n)
	p.chunk = int64(max(1, chunk))
	p.fn = fn
	p.cursor.Store(0)
	p.wg.Add(activeHelpers)
	for w := range activeHelpers {
		p.notify[w] <- struct{}{}
	}
	p.runChunks(0)
	p.wg.Wait()
	p.fn = nil
	p.mu.Unlock()
}

// workerLoop waits for work signals, runs chunks for workerID, and marks each completed dispatch on the wait group.
func (p *ParallelWorkerPool) workerLoop(workerID int, ch <-chan struct{}) {
	for range ch {
		p.runChunks(workerID)
		p.wg.Done()
	}
}

// runChunks claims chunk-sized ranges from the shared cursor and runs the pool function for each range.
func (p *ParallelWorkerPool) runChunks(workerID int) {
	n := p.n
	chunk := p.chunk
	fn := p.fn
	for {
		end := p.cursor.Add(chunk)
		start := end - chunk
		if start >= n {
			return
		}
		if end > n {
			end = n
		}
		fn(workerID, int(start), int(end))
	}
}

// ensureInit lazily starts helper workers and prepares their notification channels.
func (p *ParallelWorkerPool) ensureInit() {
	p.init.Do(func() {
		p.notify = make([]chan struct{}, maxPoolHelpers)
		for w := range maxPoolHelpers {
			ch := make(chan struct{}, 1)
			p.notify[w] = ch
			workerID := w + 1
			go p.workerLoop(workerID, ch)
		}
	})
}
