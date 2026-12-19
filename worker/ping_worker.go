package worker

import (
	"context"
	"log"
	"time"

	"tlacuache-backend/config"
	"tlacuache-backend/models"
	"tlacuache-backend/mq"

	probing "github.com/prometheus-community/pro-bing"
	"go.mongodb.org/mongo-driver/mongo"
)

func StartL2LMonitor(ctx context.Context, cfg *config.Config, mongoDB *mongo.Database, publisher *mq.Publisher) {
	collection := mongoDB.Collection("ping_logs")

	for _, enlace := range cfg.EnlacesL2L {
		if !enlace.Activo {
			continue
		}
		go monitorSingleEnlace(ctx, enlace, collection, publisher)
	}
}

func monitorSingleEnlace(ctx context.Context, enlace config.EnlaceL2L, col *mongo.Collection, pub *mq.Publisher) {
	intervalo := time.Duration(enlace.IntervaloPingSegundos) * time.Second
	if intervalo <= 0 {
		intervalo = 30 * time.Second
	}

	ticker := time.NewTicker(intervalo)
	defer ticker.Stop()

	log.Printf("[Monitor L2L] Iniciando monitoreo para %s (Local: %s | Remoto: %s) cada %v",
		enlace.Nombre, enlace.ExtremoLocal.IP, enlace.ExtremoRemoto.IP, intervalo)

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			go pingAndRecord(enlace.ID, "LOCAL", enlace.ExtremoLocal.IP, col, pub)
			go pingAndRecord(enlace.ID, "REMOTO", enlace.ExtremoRemoto.IP, col, pub)
		}
	}
}

func pingAndRecord(enlaceID, extremo, ip string, col *mongo.Collection, pub *mq.Publisher) {
	pinger, err := probing.NewPinger(ip)
	if err != nil {
		log.Printf("[Monitor L2L] Error creando pinger para %s (%s): %v", enlaceID, ip, err)
		return
	}
	pinger.Count = 3
	pinger.Timeout = 4 * time.Second
	pinger.SetPrivileged(true) // Requiere CAP_NET_RAW o root (se configurará en systemd)

	err = pinger.Run()
	var registro models.PingLog
	registro.Timestamp = time.Now()
	registro.Metadata.EnlaceID = enlaceID
	registro.Metadata.Extremo = extremo
	registro.Metadata.IP = ip

	if err != nil {
		registro.Alcanzable = false
		registro.PaquetesLoss = 100
		registro.LatenciaMs = -1
	} else {
		stats := pinger.Statistics()
		registro.PaquetesLoss = stats.PacketLoss
		if stats.PacketsRecv > 0 {
			registro.Alcanzable = true
			registro.LatenciaMs = float64(stats.AvgRtt.Microseconds()) / 1000.0
		} else {
			registro.Alcanzable = false
			registro.LatenciaMs = -1
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if _, err := col.InsertOne(ctx, registro); err != nil {
		log.Printf("[Monitor L2L] Error guardando métrica en MongoDB: %v", err)
	}

	// Si el extremo no responde (100% packet loss), emitir alerta a RabbitMQ
	if !registro.Alcanzable {
		pub.PublishEvent("tlacuache.l2l.caida", map[string]interface{}{
			"enlace_id": enlaceID,
			"extremo":   extremo,
			"ip":        ip,
			"timestamp": registro.Timestamp,
			"mensaje":   "Extremo L2L no responde a ICMP Ping",
		})
	}
}