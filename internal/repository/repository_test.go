// Pruebas de integración del repositorio contra SQLite real (casos R03–R13 de
// docs/plan-pruebas.md). Cada prueba crea su propia base de datos en un directorio
// temporal, así que son independientes entre sí y no tocan reservas.db.
//
// El repositorio no aplica reglas de negocio (horario, solapamientos): eso se prueba
// en internal/service. Aquí se comprueba que los datos se guardan, filtran y leen bien.
package repository_test

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/DanielNaupari/reservas-go/internal/db"
	"github.com/DanielNaupari/reservas-go/internal/models"
	"github.com/DanielNaupari/reservas-go/internal/repository"
)

// ---------------------------------------------------------------------------
// Utilidades
// ---------------------------------------------------------------------------

// nuevoRepo abre una base de datos SQLite nueva en un directorio temporal.
func nuevoRepo(t *testing.T) *repository.Repositorio {
	t.Helper()
	conexion, err := db.Abrir(filepath.Join(t.TempDir(), "prueba.db"))
	if err != nil {
		t.Fatalf("abrir base de datos temporal: %v", err)
	}
	t.Cleanup(func() { conexion.Close() })
	return repository.Nuevo(conexion)
}

// en devuelve la fecha d de enero de 2027 a la hora hh:mm (el día 11 es lunes).
func en(d, hh, mm int) time.Time {
	return time.Date(2027, time.January, d, hh, mm, 0, 0, time.Local)
}

// servicioPorNombre busca un servicio de ejemplo por su nombre, para no depender
// del orden en que se insertaron (y por tanto de sus ids).
func servicioPorNombre(t *testing.T, repo *repository.Repositorio, nombre string) models.Servicio {
	t.Helper()
	servicios, err := repo.ListarServicios()
	if err != nil {
		t.Fatalf("listar servicios: %v", err)
	}
	for _, s := range servicios {
		if s.Nombre == nombre {
			return s
		}
	}
	t.Fatalf("no existe el servicio %q", nombre)
	return models.Servicio{}
}

func crear(t *testing.T, repo *repository.Repositorio, servicioID int64, nombre string, inicio time.Time) int64 {
	t.Helper()
	id, err := repo.CrearReserva(models.Reserva{
		ClienteNombre:   nombre,
		ClienteTelefono: "600111222",
		ServicioID:      servicioID,
		Inicio:          inicio,
	})
	if err != nil {
		t.Fatalf("crear reserva de %s: %v", nombre, err)
	}
	return id
}

func listar(t *testing.T, repo *repository.Repositorio, dia time.Time) []models.Reserva {
	t.Helper()
	reservas, err := repo.ListarReservasDia(dia)
	if err != nil {
		t.Fatalf("listar reservas del %s: %v", dia.Format("2006-01-02"), err)
	}
	return reservas
}

func nombres(reservas []models.Reserva) []string {
	var r []string
	for _, res := range reservas {
		r = append(r, res.ClienteNombre)
	}
	return r
}

// ---------------------------------------------------------------------------
// Servicios — RF1, RF2
// ---------------------------------------------------------------------------

// R03 (RF1): los 5 servicios se listan ordenados por nombre, con duración y precio.
func TestListarServicios_R03_OrdenadosConDuracionYPrecio(t *testing.T) {
	repo := nuevoRepo(t)

	servicios, err := repo.ListarServicios()
	if err != nil {
		t.Fatalf("ListarServicios: %v", err)
	}

	esperados := []models.Servicio{
		{Nombre: "Corte de pelo", DuracionMin: 30, Precio: 15},
		{Nombre: "Corte y barba", DuracionMin: 45, Precio: 22},
		{Nombre: "Lavado y peinado", DuracionMin: 30, Precio: 12},
		{Nombre: "Mechas", DuracionMin: 120, Precio: 60},
		{Nombre: "Tinte", DuracionMin: 90, Precio: 45},
	}
	if len(servicios) != len(esperados) {
		t.Fatalf("servicios = %d, se esperaban %d", len(servicios), len(esperados))
	}
	for i, e := range esperados {
		s := servicios[i]
		if s.Nombre != e.Nombre || s.DuracionMin != e.DuracionMin || s.Precio != e.Precio {
			t.Errorf("posición %d = %+v, se esperaba %s (%d min, %.2f €)",
				i, s, e.Nombre, e.DuracionMin, e.Precio)
		}
		if s.ID <= 0 {
			t.Errorf("%s tiene id %d, se esperaba > 0", s.Nombre, s.ID)
		}
	}
}

// R04 (RF2): obtener un servicio existente y uno inexistente.
func TestObtenerServicio_R04(t *testing.T) {
	repo := nuevoRepo(t)
	tinte := servicioPorNombre(t, repo, "Tinte")

	t.Run("existente", func(t *testing.T) {
		s, err := repo.ObtenerServicio(tinte.ID)
		if err != nil {
			t.Fatalf("error inesperado: %v", err)
		}
		if s != tinte {
			t.Errorf("servicio = %+v, se esperaba %+v", s, tinte)
		}
	})

	t.Run("inexistente", func(t *testing.T) {
		_, err := repo.ObtenerServicio(999)
		if !errors.Is(err, repository.ErrNoEncontrado) {
			t.Errorf("error = %v, se esperaba ErrNoEncontrado", err)
		}
	})
}

