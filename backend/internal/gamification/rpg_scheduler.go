package gamification

import (
	"context"
	"log"
	"time"
)

// RPGNightlyPrepHour is the local hour (04:00) from which the Dungeon Master prepares the day's RPG turn.
const RPGNightlyPrepHour = 4

// IsRPGTurnPrepDue reports whether the nightly Dungeon Master window is open for localNow.
func IsRPGTurnPrepDue(localNow time.Time) bool {
	return localNow.Hour() >= RPGNightlyPrepHour
}

// StartRPGScheduler runs the nightly Dungeon Master turn generator every 15 minutes
// (with one initial pass 45s after startup) so turns are ready before users wake up.
func StartRPGScheduler(ctx context.Context, svc *Service) {
	if svc == nil || svc.repo == nil {
		return
	}

	go func() {
		// Short startup delay so DB migrations and BEDCA seed settle cleanly.
		select {
		case <-ctx.Done():
			return
		case <-time.After(45 * time.Second):
			runNightlyRPGPrep(ctx, svc)
		}

		ticker := time.NewTicker(15 * time.Minute)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				runNightlyRPGPrep(ctx, svc)
			}
		}
	}()
	log.Println("Scheduler del Dungeon Master RPG activat (preparació nocturna a partir de les 04:00, comprovació cada 15 min).")
}

func runNightlyRPGPrep(parent context.Context, svc *Service) {
	listCtx, cancel := context.WithTimeout(parent, 30*time.Second)
	users, err := svc.repo.ListActiveRPGUsers(listCtx)
	cancel()
	if err != nil {
		log.Printf("rpg_scheduler: error llistant usuaris actius: %v", err)
		return
	}

	now := time.Now()
	for _, u := range users {
		if parent.Err() != nil {
			return
		}
		loc, locErr := time.LoadLocation(u.Timezone)
		if locErr != nil {
			loc, _ = time.LoadLocation("Europe/Madrid")
			if loc == nil {
				loc = time.UTC
			}
		}
		localNow := now.In(loc)
		if !IsRPGTurnPrepDue(localNow) {
			continue
		}

		userCtx, uCancel := context.WithTimeout(parent, 2*time.Minute)
		created, prepErr := svc.PrepareRPGTurnIfMissing(userCtx, u.UserID, localNow)
		uCancel()
		if prepErr != nil {
			log.Printf("rpg_scheduler: error preparant torn per usuari %s: %v", u.UserID, prepErr)
			continue
		}
		if created {
			log.Printf("rpg_scheduler: torn RPG preparat per usuari %s (%s).", u.UserID, localNow.Format("2006-01-02"))
		}
	}
}
