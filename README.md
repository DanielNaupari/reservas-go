# Corte & Estilo — Reservas de peluquería

Aplicación web en Go para gestionar las reservas de una peluquería ficticia.
Desarrollada íntegramente mediante interacción con un asistente de IA
(Actividad 1 — *Generación de código y automatización en desarrollo de software con IA*, UNIR).

## Funcionalidades

- Listado de servicios con duración y precio.
- Creación de reservas (nombre, teléfono, servicio, fecha y hora).
- Validaciones:
  - horario de lunes a sábado, de 9:00 a 18:00 (la cita debe terminar a las 18:00 como máximo);
  - sin solapamientos con otras reservas activas;
  - sin reservas en fechas u horas pasadas.
- Listado de reservas por día con selector de fecha.
- Cancelación de reservas (quedan marcadas como canceladas y liberan el hueco).

## Tecnologías

- Go 1.22+ (desarrollado con Go 1.27)
- `net/http` y `html/template` de la librería estándar
- SQLite con [`modernc.org/sqlite`](https://pkg.go.dev/modernc.org/sqlite) (Go puro, no necesita CGO ni compilador de C)

Las dependencias están declaradas en `go.mod` y `go.sum` (el equivalente en Go a `requirements.txt`).

## Ejecución en local

Requisitos: tener [Go](https://go.dev/dl/) 1.22 o superior instalado.

```bash
git clone https://github.com/DanielNaupari/reservas-go.git
cd reservas-go
go run .
```

Abrir <http://localhost:8080>.

La primera ejecución crea el fichero `reservas.db` con cinco servicios de ejemplo.

Opciones:

| Opción  | Por defecto   | Descripción |
|---------|---------------|-------------|
| `-addr` | `:8080`       | Dirección y puerto del servidor |
| `-db`   | `reservas.db` | Ruta del fichero SQLite |

Ejemplo: `go run . -addr :8081 -db /tmp/prueba.db`

> La aplicación debe ejecutarse desde la carpeta del proyecto, ya que carga `templates/` y `static/` desde el directorio actual.

## Estructura

```
.
├── main.go                  # arranque del servidor
├── docs/requisitos.md       # diseño: requisitos, entidades, diagrama
├── internal/
│   ├── models/              # entidades Servicio y Reserva
│   ├── db/                  # conexión SQLite, tablas y datos iniciales
│   ├── repository/          # consultas SQL
│   ├── service/             # reglas de negocio (horario, solapamientos, fechas pasadas)
│   └── handlers/            # rutas HTTP
├── templates/               # vistas HTML
└── static/                  # estilos CSS
```

## Rutas

| Método | Ruta                       | Descripción |
|--------|----------------------------|-------------|
| GET    | `/`                        | Servicios |
| GET    | `/reservas/nueva`          | Formulario de reserva (`?servicio=ID` para preseleccionar) |
| POST   | `/reservas`                | Crear reserva |
| GET    | `/reservas?fecha=AAAA-MM-DD` | Reservas del día |
| POST   | `/reservas/{id}/cancelar`  | Cancelar reserva |
