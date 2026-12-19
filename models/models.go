package models

import "time"

// AtencionServicio representa un registro de incidente en un Servicio de Internet o Enlace L2L
type AtencionServicio struct {
	ID                      int        `json:"id"`
	TipoRecurso             string     `json:"tipo_recurso"` // "INTERNET" o "L2L"
	RecursoID               string     `json:"recurso_id"`
	Fecha                   time.Time  `json:"fecha"`
	Reporte                 string     `json:"reporte"`
	Interrupcion            time.Time  `json:"interrupcion"`
	Restablecimiento        *time.Time `json:"restablecimiento"`
	MinutosInterrupcion     float64    `json:"minutos_interrupcion"`
	TiempoTotalInterrupcion string     `json:"tiempo_total_interrupcion"`
	Observaciones           string     `json:"observaciones"` // Técnico-administrativo interno
	Notas                   string     `json:"notas"`         // Información para población del instituto
	Status                  string     `json:"status"`        // Abierto, En Proceso, En Validación, Resuelto, Cancelado
	CreadoPor               string     `json:"creado_por"`
	ActualizadoEn           time.Time  `json:"actualizado_en"`
}

// ReinicioL2L representa el intento de desbloqueo de equipo en el lado del Instituto
type ReinicioL2L struct {
	ID                     int       `json:"id"`
	EnlaceID               string    `json:"enlace_id"`
	FechaIntento           time.Time `json:"fecha_intento"`
	ReportadoPor           string    `json:"reportado_por"`
	CentroAtencion         string    `json:"centro_atencion"`
	RecuperoServicio       bool      `json:"recupero_servicio"`
	ComentariosAdicionales string    `json:"comentarios_adicionales"`
	RegistradoPor          string    `json:"registrado_por"`
}

// PingLog representa una medición de ping almacenada en MongoDB Timeseries
type PingLog struct {
	Timestamp time.Time `bson:"timestamp" json:"timestamp"`
	Metadata  struct {
		EnlaceID string `bson:"enlace_id" json:"enlace_id"`
		Extremo  string `bson:"extremo" json:"extremo"` // "LOCAL" o "REMOTO"
		IP       string `bson:"ip" json:"ip"`
	} `bson:"metadata" json:"metadata"`
	LatenciaMs   float64 `bson:"latencia_ms" json:"latencia_ms"`
	PaquetesLoss float64 `bson:"paquetes_loss" json:"paquetes_loss"`
	Alcanzable   bool    `bson:"alcanzable" json:"alcanzable"`
}