// Pruebas de integración HTTP (casos H01–H16 de docs/plan-pruebas.md, salvo H15).
//
// Cada prueba monta la aplicación completa —handlers, servicio y repositorio— sobre una
// base SQLite temporal y la ejercita con peticiones HTTP en memoria (httptest).
// El reloj del servicio está fijado en el lunes 2027-01-11 08:00 para que las reglas de
// "fecha pasada" no dependan del día de ejecución.
//
// H15 (/static/estilos.css) no se prueba aquí: los estáticos los sirve main.go, no
// handlers.Rutas(). Se cubre en las pruebas E2E.
package handlers_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/DanielNaupari/reservas-go/internal/db"
	"github.com/DanielNaupari/reservas-go/internal/handlers"
	"github.com/DanielNaupari/reservas-go/internal/models"
	"github.com/DanielNaupari/reservas-go/internal/repository"
	"github.com/DanielNaupari/reservas-go/internal/service"
)

// ---------------------------------------------------------------------------
// Entorno de prueba
// ---------------------------------------------------------------------------

const (
	lunes          = "2027-01-11"
	sabadoAnterior = "2027-01-09"
	domingo        = "2027-01-17"
)

var relojFijo = time.Date(2027, time.January, 11, 8, 0, 0, 0, time.Local)

type app struct {
	t       *testing.T
	repo    *repository.Repositorio
	handler http.Handler
}

func nuevaApp(t *testing.T) *app {
	t.Helper()
	conexion, err := db.Abrir(filepath.Join(t.TempDir(), "http.db"))
	if err != nil {
		t.Fatalf("abrir base de datos temporal: %v", err)
	}
	t.Cleanup(func() { conexion.Close() })

	repo := repository.Nuevo(conexion)
	svc := service.NuevoReservaService(repo).ConReloj(func() time.Time { return relojFijo })

	// Las pruebas se ejecutan desde internal/handlers; las plantillas están en la raíz.
	h, err := handlers.Nuevo(repo, svc, filepath.Join("..", "..", "templates"))
	if err != nil {
		t.Fatalf("cargar handlers: %v", err)
	}
	return &app{t: t, repo: repo, handler: h.Rutas()}
}

