package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"tlacuache-backend/config"
	"tlacuache-backend/database"
	"tlacuache-backend/handlers"
	"tlacuache-backend/mq"
	"tlacuache-backend/worker"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
)

func main() {
	configPath := flag.String("config", "/opt/tlacuache/config/config.yaml", "Ruta al archivo de configuración")
	flag.Parse()

	// 1. Cargar configuración YAML
	cfg, err := config.LoadConfig(*configPath)
	if err != nil {
		log.Fatalf("No se pudo cargar %s: %v", *configPath, err)
	}

	// 2. Conectar a PostgreSQL y MongoDB
	dbConns, err := database.ConnectAll(cfg)
	if err != nil {
		log.Fatalf("Error de base de datos: %v", err)
	}
	defer dbConns.PG.Close()

	// 3. Conectar a RabbitMQ
	publisher, err := mq.NewPublisher(cfg.RabbitMQ)
	if err != nil {
		log.Printf("ADVERTENCIA: No se pudo conectar a RabbitMQ (%v). Continuando sin eventos MQ.", err)
	} else {
		defer publisher.Close()
	}

	// 4. Iniciar Worker de Monitoreo ICMP L2L en segundo plano
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	worker.StartL2LMonitor(ctx, cfg, dbConns.Mongo, publisher)

	// 5. Configurar Router HTTP
	if cfg.App.Environment == "production" {
		gin.SetMode(gin.ReleaseMode)
	}
	r := gin.Default()
	r.Use(cors.Default())

	// Servir imágenes institucionales y de Tlacuache
	r.Static("/assets", "/opt/tlacuache/assets")

	h := &handlers.Handler{
		Cfg: cfg,
		DB:  dbConns,
		MQ:  publisher,
	}

	api := r.Group("/api/v1")
	{
		api.GET("/config", h.GetConfig)
		api.GET("/resumen", h.GetResumen)

		// Atenciones a Servicio (Internet y L2L)
		api.GET("/atenciones/:recursoId", h.GetAtencionesPorRecurso)
		api.POST("/atenciones", h.CreateAtencion)
		api.PUT("/atenciones/:id", h.UpdateAtencion)
		
		// Monitoreo y Reinicios exclusivos de Enlaces L2L
		api.GET("/monitoreo/:enlaceId", h.GetMonitoreoL2L)
		api.GET("/reinicios/:enlaceId", h.GetReiniciosL2L)
		api.POST("/reinicios", h.CreateReinicioL2L)
		api.PUT("/reinicios/:id", h.UpdateReinicioL2L)
	}

	// Manejo elegante de apagado
	go func() {
		addr := fmt.Sprintf(":%d", cfg.App.Port)
		log.Printf("Servidor Tlacuache escuchando en %s", addr)
		if err := r.Run(addr); err != nil {
			log.Fatalf("Error en servidor HTTP: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	log.Println("Apagando servicio Tlacuache...")
}