// ---------------------------------------------------------------------------
// Reservas — RF2, RF5
// ---------------------------------------------------------------------------

// R05 (RF2): una reserva guardada se lee con los mismos datos, activa y a la misma hora.
func TestCrearReserva_R05_GuardaYLee(t *testing.T) {
	repo := nuevoRepo(t)
	corte := servicioPorNombre(t, repo, "Corte de pelo")
	inicio := en(11, 10, 15)

	id, err := repo.CrearReserva(models.Reserva{
		ClienteNombre:   "Lucía Fernández",
		ClienteTelefono: "612 345 678",
		ServicioID:      corte.ID,
		Inicio:          inicio,
	})
	if err != nil {
		t.Fatalf("CrearReserva: %v", err)
	}
	if id <= 0 {
		t.Fatalf("id = %d, se esperaba > 0", id)
	}

	reservas := listar(t, repo, inicio)
	if len(reservas) != 1 {
		t.Fatalf("reservas del día = %d, se esperaba 1", len(reservas))
	}
	r := reservas[0]
	if r.ID != id {
		t.Errorf("id leído = %d, se esperaba %d", r.ID, id)
	}
	if r.ClienteNombre != "Lucía Fernández" || r.ClienteTelefono != "612 345 678" {
		t.Errorf("cliente = %q / %q, no coincide con lo guardado", r.ClienteNombre, r.ClienteTelefono)
	}
	if r.ServicioID != corte.ID {
		t.Errorf("servicio_id = %d, se esperaba %d", r.ServicioID, corte.ID)
	}
	if !r.Inicio.Equal(inicio) {
		t.Errorf("inicio = %v, se esperaba %v", r.Inicio, inicio)
	}
	if r.Estado != models.EstadoActiva {
		t.Errorf("estado = %q, se esperaba %q", r.Estado, models.EstadoActiva)
	}
}

// R06 (RF5): el listado de un día solo incluye las reservas de ese día.
func TestListarReservasDia_R06_SoloElDiaPedido(t *testing.T) {
	repo := nuevoRepo(t)
	corte := servicioPorNombre(t, repo, "Corte de pelo")

	crear(t, repo, corte.ID, "lunes", en(11, 10, 0))
	crear(t, repo, corte.ID, "martes-1", en(12, 10, 0))
	crear(t, repo, corte.ID, "martes-2", en(12, 15, 0))
	crear(t, repo, corte.ID, "miercoles", en(13, 10, 0))

	got := nombres(listar(t, repo, en(12, 0, 0)))
	if len(got) != 2 || got[0] != "martes-1" || got[1] != "martes-2" {
		t.Errorf("reservas del martes = %v, se esperaba [martes-1 martes-2]", got)
	}
}

// R07 (RF5): las reservas se devuelven ordenadas por hora aunque se crearan en desorden.
func TestListarReservasDia_R07_OrdenadasPorHora(t *testing.T) {
	repo := nuevoRepo(t)
	corte := servicioPorNombre(t, repo, "Corte de pelo")

	crear(t, repo, corte.ID, "12:00", en(11, 12, 0))
	crear(t, repo, corte.ID, "09:00", en(11, 9, 0))
	crear(t, repo, corte.ID, "16:45", en(11, 16, 45))
	crear(t, repo, corte.ID, "10:30", en(11, 10, 30))

	got := nombres(listar(t, repo, en(11, 0, 0)))
	want := []string{"09:00", "10:30", "12:00", "16:45"}
	if len(got) != len(want) {
		t.Fatalf("reservas = %v, se esperaba %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("orden = %v, se esperaba %v", got, want)
		}
	}
}

// R08 (RF5): los límites del día. Las 23:59 pertenecen al día; las 00:00 del día
// siguiente no. (El repositorio no aplica el horario de apertura, por eso se pueden
// usar estas horas para probar el filtro.)
func TestListarReservasDia_R08_LimitesDelDia(t *testing.T) {
	repo := nuevoRepo(t)
	corte := servicioPorNombre(t, repo, "Corte de pelo")

	crear(t, repo, corte.ID, "lunes-00:00", en(11, 0, 0))
	crear(t, repo, corte.ID, "lunes-23:59", en(11, 23, 59))
	crear(t, repo, corte.ID, "martes-00:00", en(12, 0, 0))

	got := nombres(listar(t, repo, en(11, 15, 0))) // la hora del día pedido no debe influir
	if len(got) != 2 || got[0] != "lunes-00:00" || got[1] != "lunes-23:59" {
		t.Errorf("reservas del lunes = %v, se esperaba [lunes-00:00 lunes-23:59]", got)
	}

	got = nombres(listar(t, repo, en(12, 0, 0)))
	if len(got) != 1 || got[0] != "martes-00:00" {
		t.Errorf("reservas del martes = %v, se esperaba [martes-00:00]", got)
	}
}

