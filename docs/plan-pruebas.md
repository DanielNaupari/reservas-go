# Plan de pruebas — Reservas Peluquería

## 1. Objetivo

Verificar que la aplicación cumple los requisitos de `docs/requisitos.md`.
Los **resultados esperados se derivan de los requisitos**, no del código: si el código
hace algo distinto a lo especificado, la prueba debe fallar y señalarlo.

## 2. Base de requisitos

| ID  | Requisito | Origen |
|-----|-----------|--------|
| RF1 | Listar servicios con nombre, duración y precio | requisitos.md |
| RF2 | Crear reserva con nombre, teléfono, servicio, fecha y hora | requisitos.md |
| RF3 | Rechazar reservas que se solapen con otra reserva **activa** | requisitos.md |
| RF4 | Horario L–S 9:00–18:00; la cita debe **terminar** a las 18:00 como máximo | requisitos.md |
| RF5 | Listar las reservas de un día, ordenadas por hora | requisitos.md |
| RF6 | Cancelar reserva: pasa a `cancelada` y libera el hueco | requisitos.md |
| RF7 | Rechazar reservas en fechas u horas pasadas | Añadido en la Actividad 1 (turno 7) |

> **Hallazgo del análisis:** RF7 está implementado pero **no figura en `docs/requisitos.md`**.
> Se incluye en el plan porque fue un requisito pedido explícitamente; conviene añadirlo
> al documento de requisitos para mantener la trazabilidad.

## 3. Funcionalidades críticas y priorización por riesgo

Riesgo = probabilidad de fallo × impacto para el negocio (una peluquería con citas dobles
o fuera de horario pierde clientes y tiempo).

| Prioridad | Funcionalidad | Req. | Por qué es crítica |
|-----------|---------------|------|--------------------|
| **Alta** | Detección de solapamientos | RF3 | Núcleo del negocio. Lógica de intervalos con muchos casos límite (contiguos, contenidos, cancelados). |
| **Alta** | Validación de horario | RF4 | Casos límite de hora exacta (9:00, 18:00) y de duración del servicio. Fácil equivocarse con `<` / `<=`. |
| **Alta** | Reservas simultáneas | RF3 | Dos peticiones a la vez podrían ocupar el mismo hueco (condición de carrera). Difícil de detectar a mano. |
| **Alta** | Rechazo de fechas pasadas | RF7 | Depende de la hora actual: riesgo de pruebas no deterministas. |
| **Media** | Validación de datos obligatorios | RF2 | Entradas vacías o con solo espacios; servicio inexistente. |
| **Media** | Cancelación | RF6 | Debe liberar el hueco y no permitir cancelar dos veces. |
| **Media** | Listado diario | RF5 | Filtro por día (límites de medianoche) y orden por hora. |
| **Media** | Respuestas HTTP y mensajes de error | RF2–RF7 | Códigos de estado, redirecciones, que el usuario vea el motivo del rechazo y no pierda lo escrito. |
| **Media** | Seguridad de las entradas | RF2 | Nombres con HTML/JS (XSS) e inyección SQL. |
| **Baja** | Listado de servicios | RF1 | Consulta simple con datos iniciales fijos. |
| **Baja** | Presentación (estilos, móvil) | — | Sin impacto funcional; se cubre con una comprobación de interfaz. |

## 4. Alcance por nivel

| Nivel | Qué se prueba | Herramienta | Aislamiento |
|-------|---------------|-------------|-------------|
| **Unitarias** | Reglas de negocio de `internal/service` | `testing` de Go, tablas de casos | Almacén falso en memoria (interfaz `Almacen`) y **reloj fijo** (`ConReloj`) |
| **Integración — datos** | `internal/repository` + `internal/db` contra SQLite real | `testing` de Go | Base de datos temporal por prueba (`t.TempDir()`) |
| **Integración — HTTP** | Rutas de `internal/handlers` con servicio y BD reales | `net/http/httptest` | Servidor en memoria + BD temporal |
| **Interfaz (E2E)** | Flujos completos en el navegador | Playwright (Node) | App arrancada con BD temporal |

**Fuera de alcance:** rendimiento y carga, compatibilidad entre navegadores (solo Chromium),
accesibilidad completa, formato del teléfono (no especificado en los requisitos).

**Criterio de cobertura:** cubrir todos los requisitos y sus casos límite. Objetivo orientativo
de cobertura de código ≥ 80 % en `service` y `repository`; no se persigue el 100 %.

## 5. Casos de prueba

Fecha de referencia para el reloj fijo: **lunes 2027-01-11 08:00** (hora local).
Servicios de ejemplo: Corte 30 min, Corte y barba 45 min, Tinte 90 min, Mechas 120 min.

