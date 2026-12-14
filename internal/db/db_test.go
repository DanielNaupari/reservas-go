// Pruebas de integración de la capa de base de datos (casos R01–R02 de docs/plan-pruebas.md).
// Cada prueba usa un fichero SQLite nuevo en un directorio temporal.
package db_test

import (
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/DanielNaupari/reservas-go/internal/db"
)

// serviciosEsperados son los servicios de ejemplo definidos en el diseño (Actividad 1, turno 2).
var serviciosEsperados = map[string]struct {
	duracion int
	precio   float64
}{
	"Corte de pelo":    {30, 15.00},
	"Corte y barba":    {45, 22.00},
	"Lavado y peinado": {30, 12.00},
	"Tinte":            {90, 45.00},
	"Mechas":           {120, 60.00},
}

func abrir(t *testing.T, ruta string) *sql.DB {
	t.Helper()
	conexion, err := db.Abrir(ruta)
	if err != nil {
		t.Fatalf("db.Abrir(%q): %v", ruta, err)
	}
	t.Cleanup(func() { conexion.Close() })
	return conexion
}

func contarServicios(t *testing.T, conexion *sql.DB) int {
	t.Helper()
	var n int
	if err := conexion.QueryRow("SELECT COUNT(*) FROM servicios").Scan(&n); err != nil {
		t.Fatalf("contar servicios: %v", err)
	}
	return n
}

// R01 (RF1): una base de datos nueva tiene las tablas y los 5 servicios de ejemplo.
func TestAbrir_R01_BDNuevaCreaTablasYServicios(t *testing.T) {
	conexion := abrir(t, filepath.Join(t.TempDir(), "nueva.db"))

	for _, tabla := range []string{"servicios", "reservas"} {
		var nombre string
		err := conexion.QueryRow(
			"SELECT name FROM sqlite_master WHERE type = 'table' AND name = ?", tabla,
		).Scan(&nombre)
		if err != nil {
			t.Errorf("la tabla %q no existe: %v", tabla, err)
		}
	}

	filas, err := conexion.Query("SELECT nombre, duracion_min, precio FROM servicios")
	if err != nil {
		t.Fatalf("leer servicios: %v", err)
	}
	defer filas.Close()

	vistos := 0
	for filas.Next() {
		var (
			nombre   string
			duracion int
			precio   float64
		)
		if err := filas.Scan(&nombre, &duracion, &precio); err != nil {
			t.Fatalf("leer fila: %v", err)
		}
		esperado, ok := serviciosEsperados[nombre]
		if !ok {
			t.Errorf("servicio inesperado %q", nombre)
			continue
		}
		vistos++
		if duracion != esperado.duracion || precio != esperado.precio {
			t.Errorf("%s: duración %d min y precio %.2f, se esperaba %d min y %.2f",
				nombre, duracion, precio, esperado.duracion, esperado.precio)
		}
	}
	if vistos != len(serviciosEsperados) {
		t.Errorf("servicios encontrados = %d, se esperaban %d", vistos, len(serviciosEsperados))
	}
}

// R02 (RF1): abrir dos veces la misma base de datos no duplica los servicios.
func TestAbrir_R02_ReabrirNoDuplicaServicios(t *testing.T) {
	ruta := filepath.Join(t.TempDir(), "reabrir.db")

	primera, err := db.Abrir(ruta)
	if err != nil {
		t.Fatalf("primera apertura: %v", err)
	}
	primera.Close()

	segunda := abrir(t, ruta)
	if n := contarServicios(t, segunda); n != len(serviciosEsperados) {
		t.Errorf("servicios tras reabrir = %d, se esperaban %d (no deben duplicarse)", n, len(serviciosEsperados))
	}
}
