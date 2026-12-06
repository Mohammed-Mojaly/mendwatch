package commands

import (
	"context"

	"go.laravel.com/schedule"
)

// Schedule is empty: Mendwatch's periodic work runs as ticks inside the server (see bootstrap).
func Schedule(ctx context.Context, s *schedule.Schedule) {}
