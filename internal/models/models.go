// Package models define las entidades del dominio de la peluquería.
package models

import "time"

// Estados posibles de una reserva.
const (
	EstadoActiva    = "activa"
	EstadoCancelada = "cancelada"
)

// Servicio es un servicio que ofrece la peluquería (corte, tinte, etc.).
type Servicio struct {
	ID          int64
	Nombre      string
	DuracionMin int
	Precio      float64
}

// Reserva es una cita de un cliente para un servicio en una fecha y hora.
type Reserva struct {
	ID              int64
	ClienteNombre   string
	ClienteTelefono string
	ServicioID      int64
	Inicio          time.Time
	Estado          string

	// Servicio se rellena al consultar reservas junto con su servicio (JOIN).
	Servicio *Servicio
}

// Fin devuelve la hora de finalización de la reserva según la duración del servicio.
// Requiere que Servicio esté cargado; si no, devuelve Inicio.
func (r Reserva) Fin() time.Time {
	if r.Servicio == nil {
		return r.Inicio
	}
	return r.Inicio.Add(time.Duration(r.Servicio.DuracionMin) * time.Minute)
}
