package approval

import (
	"time"

	"indie/internal/model"
)

type RuntimeStore interface {
	Create(call *model.ToolCall, reason string, timeout time.Duration) (Pending, error)
	Wait(requestID string, timeout time.Duration) (model.Decision, Pending, error)
	Resolve(requestID, nonce string, decision model.Decision) (Pending, error)
	ListPending(limit int) []Pending
	QueryHistory(filter HistoryFilter) []Pending
	Close()
}

var _ RuntimeStore = (*Store)(nil)