// R09 (RF5): cada reserva listada trae su servicio y la hora de fin es correcta.
func TestListarReservasDia_R09_IncluyeServicioYFin(t *testing.T) {
	repo := nuevoRepo(t)
	tinte := servicioPorNombre(t, repo, "Tinte") // 90 min

	crear(t, repo, tinte.ID, "Elena", en(11, 11, 0))

	reservas := listar(t, repo, en(11, 0, 0))
	if len(reservas) != 1 {
		t.Fatalf("reservas = %d, se esperaba 1", len(reservas))
	}
	r := reservas[0]
	if r.Servicio == nil {
		t.Fatal("Servicio es nil: el listado debe incluir el servicio de cada reserva")
	}
	if *r.Servicio != tinte {
		t.Errorf("servicio = %+v, se esperaba %+v", *r.Servicio, tinte)
	}
	if fin := en(11, 12, 30); !r.Fin().Equal(fin) {
		t.Errorf("Fin() = %s, se esperaba %s", r.Fin().Format("15:04"), fin.Format("15:04"))
	}
}

// ---------------------------------------------------------------------------
// Cancelación — RF6
// ---------------------------------------------------------------------------

// R10 (RF6): cancelar una reserva activa la deja en estado cancelada (sin borrarla).
func TestCancelarReserva_R10_PasaACancelada(t *testing.T) {
	repo := nuevoRepo(t)
	corte := servicioPorNombre(t, repo, "Corte de pelo")
	id := crear(t, repo, corte.ID, "Javier", en(11, 13, 0))

	if err := repo.CancelarReserva(id); err != nil {
		t.Fatalf("CancelarReserva: %v", err)
	}

	reservas := listar(t, repo, en(11, 0, 0))
	if len(reservas) != 1 {
		t.Fatalf("reservas = %d, se esperaba 1 (cancelar no debe borrar)", len(reservas))
	}
	if reservas[0].Estado != models.EstadoCancelada {
		t.Errorf("estado = %q, se esperaba %q", reservas[0].Estado, models.EstadoCancelada)
	}
}

// R11 (RF6): no se puede cancelar dos veces ni cancelar una reserva que no existe.
func TestCancelarReserva_R11_YaCanceladaOInexistente(t *testing.T) {
	repo := nuevoRepo(t)
	corte := servicioPorNombre(t, repo, "Corte de pelo")
	id := crear(t, repo, corte.ID, "Javier", en(11, 13, 0))

	if err := repo.CancelarReserva(id); err != nil {
		t.Fatalf("primera cancelación: %v", err)
	}

	t.Run("dos_veces", func(t *testing.T) {
		if err := repo.CancelarReserva(id); !errors.Is(err, repository.ErrNoEncontrado) {
			t.Errorf("error = %v, se esperaba ErrNoEncontrado", err)
		}
	})
	t.Run("inexistente", func(t *testing.T) {
		if err := repo.CancelarReserva(9999); !errors.Is(err, repository.ErrNoEncontrado) {
			t.Errorf("error = %v, se esperaba ErrNoEncontrado", err)
		}
	})
}

// ---------------------------------------------------------------------------
// Integridad y seguridad
// ---------------------------------------------------------------------------

// R12: la base de datos impide guardar una reserva de un servicio que no existe.
func TestCrearReserva_R12_ClaveForanea(t *testing.T) {
	repo := nuevoRepo(t)

	_, err := repo.CrearReserva(models.Reserva{
		ClienteNombre:   "Fantasma",
		ClienteTelefono: "600000000",
		ServicioID:      999,
		Inicio:          en(11, 10, 0),
	})
	if err == nil {
		t.Fatal("se guardó una reserva con servicio_id inexistente; se esperaba error de clave foránea")
	}
	if n := len(listar(t, repo, en(11, 0, 0))); n != 0 {
		t.Errorf("reservas guardadas = %d, se esperaba 0", n)
	}
}

// R13 (RF2): un nombre con inyección SQL se guarda literalmente y no altera la base de datos.
func TestCrearReserva_R13_InyeccionSQL(t *testing.T) {
	repo := nuevoRepo(t)
	corte := servicioPorNombre(t, repo, "Corte de pelo")
	malicioso := "Robert'); DROP TABLE reservas; --"

	crear(t, repo, corte.ID, malicioso, en(11, 10, 0))

	// Si la tabla se hubiera borrado, listar fallaría.
	reservas := listar(t, repo, en(11, 0, 0))
	if len(reservas) != 1 {
		t.Fatalf("reservas = %d, se esperaba 1", len(reservas))
	}
	if reservas[0].ClienteNombre != malicioso {
		t.Errorf("nombre guardado = %q, se esperaba el texto literal %q", reservas[0].ClienteNombre, malicioso)
	}

	// Se puede seguir trabajando con normalidad.
	crear(t, repo, corte.ID, "Normal", en(11, 11, 0))
	if n := len(listar(t, repo, en(11, 0, 0))); n != 2 {
		t.Errorf("reservas tras la inyección = %d, se esperaban 2", n)
	}
}