func (a *app) peticion(metodo, ruta string, form url.Values) *httptest.ResponseRecorder {
	a.t.Helper()
	var req *http.Request
	if form != nil {
		req = httptest.NewRequest(metodo, ruta, strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	} else {
		req = httptest.NewRequest(metodo, ruta, nil)
	}
	rec := httptest.NewRecorder()
	a.handler.ServeHTTP(rec, req)
	return rec
}

func (a *app) get(ruta string) *httptest.ResponseRecorder {
	return a.peticion(http.MethodGet, ruta, nil)
}

func (a *app) post(ruta string, form url.Values) *httptest.ResponseRecorder {
	return a.peticion(http.MethodPost, ruta, form)
}

func (a *app) servicio(nombre string) models.Servicio {
	a.t.Helper()
	servicios, err := a.repo.ListarServicios()
	if err != nil {
		a.t.Fatalf("listar servicios: %v", err)
	}
	for _, s := range servicios {
		if s.Nombre == nombre {
			return s
		}
	}
	a.t.Fatalf("no existe el servicio %q", nombre)
	return models.Servicio{}
}

// reservar guarda una reserva directamente en el repositorio (preparación de datos).
func (a *app) reservar(servicio, cliente, fecha, hora string) int64 {
	a.t.Helper()
	inicio, err := time.ParseInLocation("2006-01-02 15:04", fecha+" "+hora, time.Local)
	if err != nil {
		a.t.Fatalf("fecha de preparación inválida: %v", err)
	}
	id, err := a.repo.CrearReserva(models.Reserva{
		ClienteNombre: cliente, ClienteTelefono: "600111222",
		ServicioID: a.servicio(servicio).ID, Inicio: inicio,
	})
	if err != nil {
		a.t.Fatalf("preparar reserva: %v", err)
	}
	return id
}

func (a *app) reservasDel(fecha string) []models.Reserva {
	a.t.Helper()
	dia, _ := time.ParseInLocation("2006-01-02", fecha, time.Local)
	reservas, err := a.repo.ListarReservasDia(dia)
	if err != nil {
		a.t.Fatalf("listar reservas: %v", err)
	}
	return reservas
}

func formulario(servicioID int64, nombre, telefono, fecha, hora string) url.Values {
	return url.Values{
		"servicio": {fmt.Sprint(servicioID)},
		"nombre":   {nombre},
		"telefono": {telefono},
		"fecha":    {fecha},
		"hora":     {hora},
	}
}

// ---------------------------------------------------------------------------
// Aserciones
// ---------------------------------------------------------------------------

func estado(t *testing.T, rec *httptest.ResponseRecorder, esperado int) {
	t.Helper()
	if rec.Code != esperado {
		t.Fatalf("código HTTP = %d, se esperaba %d\ncuerpo:\n%s", rec.Code, esperado, recortar(rec.Body.String()))
	}
}

func contiene(t *testing.T, rec *httptest.ResponseRecorder, textos ...string) {
	t.Helper()
	cuerpo := rec.Body.String()
	for _, txt := range textos {
		if !strings.Contains(cuerpo, txt) {
			t.Errorf("la respuesta no contiene %q", txt)
		}
	}
}

func redirigeA(t *testing.T, rec *httptest.ResponseRecorder, destino string) {
	t.Helper()
	estado(t, rec, http.StatusSeeOther)
	if loc := rec.Header().Get("Location"); loc != destino {
		t.Errorf("Location = %q, se esperaba %q", loc, destino)
	}
}

func recortar(s string) string {
	if len(s) > 600 {
		return s[:600] + "…"
	}
	return s
}

// ---------------------------------------------------------------------------
// RF1 — servicios
// ---------------------------------------------------------------------------

// H01: la página de inicio lista los 5 servicios con duración y precio.
func TestH01_InicioListaServicios(t *testing.T) {
	a := nuevaApp(t)
	rec := a.get("/")

	estado(t, rec, http.StatusOK)
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Errorf("Content-Type = %q, se esperaba text/html", ct)
	}
	contiene(t, rec,
		"Corte de pelo", "30 min", "15.00 €",
		"Corte y barba", "45 min", "22.00 €",
		"Lavado y peinado", "12.00 €",
		"Tinte", "90 min", "45.00 €",
		"Mechas", "120 min", "60.00 €",
	)
}

// ---------------------------------------------------------------------------
// RF2 — crear reserva
// ---------------------------------------------------------------------------

// H02: el formulario llega con el servicio indicado en la URL ya seleccionado.
func TestH02_FormularioPreseleccionaServicio(t *testing.T) {
	a := nuevaApp(t)
	barba := a.servicio("Corte y barba")

	rec := a.get(fmt.Sprintf("/reservas/nueva?servicio=%d", barba.ID))

	estado(t, rec, http.StatusOK)
	seleccionado := regexp.MustCompile(`<option value="(\d+)"\s+selected>`).FindAllStringSubmatch(rec.Body.String(), -1)
	if len(seleccionado) != 1 || seleccionado[0][1] != fmt.Sprint(barba.ID) {
		t.Errorf("opciones seleccionadas = %v, se esperaba solo la %d (Corte y barba)", seleccionado, barba.ID)
	}
}

// H03: una reserva válida se guarda y redirige al listado de ese día con aviso.
func TestH03_CrearReservaValida(t *testing.T) {
	a := nuevaApp(t)
	corte := a.servicio("Corte de pelo")

	rec := a.post("/reservas", formulario(corte.ID, "Ana López", "600111222", lunes, "10:00"))

	redirigeA(t, rec, "/reservas?fecha="+lunes+"&ok=creada")
	reservas := a.reservasDel(lunes)
	if len(reservas) != 1 {
		t.Fatalf("reservas guardadas = %d, se esperaba 1", len(reservas))
	}
	r := reservas[0]
	if r.ClienteNombre != "Ana López" || r.ServicioID != corte.ID || r.Inicio.Format("15:04") != "10:00" {
		t.Errorf("reserva guardada = %+v, no coincide con el formulario", r)
	}
}

