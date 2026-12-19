package handlers

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"tlacuache-backend/config"
	"tlacuache-backend/database"
	"tlacuache-backend/models"
	"tlacuache-backend/mq"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgconn"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo/options"
)

type Handler struct {
	Cfg *config.Config
	DB  *database.DBConnections
	MQ  *mq.Publisher
}

// GetConfig expone la configuración dinámica al frontend Angular
func (h *Handler) GetConfig(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"app":                h.Cfg.App,
		"servicios_internet": h.Cfg.ServiciosInternet,
		"enlaces_l2l":        h.Cfg.EnlacesL2L,
	})
}

// GetResumen devuelve indicadores ejecutivos para la pantalla principal
func (h *Handler) GetResumen(c *gin.Context) {
	ctx := c.Request.Context()

	var incidentesActivos int
	var incidentesResueltosMes int
	var totalReiniciosMes int

	_ = h.DB.PG.QueryRow(ctx, `SELECT COUNT(*) FROM tlacuache.atenciones_servicio WHERE status NOT IN ('Resuelto', 'Cancelado')`).Scan(&incidentesActivos)
	_ = h.DB.PG.QueryRow(ctx, `SELECT COUNT(*) FROM tlacuache.atenciones_servicio WHERE status = 'Resuelto' AND fecha_registro >= date_trunc('month', NOW())`).Scan(&incidentesResueltosMes)
	_ = h.DB.PG.QueryRow(ctx, `SELECT COUNT(*) FROM tlacuache.reinicios_l2l WHERE fecha_intento >= date_trunc('month', NOW())`).Scan(&totalReiniciosMes)

	c.JSON(http.StatusOK, gin.H{
		"total_servicios_internet": len(h.Cfg.ServiciosInternet),
		"total_enlaces_l2l":        len(h.Cfg.EnlacesL2L),
		"incidentes_activos":       incidentesActivos,
		"incidentes_resueltos_mes": incidentesResueltosMes,
		"reinicios_l2l_mes":        totalReiniciosMes,
	})
}

// GetAtencionesPorRecurso lista el historial y evalúa si se puede agregar un nuevo incidente
func (h *Handler) GetAtencionesPorRecurso(c *gin.Context) {
	recursoID := c.Param("recursoId")
	ctx := c.Request.Context()

	rows, err := h.DB.PG.Query(ctx, `
		SELECT id, tipo_recurso, recurso_id, fecha, reporte, interrupcion, restablecimiento,
		       minutos_interrupcion, tiempo_total_interrupcion, COALESCE(observaciones, ''),
		       COALESCE(notas, ''), status, COALESCE(creado_por, ''), actualizado_en
		FROM tlacuache.vw_atenciones_servicio
		WHERE recurso_id = $1
		ORDER BY fecha DESC
	`, recursoID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error consultando atenciones: " + err.Error()})
		return
	}
	defer rows.Close()

	lista := []models.AtencionServicio{}
	puedeCrearNuevo := true

	for rows.Next() {
		var a models.AtencionServicio
		err := rows.Scan(
			&a.ID, &a.TipoRecurso, &a.RecursoID, &a.Fecha, &a.Reporte, &a.Interrupcion,
			&a.Restablecimiento, &a.MinutosInterrupcion, &a.TiempoTotalInterrupcion,
			&a.Observaciones, &a.Notas, &a.Status, &a.CreadoPor, &a.ActualizadoEn,
		)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Error leyendo fila: " + err.Error()})
			return
		}
		// Regla de negocio: si hay al menos uno que no esté Resuelto ni Cancelado, bloquear creación
		if a.Status != "Resuelto" && a.Status != "Cancelado" {
			puedeCrearNuevo = false
		}
		lista = append(lista, a)
	}

	c.JSON(http.StatusOK, gin.H{
		"puede_crear_nuevo": puedeCrearNuevo,
		"atenciones":        lista,
	})
}

