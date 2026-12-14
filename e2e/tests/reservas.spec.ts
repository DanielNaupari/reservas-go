// Pruebas de interfaz (E2E) — casos E01–E07 de docs/plan-pruebas.md.
//
// La app se arranca sola (ver playwright.config.ts) con una base de datos vacía.
// Aquí el servidor corre con el reloj real, así que se usan fechas FUTURAS FIJAS
// (marzo de 2027, de lunes a viernes) para que el resultado no dependa del día de
// ejecución. Cada prueba usa su propio día para no interferir con las demás.
//
// Los selectores son accesibles: roles (link, button, row, alert, status...) y
// etiquetas de formulario (getByLabel), como los usaría una persona.

import { test, expect, type Page, type Locator } from '@playwright/test';

// Fechas de prueba (todas laborables).
const DIA = {
  e02: '2027-03-01', // lunes
  e03: '2027-03-02', // martes
  e04: '2027-03-03', // miércoles
  e05a: '2027-03-04', // jueves
  e05b: '2027-03-05', // viernes
  e06: '2027-03-08', // lunes (día propio de E06)
};

// Texto de cada opción del desplegable de servicios.
const SERVICIO = {
  corte: 'Corte de pelo (30 min · 15.00 €)',
  barba: 'Corte y barba (45 min · 22.00 €)',
  tinte: 'Tinte (90 min · 45.00 €)',
};

type DatosReserva = {
  servicio: string;
  nombre: string;
  telefono: string;
  fecha: string; // AAAA-MM-DD
  hora: string; // HH:MM
};

/** Rellena y envía el formulario de nueva reserva. */
async function enviarReserva(page: Page, d: DatosReserva) {
  await page.goto('/reservas/nueva');
  await page.getByLabel('Servicio').selectOption({ label: d.servicio });
  await page.getByLabel('Nombre').fill(d.nombre);
  await page.getByLabel('Teléfono').fill(d.telefono);
  await page.getByLabel('Fecha').fill(d.fecha);
  await page.getByLabel('Hora').fill(d.hora);
  await page.getByRole('button', { name: 'Reservar' }).click();
}

/** Crea una reserva y comprueba que se aceptó. */
async function reservar(page: Page, d: DatosReserva) {
  await enviarReserva(page, d);
  await expect(page.getByRole('status')).toHaveText('Reserva creada correctamente.');
}

/** Formato dd/mm/aaaa que muestra la app en los títulos. */
function fechaVisible(iso: string) {
  const [a, m, d] = iso.split('-');
  return `${d}/${m}/${a}`;
}

// ---------------------------------------------------------------------------

test('E01 · desde el inicio, "Reservar" abre el formulario con el servicio preseleccionado (RF1, RF2)', async ({ page }) => {
  await page.goto('/');
  await expect(page.getByRole('heading', { name: 'Nuestros servicios' })).toBeVisible();

  const filaTinte = page.getByRole('row', { name: /Tinte/ });
  await expect(filaTinte).toContainText('90 min');
  await expect(filaTinte).toContainText('45.00 €');

  await filaTinte.getByRole('link', { name: 'Reservar' }).click();

  await expect(page).toHaveURL(/\/reservas\/nueva\?servicio=\d+/);
  await expect(page.getByRole('heading', { name: 'Nueva reserva' })).toBeVisible();
  await expect(page.getByLabel('Servicio').locator('option:checked')).toHaveText(SERVICIO.tinte);
});

test('E02 · una reserva válida se crea y aparece en el listado del día (RF2, RF5)', async ({ page }) => {
  await enviarReserva(page, {
    servicio: SERVICIO.corte, nombre: 'Ana E2E', telefono: '600111222', fecha: DIA.e02, hora: '10:00',
  });

  await expect(page).toHaveURL(new RegExp(`/reservas\\?fecha=${DIA.e02}&ok=creada`));
  await expect(page.getByRole('status')).toHaveText('Reserva creada correctamente.');
  await expect(page.getByRole('heading', { name: `Reservas del ${fechaVisible(DIA.e02)}` })).toBeVisible();

  const fila = page.getByRole('row', { name: /Ana E2E/ });
  await expect(fila).toContainText('10:00 – 10:30');
  await expect(fila).toContainText('Corte de pelo');
  await expect(fila).toContainText('600111222');
  await expect(fila).toContainText('activa');
});