### 5.1 Unitarias — servicio de reservas

| ID | Req. | Caso | Resultado esperado |
|----|------|------|--------------------|
| U01 | RF2 | Solicitud válida (lunes 10:00, Corte) | Se guarda; devuelve id |
| U02 | RF2 | Nombre vacío | `ErrDatosInvalidos` |
| U03 | RF2 | Nombre solo con espacios | `ErrDatosInvalidos` |
| U04 | RF2 | Teléfono vacío | `ErrDatosInvalidos` |
| U05 | RF2 | Sin servicio (id 0) | `ErrDatosInvalidos` |
| U06 | RF2 | Sin fecha/hora | `ErrDatosInvalidos` |
| U07 | RF2 | Servicio inexistente (id 999) | `ErrServicioNoExiste` |
| U08 | RF2 | Nombre y teléfono con espacios alrededor | Se guardan recortados |
| U09 | RF4 | Domingo 10:00 | `ErrFueraDeHorario` |
| U10 | RF4 | Sábado 10:00 | Se acepta |
| U11 | RF4 | Empieza 8:59 | `ErrFueraDeHorario` |
| U12 | RF4 | Empieza 9:00 exactas | Se acepta (límite inferior incluido) |
| U13 | RF4 | Corte 30 min a las 17:30 → termina 18:00 | Se acepta (límite superior incluido) |
| U14 | RF4 | Corte 30 min a las 17:31 → termina 18:01 | `ErrFueraDeHorario` |
| U15 | RF4 | Mechas 120 min a las 16:30 → termina 18:30 | `ErrFueraDeHorario` |
| U16 | RF4 | Empieza 18:00 | `ErrFueraDeHorario` |
| U17 | RF3 | Existe 10:00–10:30; nueva 10:15 | `ErrSolapamiento` |
| U18 | RF3 | Existe 10:00–10:30; nueva 9:45 (Corte, termina 10:15) | `ErrSolapamiento` |
| U19 | RF3 | Existe 10:00–11:30 (Tinte); nueva 10:30 Corte (contenida) | `ErrSolapamiento` |
| U20 | RF3 | Existe 10:30–11:00 (Corte); nueva 10:00 Tinte (la contiene) | `ErrSolapamiento` |
| U21 | RF3 | Existe 10:00–10:30; nueva 10:30 (contigua después) | Se acepta |
| U22 | RF3 | Existe 10:30–11:00; nueva 10:00 Corte (contigua antes) | Se acepta |
| U23 | RF3 | Misma hora exacta que una existente | `ErrSolapamiento` |
| U24 | RF3, RF6 | Coincide con una reserva **cancelada** | Se acepta |
| U25 | RF3 | Misma hora pero otro día | Se acepta |
| U26 | RF7 | Sábado anterior (2027-01-09) 10:00 | `ErrFechaPasada` |
| U27 | RF7 | Hoy, hora ya pasada (reloj 12:00, reserva 10:00) | `ErrFechaPasada` |
| U28 | RF7 | Hoy, hora futura (reloj 08:00, reserva 10:00) | Se acepta |
| U29 | RF3 | 20 peticiones concurrentes al mismo hueco | Exactamente 1 éxito y 19 `ErrSolapamiento` |
| U30 | — | El almacén falla al guardar/consultar | El error se propaga (no se oculta) |

### 5.2 Integración — repositorio y base de datos

| ID | Req. | Caso | Resultado esperado |
|----|------|------|--------------------|
| R01 | RF1 | BD nueva | Se crean las tablas y los 5 servicios de ejemplo |
| R02 | RF1 | Abrir dos veces la misma BD | Los servicios no se duplican |
| R03 | RF1 | `ListarServicios` | 5 servicios ordenados por nombre con duración y precio |
| R04 | RF2 | `ObtenerServicio` existente / inexistente | Servicio / `ErrNoEncontrado` |
| R05 | RF2 | `CrearReserva` y leerla | Mismos datos; estado `activa`; fecha y hora conservadas |
| R06 | RF5 | Reservas en tres días distintos; listar el del medio | Solo las de ese día |
| R07 | RF5 | Reservas creadas en desorden | Devueltas ordenadas por hora |
| R08 | RF5 | Reserva a las 00:00 del día siguiente | No aparece en el día anterior |
| R09 | RF5 | Listado incluye el servicio (JOIN) | `Servicio` relleno; `Fin()` correcto |
| R10 | RF6 | Cancelar activa | Estado `cancelada` |
| R11 | RF6 | Cancelar dos veces / id inexistente | `ErrNoEncontrado` |
| R12 | — | Servicio_id inexistente al insertar | Error por clave foránea |
| R13 | RF2 | Nombre con `'; DROP TABLE reservas; --` | Se guarda literal; la tabla sigue existiendo |