// CreateAtencion registra un nuevo reporte si no existen incidentes abiertos para el recurso
func (h *Handler) CreateAtencion(c *gin.Context) {
	var req models.AtencionServicio
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Datos inválidos: " + err.Error()})
		return
	}

	ctx := c.Request.Context()
	if req.Fecha.IsZero() {
		req.Fecha = time.Now()
	}
	if req.Status == "" {
		req.Status = "Abierto"
	}

	var newID int
	err := h.DB.PG.QueryRow(ctx, `
		INSERT INTO tlacuache.atenciones_servicio
		(tipo_recurso, recurso_id, fecha_registro, numero_reporte, fecha_interrupcion, fecha_restablecimiento, observaciones, notas, status, creado_por)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		RETURNING id
	`, req.TipoRecurso, req.RecursoID, req.Fecha, req.Reporte, req.Interrupcion, req.Restablecimiento,
		req.Observaciones, req.Notas, req.Status, req.CreadoPor).Scan(&newID)

	if err != nil {
		var pgErr *pgconn.PgError
		// Código 23505 = unique_violation (disparado por nuestro índice parcial si hay un ticket abierto)
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			c.JSON(http.StatusConflict, gin.H{
				"error": "No se puede registrar un nuevo incidente mientras exista otro reporte activo (no Resuelto ni Cancelado) para este servicio/enlace.",
			})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error guardando atención: " + err.Error()})
		return
	}

	h.MQ.PublishEvent("tlacuache.atencion.creada", gin.H{
		"id":         newID,
		"recurso_id": req.RecursoID,
		"reporte":    req.Reporte,
		"status":     req.Status,
	})

	c.JSON(http.StatusCreated, gin.H{"id": newID, "mensaje": "Atención registrada correctamente"})
}

// UpdateAtencion actualiza los detalles o cierra un reporte
func (h *Handler) UpdateAtencion(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ID inválido"})
		return
	}

	var req models.AtencionServicio
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Datos inválidos: " + err.Error()})
		return
	}

	ctx := c.Request.Context()
	cmdTag, err := h.DB.PG.Exec(ctx, `
		UPDATE tlacuache.atenciones_servicio
		SET fecha_registro = COALESCE($1, fecha_registro),
		    numero_reporte = $2,
		    fecha_interrupcion = $3,
		    fecha_restablecimiento = $4,
		    observaciones = $5,
		    notas = $6,
		    status = $7,
		    actualizado_en = NOW()
		WHERE id = $8
	`, func() *time.Time {
		if req.Fecha.IsZero() {
			return nil
		}
		return &req.Fecha
	}(), req.Reporte, req.Interrupcion, req.Restablecimiento, req.Observaciones, req.Notas, req.Status, id)

	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			c.JSON(http.StatusConflict, gin.H{
				"error": "Ya existe otro incidente abierto para este recurso. Ciérralo antes de reabrir este.",
			})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error actualizando atención: " + err.Error()})
		return
	}

	if cmdTag.RowsAffected() == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "Atención no encontrada"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"mensaje": "Atención actualizada correctamente"})
}

// GetMonitoreoL2L devuelve las métricas de ping de ambos extremos desde MongoDB
func (h *Handler) GetMonitoreoL2L(c *gin.Context) {
	enlaceID := c.Param("enlaceId")
	horasStr := c.DefaultQuery("horas", "6")
	horas, _ := strconv.Atoi(horasStr)
	if horas <= 0 {
		horas = 6
	}

	desde := time.Now().Add(-time.Duration(horas) * time.Hour)
	col := h.DB.Mongo.Collection("ping_logs")

	filter := bson.M{
		"metadata.enlace_id": enlaceID,
		"timestamp":          bson.M{"$gte": desde},
	}
	opts := options.Find().SetSort(bson.D{{Key: "timestamp", Value: 1}})

	cursor, err := col.Find(c.Request.Context(), filter, opts)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error consultando métricas de ping: " + err.Error()})
		return
	}
	defer cursor.Close(c.Request.Context())

	var logs []models.PingLog
	if err := cursor.All(c.Request.Context(), &logs); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error decodificando métricas: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, logs)
}

