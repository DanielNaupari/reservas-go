// Pruebas unitarias del servicio de reservas (casos U01–U30 de docs/plan-pruebas.md).
//
// Se prueba desde fuera del paquete (service_test), usando solo la API pública.
// El almacén es un doble en memoria y el reloj está fijo, así que las pruebas no
// dependen de la base de datos ni del día en que se ejecutan.
//
// Los resultados esperados salen de los requisitos (docs/requisitos.md), no del código.
package service_test

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/DanielNaupari/reservas-go/internal/models"
	"github.com/DanielNaupari/reservas-go/internal/repository"
	"github.com/DanielNaupari/reservas-go/internal/service"
)

// ---------------------------------------------------------------------------
// Datos de referencia
// ---------------------------------------------------------------------------

// IDs de los servicios del almacén falso (mismas duraciones que los datos de ejemplo).
const (
	idCorte      int64 = 1 // 30 min
	idCorteBarba int64 = 2 // 45 min
	idLavado     int64 = 3 // 30 min
	idTinte      int64 = 4 // 90 min
	idMechas     int64 = 5 // 120 min
)

var serviciosFalsos = map[int64]models.Servicio{
	idCorte:      {ID: idCorte, Nombre: "Corte de pelo", DuracionMin: 30, Precio: 15},
	idCorteBarba: {ID: idCorteBarba, Nombre: "Corte y barba", DuracionMin: 45, Precio: 22},
	idLavado:     {ID: idLavado, Nombre: "Lavado y peinado", DuracionMin: 30, Precio: 12},
	idTinte:      {ID: idTinte, Nombre: "Tinte", DuracionMin: 90, Precio: 45},
	idMechas:     {ID: idMechas, Nombre: "Mechas", DuracionMin: 120, Precio: 60},
}

// Enero de 2027: el día 11 es lunes, el 16 sábado y el 17 domingo.
const (
	sabadoAnterior = 9
	lunes          = 11
	martes         = 12
	sabado         = 16
	domingo        = 17
)

// en devuelve la fecha d de enero de 2027 a la hora hh:mm, en hora local.
func en(d, hh, mm int) time.Time {
	return time.Date(2027, time.January, d, hh, mm, 0, 0, time.Local)
}

// relojFijo es la hora "actual" por defecto: lunes 2027-01-11 08:00.
var relojFijo = en(lunes, 8, 0)

// ---------------------------------------------------------------------------
// Almacén falso en memoria
// ---------------------------------------------------------------------------

type almacenFalso struct {
	mu        sync.Mutex
	reservas  []models.Reserva
	siguiente int64

	// Errores inyectables para comprobar que el servicio los propaga (U30).
	errObtener error
	errListar  error
	errCrear   error

	// pausaListar simula una base de datos lenta: tras leer las reservas, espera
	// antes de devolverlas. Amplía la ventana entre "comprobar el hueco" y "guardar",
	// de modo que, si el servicio no la protege, las peticiones concurrentes se
	// cruzan siempre (U29). Con valor cero no hay pausa.
	pausaListar time.Duration
}

func nuevoAlmacen(existentes ...models.Reserva) *almacenFalso {
	a := &almacenFalso{}
	for _, r := range existentes {
		a.siguiente++
		r.ID = a.siguiente
		a.reservas = append(a.reservas, r)
	}
	return a
}

func (a *almacenFalso) ObtenerServicio(id int64) (models.Servicio, error) {
	if a.errObtener != nil {
		return models.Servicio{}, a.errObtener
	}
	s, ok := serviciosFalsos[id]
	if !ok {
		return models.Servicio{}, repository.ErrNoEncontrado
	}
	return s, nil
}

