package ledger

import (
	"fmt"
	"time"

	"github.com/JoshJancula/jevkit/internal/sdlc/adaptive"
)

// ReserveFanoutSlot serializes a schedule update under the run lock so
// simultaneous drive/host requests cannot oversubscribe or double-launch. The
// run is re-read inside the lock and only written if mutate succeeds.
func (s *Store) ReserveFanoutSlot(now time.Time, mutate func(run *Run, schedule *adaptive.Schedule) error) error {
	return s.WithRunLock(func() error {
		run, err := s.ReadRun()
		if err != nil {
			return err
		}
		if run.Fanout == nil {
			return fmt.Errorf("ledger: no fan-out schedule on run %s", run.RunID)
		}
		if err := mutate(&run, run.Fanout); err != nil {
			return err
		}
		run.UpdatedAt = now.UTC().Format(time.RFC3339)
		return s.WriteRun(run)
	})
}

// UpdateIntegration serializes supervisor integration state under the run lock.
func (s *Store) UpdateIntegration(now time.Time, mutate func(run *Run, integration *adaptive.IntegrationRecord) error) error {
	return s.WithRunLock(func() error {
		run, err := s.ReadRun()
		if err != nil {
			return err
		}
		if run.Integration == nil {
			run.Integration = &adaptive.IntegrationRecord{}
		}
		if err := mutate(&run, run.Integration); err != nil {
			return err
		}
		run.UpdatedAt = now.UTC().Format(time.RFC3339)
		return s.WriteRun(run)
	})
}

// UpdateVerification serializes supervisor verification receipts under the run lock.
func (s *Store) UpdateVerification(now time.Time, mutate func(run *Run, verification *adaptive.VerificationRecord) error) error {
	return s.WithRunLock(func() error {
		run, err := s.ReadRun()
		if err != nil {
			return err
		}
		if run.Verification == nil {
			run.Verification = &adaptive.VerificationRecord{}
		}
		if err := mutate(&run, run.Verification); err != nil {
			return err
		}
		run.UpdatedAt = now.UTC().Format(time.RFC3339)
		return s.WriteRun(run)
	})
}
