package workspace

import (
	"context"
	"sync"
	"time"

	"github.com/sspross/customcode-go/internal/outposthub"
	"github.com/sspross/customcode-go/internal/wire"
)

const uninstallAnswerWaitSeconds = 5

var uninstallAnswerWait = uninstallAnswerWaitSeconds * time.Second

type uninstallAnswers struct {
	lock     sync.Mutex
	expected map[*outposthub.Connection]chan struct{}
}

var (
	uninstallAnswersLock  sync.Mutex
	uninstallAnswersByHub = map[*outposthub.Hub]*uninstallAnswers{}
)

func uninstallAnswersOf(hub *outposthub.Hub) *uninstallAnswers {
	uninstallAnswersLock.Lock()
	defer uninstallAnswersLock.Unlock()
	if answers, known := uninstallAnswersByHub[hub]; known {
		return answers
	}
	answers := &uninstallAnswers{expected: map[*outposthub.Connection]chan struct{}{}}
	uninstallAnswersByHub[hub] = answers
	return answers
}

func (answers *uninstallAnswers) expectFrom(connection *outposthub.Connection) (answered <-chan struct{}, stopExpecting func()) {
	answers.lock.Lock()
	defer answers.lock.Unlock()
	arrival := make(chan struct{})
	answers.expected[connection] = arrival
	return arrival, func() {
		answers.lock.Lock()
		defer answers.lock.Unlock()
		if answers.expected[connection] == arrival {
			delete(answers.expected, connection)
		}
	}
}

func (answers *uninstallAnswers) take(_ context.Context, connection *outposthub.Connection, _ wire.UninstallStarted) error {
	answers.lock.Lock()
	defer answers.lock.Unlock()
	if arrival, isExpected := answers.expected[connection]; isExpected {
		close(arrival)
		delete(answers.expected, connection)
	}
	return nil
}

func answeredInTime(ctx context.Context, answered <-chan struct{}) bool {
	timer := time.NewTimer(uninstallAnswerWait)
	defer timer.Stop()
	select {
	case <-answered:
		return true
	case <-timer.C:
		return false
	case <-ctx.Done():
		return false
	}
}
