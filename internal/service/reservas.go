// Package service contiene la lógica de negocio de las reservas:
// validación de datos, horario de apertura y control de solapamientos.
package service

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/DanielNaupari/reservas-go/internal/models"
	"github.com/DanielNaupari/reservas-go/internal/repository"
)

// Horario de apertura: lunes a sábado de 9:00 a 18:00.
const (
	HoraApertura = 9
	HoraCierre   = 18
)

// Errores de negocio. Los handlers los usan para mostrar un mensaje adecuado.
var (
	ErrDatosInvalidos   = errors.New("datos de la reserva incompletos o inválidos")
	ErrServicioNoExiste = errors.New("el servicio seleccionado no existe")
	ErrFueraDeHorario   = errors.New("la reserva está fuera del horario de apertura")
	ErrSolapamiento     = errors.New("ya existe una reserva en ese horario")
	ErrFechaPasada      = errors.New("no se puede reservar en una fecha u hora pasada")
)

// Almacen es lo que el servicio necesita del repositorio.
// Al ser una interfaz, en las pruebas se puede sustituir por un doble en memoria.
type Almacen interface {
	ObtenerServicio(id int64) (models.Servicio, error)
	ListarReservasDia(dia time.Time) ([]models.Reserva, error)
	CrearReserva(res models.Reserva) (int64, error)
}

// ReservaService aplica las reglas de negocio antes de guardar reservas.
type ReservaService struct {
	almacen Almacen
	// mu serializa la creación de reservas: comprobar solapamiento e insertar
	// debe ser atómico para que dos peticiones simultáneas no ocupen el mismo hueco.
	mu sync.Mutex
	// ahora devuelve la hora actual. Es un campo para poder fijar el reloj en las pruebas.
	ahora func() time.Time
}

// NuevoReservaService crea el servicio sobre un almacén (normalmente *repository.Repositorio).
func NuevoReservaService(almacen Almacen) *ReservaService {
	return &ReservaService{almacen: almacen, ahora: time.Now}
}

// ConReloj sustituye el reloj del servicio (útil en pruebas) y devuelve el propio servicio.
func (s *ReservaService) ConReloj(ahora func() time.Time) *ReservaService {
	s.ahora = ahora
	return s
}

// SolicitudReserva son los datos que envía el cliente para reservar.
type SolicitudReserva struct {
	ClienteNombre   string
	ClienteTelefono string
	ServicioID      int64
	Inicio          time.Time
}

// CrearReserva valida la solicitud y, si cumple todas las reglas, la guarda.
// Devuelve el id de la nueva reserva o uno de los errores de negocio
// (envueltos con detalle; se pueden comprobar con errors.Is).
func (s *ReservaService) CrearReserva(sol SolicitudReserva) (int64, error) {
	sol.ClienteNombre = strings.TrimSpace(sol.ClienteNombre)
	sol.ClienteTelefono = strings.TrimSpace(sol.ClienteTelefono)

	if err := validarDatos(sol); err != nil {
		return 0, err
	}
	if sol.Inicio.Before(s.ahora()) {
		return 0, ErrFechaPasada
	}

	servicio, err := s.almacen.ObtenerServicio(sol.ServicioID)
	if errors.Is(err, repository.ErrNoEncontrado) {
		return 0, ErrServicioNoExiste
	}
	if err != nil {
		return 0, err
	}

	fin := sol.Inicio.Add(time.Duration(servicio.DuracionMin) * time.Minute)
	if err := validarHorario(sol.Inicio, fin); err != nil {
		return 0, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if err := s.comprobarSolapamiento(sol.Inicio, fin); err != nil {
		return 0, err
	}

	return s.almacen.CrearReserva(models.Reserva{
		ClienteNombre:   sol.ClienteNombre,
		ClienteTelefono: sol.ClienteTelefono,
		ServicioID:      servicio.ID,
		Inicio:          sol.Inicio,
	})
}

// validarDatos comprueba que estén todos los campos obligatorios.
func validarDatos(sol SolicitudReserva) error {
	var faltan []string
	if sol.ClienteNombre == "" {
		faltan = append(faltan, "nombre")
	}
	if sol.ClienteTelefono == "" {
		faltan = append(faltan, "teléfono")
	}
	if sol.ServicioID <= 0 {
		faltan = append(faltan, "servicio")
	}
	if sol.Inicio.IsZero() {
		faltan = append(faltan, "fecha y hora")
	}
	if len(faltan) > 0 {
		return fmt.Errorf("%w: falta %s", ErrDatosInvalidos, strings.Join(faltan, ", "))
	}
	return nil
}

// validarHorario comprueba que la cita sea de lunes a sábado, empiece a las 9:00
// o después y termine a las 18:00 como máximo.
func validarHorario(inicio, fin time.Time) error {
	if inicio.Weekday() == time.Sunday {
		return fmt.Errorf("%w: los domingos está cerrado", ErrFueraDeHorario)
	}
	apertura := time.Date(inicio.Year(), inicio.Month(), inicio.Day(), HoraApertura, 0, 0, 0, inicio.Location())
	cierre := time.Date(inicio.Year(), inicio.Month(), inicio.Day(), HoraCierre, 0, 0, 0, inicio.Location())

	if inicio.Before(apertura) {
		return fmt.Errorf("%w: se abre a las %d:00", ErrFueraDeHorario, HoraApertura)
	}
	if fin.After(cierre) {
		return fmt.Errorf("%w: la cita terminaría a las %s y se cierra a las %d:00",
			ErrFueraDeHorario, fin.Format("15:04"), HoraCierre)
	}
	return nil
}

// comprobarSolapamiento devuelve ErrSolapamiento si el intervalo [inicio, fin)
// coincide con alguna reserva activa del mismo día.
func (s *ReservaService) comprobarSolapamiento(inicio, fin time.Time) error {
	reservas, err := s.almacen.ListarReservasDia(inicio)
	if err != nil {
		return err
	}
	for _, r := range reservas {
		if r.Estado != models.EstadoActiva {
			continue
		}
		// Dos intervalos se solapan si cada uno empieza antes de que termine el otro.
		if inicio.Before(r.Fin()) && r.Inicio.Before(fin) {
			return fmt.Errorf("%w: ocupado de %s a %s",
				ErrSolapamiento, r.Inicio.Format("15:04"), r.Fin().Format("15:04"))
		}
	}
	return nil
}
