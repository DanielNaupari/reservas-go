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
