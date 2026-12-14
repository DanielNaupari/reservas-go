// Package handlers expone la aplicación por HTTP y renderiza las vistas HTML.
package handlers

import (
	"errors"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"path/filepath"
	"strconv"
	"time"
	"unicode"

	"github.com/DanielNaupari/reservas-go/internal/models"
	"github.com/DanielNaupari/reservas-go/internal/repository"
	"github.com/DanielNaupari/reservas-go/internal/service"
)

const (
	formatoDia  = "2006-01-02"
	formatoHora = "15:04"
)

// Handlers agrupa las dependencias que necesitan las rutas.
type Handlers struct {
	repo       *repository.Repositorio
	reservas   *service.ReservaService
	plantillas map[string]*template.Template
}

// Nuevo carga las plantillas de dirPlantillas y crea los handlers.
func Nuevo(repo *repository.Repositorio, reservas *service.ReservaService, dirPlantillas string) (*Handlers, error) {
	funciones := template.FuncMap{
		"precio": func(p float64) string { return fmt.Sprintf("%.2f €", p) },
		"hora":   func(t time.Time) string { return t.Format(formatoHora) },
		"fecha":  func(t time.Time) string { return t.Format("02/01/2006") },
	}

	plantillas := make(map[string]*template.Template)
	for _, pagina := range []string{"inicio.html", "nueva_reserva.html", "reservas.html"} {
		t, err := template.New("layout.html").Funcs(funciones).ParseFiles(
			filepath.Join(dirPlantillas, "layout.html"),
			filepath.Join(dirPlantillas, pagina),
		)
		if err != nil {
			return nil, fmt.Errorf("cargar plantilla %s: %w", pagina, err)
		}
		plantillas[pagina] = t
	}
	return &Handlers{repo: repo, reservas: reservas, plantillas: plantillas}, nil
}

// Rutas registra todas las rutas de la aplicación.
func (h *Handlers) Rutas() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", h.inicio)
	mux.HandleFunc("GET /reservas/nueva", h.formularioReserva)
	mux.HandleFunc("POST /reservas", h.crearReserva)
	mux.HandleFunc("GET /reservas", h.listarReservas)
	mux.HandleFunc("POST /reservas/{id}/cancelar", h.cancelarReserva)
	return mux
}

// inicio muestra la lista de servicios (RF1).
func (h *Handlers) inicio(w http.ResponseWriter, r *http.Request) {
	servicios, err := h.repo.ListarServicios()
	if err != nil {
		h.errorInterno(w, err)
		return
	}
	h.render(w, http.StatusOK, "inicio.html", map[string]any{
		"Servicios": servicios,
	})
}

// datosFormulario son los valores que se muestran en el formulario de reserva.
type datosFormulario struct {
	Servicios  []models.Servicio
	ServicioID int64
	Nombre     string
	Telefono   string
	Fecha      string
	Hora       string
	Hoy        string // fecha mínima del selector (no se puede reservar en el pasado)
	Error      string
}

// formularioReserva muestra el formulario vacío; admite ?servicio=ID para preseleccionarlo.
func (h *Handlers) formularioReserva(w http.ResponseWriter, r *http.Request) {
	servicios, err := h.repo.ListarServicios()
	if err != nil {
		h.errorInterno(w, err)
		return
	}
	servicioID, _ := strconv.ParseInt(r.URL.Query().Get("servicio"), 10, 64)
	h.render(w, http.StatusOK, "nueva_reserva.html", datosFormulario{
		Servicios:  servicios,
		ServicioID: servicioID,
		Fecha:      time.Now().Format(formatoDia),
		Hoy:        time.Now().Format(formatoDia),
	})
}