### 5.3 Integración — HTTP

| ID | Req. | Petición | Resultado esperado |
|----|------|----------|--------------------|
| H01 | RF1 | `GET /` | 200; contiene los 5 servicios y sus precios |
| H02 | RF2 | `GET /reservas/nueva?servicio=2` | 200; el servicio 2 aparece seleccionado |
| H03 | RF2 | `POST /reservas` válido | 303 a `/reservas?fecha=…&ok=creada`; la reserva existe |
| H04 | RF3 | `POST` solapado | 422; mensaje de solapamiento; el formulario conserva los datos |
| H05 | RF4 | `POST` en domingo | 422; mensaje de horario |
| H06 | RF7 | `POST` en el pasado | 422; mensaje de fecha pasada |
| H07 | RF2 | `POST` con campos vacíos | 422; indica qué falta |
| H08 | RF2 | `POST` con hora mal formada (`25:99`) | 422; mensaje de formato |
| H09 | RF5 | `GET /reservas?fecha=…` | 200; reservas del día en orden |
| H10 | RF5 | `GET /reservas?fecha=no-es-fecha` | 400 |
| H11 | RF6 | `POST /reservas/{id}/cancelar` | 303 al listado con `ok=cancelada`; estado cancelado |
| H12 | RF6 | Cancelar inexistente / ya cancelada | 404 |
| H13 | RF6 | Cancelar con id no numérico | 400 |
| H14 | RF2 | Nombre `<script>alert(1)</script>` | Se muestra escapado en el listado (sin XSS) |
| H15 | — | `GET /static/estilos.css` | **Movido a E2E (E07):** los estáticos los sirve `main.go`, no `handlers.Rutas()` |
| H16 | — | Método no permitido (`DELETE /reservas`) | 405 |

### 5.4 Interfaz (E2E con Playwright)

| ID | Req. | Flujo | Resultado esperado |
|----|------|-------|--------------------|
| E01 | RF1, RF2 | Inicio → "Reservar" en un servicio → formulario | El servicio llega preseleccionado |
| E02 | RF2, RF5 | Rellenar y enviar una reserva válida | Aviso "Reserva creada"; aparece en el listado del día |
| E03 | RF3 | Intentar reservar el mismo hueco | Mensaje de error visible; los datos siguen en el formulario |
| E04 | RF6 | Cancelar la reserva desde el listado | Aviso "Reserva cancelada"; estado cancelada; sin botón Cancelar |
| E05 | RF5 | Cambiar el día con el selector | Muestra las reservas del día elegido |
| E06 | — | Vista móvil (390 px) | Menú visible y sin desplazamiento horizontal |
| E07 | — | La hoja de estilos se carga (antes H15) | `/static/estilos.css` responde 200 `text/css` y se aplica a la página |

## 6. Casos límite y riesgos a vigilar

- **Límites de horario** (9:00 y 18:00 exactas): los requisitos dicen que la cita debe
  terminar "a las 18:00 como máximo", así que terminar justo a las 18:00 **se acepta**.
- **Intervalos contiguos** (una termina 10:30, otra empieza 10:30): no se solapan.
- **Determinismo**: ninguna prueba debe depender de la fecha real; usar reloj fijo en
  unitarias y fechas lejanas en el futuro en integración y E2E.
- **Zona horaria**: las fechas se guardan como texto en hora local; las pruebas deben
  construir las fechas con `time.Local`.
- **No especificado**: el formulario sugiere intervalos de 15 min, pero los requisitos no
  lo exigen; el servidor acepta cualquier minuto. No se prueba como error.

## 7. Trazabilidad requisito → pruebas

| Req. | Unitarias | Integración | HTTP | E2E |
|------|-----------|-------------|------|-----|
| RF1 | — | R01–R03 | H01 | E01 |
| RF2 | U01–U08 | R04, R05, R13 | H02, H03, H07, H08, H14 | E01, E02 |
| RF3 | U17–U25, U29 | — | H04 | E03 |
| RF4 | U09–U16 | — | H05 | — |
| RF5 | — | R06–R09 | H09, H10 | E02, E05 |
| RF6 | U24 | R10, R11 | H11–H13 | E04 |
| RF7 | U26–U28 | — | H06 | — |

## 8. Criterios de finalización

- Todos los casos de prioridad **Alta** implementados y en verde.
- Cada requisito cubierto al menos en un nivel.
- Cualquier fallo se analiza: **¿es error del código o de la prueba?** Si la prueba
  contradice un requisito, se corrige la prueba; si el código contradice un requisito,
  se documenta como defecto encontrado.