func (a *almacenFalso) ListarReservasDia(dia time.Time) ([]models.Reserva, error) {
	if a.errListar != nil {
		return nil, a.errListar
	}
	a.mu.Lock()
	var resultado []models.Reserva
	for _, r := range a.reservas {
		if r.Inicio.Year() == dia.Year() && r.Inicio.YearDay() == dia.YearDay() {
			s := serviciosFalsos[r.ServicioID]
			r.Servicio = &s
			resultado = append(resultado, r)
		}
	}
	a.mu.Unlock()

	// La pausa va después de leer y fuera del candado del almacén: el resultado ya
	// está "congelado" y otras peticiones pueden leer el mismo estado mientras tanto,
	// igual que ocurriría con una consulta real a la base de datos.
	if a.pausaListar > 0 {
		time.Sleep(a.pausaListar)
	}
	return resultado, nil
}

func (a *almacenFalso) CrearReserva(r models.Reserva) (int64, error) {
	if a.errCrear != nil {
		return 0, a.errCrear
	}
	a.mu.Lock()
	defer a.mu.Unlock()

	a.siguiente++
	r.ID = a.siguiente
	r.Estado = models.EstadoActiva
	a.reservas = append(a.reservas, r)
	return r.ID, nil
}

func (a *almacenFalso) total() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return len(a.reservas)
}

// existente crea una reserva ya guardada en el almacén.
func existente(servicioID int64, inicio time.Time, estado string) models.Reserva {
	return models.Reserva{
		ClienteNombre:   "Cliente previo",
		ClienteTelefono: "600000000",
		ServicioID:      servicioID,
		Inicio:          inicio,
		Estado:          estado,
	}
}

// solicitud devuelve una solicitud válida para el servicio y la hora indicados.
func solicitud(servicioID int64, inicio time.Time) service.SolicitudReserva {
	return service.SolicitudReserva{
		ClienteNombre:   "Ana López",
		ClienteTelefono: "600111222",
		ServicioID:      servicioID,
		Inicio:          inicio,
	}
}

// ---------------------------------------------------------------------------
// Casos en tabla: U01–U28
// ---------------------------------------------------------------------------

type caso struct {
	id          string
	descripcion string
	reloj       time.Time // si es cero, se usa relojFijo
	existentes  []models.Reserva
	sol         service.SolicitudReserva
	errEsperado error // nil = la reserva debe crearse
}

func ejecutarCasos(t *testing.T, casos []caso) {
	t.Helper()
	for _, c := range casos {
		t.Run(c.id+"_"+c.descripcion, func(t *testing.T) {
			reloj := c.reloj
			if reloj.IsZero() {
				reloj = relojFijo
			}
			almacen := nuevoAlmacen(c.existentes...)
			svc := service.NuevoReservaService(almacen).ConReloj(func() time.Time { return reloj })
			antes := almacen.total()

			id, err := svc.CrearReserva(c.sol)

			if c.errEsperado == nil {
				if err != nil {
					t.Fatalf("se esperaba que la reserva se aceptara, pero devolvió: %v", err)
				}
				if id <= 0 {
					t.Errorf("id devuelto = %d, se esperaba > 0", id)
				}
				if almacen.total() != antes+1 {
					t.Errorf("reservas guardadas = %d, se esperaba %d", almacen.total(), antes+1)
				}
				return
			}

			if !errors.Is(err, c.errEsperado) {
				t.Fatalf("error = %v, se esperaba %v", err, c.errEsperado)
			}
			if id != 0 {
				t.Errorf("id devuelto = %d, se esperaba 0 al rechazar", id)
			}
			if almacen.total() != antes {
				t.Errorf("se guardó una reserva rechazada: había %d y ahora hay %d", antes, almacen.total())
			}
		})
	}
}

