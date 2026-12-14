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

## Pruebas

El plan de pruebas (alcance, priorización por riesgo y casos) está en [`docs/plan-pruebas.md`](docs/plan-pruebas.md).

| Nivel | Qué cubre | Herramienta |
|-------|-----------|-------------|
| Unitarias | Reglas de negocio (`internal/service`) | `testing` de Go |
| Integración | Base de datos SQLite y rutas HTTP (`internal/db`, `internal/repository`, `internal/handlers`) | `testing` + `net/http/httptest` |
| Interfaz (E2E) | Flujos completos en el navegador | [Playwright](https://playwright.dev) (Node.js) |

### Requisitos

- Go 1.22 o superior (pruebas unitarias y de integración; no necesitan nada más).
- Node.js 18 o superior y `make` (solo para las pruebas E2E).

### Instalación (solo la primera vez, para E2E)

```bash
make e2e-install     # instala @playwright/test y el navegador Chromium
```

Las dependencias están fijadas en `go.mod`/`go.sum` (Go) y `e2e/package.json`/`e2e/package-lock.json` (Node).

### Ejecución

```bash
make test-unit         # unitarias
make test-integration  # integración
make test              # unitarias + integración
make cover             # cobertura en consola (con detector de carreras -race)
make cover-html        # informe de cobertura en coverage.html
make e2e               # interfaz con Playwright (arranca la app sola en el puerto 8099)
make e2e-report        # abre el informe HTML de Playwright
make test-all          # todo
make clean             # borra artefactos de pruebas
```

Las pruebas E2E arrancan la aplicación con una base de datos nueva en `e2e/.tmp/`, así que no tocan `reservas.db`.
