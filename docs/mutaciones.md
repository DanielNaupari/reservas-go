# Test de mutación — servicio de reservas

**Objetivo:** comprobar que las pruebas unitarias (U01–U30) **detectan errores reales** y no
se limitan a confirmar lo que ya hace el código. Una cobertura del 100 % solo indica que se
ejecutó cada línea, no que se comprobara bien.

**Método:** se introdujo, de uno en uno, un error realista en `internal/service/reservas.go`,
se ejecutaron las pruebas con `go test -race` y se restauró el original. Tras la última
mutación se verificó con una suma SHA-1 que el fichero es idéntico al original
(`b5e8f748…`) y que las 30 pruebas vuelven a pasar.

## Resultados

| ID | Error introducido | Cambio en el código | Requisito | Prueba que lo detecta | ¿Detectado? |
|----|-------------------|---------------------|-----------|-----------------------|-------------|
| M1 | Límite de cierre excluido: una cita que termina justo a las 18:00 se rechaza | `fin.After(cierre)` → `!fin.Before(cierre)` | RF4 | **U13** termina_18_00_exactas | ✅ Siempre |
| M2 | Citas contiguas tratadas como solapadas (`<=` en lugar de `<`) | `inicio.Before(r.Fin()) && r.Inicio.Before(fin)` → `!inicio.After(r.Fin()) && !r.Inicio.After(fin)` | RF3 | **U21** contigua_despues, **U22** contigua_antes | ✅ Siempre |
| M3 | Las reservas canceladas siguen bloqueando el hueco | Se anula el `continue` de las reservas no activas | RF3, RF6 | **U24** coincide_con_cancelada | ✅ Siempre |
| M4 | Sin exclusión mutua: comprobar y guardar ya no es atómico | Se eliminan `s.mu.Lock()` / `defer s.mu.Unlock()` | RF3 | **U29** concurrencia | ⚠️ Solo a veces → ✅ **Siempre tras mejorar U29** (ver abajo) |
| M5 | Fecha pasada comparada solo por día: se acepta una hora ya pasada de hoy | `sol.Inicio.Before(ahora)` → `sol.Inicio.Before(inicio del día de ahora)` | RF7 | **U27** hoy_hora_ya_pasada | ✅ Siempre |

**Puntuación de mutación: 5/5 mutaciones detectadas.** En la primera versión M4 se detectaba
de forma no fiable; tras mejorar U29 se detecta en el 100 % de las ejecuciones.

### Salida de las pruebas con cada mutación (extracto)

```
M1  --- FAIL: TestCrearReserva_Horario/U13_termina_18_00_exactas
    se esperaba que la reserva se aceptara, pero devolvió: la reserva está fuera del
    horario de apertura: la cita terminaría a las 18:00 y se cierra a las 18:00

M2  --- FAIL: TestCrearReserva_Solapamientos/U21_contigua_despues
    --- FAIL: TestCrearReserva_Solapamientos/U22_contigua_antes
    se esperaba que la reserva se aceptara, pero devolvió: ya existe una reserva en ese
    horario: ocupado de 10:00 a 10:30

M3  --- FAIL: TestCrearReserva_Solapamientos/U24_coincide_con_cancelada
    se esperaba que la reserva se aceptara, pero devolvió: ya existe una reserva en ese
    horario: ocupado de 10:00 a 10:30

M4  --- FAIL: TestCrearReserva_U29_Concurrencia
    reservas aceptadas = 2, se esperaba exactamente 1
    reservas guardadas = 2, se esperaba 1

M5  --- FAIL: TestCrearReserva_FechasPasadas/U27_hoy_hora_ya_pasada
    error = <nil>, se esperaba no se puede reservar en una fecha u hora pasada
```

En todos los casos **falla solo la prueba del caso límite correspondiente** y el resto
sigue en verde: cada prueba comprueba una regla concreta.

## Hallazgo: la prueba de concurrencia (U29) es débil

Con la mutación M4 se midió cuántas veces la detecta U29 en 200 ejecuciones:

| Ejecución | Fallos detectados | Tasa de detección |
|-----------|-------------------|-------------------|
| `go test -count=200` | 6 / 200 | **3 %** |
| `go test -race -count=200` | 23 / 200 | **11,5 %** |

**Causa:** el almacén falso responde de forma instantánea, así que la ventana entre
"comprobar si el hueco está libre" y "guardar la reserva" es tan corta que las goroutines
casi nunca se cruzan en ella. La prueba **pasa casi siempre aunque el código esté mal**.
El detector de carreras (`-race`) no lo señala como carrera de datos porque el almacén
falso protege sus propios datos con un mutex: el error es **lógico** (dos reservas en el
mismo hueco), no un acceso concurrente a memoria.

**Conclusión:** sin el test de mutación, U29 en verde habría dado una falsa sensación de
seguridad. Es exactamente el riesgo señalado en clase: una prueba que pasa no demuestra
que detecte el fallo.

## Mejora de U29 y verificación

**Cambio en la prueba** (el código de la aplicación no se tocó):

- El almacén falso tiene un nuevo campo `pausaListar`. Al listar reservas, lee el estado,
  suelta su propio candado y **espera** antes de devolver el resultado, como haría una
  consulta real a una base de datos lenta.
- U29 activa una pausa de **5 ms**. Así, si el servicio no protege la sección
  "comprobar → guardar", las 20 goroutines leen el hueco libre antes de que ninguna
  guarde, y todas lo reservan.
- El resto de pruebas no usa la pausa y siguen siendo instantáneas.

**Verificación (200 ejecuciones en cada escenario):**