// H04, H05, H06, H07, H08: los rechazos devuelven 422, explican el motivo y
// conservan lo que el usuario escribió.
func TestH04aH08_RechazosMuestranMotivo(t *testing.T) {
	casos := []struct {
		id, descripcion string
		fecha, hora     string
		nombre          string
		preparar        bool // crear antes una reserva lunes 10:00–10:30
		mensajes        []string
	}{
		{id: "H04", descripcion: "solapamiento_RF3", fecha: lunes, hora: "10:15", nombre: "Pedro", preparar: true,
			mensajes: []string{"Ya existe una reserva en ese horario", "ocupado de 10:00 a 10:30"}},
		{id: "H05", descripcion: "domingo_RF4", fecha: domingo, hora: "10:00", nombre: "Pedro",
			mensajes: []string{"fuera del horario de apertura", "domingos está cerrado"}},
		{id: "H06", descripcion: "fecha_pasada_RF7", fecha: sabadoAnterior, hora: "10:00", nombre: "Pedro",
			mensajes: []string{"No se puede reservar en una fecha u hora pasada"}},
		{id: "H08", descripcion: "hora_mal_formada_RF2", fecha: lunes, hora: "25:99", nombre: "Pedro",
			mensajes: []string{"La fecha u hora no tienen un formato válido"}},
	}

	for _, c := range casos {
		t.Run(c.id+"_"+c.descripcion, func(t *testing.T) {
			a := nuevaApp(t)
			if c.preparar {
				a.reservar("Corte de pelo", "Cliente previo", lunes, "10:00")
			}
			antes := len(a.reservasDel(c.fecha))
			corte := a.servicio("Corte de pelo")

			rec := a.post("/reservas", formulario(corte.ID, c.nombre, "611222333", c.fecha, c.hora))

			estado(t, rec, http.StatusUnprocessableEntity)
			contiene(t, rec, c.mensajes...)
			// El formulario conserva lo escrito para no obligar a repetirlo.
			contiene(t, rec, `value="`+c.nombre+`"`, `value="611222333"`, `value="`+c.fecha+`"`)
			if despues := len(a.reservasDel(c.fecha)); despues != antes {
				t.Errorf("reservas del día: %d antes, %d después; no debe guardarse nada", antes, despues)
			}
		})
	}

	t.Run("H07_campos_vacios_RF2", func(t *testing.T) {
		a := nuevaApp(t)
		rec := a.post("/reservas", url.Values{
			"servicio": {""}, "nombre": {""}, "telefono": {""}, "fecha": {""}, "hora": {""},
		})
		estado(t, rec, http.StatusUnprocessableEntity)
		contiene(t, rec, "incompletos", "nombre", "teléfono", "servicio", "fecha y hora")
	})
}

// ---------------------------------------------------------------------------
// RF5 — listado diario
// ---------------------------------------------------------------------------

// H09: el listado de un día muestra sus reservas ordenadas por hora y no las de otros días.
func TestH09_ListadoDelDiaOrdenado(t *testing.T) {
	a := nuevaApp(t)
	a.reservar("Corte de pelo", "Cliente-Tarde", lunes, "16:00")
	a.reservar("Corte de pelo", "Cliente-Manana", lunes, "09:30")
	a.reservar("Tinte", "Cliente-Mediodia", lunes, "12:00")
	a.reservar("Corte de pelo", "Cliente-Martes", "2027-01-12", "10:00")

	rec := a.get("/reservas?fecha=" + lunes)

	estado(t, rec, http.StatusOK)
	cuerpo := rec.Body.String()
	contiene(t, rec, "Reservas del 11/01/2027", "12:00 – 13:30") // Tinte: fin calculado
	if strings.Contains(cuerpo, "Cliente-Martes") {
		t.Error("el listado del lunes incluye una reserva del martes")
	}
	orden := []string{"Cliente-Manana", "Cliente-Mediodia", "Cliente-Tarde"}
	ultima := -1
	for _, nombre := range orden {
		pos := strings.Index(cuerpo, nombre)
		if pos == -1 {
			t.Fatalf("no aparece %q en el listado", nombre)
		}
		if pos < ultima {
			t.Errorf("orden incorrecto: %q aparece antes de la reserva anterior", nombre)
		}
		ultima = pos
	}
}

