package worker

import (
	"context"
	"fmt"

	"github.com/maestro/runledger/internal/compare"
	"github.com/maestro/runledger/internal/store"
)

func CompareRuns(ctx context.Context, s *store.Store, aID, bID string) (compare.Result, error) {
	if aID == "" || bID == "" {
		return compare.Result{}, fmt.Errorf("a and b run ids required")
	}
	runA, err := s.GetRun(ctx, aID)
	if err != nil {
		return compare.Result{}, err
	}
	runB, err := s.GetRun(ctx, bID)
	if err != nil {
		return compare.Result{}, err
	}
	snapA, err := s.GetSnapshot(ctx, runA.SnapshotID)
	if err != nil {
		return compare.Result{}, err
	}
	snapB, err := s.GetSnapshot(ctx, runB.SnapshotID)
	if err != nil {
		return compare.Result{}, err
	}
	attA, err := s.ListAttemptsForRun(ctx, aID)
	if err != nil {
		return compare.Result{}, err
	}
	attB, err := s.ListAttemptsForRun(ctx, bID)
	if err != nil {
		return compare.Result{}, err
	}
	return compare.Compare(snapA, snapB, attA, attB), nil
}