| Escenario | `go test -count=200` | `go test -race -count=200` |
|-----------|----------------------|----------------------------|
| Código original (con mutex) | ✅ 200/200 pasan | ✅ 200/200 pasan |
| Mutación M4 (sin mutex) | ❌ **200/200 fallan** | ❌ **200/200 fallan** |

Con la mutación, cada ejecución informa `reservas aceptadas = 20, se esperaba exactamente 1`:
sin exclusión mutua **todas** las peticiones se cuelan, no solo dos.

| | Antes | Después |
|---|---|---|
| Detección de M4 sin `-race` | 3 % | **100 %** |
| Detección de M4 con `-race` | 11,5 % | **100 %** |
| Duración de U29 con mutex | < 1 ms | ~110 ms (20 × 5 ms en serie) |

El coste es de unos 0,1 s por ejecución, aceptable a cambio de una prueba determinista.
Tras la verificación se restauró el código original (SHA-1 `b5e8f748…` comprobado) y las
30 pruebas unitarias pasan con `-race`.

---

# Mutación de interfaz (E2E) — vista móvil

## M6: se elimina el CSS de móvil

**Error introducido:** se borra el bloque `@media (max-width: 600px)` de `static/estilos.css`,
que es la corrección de la vista móvil hecha en la Actividad 1 (turno 11).
**Prueba responsable:** E06 (vista móvil a 390 px).

### Primera versión de E06: no detectaba el fallo

E06 comprobaba que los enlaces del menú fueran visibles y estuvieran dentro de la pantalla
y que ninguna página fuera más ancha que la pantalla. **Con el CSS de móvil eliminado
seguía en verde.**

Medición de la página a 390 px sin el bloque `@media`:

| Página | Ancho de la página | Tabla: contenido / visible | Botón de acción (borde derecho) | Altura de los enlaces del menú |
|--------|--------------------|----------------------------|---------------------------------|-------------------------------|
| `/` | 390 px ✅ | **403** / 292 px | "Reservar" en **x = 440** | **64 px** (2 líneas) |
| `/reservas` | 390 px ✅ | **607** / 292 px | "Cancelar" en **x = 644** | **64 px** (2 líneas) |

**Causa:** la tabla está dentro de un contenedor con desplazamiento horizontal propio, así
que **la página no crece**: el contenido sobrante se desplaza dentro de la tarjeta y los
botones quedan fuera de la vista. Los enlaces del menú se parten en dos líneas, pero no se
salen de la pantalla. E06 medía justo las dos cosas que no cambian con este fallo.

### Segunda versión de E06

Comprueba lo que de verdad se rompe en móvil:

1. Cada enlace del menú ocupa **una sola línea** (se cuentan los rectángulos del texto).
2. Ninguna tabla necesita **desplazamiento interno** (`scrollWidth ≤ clientWidth` de su contenedor).
3. Los 5 botones **Reservar** y el botón **Cancelar** quedan **dentro del ancho de la pantalla**.
4. Ninguna página es más ancha que la pantalla (la comprobación original se mantiene).

Durante la mejora aparecieron dos problemas en la propia prueba:

- **Se detenía en el primer fallo** (el menú) y no demostraba que las comprobaciones de
  tabla y botones funcionaran → las mediciones pasan a `expect.soft`, que anota cada
  fallo y continúa.
- **Los botones fuera de pantalla no se detectaban** porque la prueba llamaba a
  `scrollIntoViewIfNeeded()` antes de medir: el navegador desplazaba la tabla hasta dejar
  el botón visible, **ocultando el fallo que se buscaba**. Se eliminó; solo se mide la
  posición horizontal.

E06 además crea su propia reserva (lunes 2027-03-08) para no depender de otras pruebas.

### Verificación

| Escenario | Resultado de E06 |
|-----------|------------------|
| CSS original | ✅ pasa (suite completa 7/7 en 3 ejecuciones seguidas) |
| Sin el bloque `@media` (M6) | ❌ falla con **10 errores** |

Errores detectados con M6:

```
el enlace "Nueva reserva" ocupa una sola línea         Expected: 1      Received: 2
el enlace "Reservas del día" ocupa una sola línea      Expected: 1      Received: 2
la tabla de / cabe sin desplazarse                     Expected: <= 292 Received: 403
la tabla de /reservas?fecha=2027-03-08 cabe sin desp.  Expected: <= 292 Received: 607
el botón Reservar nº 1..5 termina dentro de la pantalla Expected: <= 390 Received: 440  (×5)
el botón Cancelar termina dentro de la pantalla        Expected: <= 390 Received: 643.6
```

Tras la verificación se restauró el CSS original (SHA-1 `3bb4ed90…` comprobado).

## Resumen de todas las mutaciones

| ID | Mutación | Primera versión de la prueba | Versión final |
|----|----------|------------------------------|---------------|
| M1 | Límite de cierre excluido | ✅ U13 | ✅ U13 |
| M2 | Contiguas como solapadas | ✅ U21, U22 | ✅ U21, U22 |
| M3 | Canceladas bloquean el hueco | ✅ U24 | ✅ U24 |
| M4 | Sin mutex | ⚠️ U29 detecta 3–11 % | ✅ U29 detecta 100 % |
| M5 | Fecha pasada solo por día | ✅ U27 | ✅ U27 |
| M6 | Sin CSS de móvil | ❌ E06 no detecta | ✅ E06 detecta 10 fallos |

**6/6 mutaciones detectadas en la versión final.** Dos de las seis pruebas generadas en
primera instancia (U29 y E06) **pasaban en verde sin proteger realmente** el requisito;
solo el test de mutación lo puso de manifiesto.