// RF2: datos obligatorios y servicio existente.
func TestCrearReserva_Datos(t *testing.T) {
	conCambio := func(cambiar func(*service.SolicitudReserva)) service.SolicitudReserva {
		s := solicitud(idCorte, en(lunes, 10, 0))
		cambiar(&s)
		return s
	}

	ejecutarCasos(t, []caso{
		{id: "U01", descripcion: "solicitud_valida",
			sol: solicitud(idCorte, en(lunes, 10, 0))},
		{id: "U02", descripcion: "nombre_vacio",
			sol:         conCambio(func(s *service.SolicitudReserva) { s.ClienteNombre = "" }),
			errEsperado: service.ErrDatosInvalidos},
		{id: "U03", descripcion: "nombre_solo_espacios",
			sol:         conCambio(func(s *service.SolicitudReserva) { s.ClienteNombre = "   \t " }),
			errEsperado: service.ErrDatosInvalidos},
		{id: "U04", descripcion: "telefono_vacio",
			sol:         conCambio(func(s *service.SolicitudReserva) { s.ClienteTelefono = "" }),
			errEsperado: service.ErrDatosInvalidos},
		{id: "U05", descripcion: "sin_servicio",
			sol:         conCambio(func(s *service.SolicitudReserva) { s.ServicioID = 0 }),
			errEsperado: service.ErrDatosInvalidos},
		{id: "U06", descripcion: "sin_fecha_hora",
			sol:         conCambio(func(s *service.SolicitudReserva) { s.Inicio = time.Time{} }),
			errEsperado: service.ErrDatosInvalidos},
		{id: "U07", descripcion: "servicio_inexistente",
			sol:         conCambio(func(s *service.SolicitudReserva) { s.ServicioID = 999 }),
			errEsperado: service.ErrServicioNoExiste},
	})
}

// RF2 (U08): nombre y teléfono se guardan sin espacios alrededor.
func TestCrearReserva_U08_RecortaEspacios(t *testing.T) {
	almacen := nuevoAlmacen()
	svc := service.NuevoReservaService(almacen).ConReloj(func() time.Time { return relojFijo })

	sol := solicitud(idCorte, en(lunes, 10, 0))
	sol.ClienteNombre = "  Ana López  "
	sol.ClienteTelefono = " 600111222\t"

	if _, err := svc.CrearReserva(sol); err != nil {
		t.Fatalf("error inesperado: %v", err)
	}
	guardada := almacen.reservas[0]
	if guardada.ClienteNombre != "Ana López" {
		t.Errorf("nombre guardado = %q, se esperaba %q", guardada.ClienteNombre, "Ana López")
	}
	if guardada.ClienteTelefono != "600111222" {
		t.Errorf("teléfono guardado = %q, se esperaba %q", guardada.ClienteTelefono, "600111222")
	}
}

// RF4: lunes a sábado de 9:00 a 18:00; la cita debe terminar a las 18:00 como máximo.
func TestCrearReserva_Horario(t *testing.T) {
	ejecutarCasos(t, []caso{
		{id: "U09", descripcion: "domingo",
			sol: solicitud(idCorte, en(domingo, 10, 0)), errEsperado: service.ErrFueraDeHorario},
		{id: "U10", descripcion: "sabado_abierto",
			sol: solicitud(idCorte, en(sabado, 10, 0))},
		{id: "U11", descripcion: "empieza_8_59",
			sol: solicitud(idCorte, en(lunes, 8, 59)), errEsperado: service.ErrFueraDeHorario},
		{id: "U12", descripcion: "empieza_9_00_exactas",
			sol: solicitud(idCorte, en(lunes, 9, 0))},
		{id: "U13", descripcion: "termina_18_00_exactas",
			sol: solicitud(idCorte, en(lunes, 17, 30))},
		{id: "U14", descripcion: "termina_18_01",
			sol: solicitud(idCorte, en(lunes, 17, 31)), errEsperado: service.ErrFueraDeHorario},
		{id: "U15", descripcion: "mechas_terminan_18_30",
			sol: solicitud(idMechas, en(lunes, 16, 30)), errEsperado: service.ErrFueraDeHorario},
		{id: "U16", descripcion: "empieza_18_00",
			sol: solicitud(idCorte, en(lunes, 18, 0)), errEsperado: service.ErrFueraDeHorario},
	})
}

