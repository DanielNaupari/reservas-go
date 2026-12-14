# Reservas Peluquería — Documento de diseño

## Descripción funcional

Aplicación web para gestionar las reservas de una peluquería ficticia. Los clientes
consultan los servicios disponibles y reservan una cita en una fecha y hora concretas.
El sistema impide reservas que se solapen o que caigan fuera del horario de apertura,
y permite consultar y cancelar las reservas de cada día.

## Requisitos funcionales

| ID   | Requisito |
|------|-----------|
| RF1  | Listar los servicios con nombre, duración (minutos) y precio. |
| RF2  | Crear una reserva indicando nombre del cliente, teléfono, servicio, fecha y hora. |
| RF3  | Rechazar una reserva que se solape con otra reserva activa. |
| RF4  | Rechazar una reserva fuera del horario: lunes a sábado, 9:00–18:00. La cita debe **terminar** a las 18:00 como máximo. |
| RF5  | Listar las reservas de un día concreto, ordenadas por hora. |
| RF6  | Cancelar una reserva (pasa a estado `cancelada` y deja libre su hueco). |

## Requisitos no funcionales

| ID    | Requisito |
|-------|-----------|
| RNF1  | Lenguaje Go, servidor con `net/http` de la librería estándar. |
| RNF2  | Interfaz web con `html/template`. |
| RNF3  | Persistencia en SQLite (fichero local). |
| RNF4  | Se ejecuta en local con `go run .`. |

## Entidades

### Servicio
| Campo         | Tipo    | Notas |
|---------------|---------|-------|
| id            | int     | Clave primaria |
| nombre        | string  | Ej.: "Corte de pelo" |
| duracion_min  | int     | Duración en minutos |
| precio        | float   | Precio en euros |

### Reserva
| Campo            | Tipo     | Notas |
|------------------|----------|-------|
| id               | int      | Clave primaria |
| cliente_nombre   | string   | Obligatorio |
| cliente_telefono | string   | Obligatorio |
| servicio_id      | int      | FK → Servicio.id |
| inicio           | datetime | Fecha y hora de inicio |
| estado           | string   | `activa` o `cancelada` |

Relación: un Servicio tiene muchas Reservas (1 — N).

## Diagrama de clases (simplificado)

```
┌──────────────┐        1     N ┌──────────────────┐
│  Servicio    │◄───────────────│  Reserva         │
├──────────────┤                ├──────────────────┤
│ ID           │                │ ID               │
│ Nombre       │                │ ClienteNombre    │
│ DuracionMin  │                │ ClienteTelefono  │
│ Precio       │                │ ServicioID       │
└──────────────┘                │ Inicio           │
                                │ Estado           │
                                └──────────────────┘

Repository (acceso a SQLite) ─► ReservaService (reglas RF3, RF4) ─► Handlers HTTP ─► Templates
```

## Estructura del proyecto

```
reservas-peluqueria/
├── go.mod
├── docs/requisitos.md     # este documento
├── internal/
│   ├── models/            # structs Servicio y Reserva
│   ├── db/                # conexión y creación de tablas
│   ├── repository/        # consultas SQL
│   ├── service/           # lógica de negocio (solapamientos, horario)
│   └── handlers/          # handlers HTTP
├── templates/             # vistas HTML
└── static/                # CSS
```
