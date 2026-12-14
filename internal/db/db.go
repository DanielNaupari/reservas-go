// Package db gestiona la conexión a SQLite, la creación de tablas y los datos iniciales.
package db

import (
	"database/sql"
	"fmt"

	_ "modernc.org/sqlite" // registra el driver "sqlite"
)

// FormatoFecha es el formato con el que se guardan las fechas en la columna inicio.
// Al ser texto ordenable, permite comparar fechas directamente en SQL.
const FormatoFecha = "2006-01-02 15:04"

const esquema = `
CREATE TABLE IF NOT EXISTS servicios (
	id           INTEGER PRIMARY KEY AUTOINCREMENT,
	nombre       TEXT    NOT NULL UNIQUE,
	duracion_min INTEGER NOT NULL CHECK (duracion_min > 0),
	precio       REAL    NOT NULL CHECK (precio >= 0)
);

CREATE TABLE IF NOT EXISTS reservas (
	id               INTEGER PRIMARY KEY AUTOINCREMENT,
	cliente_nombre   TEXT    NOT NULL,
	cliente_telefono TEXT    NOT NULL,
	servicio_id      INTEGER NOT NULL REFERENCES servicios(id),
	inicio           TEXT    NOT NULL,
	estado           TEXT    NOT NULL DEFAULT 'activa'
	                 CHECK (estado IN ('activa', 'cancelada'))
);

CREATE INDEX IF NOT EXISTS idx_reservas_inicio ON reservas(inicio);
`

// serviciosEjemplo son los servicios que se cargan si la tabla está vacía.
var serviciosEjemplo = []struct {
	nombre   string
	duracion int
	precio   float64
}{
	{"Corte de pelo", 30, 15.00},
	{"Corte y barba", 45, 22.00},
	{"Lavado y peinado", 30, 12.00},
	{"Tinte", 90, 45.00},
	{"Mechas", 120, 60.00},
}

// Abrir abre (o crea) la base de datos en la ruta indicada, crea las tablas
// y carga los servicios de ejemplo si todavía no hay ninguno.
func Abrir(ruta string) (*sql.DB, error) {
	conexion, err := sql.Open("sqlite", "file:"+ruta+"?_pragma=foreign_keys(1)")
	if err != nil {
		return nil, fmt.Errorf("abrir base de datos: %w", err)
	}
	// SQLite admite un único escritor; una sola conexión evita errores de bloqueo.
	conexion.SetMaxOpenConns(1)

	if _, err := conexion.Exec(esquema); err != nil {
		conexion.Close()
		return nil, fmt.Errorf("crear tablas: %w", err)
	}
	if err := cargarServicios(conexion); err != nil {
		conexion.Close()
		return nil, err
	}
	return conexion, nil
}

func cargarServicios(conexion *sql.DB) error {
	var total int
	if err := conexion.QueryRow("SELECT COUNT(*) FROM servicios").Scan(&total); err != nil {
		return fmt.Errorf("contar servicios: %w", err)
	}
	if total > 0 {
		return nil
	}
	for _, s := range serviciosEjemplo {
		_, err := conexion.Exec(
			"INSERT INTO servicios (nombre, duracion_min, precio) VALUES (?, ?, ?)",
			s.nombre, s.duracion, s.precio,
		)
		if err != nil {
			return fmt.Errorf("insertar servicio %q: %w", s.nombre, err)
		}
	}
	return nil
}
