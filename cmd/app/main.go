package main

import (
	"html/template"
	"log"
	"net/http"
	"os"

	"habit-game/internal/db"
	"habit-game/internal/handler"
	"habit-game/internal/repository"
	"habit-game/internal/service"
	"habit-game/migrations"
	"habit-game/templates"
)

func main() {
	dsn := os.Getenv("DATABASE_DSN")
	if dsn == "" {
		dsn = "habit.db"
	}

	conn, err := db.Open(dsn, migrations.FS)
	if err != nil {
		log.Fatalf("database init: %v", err)
	}
	defer conn.Close()

	indexTmpl := template.Must(template.ParseFS(templates.FS, "index.html"))
	historyTmpl := template.Must(template.ParseFS(templates.FS, "history.html"))
	settingsTmpl := template.Must(template.ParseFS(templates.FS, "settings.html"))
	dayTmpl := template.Must(template.ParseFS(templates.FS, "day.html"))
	achievementsTmpl := template.Must(template.ParseFS(templates.FS, "achievements.html"))
	notFoundTmpl := template.Must(template.ParseFS(templates.FS, "notfound.html"))

	habitRepository := repository.NewSQLiteHabitRepository(conn)
	habitService := service.NewHabitService(habitRepository)

	dailyRecordRepo := repository.NewDailyRecord(conn)
	habitDoneService := service.NewHabitDone(dailyRecordRepo, nil)
	expService := service.NewExpService(dailyRecordRepo)
	historyService := service.NewHistoryService(habitService, dailyRecordRepo, nil)

	achievementService := service.NewAchievementService(repository.NewSQLiteAchievementRepository(conn), expService, habitDoneService, habitService)

	h := handler.New(handler.Deps{
		Tmpl:               indexTmpl,
		HistoryTmpl:        historyTmpl,
		SettingsTmpl:       settingsTmpl,
		DayTmpl:            dayTmpl,
		AchievementsTmpl:   achievementsTmpl,
		NotFoundTmpl:       notFoundTmpl,
		Service:            habitService,
		DoneService:        habitDoneService,
		ExpService:         expService,
		HistoryService:     historyService,
		AchievementService: achievementService,
	})

	addr := ":8080"
	log.Printf("starting server on %s", addr)
	if err := http.ListenAndServe(addr, h); err != nil {
		log.Fatalf("server error: %v", err)
	}
}
