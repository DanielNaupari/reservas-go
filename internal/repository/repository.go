// Package repository contiene las consultas SQL sobre servicios y reservas.
// No aplica reglas de negocio: eso es responsabilidad del paquete service.
package repository

import (
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/DanielNaupari/reservas-go/internal/db"
	"github.com/DanielNaupari/reservas-go/internal/models"
)

// ErrNoEncontrado se devuelve cuando el registro buscado no existe
// (o, al cancelar, cuando la reserva no existe o ya estaba cancelada).
var ErrNoEncontrado = errors.New("registro no encontrado")

// Repositorio agrupa el acceso a datos de la aplicación.
type Repositorio struct {
	db *sql.DB
}

// Nuevo crea un repositorio sobre una conexión abierta.
func Nuevo(conexion *sql.DB) *Repositorio {
	return &Repositorio{db: conexion}
}

// ListarServicios devuelve todos los servicios ordenados por nombre.
func (r *Repositorio) ListarServicios() ([]models.Servicio, error) {
	filas, err := r.db.Query(
		"SELECT id, nombre, duracion_min, precio FROM servicios ORDER BY nombre",
	)
	if err != nil {
		return nil, fmt.Errorf("listar servicios: %w", err)
	}
	defer filas.Close()

	var servicios []models.Servicio
	for filas.Next() {
		var s models.Servicio
		if err := filas.Scan(&s.ID, &s.Nombre, &s.DuracionMin, &s.Precio); err != nil {
			return nil, fmt.Errorf("leer servicio: %w", err)
		}
		servicios = append(servicios, s)
	}
	return servicios, filas.Err()
}

// ObtenerServicio devuelve el servicio con el id indicado o ErrNoEncontrado.
func (r *Repositorio) ObtenerServicio(id int64) (models.Servicio, error) {
	var s models.Servicio
	err := r.db.QueryRow(
		"SELECT id, nombre, duracion_min, precio FROM servicios WHERE id = ?", id,
	).Scan(&s.ID, &s.Nombre, &s.DuracionMin, &s.Precio)
	if errors.Is(err, sql.ErrNoRows) {
		return s, ErrNoEncontrado
	}
	if err != nil {
		return s, fmt.Errorf("obtener servicio %d: %w", id, err)
	}
	return s, nil
}

// CrearReserva inserta la reserva como activa y devuelve su id.
// No comprueba solapamientos ni horario: eso lo hace la capa de servicio antes de llamar aquí.
func (r *Repositorio) CrearReserva(res models.Reserva) (int64, error) {
	resultado, err := r.db.Exec(
		`INSERT INTO reservas (cliente_nombre, cliente_telefono, servicio_id, inicio, estado)
		 VALUES (?, ?, ?, ?, ?)`,
		res.ClienteNombre, res.ClienteTelefono, res.ServicioID,
		res.Inicio.Format(db.FormatoFecha), models.EstadoActiva,
	)
	if err != nil {
		return 0, fmt.Errorf("crear reserva: %w", err)
	}
	return resultado.LastInsertId()
}

// ListarReservasDia devuelve las reservas (activas y canceladas) del día indicado,
// ordenadas por hora de inicio y con su Servicio cargado.
func (r *Repositorio) ListarReservasDia(dia time.Time) ([]models.Reserva, error) {
	inicioDia := time.Date(dia.Year(), dia.Month(), dia.Day(), 0, 0, 0, 0, dia.Location())
	finDia := inicioDia.AddDate(0, 0, 1)

	filas, err := r.db.Query(
		`SELECT r.id, r.cliente_nombre, r.cliente_telefono, r.servicio_id, r.inicio, r.estado,
		        s.id, s.nombre, s.duracion_min, s.precio
		   FROM reservas r
		   JOIN servicios s ON s.id = r.servicio_id
		  WHERE r.inicio >= ? AND r.inicio < ?
		  ORDER BY r.inicio`,
		inicioDia.Format(db.FormatoFecha), finDia.Format(db.FormatoFecha),
	)
	if err != nil {
		return nil, fmt.Errorf("listar reservas del día: %w", err)
	}
	defer filas.Close()

	var reservas []models.Reserva
	for filas.Next() {
		var (
			res    models.Reserva
			s      models.Servicio
			inicio string
		)
		if err := filas.Scan(
			&res.ID, &res.ClienteNombre, &res.ClienteTelefono, &res.ServicioID, &inicio, &res.Estado,
			&s.ID, &s.Nombre, &s.DuracionMin, &s.Precio,
		); err != nil {
			return nil, fmt.Errorf("leer reserva: %w", err)
		}
		res.Inicio, err = time.ParseInLocation(db.FormatoFecha, inicio, dia.Location())
		if err != nil {
			return nil, fmt.Errorf("fecha inválida en reserva %d: %w", res.ID, err)
		}
		res.Servicio = &s
		reservas = append(reservas, res)
	}
	return reservas, filas.Err()
}

// CancelarReserva marca como cancelada una reserva activa.
// Devuelve ErrNoEncontrado si no existe o ya estaba cancelada.
func (r *Repositorio) CancelarReserva(id int64) error {
	resultado, err := r.db.Exec(
		"UPDATE reservas SET estado = ? WHERE id = ? AND estado = ?",
		models.EstadoCancelada, id, models.EstadoActiva,
	)
	if err != nil {
		return fmt.Errorf("cancelar reserva %d: %w", id, err)
	}
	afectadas, err := resultado.RowsAffected()
	if err != nil {
		return fmt.Errorf("cancelar reserva %d: %w", id, err)
	}
	if afectadas == 0 {
		return ErrNoEncontrado
	}
	return nil
}