// GetReiniciosL2L lista el historial de reinicios del equipo en el lado del Instituto
func (h *Handler) GetReiniciosL2L(c *gin.Context) {
	enlaceID := c.Param("enlaceId")
	rows, err := h.DB.PG.Query(c.Request.Context(), `
		SELECT id, enlace_id, fecha_intento, reportado_por, centro_atencion,
		       recupero_servicio, COALESCE(comentarios_adicionales, ''), COALESCE(registrado_por, '')
		FROM tlacuache.reinicios_l2l
		WHERE enlace_id = $1
		ORDER BY fecha_intento DESC
	`, enlaceID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error consultando reinicios: " + err.Error()})
		return
	}
	defer rows.Close()

	lista := []models.ReinicioL2L{}
	for rows.Next() {
		var r models.ReinicioL2L
		if err := rows.Scan(&r.ID, &r.EnlaceID, &r.FechaIntento, &r.ReportadoPor,
			&r.CentroAtencion, &r.RecuperoServicio, &r.ComentariosAdicionales, &r.RegistradoPor); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		lista = append(lista, r)
	}

	c.JSON(http.StatusOK, lista)
}

// CreateReinicioL2L registra un nuevo intento de reinicio de equipo L2L
func (h *Handler) CreateReinicioL2L(c *gin.Context) {
	var req models.ReinicioL2L
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Datos inválidos: " + err.Error()})
		return
	}
	if req.FechaIntento.IsZero() {
		req.FechaIntento = time.Now()
	}

	var newID int
	err := h.DB.PG.QueryRow(c.Request.Context(), `
		INSERT INTO tlacuache.reinicios_l2l
		(enlace_id, fecha_intento, reportado_por, centro_atencion, recupero_servicio, comentarios_adicionales, registrado_por)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id
	`, req.EnlaceID, req.FechaIntento, req.ReportadoPor, req.CentroAtencion,
		req.RecuperoServicio, req.ComentariosAdicionales, req.RegistradoPor).Scan(&newID)

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error registrando reinicio: " + err.Error()})
		return
	}

	h.MQ.PublishEvent("tlacuache.l2l.reinicio", gin.H{
		"id":                newID,
		"enlace_id":         req.EnlaceID,
		"recupero_servicio": req.RecuperoServicio,
		"reportado_por":     req.ReportadoPor,
	})

	c.JSON(http.StatusCreated, gin.H{"id": newID, "mensaje": "Intento de reinicio registrado"})
}

// UpdateReinicioL2L modifica un intento de reinicio de equipo L2L existente
func (h *Handler) UpdateReinicioL2L(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ID inválido"})
		return
	}

	var req models.ReinicioL2L
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Datos inválidos: " + err.Error()})
		return
	}
	if req.FechaIntento.IsZero() {
		req.FechaIntento = time.Now()
	}

	cmdTag, err := h.DB.PG.Exec(c.Request.Context(), `
		UPDATE tlacuache.reinicios_l2l
		SET fecha_intento = $1,
		    reportado_por = $2,
		    centro_atencion = $3,
		    recupero_servicio = $4,
		    comentarios_adicionales = $5,
		    registrado_por = $6
		WHERE id = $7
	`, req.FechaIntento, req.ReportadoPor, req.CentroAtencion,
		req.RecuperoServicio, req.ComentariosAdicionales, req.RegistradoPor, id)

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error actualizando reinicio: " + err.Error()})
		return
	}

	if cmdTag.RowsAffected() == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "Registro de reinicio no encontrado"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"mensaje": "Intento de reinicio actualizado correctamente"})
}