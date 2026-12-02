package store

import (
	"context"
	"encoding/json"
	"fmt"
)

// AttachTelemetry adds measurements to existing attempts without changing their result.
func (s *Store) AttachTelemetry(ctx context.Context, measurements map[string]Telemetry) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for id, metrics := range measurements {
		payload, err := json.Marshal(metrics)
		if err != nil {
			return err
		}
		result, err := tx.ExecContext(ctx, `
UPDATE attempts
SET unknown_json = json_patch(unknown_json, json_object('telemetry', json(?)))
WHERE id = ?`, string(payload), id)
		if err != nil {
			return err
		}
		count, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if count != 1 {
			return fmt.Errorf("attempt %q does not exist", id)
		}
	}
	return tx.Commit()
}
