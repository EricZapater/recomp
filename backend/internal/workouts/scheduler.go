package workouts

import (
	"context"
	"log"
	"time"
)

// StartSyncScheduler starts background periodic tickers for Hevy (2h), Garmin (4h), and COROS (4h).
func StartSyncScheduler(ctx context.Context, svc *Service) {
	hevyTicker := time.NewTicker(2 * time.Hour)
	garminTicker := time.NewTicker(4 * time.Hour)
	corosTicker := time.NewTicker(4 * time.Hour)

	go func() {
		defer hevyTicker.Stop()
		defer garminTicker.Stop()
		defer corosTicker.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-hevyTicker.C:
				runHevyCron(ctx, svc)
			case <-garminTicker.C:
				runGarminCron(ctx, svc)
			case <-corosTicker.C:
				runCorosCron(ctx, svc)
			}
		}
	}()
	log.Println("Scheduler de sincronització activat (Hevy cada 2h, Garmin cada 4h, COROS cada 4h).")
}

func runHevyCron(parent context.Context, svc *Service) {
	ctx, cancel := context.WithTimeout(parent, 5*time.Minute)
	defer cancel()

	userIDs, err := svc.repo.ListActiveUsersWithHevy(ctx)
	if err != nil {
		log.Printf("Cron Hevy error llistant usuaris: %v", err)
		return
	}
	for _, uid := range userIDs {
		if _, err := svc.SyncHevyForUser(ctx, uid, 7); err != nil {
			log.Printf("Cron Hevy error per usuari %s: %v", uid, err)
		}
	}
}

func runGarminCron(parent context.Context, svc *Service) {
	ctx, cancel := context.WithTimeout(parent, 5*time.Minute)
	defer cancel()

	userIDs, err := svc.repo.ListActiveUsersWithGarmin(ctx)
	if err != nil {
		log.Printf("Cron Garmin error llistant usuaris: %v", err)
		return
	}
	for _, uid := range userIDs {
		if _, err := svc.SyncGarminForUser(ctx, uid, 3); err != nil {
			log.Printf("Cron Garmin error per usuari %s: %v", uid, err)
		}
	}
}

func runCorosCron(parent context.Context, svc *Service) {
	ctx, cancel := context.WithTimeout(parent, 5*time.Minute)
	defer cancel()

	userIDs, err := svc.repo.ListActiveUsersWithCoros(ctx)
	if err != nil {
		log.Printf("Cron COROS error llistant usuaris: %v", err)
		return
	}
	for _, uid := range userIDs {
		if _, err := svc.SyncCorosForUser(ctx, uid, 3); err != nil {
			log.Printf("Cron COROS error per usuari %s: %v", uid, err)
		}
	}
}
