package transfer

import (
	"container/list"
	"context"
	"time"
)

// Match the largest transfer limit supported by Gate. The gate still controls
// the actual number of simultaneous transfers, including deployments.
const maxTransferWorkers = 5

// transferJob is one manual upload or download from admission to its end.
type transferJob struct {
	activity Activity
	order    uint64
	ctx      context.Context
	element  *list.Element
	running  bool
	waiting  bool
	policy   string
}

// scheduleLocked puts a job in the queue. An answered question returns to its
// old place, so the queue always runs in the order in which files were added.
func (m *ActivityManager) scheduleLocked(job *transferJob) {
	job.waiting = false
	next := m.queue.Back()
	for next != nil && next.Value.(*transferJob).order > job.order {
		next = next.Prev()
	}
	if next == nil {
		job.element = m.queue.PushFront(job)
	} else {
		job.element = m.queue.InsertAfter(job, next)
	}
	if m.queueWorkers < maxTransferWorkers {
		m.queueWorkers++
		m.workers.Add(1)
		go m.work()
	}
}

func (m *ActivityManager) work() {
	defer m.workers.Done()
	for m.workNext() {
	}
}

// workNext waits for a place first and takes the job after that. Taking the job
// first would let a later file overtake an earlier one.
func (m *ActivityManager) workNext() bool {
	release := func() {}
	var gateErr error
	if m.Gate != nil {
		if release, gateErr = m.Gate.Acquire(m.ctx); gateErr != nil {
			release = func() {}
		}
	}
	defer release()

	m.mu.Lock()
	next := m.queue.Front()
	if next == nil || m.closed || gateErr != nil {
		m.queueWorkers--
		m.mu.Unlock()
		return false
	}
	job := m.queue.Remove(next).(*transferJob)
	job.element = nil
	job.running = true
	id := job.activity.ID
	client := m.clients[id]
	m.mu.Unlock()

	if job.activity.Direction == "Upload" {
		m.runUpload(job, client)
	} else {
		m.runDownload(job, client)
	}

	m.mu.Lock()
	// A finished transfer has already been removed. Conflicts park the
	// job here, freeing the worker while the user decides what to do.
	parked := m.jobs[id] != nil
	if parked && !m.closed && job.ctx.Err() == nil {
		job.running = false
		if job.policy != "" {
			m.scheduleLocked(job)
		}
		m.mu.Unlock()
		return true
	}
	m.mu.Unlock()
	if parked {
		m.finish(id, "Cancelled", context.Canceled)
	}
	m.releaseClient(client)
	return true
}

// park leaves the job until the user has decided what happens to a file that exists.
func (m *ActivityManager) park(job *transferJob, reason string) {
	m.mu.Lock()
	job.waiting = true
	m.mu.Unlock()
	m.update(job.activity.ID, true, func(x *Activity) {
		x.Status = "Waiting"
		x.Error = reason
	})
}

// removePendingLocked claims a queued or parked job for cancellation.
func (m *ActivityManager) removePendingLocked(id string) bool {
	job := m.jobs[id]
	if job == nil || job.running {
		return false
	}
	if job.element != nil {
		m.queue.Remove(job.element)
	}
	delete(m.jobs, id)
	return true
}

func (m *ActivityManager) cancelPending(id string) {
	m.mu.Lock()
	client := m.clients[id]
	m.mu.Unlock()
	m.finish(id, "Cancelled", context.Canceled)
	m.releaseClient(client)
}

// persistSoonLocked saves the list shortly. Writing it for every file made a
// folder of thousands of small files wait for this PC's disk. New files are
// saved at once; only their progress can be a moment behind after a crash.
func (m *ActivityManager) persistSoonLocked() {
	if m.path == "" || m.saving || m.closed {
		return
	}
	m.saving = true
	time.AfterFunc(max(300*time.Millisecond, 20*m.saveTook), func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		m.saving = false
		if !m.closed {
			_ = m.persistLocked()
		}
	})
}
