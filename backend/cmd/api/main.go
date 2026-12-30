package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"path/filepath"

	"github.com/gin-gonic/gin"

	"recomp/backend/internal/admin"
	"recomp/backend/internal/ai"
	"recomp/backend/internal/auth"
	"recomp/backend/internal/body"
	"recomp/backend/internal/chat"
	"recomp/backend/internal/config"
	"recomp/backend/internal/crypto"
	"recomp/backend/internal/dashboard"
	"recomp/backend/internal/db"
	"recomp/backend/internal/gamification"
	"recomp/backend/internal/gemini"
	"recomp/backend/internal/media"
	"recomp/backend/internal/nutrition"
	"recomp/backend/internal/reminders"
	"recomp/backend/internal/settings"
	"recomp/backend/internal/storage"
	"recomp/backend/internal/webpush"
	"recomp/backend/internal/workouts"
)

func main() {
	cfg := config.Load()
	gin.SetMode(cfg.GinMode)

	ctx := context.Background()
	conn, err := db.Connect(cfg)
	if err != nil {
		log.Fatalf("Error connectant a PostgreSQL: %v", err)
	}
	defer conn.Close()
	log.Println("Connexió establerta amb PostgreSQL.")

	migrationsDir := filepath.Join(cfg.AssetsDir, "db")
	if err := db.AutoMigrate(ctx, conn, migrationsDir); err != nil {
		log.Fatalf("Error aplicant migracions SQL: %v", err)
	}
	if _, err := nutrition.SeedBEDCAFoods(ctx, conn, cfg.AssetsDir); err != nil {
		log.Printf("Avís: error fent seed de BEDCA: %v", err)
	}

	cipher := crypto.NewCipher(cfg.EncryptionKey)
	st := storage.NewStorage(cfg)
	geminiClient := gemini.NewClient(cfg.GeminiAPIKey)
	cfClient := ai.NewCloudflareClient(cfg.CloudflareAccountID, cfg.CloudflareAIAPIToken)
	aiRouter := ai.NewRouter(geminiClient, cfClient, cfg)
	consensusLogStore := ai.NewConsensusLogStore(conn)
	consensusLogHandler := ai.NewConsensusLogHandler(consensusLogStore)

	authRepo := auth.NewRepository(conn)
	authService := auth.NewService(authRepo, cfg)
	if err := authService.BootstrapMasterIfConfigured(ctx, cfg); err != nil {
		log.Fatalf("Error inicialitzant usuari master: %v", err)
	}
	authHandler := auth.NewHandler(authService)

	settingsRepo := settings.NewRepository(conn)
	settingsService := settings.NewService(settingsRepo, cipher, cfg)
	settingsHandler := settings.NewHandler(settingsService)

	adminRepo := admin.NewRepository(conn)
	adminService := admin.NewService(adminRepo, cfg)
	adminHandler := admin.NewHandler(adminService)

	nutritionRepo := nutrition.NewRepository(conn)
	nutritionService := nutrition.NewService(nutritionRepo, st)
	nutritionService.ConfigureAI(aiRouter, cfg.AssetsDir)
	usdaClient := nutrition.NewUSDAClient(cfg.USDAAPIKey, cfg.USDAAPIBaseURL)
	nutritionService.ConfigureUSDA(usdaClient)
	nutritionService.ConfigureConsensusLogs(consensusLogStore)
	nutritionHandler := nutrition.NewHandler(nutritionService)

	bodyRepo := body.NewRepository(conn)
	bodyService := body.NewService(bodyRepo, settingsRepo, st, aiRouter, cfg.AssetsDir)
	bodyService.ConfigureConsensusLogs(consensusLogStore)
	bodyHandler := body.NewHandler(bodyService)

	dashboardRepo := dashboard.NewRepository(conn)
	dashboardService := dashboard.NewService(dashboardRepo, settingsRepo, nutritionRepo, nutritionService, st)
	dashboardHandler := dashboard.NewHandler(dashboardService)

	workoutsRepo := workouts.NewRepository(conn)
	hevyClient := workouts.NewHevyClient()
	garminClient := workouts.NewGarminClient(cfg.GarminWorkerURL, cfg.GarminWorkerSecret)
	workoutsService := workouts.NewService(workoutsRepo, cipher, hevyClient, garminClient)
	workoutsHandler := workouts.NewHandler(workoutsService)
	workoutsHandler.SetAppBaseURL(cfg.AppBaseURL)
	dashboardService.ConfigureWorkoutPlanner(workoutsService)
	bodyService.ConfigureHevySync(&hevyBodySyncAdapter{workouts: workoutsService})

	chatRepo := chat.NewRepository(conn)
	chatToolExec := chat.NewToolExecutor(conn, settingsRepo, dashboardService, nutritionService, workoutsService, bodyRepo)
	chatService := chat.NewService(chatRepo, settingsRepo, chatToolExec, aiRouter, cfg.AssetsDir)
	chatService.ConfigureConsensusLogs(consensusLogStore)
	chatHandler := chat.NewHandler(chatService)

	mediaHandler := media.NewHandler(st)

	pushRepo := webpush.NewRepository(conn)
	pushSvc, err := webpush.NewService(ctx, pushRepo, cfg.VAPIDPublicKey, cfg.VAPIDPrivateKey, cfg.VAPIDSubject)
	if err != nil {
		log.Fatalf("Error inicialitzant servei Web Push: %v", err)
	}
	pushHandler := webpush.NewHandler(pushSvc, pushRepo)
	gamificationService := gamification.NewService(conn, settingsRepo)
	gamificationService.ConfigureAI(aiRouter, cfg.AssetsDir)
	gamificationService.ConfigureSyncer(workoutsService)
	gamificationHandler := gamification.NewHandler(gamificationService)
	remindersSvc := reminders.NewService(conn, pushSvc, pushRepo)
	remindersSvc.ConfigureMorningBriefing(workoutsService, chatService, gamificationService)
	chatHandler.SetMorningBriefingTrigger(remindersSvc.TriggerMorningBriefingNow)

	schedCtx, schedCancel := context.WithCancel(ctx)
	defer schedCancel()
	workouts.StartSyncScheduler(schedCtx, workoutsService)
	reminders.StartScheduler(schedCtx, remindersSvc)
	nutritionService.StartAnalysisWorker(schedCtx)
	gamification.StartRPGScheduler(schedCtx, gamificationService)

	router := gin.Default()
	router.MaxMultipartMemory = 20 << 20 // 20 MiB

	healthHandler := func(c *gin.Context) {
		dbStatus := "connected"
		if err := conn.PingContext(c.Request.Context()); err != nil {
			dbStatus = "disconnected"
		}
		storageMode := "local"
		if st.UseR2() {
			storageMode = "r2"
		}
		c.JSON(http.StatusOK, gin.H{
			"status":   "ok",
			"app":      "recomp-backend",
			"database": dbStatus,
			"storage":  storageMode,
		})
	}

	router.GET("/health", healthHandler)

	api := router.Group("/api")
	{
		api.GET("/health", healthHandler)

		// Rutes públiques d'autenticació, callback OAuth i webhook d'ingesta
		api.GET("/auth/setup-status", authHandler.SetupStatus)
		api.POST("/auth/setup", authHandler.Setup)
		api.POST("/auth/login", authHandler.Login)
		api.POST("/auth/refresh", authHandler.Refresh)
		api.POST("/auth/logout", authHandler.Logout)
		api.GET("/integrations/coros/callback", workoutsHandler.CorosOAuthCallback)
		api.POST("/sync/health-ingest", workoutsHandler.IngestHealthConnect)

		// Rutes autenticades
		protected := api.Group("")
		protected.Use(auth.AuthMiddleware(cfg.JWTSecret))
		{
			protected.GET("/auth/me", authHandler.Me)
			protected.PATCH("/auth/password", authHandler.ChangePassword)

			protected.GET("/settings", settingsHandler.GetSettings)
			protected.PUT("/settings", settingsHandler.UpdateSettings)
			protected.PATCH("/settings/nutrition-plan", settingsHandler.UpdateNutritionPlan)
			protected.POST("/settings/import-defaults", settingsHandler.ImportDefaults)

			protected.GET("/off-days", settingsHandler.ListOffDays)
			protected.PUT("/off-days/:date", settingsHandler.UpsertOffDay)
			protected.POST("/off-days/bulk", settingsHandler.BulkUpsertOffDays)
			protected.DELETE("/off-days/:date", settingsHandler.DeleteOffDay)

			protected.GET("/integrations", settingsHandler.GetIntegrations)
			protected.PUT("/integrations", settingsHandler.UpdateIntegrations)

			protected.GET("/dashboard", dashboardHandler.GetDashboard)

			protected.GET("/gamification", gamificationHandler.GetOverview)
			protected.GET("/gamification/leaderboard", gamificationHandler.GetLeaderboard)
			protected.PUT("/gamification/leaderboard/preferences", gamificationHandler.UpdateLeaderboardPrefs)
			protected.POST("/gamification/recalculate", gamificationHandler.Recalculate)
			protected.POST("/gamification/flex-day", gamificationHandler.ActivateFlexDay)
			protected.POST("/gamification/rewards", gamificationHandler.CreateReward)
			protected.PUT("/gamification/rewards/:id", gamificationHandler.UpdateReward)
			protected.DELETE("/gamification/rewards/:id", gamificationHandler.DeleteReward)
			protected.POST("/gamification/rewards/:id/redeem", gamificationHandler.RedeemReward)

			protected.GET("/rpg/state", gamificationHandler.GetRPGState)
			protected.POST("/rpg/play", gamificationHandler.PlayRPGTurn)
			protected.PATCH("/rpg/hero", gamificationHandler.UpdateRPGHero)

			protected.GET("/meal-templates", nutritionHandler.ListTemplates)
			protected.POST("/meal-templates", nutritionHandler.CreateTemplate)
			protected.PUT("/meal-templates/:id", nutritionHandler.UpdateTemplate)
			protected.DELETE("/meal-templates/:id", nutritionHandler.DeleteTemplate)

			protected.GET("/carb-equivalents", nutritionHandler.ListCarbEquivalents)
			protected.POST("/carb-equivalents", nutritionHandler.CreateCarbEquivalent)
			protected.PUT("/carb-equivalents/:id", nutritionHandler.UpdateCarbEquivalent)
			protected.DELETE("/carb-equivalents/:id", nutritionHandler.DeleteCarbEquivalent)

			protected.GET("/meals", nutritionHandler.ListMeals)
			protected.GET("/meals/recent", nutritionHandler.ListRecentMeals)
			protected.POST("/meals/quick-log", nutritionHandler.QuickLogMeal)
			protected.POST("/meals/analyze", nutritionHandler.AnalyzeMeal)
			protected.POST("/meals/:id/analyze", nutritionHandler.TriggerMealAnalysis)
			protected.POST("/meals/:id/items/:index/dismiss-food", nutritionHandler.DismissFoodSuggestion)
			protected.GET("/foods", nutritionHandler.ListFoods)
			protected.POST("/foods", nutritionHandler.CreateFood)
			protected.DELETE("/foods/:id", nutritionHandler.DeleteFood)
			protected.POST("/nutrition/import-plan/parse", nutritionHandler.ParseNutritionPlan)
			protected.POST("/nutrition/import-plan/apply", nutritionHandler.ApplyNutritionPlan)
			protected.POST("/meals", nutritionHandler.CreateMeal)
			protected.PATCH("/meals/:id", nutritionHandler.UpdateMeal)
			protected.DELETE("/meals/:id", nutritionHandler.DeleteMeal)

			protected.GET("/body-metrics", bodyHandler.ListMetrics)
			protected.POST("/body-metrics", bodyHandler.UpsertMetric)
			protected.PUT("/body-metrics/:date", bodyHandler.UpsertMetric)
			protected.DELETE("/body-metrics/:date", bodyHandler.DeleteMetric)
			protected.DELETE("/body-metrics/:date/photo/:side", bodyHandler.DeletePhoto)
			protected.POST("/body-metrics/analyze", bodyHandler.AnalyzeProgress)
			protected.POST("/body-metrics/import-hevy", bodyHandler.ImportFromHevy)
			protected.POST("/body-metrics/:date/sync-hevy", bodyHandler.SyncDateToHevy)

			protected.POST("/sync/all", workoutsHandler.SyncAll)
			protected.POST("/sync/hevy", workoutsHandler.SyncHevy)
			protected.POST("/sync/garmin", workoutsHandler.SyncGarmin)
			protected.POST("/sync/garmin/mfa", workoutsHandler.SubmitGarminMFA)
			protected.POST("/integrations/coros/connect", workoutsHandler.StartCorosOAuth)
			protected.DELETE("/integrations/coros", workoutsHandler.DisconnectCoros)
			protected.POST("/sync/coros", workoutsHandler.SyncCoros)
			protected.GET("/integrations/health-connect/token", workoutsHandler.GetHealthConnectToken)
			protected.POST("/integrations/health-connect/token", workoutsHandler.RegenerateHealthConnectToken)
			protected.DELETE("/integrations/health-connect/token", workoutsHandler.RevokeHealthConnectToken)
			protected.POST("/sync/health-connect/import", workoutsHandler.ImportHealthConnectFile)
			protected.GET("/workouts", workoutsHandler.ListWorkouts)
			protected.POST("/workouts/manual", workoutsHandler.CreateManualWorkout)
			protected.GET("/workouts/:id", workoutsHandler.GetWorkout)
			protected.PATCH("/workouts/:id/category", workoutsHandler.UpdateWorkoutCategory)
			protected.DELETE("/workouts/:id", workoutsHandler.DeleteManualWorkout)
			protected.GET("/daily-activity", workoutsHandler.ListDailyActivity)
			protected.PUT("/daily-activity/:date", workoutsHandler.UpsertDailyActivity)
			protected.GET("/workout-plan", workoutsHandler.ListWorkoutPlans)
			protected.GET("/workout-plan/config", workoutsHandler.GetWorkoutPlanConfig)
			protected.PUT("/workout-plan/config", workoutsHandler.SaveWorkoutPlanConfig)
			protected.POST("/workout-plan/rotation/select", workoutsHandler.SelectRotationSession)
			protected.PUT("/workout-plan/:day", workoutsHandler.UpsertWorkoutPlanDay)
			protected.DELETE("/workout-plan/:day", workoutsHandler.DeleteWorkoutPlanDay)
			protected.GET("/workouts/hevy-sources", workoutsHandler.DiscoverHevySources)
			protected.GET("/workouts/hevy-routines", workoutsHandler.ListHevyRoutines)
			protected.POST("/workouts/hevy-routines/import", workoutsHandler.ImportHevyRoutines)

			protected.GET("/chat/sessions", chatHandler.ListSessions)
			protected.POST("/chat/sessions", chatHandler.CreateSession)
			protected.DELETE("/chat/sessions/:id", chatHandler.DeleteSession)
			protected.GET("/chat/sessions/:id/messages", chatHandler.ListMessages)
			protected.POST("/chat/sessions/:id/messages", chatHandler.StreamMessage)
			protected.POST("/chat/morning-briefing", chatHandler.TriggerMorningBriefing)

			protected.GET("/media/*key", mediaHandler.GetObject)

			protected.GET("/ai/consensus-logs", consensusLogHandler.ListLogs)
			protected.GET("/ai/consensus-logs/:id", consensusLogHandler.GetLog)
			protected.DELETE("/ai/consensus-logs/:id", consensusLogHandler.DeleteLog)

			protected.GET("/push/vapid-key", pushHandler.GetVAPIDKey)
			protected.GET("/push/status", pushHandler.GetStatus)
			protected.POST("/push/subscribe", pushHandler.Subscribe)
			protected.DELETE("/push/subscribe", pushHandler.Unsubscribe)
			protected.POST("/push/test", pushHandler.SendTest)

			// Rutes exclusives del rol master
			masterGroup := protected.Group("/admin")
			masterGroup.Use(auth.RequireMaster())
			{
				masterGroup.GET("/users", adminHandler.ListUsers)
				masterGroup.POST("/users", adminHandler.CreateUser)
				masterGroup.PATCH("/users/:id", adminHandler.UpdateUser)
				masterGroup.POST("/users/:id/reset-password", adminHandler.ResetPassword)
				masterGroup.DELETE("/users/:id", adminHandler.DeleteUser)
			}
		}
	}

	addr := fmt.Sprintf(":%s", cfg.Port)
	log.Printf("Servidor recomp-backend escoltant a %s", addr)
	if err := router.Run(addr); err != nil {
		log.Fatalf("Error engegant el servidor: %v", err)
	}
}