// H10: una fecha con formato inválido devuelve 400.
func TestH10_FechaInvalida(t *testing.T) {
	a := nuevaApp(t)
	rec := a.get("/reservas?fecha=no-es-fecha")
	estado(t, rec, http.StatusBadRequest)
}

// ---------------------------------------------------------------------------
// RF6 — cancelar
// ---------------------------------------------------------------------------

// H11: cancelar redirige al listado del mismo día y la reserva queda cancelada.
func TestH11_Cancelar(t *testing.T) {
	a := nuevaApp(t)
	id := a.reservar("Corte de pelo", "Javier", lunes, "13:00")

	rec := a.post(fmt.Sprintf("/reservas/%d/cancelar", id), url.Values{"fecha": {lunes}})

	redirigeA(t, rec, "/reservas?fecha="+lunes+"&ok=cancelada")
	reservas := a.reservasDel(lunes)
	if len(reservas) != 1 || reservas[0].Estado != models.EstadoCancelada {
		t.Fatalf("reservas tras cancelar = %+v, se esperaba 1 en estado cancelada", reservas)
	}

	// En el listado aparece como cancelada y sin botón para volver a cancelarla.
	listado := a.get("/reservas?fecha=" + lunes)
	contiene(t, listado, "cancelada")
	if strings.Contains(listado.Body.String(), fmt.Sprintf("/reservas/%d/cancelar", id)) {
		t.Error("una reserva cancelada sigue mostrando el botón Cancelar")
	}
}

// H12: cancelar una reserva inexistente o ya cancelada devuelve 404.
func TestH12_CancelarInexistenteOYaCancelada(t *testing.T) {
	a := nuevaApp(t)
	id := a.reservar("Corte de pelo", "Javier", lunes, "13:00")
	estado(t, a.post(fmt.Sprintf("/reservas/%d/cancelar", id), url.Values{"fecha": {lunes}}), http.StatusSeeOther)

	t.Run("ya_cancelada", func(t *testing.T) {
		estado(t, a.post(fmt.Sprintf("/reservas/%d/cancelar", id), url.Values{"fecha": {lunes}}), http.StatusNotFound)
	})
	t.Run("inexistente", func(t *testing.T) {
		estado(t, a.post("/reservas/9999/cancelar", url.Values{"fecha": {lunes}}), http.StatusNotFound)
	})
}

// H13: un id no numérico devuelve 400.
func TestH13_CancelarIdNoNumerico(t *testing.T) {
	a := nuevaApp(t)
	estado(t, a.post("/reservas/abc/cancelar", url.Values{"fecha": {lunes}}), http.StatusBadRequest)
}

// ---------------------------------------------------------------------------
// Seguridad y protocolo
// ---------------------------------------------------------------------------

// H14: un nombre con código HTML/JS se muestra escapado (sin XSS).
func TestH14_EscapaHTMLEnElListado(t *testing.T) {
	a := nuevaApp(t)
	corte := a.servicio("Corte de pelo")
	malicioso := "<script>alert(1)</script>"

	estado(t, a.post("/reservas", formulario(corte.ID, malicioso, "600111222", lunes, "10:00")), http.StatusSeeOther)

	rec := a.get("/reservas?fecha=" + lunes)
	estado(t, rec, http.StatusOK)
	if strings.Contains(rec.Body.String(), malicioso) {
		t.Error("el nombre aparece sin escapar: vulnerable a XSS")
	}
	contiene(t, rec, "&lt;script&gt;alert(1)&lt;/script&gt;")
}

// H16: un método no permitido devuelve 405.
func TestH16_MetodoNoPermitido(t *testing.T) {
	a := nuevaApp(t)
	rec := a.peticion(http.MethodDelete, "/reservas", nil)
	estado(t, rec, http.StatusMethodNotAllowed)
}
