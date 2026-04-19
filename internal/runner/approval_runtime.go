package runner

import (
	"sort"
	"time"

	"indie/internal/approval"
	"indie/internal/clusterstate"
	"indie/internal/config"
	"indie/internal/model"
)

type clusterApprovalRuntimeStore struct {
	store clusterstate.ApprovalStore
}

func selectApprovalRuntimeStore(cfg config.Config, local approval.RuntimeStore, shared *clusterstate.Stores) approval.RuntimeStore {
	if cfg.IsClusteredDeployment() && shared != nil && shared.Approvals != nil {
		return &clusterApprovalRuntimeStore{store: shared.Approvals}
	}
	return local
}

func (s *clusterApprovalRuntimeStore) Create(call *model.ToolCall, reason string, timeout time.Duration) (approval.Pending, error) {
	return s.store.Create(call, reason, timeout)
}

func (s *clusterApprovalRuntimeStore) Wait(requestID string, timeout time.Duration) (model.Decision, approval.Pending, error) {
	return s.store.Wait(requestID, timeout)
}

func (s *clusterApprovalRuntimeStore) Resolve(requestID, nonce string, decision model.Decision) (approval.Pending, error) {
	return s.store.Resolve(requestID, nonce, decision)
}

func (s *clusterApprovalRuntimeStore) ListPending(limit int) []approval.Pending {
	return s.store.ListPending(limit)
}

func (s *clusterApprovalRuntimeStore) QueryHistory(filter approval.HistoryFilter) []approval.Pending {
	limit := filter.Limit
	if limit <= 0 {
		limit = 100
	} else if limit > 50000 {
		limit = 50000
	}
	items := s.store.ListHistory(limit)
	statusSet := make(map[approval.Status]struct{}, len(filter.Statuses))
	for _, status := range filter.Statuses {
		if status == "" {
			continue
		}
		statusSet[status] = struct{}{}
	}
	from := filter.UpdatedFrom
	to := filter.UpdatedTo
	if !from.IsZero() && !to.IsZero() && to.Before(from) {
		return []approval.Pending{}
	}
	filtered := make([]approval.Pending, 0, len(items))
	for _, item := range items {
		if item.Status == approval.StatusPending {
			continue
		}
		if len(statusSet) > 0 {
			if _, ok := statusSet[item.Status]; !ok {
				continue
			}
		}
		if !from.IsZero() && item.UpdatedAt.Before(from) {
			continue
		}
		if !to.IsZero() && item.UpdatedAt.After(to) {
			continue
		}
		filtered = append(filtered, item)
	}
	sort.Slice(filtered, func(i, j int) bool {
		return filtered[i].UpdatedAt.After(filtered[j].UpdatedAt)
	})
	if len(filtered) > limit {
		filtered = filtered[:limit]
	}
	return filtered
}

func (s *clusterApprovalRuntimeStore) Close() {}
