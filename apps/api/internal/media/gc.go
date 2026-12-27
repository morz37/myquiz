package media

import (
	"context"
	"log/slog"
	"time"

	"myquiz/internal/storage"
)

// Sweep removes objects that are no longer referenced by any question or
// participant and are older than grace. Both the stored bytes and the metadata
// row are removed.
func Sweep(ctx context.Context, log *slog.Logger, store *Store, backend storage.Storage, grace time.Duration) {
	if store == nil || backend == nil {
		return
	}
	orphans, err := store.ListOrphans(ctx, grace)
	if err != nil {
		log.Warn("media gc: could not list orphans", "err", err)
		return
	}
	removed := 0
	for _, o := range orphans {
		if err := backend.Delete(ctx, o.Key); err != nil {
			log.Warn("media gc: could not delete object", "key", o.Key, "err", err)
			continue
		}
		if err := store.DeleteByID(ctx, o.ID); err != nil {
			log.Warn("media gc: could not delete record", "id", o.ID, "err", err)
			continue
		}
		removed++
	}
	if removed > 0 {
		log.Info("media gc: removed orphans", "count", removed)
	}
}

// RunSweeps runs Sweep on a ticker until the context is cancelled.
func RunSweeps(ctx context.Context, log *slog.Logger, store *Store, backend storage.Storage, interval, grace time.Duration) {
	if interval <= 0 {
		return
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			Sweep(ctx, log, store, backend, grace)
		}
	}
}
