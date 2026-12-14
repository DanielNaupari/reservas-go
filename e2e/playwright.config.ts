import { defineConfig, devices } from '@playwright/test';

// Puerto exclusivo para E2E, para no chocar con una instancia de desarrollo (8080).
const PUERTO = 8099;
const URL_BASE = `http://localhost:${PUERTO}`;

export default defineConfig({
  testDir: './tests',

  // Todas las pruebas comparten la misma base de datos: se ejecutan en serie
  // para que una reserva de una prueba no interfiera con otra.
  fullyParallel: false,
  workers: 1,

  forbidOnly: !!process.env.CI,
  retries: process.env.CI ? 1 : 0,

  reporter: [
    ['list'],
    ['html', { open: 'never' }],
  ],

  use: {
    baseURL: URL_BASE,
    locale: 'es-ES',
    trace: 'retain-on-failure',
    screenshot: 'only-on-failure',
  },

  projects: [
    {
      name: 'chromium',
      use: { ...devices['Desktop Chrome'] },
    },
  ],

  // Arranca la app con una base de datos nueva en cada ejecución, para que
  // las pruebas partan siempre del mismo estado (5 servicios, sin reservas).
  webServer: {
    command:
      `rm -f e2e/.tmp/e2e.db* && mkdir -p e2e/.tmp && ` +
      `go run . -addr :${PUERTO} -db e2e/.tmp/e2e.db`,
    cwd: '..',
    url: URL_BASE,
    // Nunca reutilizar un servidor ya arrancado: podría tener datos de otra ejecución.
    reuseExistingServer: false,
    timeout: 120_000,
    stdout: 'pipe',
  },
});