// RF3: no puede solaparse con otra reserva activa. RF6: una cancelada libera el hueco.
func TestCrearReserva_Solapamientos(t *testing.T) {
	ejecutarCasos(t, []caso{
		{id: "U17", descripcion: "empieza_dentro_de_otra",
			existentes:  []models.Reserva{existente(idCorte, en(lunes, 10, 0), models.EstadoActiva)}, // 10:00–10:30
			sol:         solicitud(idCorte, en(lunes, 10, 15)),
			errEsperado: service.ErrSolapamiento},
		{id: "U18", descripcion: "termina_dentro_de_otra",
			existentes:  []models.Reserva{existente(idCorte, en(lunes, 10, 0), models.EstadoActiva)}, // 10:00–10:30
			sol:         solicitud(idCorte, en(lunes, 9, 45)),                                        // 9:45–10:15
			errEsperado: service.ErrSolapamiento},
		{id: "U19", descripcion: "contenida_en_otra",
			existentes:  []models.Reserva{existente(idTinte, en(lunes, 10, 0), models.EstadoActiva)}, // 10:00–11:30
			sol:         solicitud(idCorte, en(lunes, 10, 30)),                                       // 10:30–11:00
			errEsperado: service.ErrSolapamiento},
		{id: "U20", descripcion: "contiene_a_otra",
			existentes:  []models.Reserva{existente(idCorte, en(lunes, 10, 30), models.EstadoActiva)}, // 10:30–11:00
			sol:         solicitud(idTinte, en(lunes, 10, 0)),                                         // 10:00–11:30
			errEsperado: service.ErrSolapamiento},
		{id: "U21", descripcion: "contigua_despues",
			existentes: []models.Reserva{existente(idCorte, en(lunes, 10, 0), models.EstadoActiva)}, // 10:00–10:30
			sol:        solicitud(idCorte, en(lunes, 10, 30))},                                      // 10:30–11:00
		{id: "U22", descripcion: "contigua_antes",
			existentes: []models.Reserva{existente(idCorte, en(lunes, 10, 30), models.EstadoActiva)}, // 10:30–11:00
			sol:        solicitud(idCorte, en(lunes, 10, 0))},                                        // 10:00–10:30
		{id: "U23", descripcion: "misma_hora_exacta",
			existentes:  []models.Reserva{existente(idCorte, en(lunes, 10, 0), models.EstadoActiva)},
			sol:         solicitud(idCorte, en(lunes, 10, 0)),
			errEsperado: service.ErrSolapamiento},
		{id: "U24", descripcion: "coincide_con_cancelada",
			existentes: []models.Reserva{existente(idCorte, en(lunes, 10, 0), models.EstadoCancelada)},
			sol:        solicitud(idCorte, en(lunes, 10, 0))},
		{id: "U25", descripcion: "misma_hora_otro_dia",
			existentes: []models.Reserva{existente(idCorte, en(lunes, 10, 0), models.EstadoActiva)},
			sol:        solicitud(idCorte, en(martes, 10, 0))},
	})
}

// RF7: no se puede reservar en una fecha u hora pasada.
func TestCrearReserva_FechasPasadas(t *testing.T) {
	ejecutarCasos(t, []caso{
		// Se usa el sábado anterior (día laborable) para que el único motivo de rechazo sea el pasado.
		{id: "U26", descripcion: "dia_pasado",
			sol: solicitud(idCorte, en(sabadoAnterior, 10, 0)), errEsperado: service.ErrFechaPasada},
		{id: "U27", descripcion: "hoy_hora_ya_pasada",
			reloj: en(lunes, 12, 0),
			sol:   solicitud(idCorte, en(lunes, 10, 0)), errEsperado: service.ErrFechaPasada},
		{id: "U28", descripcion: "hoy_hora_futura",
			reloj: en(lunes, 8, 0),
			sol:   solicitud(idCorte, en(lunes, 10, 0))},
	})
}