test('E03 · reservar un hueco ocupado muestra el error y conserva los datos (RF3)', async ({ page }) => {
  await reservar(page, {
    servicio: SERVICIO.corte, nombre: 'Primera E2E', telefono: '600000001', fecha: DIA.e03, hora: '11:00',
  });

  await enviarReserva(page, {
    servicio: SERVICIO.barba, nombre: 'Segunda E2E', telefono: '600000002', fecha: DIA.e03, hora: '11:15',
  });

  await expect(page.getByRole('alert')).toContainText('Ya existe una reserva en ese horario');
  await expect(page.getByRole('alert')).toContainText('ocupado de 11:00 a 11:30');
  // Lo escrito sigue en el formulario para no tener que repetirlo.
  await expect(page.getByLabel('Nombre')).toHaveValue('Segunda E2E');
  await expect(page.getByLabel('Teléfono')).toHaveValue('600000002');
  await expect(page.getByLabel('Fecha')).toHaveValue(DIA.e03);
  await expect(page.getByLabel('Hora')).toHaveValue('11:15');
  await expect(page.getByLabel('Servicio').locator('option:checked')).toHaveText(SERVICIO.barba);

  // Y no se ha guardado.
  await page.goto(`/reservas?fecha=${DIA.e03}`);
  await expect(page.getByRole('row', { name: /Segunda E2E/ })).toHaveCount(0);
});

test('E04 · cancelar desde el listado marca la reserva como cancelada (RF6)', async ({ page }) => {
  await reservar(page, {
    servicio: SERVICIO.corte, nombre: 'Cancelar E2E', telefono: '600000003', fecha: DIA.e04, hora: '12:00',
  });

  const fila = page.getByRole('row', { name: /Cancelar E2E/ });
  await fila.getByRole('button', { name: 'Cancelar' }).click();

  await expect(page).toHaveURL(new RegExp(`/reservas\\?fecha=${DIA.e04}&ok=cancelada`));
  await expect(page.getByRole('status')).toHaveText('Reserva cancelada.');
  await expect(fila).toContainText('cancelada');
  await expect(fila.getByRole('button', { name: 'Cancelar' })).toHaveCount(0);

  // RF6: el hueco queda libre y se puede volver a reservar.
  await reservar(page, {
    servicio: SERVICIO.corte, nombre: 'Nueva E2E', telefono: '600000004', fecha: DIA.e04, hora: '12:00',
  });
  await expect(page.getByRole('row', { name: /Nueva E2E/ })).toContainText('activa');
});

test('E05 · el selector de día muestra las reservas del día elegido (RF5)', async ({ page }) => {
  await reservar(page, {
    servicio: SERVICIO.corte, nombre: 'Jueves E2E', telefono: '600000005', fecha: DIA.e05a, hora: '09:30',
  });
  await reservar(page, {
    servicio: SERVICIO.tinte, nombre: 'Viernes E2E', telefono: '600000006', fecha: DIA.e05b, hora: '15:00',
  });

  await page.goto(`/reservas?fecha=${DIA.e05a}`);
  await expect(page.getByRole('row', { name: /Jueves E2E/ })).toBeVisible();
  await expect(page.getByRole('row', { name: /Viernes E2E/ })).toHaveCount(0);

  await page.getByLabel('Día').fill(DIA.e05b);
  await page.getByRole('button', { name: 'Ver' }).click();

  await expect(page).toHaveURL(new RegExp(`fecha=${DIA.e05b}`));
  await expect(page.getByRole('heading', { name: `Reservas del ${fechaVisible(DIA.e05b)}` })).toBeVisible();
  await expect(page.getByRole('row', { name: /Viernes E2E/ })).toContainText('15:00 – 16:30');
  await expect(page.getByRole('row', { name: /Jueves E2E/ })).toHaveCount(0);
});

