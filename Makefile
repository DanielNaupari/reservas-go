# Entorno de pruebas — Reservas Peluquería
#
#   make test-unit         pruebas unitarias (reglas de negocio, sin base de datos)
#   make test-integration  pruebas de integración (SQLite temporal + HTTP con httptest)
#   make test              unitarias + integración
#   make cover             cobertura en consola (coverage.out)
#   make cover-html        informe de cobertura navegable (coverage.html)
#   make e2e-install       instala Playwright y Chromium (solo la primera vez)
#   make e2e               pruebas de interfaz con Playwright
#   make e2e-report        abre el informe HTML de la última ejecución E2E
#   make test-all          todo lo anterior: unitarias, integración y E2E
#   make clean             borra artefactos de pruebas

GO        ?= go
UNIT_PKGS := ./internal/service/...
INT_PKGS  := ./internal/db/... ./internal/repository/... ./internal/handlers/...
ALL_PKGS  := ./internal/...

.PHONY: help test test-unit test-integration cover cover-html \
        e2e-install e2e e2e-report test-all clean

help:
	@sed -n '3,13p' Makefile

test-unit:
	$(GO) test -v -count=1 $(UNIT_PKGS)

test-integration:
	$(GO) test -v -count=1 $(INT_PKGS)

test: test-unit test-integration

# -race detecta condiciones de carrera (relevante para reservas simultáneas).
cover:
	$(GO) test -race -count=1 -covermode=atomic -coverprofile=coverage.out $(ALL_PKGS)
	$(GO) tool cover -func=coverage.out

cover-html: cover
	$(GO) tool cover -html=coverage.out -o coverage.html
	@echo "Informe generado en coverage.html"

e2e-install:
	cd e2e && npm ci && npx playwright install chromium

e2e:
	cd e2e && npx playwright test

e2e-report:
	cd e2e && npx playwright show-report

test-all: test e2e

clean:
	rm -f coverage.out coverage.html
	rm -rf e2e/test-results e2e/playwright-report e2e/.tmp