// ---------------------------------------------------------------------------
// U29: concurrencia
// ---------------------------------------------------------------------------

// RF3 con peticiones simultáneas: de 20 intentos al mismo hueco solo uno puede ganar.
//
// El almacén responde con una pausa de 5 ms al listar reservas. Sin ella la ventana
// entre comprobar y guardar es tan corta que, si faltara la exclusión mutua, la prueba
// solo lo detectaba un 3–11 % de las veces (ver docs/mutaciones.md, M4). Con la pausa,
// todas las goroutines leen el hueco libre antes de que ninguna guarde, así que sin
// exclusión mutua el doble guardado ocurre siempre. Con ella, las 20 peticiones se
// atienden en serie (~100 ms en total).
func TestCrearReserva_U29_Concurrencia(t *testing.T) {
	const intentos = 20
	almacen := nuevoAlmacen()
	almacen.pausaListar = 5 * time.Millisecond
	svc := service.NuevoReservaService(almacen).ConReloj(func() time.Time { return relojFijo })

	var (
		wg         sync.WaitGroup
		inicio     = make(chan struct{})
		resultados = make(chan error, intentos)
		hueco      = en(lunes, 11, 0)
	)
	for i := 0; i < intentos; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-inicio // todas las goroutines arrancan a la vez
			_, err := svc.CrearReserva(solicitud(idCorte, hueco))
			resultados <- err
		}()
	}
	close(inicio)
	wg.Wait()
	close(resultados)

	exitos, solapadas := 0, 0
	for err := range resultados {
		switch {
		case err == nil:
			exitos++
		case errors.Is(err, service.ErrSolapamiento):
			solapadas++
		default:
			t.Errorf("error inesperado: %v", err)
		}
	}
	if exitos != 1 {
		t.Errorf("reservas aceptadas = %d, se esperaba exactamente 1", exitos)
	}
	if solapadas != intentos-1 {
		t.Errorf("rechazos por solapamiento = %d, se esperaban %d", solapadas, intentos-1)
	}
	if almacen.total() != 1 {
		t.Errorf("reservas guardadas = %d, se esperaba 1", almacen.total())
	}
}

// ---------------------------------------------------------------------------
// U30: propagación de errores del almacén
// ---------------------------------------------------------------------------

func TestCrearReserva_U30_PropagaErroresDelAlmacen(t *testing.T) {
	errBD := errors.New("fallo simulado de la base de datos")

	casos := []struct {
		nombre   string
		preparar func(*almacenFalso)
	}{
		{"al_obtener_servicio", func(a *almacenFalso) { a.errObtener = errBD }},
		{"al_listar_reservas", func(a *almacenFalso) { a.errListar = errBD }},
		{"al_guardar", func(a *almacenFalso) { a.errCrear = errBD }},
	}

	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			almacen := nuevoAlmacen()
			c.preparar(almacen)
			svc := service.NuevoReservaService(almacen).ConReloj(func() time.Time { return relojFijo })

			id, err := svc.CrearReserva(solicitud(idCorte, en(lunes, 10, 0)))

			if !errors.Is(err, errBD) {
				t.Fatalf("error = %v, se esperaba que se propagara %v", err, errBD)
			}
			if id != 0 {
				t.Errorf("id devuelto = %d, se esperaba 0", id)
			}
			// Un fallo técnico no debe disfrazarse de error de negocio.
			for _, errNegocio := range []error{
				service.ErrDatosInvalidos, service.ErrServicioNoExiste,
				service.ErrFueraDeHorario, service.ErrSolapamiento, service.ErrFechaPasada,
			} {
				if errors.Is(err, errNegocio) {
					t.Errorf("el error técnico se confundió con %v", errNegocio)
				}
			}
		})
	}
}