// E06 · versión 2. La primera versión solo comprobaba que la página no fuera más ancha
// que la pantalla y que el menú fuera visible, y seguía en verde aunque se quitara todo
// el CSS de móvil (ver docs/mutaciones.md, M6): la tabla se desplazaba dentro de su caja
// y los botones quedaban fuera de la pantalla sin que la página creciera.
// Esta versión comprueba lo que de verdad se rompe.
test('E06 · en móvil (390 px) menú en una línea, tablas sin desplazamiento y botones en pantalla', async ({ page }) => {
  const ANCHO = 390;
  await page.setViewportSize({ width: ANCHO, height: 844 });

  // Datos propios: una reserva activa para que exista un botón Cancelar.
  await reservar(page, {
    servicio: SERVICIO.corte, nombre: 'Movil E2E', telefono: '600000007', fecha: DIA.e06, hora: '10:00',
  });

  /** Comprueba que un elemento queda entero dentro del ancho de la pantalla. */
  async function dentroDePantalla(elemento: Locator, descripcion: string) {
    // Sin scrollIntoViewIfNeeded(): desplazaría la tabla para mostrar el botón y
    // ocultaría justo el fallo que se quiere detectar. Solo se mide la posición horizontal.
    const caja = await elemento.boundingBox();
    expect(caja, `posición de ${descripcion}`).not.toBeNull();
    expect.soft(caja!.x, `${descripcion} empieza dentro de la pantalla`).toBeGreaterThanOrEqual(0);
    expect.soft(caja!.x + caja!.width, `${descripcion} termina dentro de la pantalla`).toBeLessThanOrEqual(ANCHO);
  }

  /** Comprueba que ninguna tabla de la página necesita desplazamiento horizontal propio. */
  async function tablasSinDesplazamiento(ruta: string) {
    const tablas = await page.locator('table').evaluateAll((ts) =>
      ts.map((t) => {
        const caja = t.parentElement!;
        return { real: caja.scrollWidth, visible: caja.clientWidth };
      }),
    );
    expect(tablas.length, `hay tablas en ${ruta}`).toBeGreaterThan(0);
    for (const t of tablas) {
      expect.soft(t.real, `la tabla de ${ruta} cabe sin desplazarse (${t.real}px de contenido en ${t.visible}px)`)
        .toBeLessThanOrEqual(t.visible);
    }
  }

  // Las mediciones usan expect.soft: si algo falla, se anota y se sigue comprobando,
  // para que un solo fallo no oculte los demás.

  // 1. Menú: cada enlace visible, dentro de la pantalla y en UNA sola línea.
  await page.goto('/');
  const menu = page.getByRole('navigation', { name: 'Principal' });
  for (const nombre of ['Servicios', 'Nueva reserva', 'Reservas del día']) {
    const enlace = menu.getByRole('link', { name: nombre });
    await expect(enlace).toBeVisible();
    await dentroDePantalla(enlace, `el enlace "${nombre}"`);
    const lineas = await enlace.evaluate((el) => {
      const rango = document.createRange();
      rango.selectNodeContents(el);
      return rango.getClientRects().length;
    });
    expect.soft(lineas, `el enlace "${nombre}" ocupa una sola línea`).toBe(1);
  }

  // 2. Servicios: tabla sin desplazamiento y los 5 botones "Reservar" en pantalla.
  await tablasSinDesplazamiento('/');
  const reservarBotones = page.getByRole('link', { name: 'Reservar', exact: true });
  await expect(reservarBotones).toHaveCount(5);
  for (let i = 0; i < 5; i++) {
    await dentroDePantalla(reservarBotones.nth(i), `el botón Reservar nº ${i + 1}`);
  }

  // 3. Reservas del día: tabla sin desplazamiento y el botón "Cancelar" en pantalla.
  const listado = `/reservas?fecha=${DIA.e06}`;
  await page.goto(listado);
  await tablasSinDesplazamiento(listado);
  const cancelar = page.getByRole('button', { name: 'Cancelar' });
  await expect(cancelar).toHaveCount(1);
  await dentroDePantalla(cancelar, 'el botón Cancelar');

  // 4. Ninguna página es más ancha que la pantalla.
  for (const ruta of ['/', listado, '/reservas/nueva']) {
    await page.goto(ruta);
    const { scroll, visible } = await page.evaluate(() => ({
      scroll: document.documentElement.scrollWidth,
      visible: document.documentElement.clientWidth,
    }));
    expect.soft(scroll, `ancho del contenido en ${ruta}`).toBeLessThanOrEqual(visible);
  }
});

test('E07 · la hoja de estilos se sirve y se aplica a la página (antes H15)', async ({ page, request }) => {
  const respuesta = await request.get('/static/estilos.css');
  expect(respuesta.status()).toBe(200);
  expect(respuesta.headers()['content-type']).toContain('text/css');

  await page.goto('/');
  // Si el CSS se aplica, la cabecera tiene el fondo oscuro definido en --texto (#1c1f24).
  const fondo = await page.getByRole('banner').evaluate((el) => getComputedStyle(el).backgroundColor);
  expect(fondo).toBe('rgb(28, 31, 36)');
});