// crearReserva procesa el formulario (RF2, RF3, RF4).
// Si hay un error de negocio vuelve a mostrar el formulario con los datos introducidos.
func (h *Handlers) crearReserva(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "formulario inválido", http.StatusBadRequest)
		return
	}
	form := datosFormulario{
		Nombre:   r.PostFormValue("nombre"),
		Telefono: r.PostFormValue("telefono"),
		Fecha:    r.PostFormValue("fecha"),
		Hora:     r.PostFormValue("hora"),
	}
	form.ServicioID, _ = strconv.ParseInt(r.PostFormValue("servicio"), 10, 64)

	sol := service.SolicitudReserva{
		ClienteNombre:   form.Nombre,
		ClienteTelefono: form.Telefono,
		ServicioID:      form.ServicioID,
	}
	var err error
	if form.Fecha != "" && form.Hora != "" {
		sol.Inicio, err = time.ParseInLocation(formatoDia+" "+formatoHora, form.Fecha+" "+form.Hora, time.Local)
		if err != nil {
			form.Error = "La fecha u hora no tienen un formato válido."
			h.mostrarFormularioConError(w, form)
			return
		}
	}

	_, err = h.reservas.CrearReserva(sol)
	switch {
	case err == nil:
		http.Redirect(w, r, "/reservas?fecha="+form.Fecha+"&ok=creada", http.StatusSeeOther)
	case errors.Is(err, service.ErrDatosInvalidos),
		errors.Is(err, service.ErrServicioNoExiste),
		errors.Is(err, service.ErrFueraDeHorario),
		errors.Is(err, service.ErrSolapamiento),
		errors.Is(err, service.ErrFechaPasada):
		form.Error = mensajeUsuario(err)
		h.mostrarFormularioConError(w, form)
	default:
		h.errorInterno(w, err)
	}
}

func (h *Handlers) mostrarFormularioConError(w http.ResponseWriter, form datosFormulario) {
	servicios, err := h.repo.ListarServicios()
	if err != nil {
		h.errorInterno(w, err)
		return
	}
	form.Servicios = servicios
	form.Hoy = time.Now().Format(formatoDia)
	h.render(w, http.StatusUnprocessableEntity, "nueva_reserva.html", form)
}

// listarReservas muestra las reservas del día elegido; por defecto, hoy (RF5).
func (h *Handlers) listarReservas(w http.ResponseWriter, r *http.Request) {
	dia := time.Now()
	if f := r.URL.Query().Get("fecha"); f != "" {
		parsed, err := time.ParseInLocation(formatoDia, f, time.Local)
		if err != nil {
			http.Error(w, "fecha inválida, usa el formato AAAA-MM-DD", http.StatusBadRequest)
			return
		}
		dia = parsed
	}

	reservas, err := h.repo.ListarReservasDia(dia)
	if err != nil {
		h.errorInterno(w, err)
		return
	}

	var aviso string
	switch r.URL.Query().Get("ok") {
	case "creada":
		aviso = "Reserva creada correctamente."
	case "cancelada":
		aviso = "Reserva cancelada."
	}

	h.render(w, http.StatusOK, "reservas.html", map[string]any{
		"Dia":      dia,
		"Fecha":    dia.Format(formatoDia),
		"Reservas": reservas,
		"Aviso":    aviso,
	})
}

// cancelarReserva cancela una reserva y vuelve al listado del mismo día (RF6).
func (h *Handlers) cancelarReserva(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "id de reserva inválido", http.StatusBadRequest)
		return
	}

	err = h.repo.CancelarReserva(id)
	if errors.Is(err, repository.ErrNoEncontrado) {
		http.Error(w, "la reserva no existe o ya estaba cancelada", http.StatusNotFound)
		return
	}
	if err != nil {
		h.errorInterno(w, err)
		return
	}

	fecha := r.PostFormValue("fecha")
	if _, err := time.Parse(formatoDia, fecha); err != nil {
		fecha = time.Now().Format(formatoDia)
	}
	http.Redirect(w, r, "/reservas?fecha="+fecha+"&ok=cancelada", http.StatusSeeOther)
}

// mensajeUsuario traduce un error de negocio al texto que ve el usuario.
func mensajeUsuario(err error) string {
	runas := []rune(err.Error())
	if len(runas) == 0 {
		return "No se pudo crear la reserva."
	}
	// Primera letra en mayúscula para mostrarlo como frase.
	runas[0] = unicode.ToUpper(runas[0])
	return string(runas) + "."
}

func (h *Handlers) render(w http.ResponseWriter, estado int, pagina string, datos any) {
	t, ok := h.plantillas[pagina]
	if !ok {
		h.errorInterno(w, fmt.Errorf("plantilla %s no cargada", pagina))
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(estado)
	if err := t.ExecuteTemplate(w, "layout.html", datos); err != nil {
		log.Printf("error al renderizar %s: %v", pagina, err)
	}
}

func (h *Handlers) errorInterno(w http.ResponseWriter, err error) {
	log.Printf("error interno: %v", err)
	http.Error(w, "Error interno del servidor", http.StatusInternalServerError)
}
