.PHONY: help setup build build-winback run dev test test-unit test-mutation test-mutation-domain test-mutation-app test-mutation-ventas test-mutation-ventas-domain test-mutation-ventas-app test-mutation-cobranza test-mutation-cobranza-domain test-mutation-cobranza-app test-mutation-cobranza-eventbus test-mutation-visitas test-mutation-visitas-domain test-mutation-visitas-app test-mutation-httpdispatch lint lint-fix check-sealed fmt generate clean test-firebird test-firebird-all test-firebird-ventas coverage-auth coverage-auth-full coverage-ventas coverage-ventas-full coverage-canal coverage-visitas precommit-strict test-makefile fb-migrate-up fb-migrate-down fb-migrate-status fb-seed-admin fb-snapshot fb-snapshot-list fb-restore fb-snapshot-delete fb-emu-up fb-emu-down fb-emu-logs meilisearch-up meilisearch-down test-meilisearch coverage-garantias test-mutation-garantias test-mutation-garantias-domain test-mutation-garantias-app

# ── Config ───────────────────────────────────────────────────────────
APP_NAME      := msp-api
API_BIN       := bin/api
WINBACK_BIN   := bin/winback

GO            := go
GOFLAGS       := -trimpath
LDFLAGS       := -s -w -X main.version=$(shell git rev-parse --short HEAD 2>/dev/null || echo dev) -X main.buildTime=$(shell date -u +%Y-%m-%dT%H:%M:%SZ)

# Modules sealed per ADR 0009: they may import only their own packages and
# internal/platform — not even another module's contracts. Verified by
# `make check-sealed`; also enforced statically by depguard in .golangci.yml.
# Adding a module here without its matching depguard rule leaves half the gate.
#
# ── Dos hechos medidos el 2026-09-08 (Arreglo B), sin cambiar comportamiento ──
#
# 1. `internal/asistencia` NO EXISTE. El target lo saltea imprimiendo
#    "· internal/asistencia does not exist yet — skipped" y sigue en verde: una
#    cuarta parte de esta lista no verifica nada y nadie se entera. Es la misma
#    forma que las compuertas vacías que el Arreglo B cerró; se documenta y no
#    se toca porque quitar un módulo de la lista de ADR 0009 es una decisión de
#    política, no de andamiaje.
#
# 2. `visitas` no está en la lista, y **si se lo agrega, FALLA**:
#       $ make check-sealed MODULE=visitas
#       ✘ visitas is no longer sealed — it depends on (ADR 0009):
#           github.com/abdimuy/msp-api/internal/auth
#           github.com/abdimuy/msp-api/internal/auth/domain
#    O sea que la afirmación del plan `pagos-y-visitas` de que visitas cumple la
#    disciplina de módulo sellado es **falsa**, no "pendiente de medir".
#    Sellarlo pide mover la dependencia de `internal/auth` fuera del módulo, que
#    es tarea propia y no la de este arreglo.
#
# 3. Esta variable tiene un ESPEJO ESCRITO A MANO en `.golangci.yml`: un bloque
#    `<modulo>-sealed` de depguard por cada entrada de acá (`:459 asistencia-sealed`,
#    y sus hermanos de garantias/flota/canal). El comentario de arriba ya lo
#    admite —"adding a module here without its matching depguard rule leaves half
#    the gate"— o sea que la sincronización es manual y nadie la verifica. Y ya
#    divergió del mundo real por el mismo lado que esta lista: `asistencia-sealed`
#    protege un módulo que no existe, y `.golangci.yml:438` sigue listando
#    `internal/asistencia/domain` entre los imports permitidos. Documentado y no
#    tocado: qué módulos sella el ADR 0009 es política, no andamiaje.
SEALED_MODULES := asistencia garantias flota canal

# Load .env if present (FB_* and other vars consumed by Go binaries + targets).
ifneq (,$(wildcard .env))
include .env
export
endif

# ── Help ─────────────────────────────────────────────────────────────
help: ## Show this help
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | sort | awk 'BEGIN {FS = ":.*?## "}; {printf "\033[36m%-22s\033[0m %s\n", $$1, $$2}'

# ── Setup ────────────────────────────────────────────────────────────
setup: ## First-time setup (install lefthook hooks, copy .env)
	lefthook install
	@[ -f .env ] || cp .env.example .env && echo "✔ Created .env from .env.example"
	@echo "✔ Setup complete. Edit .env with your local values."

# ── Build ────────────────────────────────────────────────────────────
# Antes este target dependía de un `build-sync` que compilaba
# ./cmd/microsip-sync. Ese directorio no existe ni existió nunca en el
# historial, así que `make build` fallaba siempre. Nadie lo notó porque el
# hook build-check corre `go build ./...`, no `make build`.
build: build-api ## Build all binaries

build-api: ## Build API server (current OS)
	$(GO) build $(GOFLAGS) -ldflags="$(LDFLAGS)" -o $(API_BIN) ./cmd/api

build-windows: ## Cross-compile all binaries to Windows amd64 (.exe)
	GOOS=windows GOARCH=amd64 CGO_ENABLED=0 $(GO) build $(GOFLAGS) -ldflags="$(LDFLAGS)" -o $(API_BIN).exe ./cmd/api
	@echo "✔ Built Windows binaries in bin/"

build-winback: ## Cross-compile the winback binary for the Linux VPS (canal, ADR 0009)
	GOOS=linux GOARCH=amd64 CGO_ENABLED=0 $(GO) build $(GOFLAGS) -ldflags="$(LDFLAGS)" -o $(WINBACK_BIN) ./cmd/winback
	@echo "✔ Built Linux winback binary in bin/"

# ── Run ──────────────────────────────────────────────────────────────
run: ## Run API server
	$(GO) run ./cmd/api

dev: ## Run with hot reload (air)
	air

# ── Test ─────────────────────────────────────────────────────────────
test: test-unit ## Run unit tests (default)

test-unit: ## Run unit tests with race detector (skips integration)
	$(GO) test ./... -race -count=1 -short -timeout 180s

coverage: ## Generate coverage report
	$(GO) test ./... -race -count=1 -short -coverprofile=coverage.out -covermode=atomic
	$(GO) tool cover -html=coverage.out -o coverage.html
	@echo "✔ Coverage report: coverage.html"

bench: ## Run benchmarks
	$(GO) test -bench=. -benchmem -run=^$$ ./...

# ── Lint / Format ────────────────────────────────────────────────────
lint: ## Run golangci-lint
	golangci-lint run ./...

lint-fix: ## Run golangci-lint with --fix
	golangci-lint run --fix ./...

check-sealed: ## Verify sealed modules import nothing but themselves + platform (ADR 0009). Narrow with MODULE=asistencia
	@modules="$(or $(MODULE),$(SEALED_MODULES))"; \
	failed=0; \
	for m in $$modules; do \
		if [ ! -d "internal/$$m" ]; then \
			echo "· internal/$$m does not exist yet — skipped"; \
			continue; \
		fi; \
		leaked=$$(go list -deps ./internal/$$m/... 2>/dev/null \
			| grep 'msp-api/internal/' \
			| grep -v "msp-api/internal/$$m\|msp-api/internal/platform" \
			| sort -u); \
		if [ -n "$$leaked" ]; then \
			echo "✘ $$m is no longer sealed — it depends on (ADR 0009):"; \
			echo "$$leaked" | sed 's/^/    /'; \
			failed=1; \
		else \
			echo "✔ $$m is sealed"; \
		fi; \
	done; \
	exit $$failed

fmt: ## Format code (gofumpt + goimports)
	gofumpt -l -w .
	goimports -local github.com/abdimuy/msp-api -l -w .

vet: ## Run go vet
	$(GO) vet ./...

tidy: ## Run go mod tidy
	$(GO) mod tidy

# ── Code generation ──────────────────────────────────────────────────
generate: sqlc ## Run all generators

sqlc: ## Generate SQL code from queries/
	sqlc generate

# ── Firebird migrations (DEV) ────────────────────────────────────────
# `golang-migrate` no soporta Firebird, así que aplicamos los .sql via isql
# dentro del container `mueblera-firebird`. Estos targets son para desarrollo
# local — en producción se aplican manualmente con autorización del DBA.
#
# isql corre SIEMPRE con -bail: sin él, una sentencia que falla se salta y el
# resto del archivo sigue — incluido el INSERT INTO MSP_MIGRATIONS del final —,
# así que una migración rota quedaba registrada como aplicada y el ciclo seguía
# con la siguiente. Con -bail isql se detiene en el primer error con exit 1 y
# el `exit 1` dentro de { } corta el for. Guardado por
# scripts/makefile-migrate_test.sh. OJO: con AUTODDL (default de isql) las
# sentencias DDL anteriores a la que falla YA quedaron confirmadas.
#
# FB_MIGRATIONS_DIR / FB_CONTAINER / FB_DATABASE se pueden pasar en la línea de
# make (`make fb-migrate-up FB_CONTAINER=x`). Como variable de ENTORNO no basta
# para las que define .env: `include .env` les gana al entorno.

FB_MIGRATIONS_DIR    ?= migrations-firebird
FB_SEEDS_DIR         := seeds-firebird
FB_CONTAINER         ?= mueblera-firebird
FB_USER              ?= SYSDBA
FB_PASSWORD          ?= masterkey
FB_DATABASE          ?= /firebird/data/MUEBLERA.FDB

# Apply only pending *.up.sql migrations. Idempotent — reads MSP_MIGRATIONS
# first and skips any ID already in there. Bootstraps when the table doesn't
# exist yet (initial install) by treating "table not found" as "nothing
# applied".
fb-migrate-up: ## Apply pending Firebird migrations (idempotent; dev only)
	@applied=$$(docker exec -i $(FB_CONTAINER) /usr/local/firebird/bin/isql \
			-u $(FB_USER) -p $(FB_PASSWORD) -ch UTF8 -q $(FB_DATABASE) \
			<<<'SELECT ID FROM MSP_MIGRATIONS;' 2>/dev/null \
		| awk 'NR>2 && $$1 ~ /^[0-9]+$$/ {print $$1}' | tr '\n' ' '); \
	echo "Applied so far: [$$applied]"; \
	for f in $$(ls $(FB_MIGRATIONS_DIR)/*.up.sql | sort); do \
		id=$$(basename $$f | sed -E 's/^0*([0-9]+)_.*/\1/'); \
		if echo " $$applied " | grep -q " $$id "; then \
			echo "↷ skip $$f (id=$$id already applied)"; \
			continue; \
		fi; \
		echo "▶ $$f (id=$$id)"; \
		docker exec -i $(FB_CONTAINER) /usr/local/firebird/bin/isql \
			-bail -u $(FB_USER) -p $(FB_PASSWORD) -ch UTF8 $(FB_DATABASE) < $$f \
			|| { echo "❌ Failed at $$f (id=$$id) — NOT registered in MSP_MIGRATIONS; stopping. Statements before the failing one may already be committed (AUTODDL): check by hand, or roll back with the snapshot you took before migrating: make fb-restore NAME=<el que tomaste>."; exit 1; }; \
	done
	@echo "✔ Firebird migrations applied"

# Rollback the latest migration. Usage: make fb-migrate-down N=000002
fb-migrate-down: ## Rollback one Firebird migration. Usage: make fb-migrate-down N=000002
	@[ -n "$(N)" ] || (echo "❌ N required: make fb-migrate-down N=000002" && exit 1)
	@f=$$(ls $(FB_MIGRATIONS_DIR)/$(N)_*.down.sql 2>/dev/null); \
	[ -n "$$f" ] || { echo "❌ No down migration found for N=$(N)"; exit 1; }; \
	echo "▶ $$f"; \
	docker exec -i $(FB_CONTAINER) /usr/local/firebird/bin/isql \
		-bail -u $(FB_USER) -p $(FB_PASSWORD) -ch UTF8 $(FB_DATABASE) < $$f \
		|| { echo "❌ Failed at $$f — stopped at the first error; the MSP_MIGRATIONS row was NOT removed if the DELETE comes after it."; exit 1; }

# List applied Firebird migrations
fb-migrate-status: ## Show applied Firebird migrations
	@docker exec -i $(FB_CONTAINER) /usr/local/firebird/bin/isql \
		-u $(FB_USER) -p $(FB_PASSWORD) -ch UTF8 $(FB_DATABASE) <<<"SELECT ID, NAME, APPLIED_AT FROM MSP_MIGRATIONS ORDER BY ID;"

# ── Firebird snapshot / restore ─────────────────────────────────────
# Hot backup via gbak — the canonical Firebird tool. No downtime needed:
# gbak takes a consistent snapshot of the running DB. Output is a .fbk
# logical backup file, portable across Firebird hosts. Restores REPLACE
# the active DB file (destructive — you lose anything written since the
# snapshot).
#
# Snapshots live under <checkout principal>/data/firebird-snapshots/
# (gitignored), en ruta ABSOLUTA: el checkout principal se deriva de
# `git rev-parse --git-common-dir`, que desde cualquier worktree apunta al .git
# del checkout principal. Antes era relativa (data/firebird-snapshots) y un
# snapshot tomado desde un worktree caía dentro del worktree y se perdía al
# borrarlo. Se sobreescribe con FB_SNAPSHOTS_DIR=/otra/ruta (entorno o línea de
# make). Fuera de git, cae al directorio actual. El dir se crea en el primer
# snapshot. Guardado por scripts/makefile-migrate_test.sh.

FB_REPO_ROOT     := $(shell d=$$(git rev-parse --git-common-dir 2>/dev/null) && cd "$$d/.." && pwd)
FB_SNAPSHOTS_DIR ?= $(if $(FB_REPO_ROOT),$(FB_REPO_ROOT),$(CURDIR))/data/firebird-snapshots

fb-snapshot: ## Take a hot snapshot of the dev DB. NAME=foo optional (defaults to timestamp). FORCE=1 to overwrite an existing NAME.
	@mkdir -p "$(FB_SNAPSHOTS_DIR)"
	@name="$${NAME:-snapshot_$$(date +%Y%m%d_%H%M%S)}"; \
	dst="$(FB_SNAPSHOTS_DIR)/$$name.fbk"; \
	if [ -e "$$dst" ] && [ "$(FORCE)" != "1" ]; then \
		echo "❌ snapshot already exists: $$dst"; \
		echo "   El directorio lo comparten todos los worktrees: usa otro NAME, o FORCE=1 para sobreescribirlo."; \
		exit 1; \
	fi; \
	echo "▶ creating snapshot $$name.fbk (this takes ~30s for 3.6GB)"; \
	docker exec $(FB_CONTAINER) /usr/local/firebird/bin/gbak \
		-b -v -t -user $(FB_USER) -password $(FB_PASSWORD) \
		$(FB_DATABASE) /tmp/$$name.fbk \
		|| { echo "❌ gbak backup failed"; exit 1; }; \
	docker cp $(FB_CONTAINER):/tmp/$$name.fbk "$$dst" \
		|| { echo "❌ docker cp failed"; exit 1; }; \
	docker exec $(FB_CONTAINER) rm -f /tmp/$$name.fbk; \
	echo "✔ snapshot saved to $$dst"; \
	ls -lh "$$dst"

fb-snapshot-list: ## List available Firebird snapshots
	@if [ ! -d "$(FB_SNAPSHOTS_DIR)" ] || [ -z "$$(ls -A "$(FB_SNAPSHOTS_DIR)" 2>/dev/null)" ]; then \
		echo "(no snapshots in $(FB_SNAPSHOTS_DIR))"; \
	else \
		ls -lht "$(FB_SNAPSHOTS_DIR)/" | grep -v '^total'; \
	fi

# NAME es OBLIGATORIO: el directorio de snapshots lo comparten todos los
# worktrees, así que "el más reciente" puede ser el de otro worktree/agente.
fb-restore: ## Restore from a snapshot. NAME=foo (REQUIRED). DESTRUCTIVE — replaces current DB.
	@name="$(NAME)"; \
	if [ -z "$$name" ]; then \
		echo "❌ NAME required: make fb-restore NAME=<snapshot> (shared dir, no 'latest' default)"; \
		echo "Available in $(FB_SNAPSHOTS_DIR):"; \
		ls -lht "$(FB_SNAPSHOTS_DIR)/" 2>/dev/null | grep -v '^total'; \
		exit 1; \
	fi; \
	src="$(FB_SNAPSHOTS_DIR)/$$name.fbk"; \
	[ -f "$$src" ] || { echo "❌ snapshot file not found: $$src"; echo "Available:"; ls "$(FB_SNAPSHOTS_DIR)/" 2>/dev/null; exit 1; }; \
	echo "⚠  RESTORE WILL REPLACE $(FB_DATABASE) WITH $$src"; \
	echo "   Current DB will be wiped. Anything written since the snapshot is gone."; \
	echo ""; \
	read -p "Type 'restore' to confirm: " confirm; \
	[ "$$confirm" = "restore" ] || { echo "aborted"; exit 1; }; \
	echo "▶ copying $$src into container"; \
	docker cp "$$src" $(FB_CONTAINER):/tmp/restore.fbk \
		|| { echo "❌ docker cp failed"; exit 1; }; \
	echo "▶ shutting down DB connections (gfix shutdown full -force 30)"; \
	docker exec $(FB_CONTAINER) /usr/local/firebird/bin/gfix \
		-user $(FB_USER) -password $(FB_PASSWORD) \
		-shut full -force 30 $(FB_DATABASE) \
		|| (echo "⚠  gfix shutdown failed — proceeding anyway"; true); \
	echo "▶ restoring (this takes ~1-2 min for 3.6GB)"; \
	docker exec $(FB_CONTAINER) /usr/local/firebird/bin/gbak \
		-c -v -user $(FB_USER) -password $(FB_PASSWORD) \
		-replace_database \
		/tmp/restore.fbk $(FB_DATABASE) \
		|| { echo "❌ gbak restore failed — DB may be in inconsistent state"; exit 1; }; \
	docker exec $(FB_CONTAINER) /usr/local/firebird/bin/gfix \
		-user $(FB_USER) -password $(FB_PASSWORD) \
		-online normal $(FB_DATABASE) || true; \
	docker exec $(FB_CONTAINER) rm -f /tmp/restore.fbk; \
	echo "✔ restored from $$src"

fb-snapshot-delete: ## Delete a snapshot. NAME=foo (required).
	@[ -n "$(NAME)" ] || (echo "❌ NAME required: make fb-snapshot-delete NAME=snapshot_20260513_120000" && exit 1)
	@f="$(FB_SNAPSHOTS_DIR)/$(NAME).fbk"; \
	[ -f "$$f" ] || { echo "❌ not found: $$f"; exit 1; }; \
	rm -f "$$f"; \
	echo "✔ deleted $$f"

# Apply seed admin (requires seeds-firebird/000001_admin_user.sql to exist — see .example)
fb-seed-admin: ## Apply admin seed file (must be created from the .example template)
	@[ -f $(FB_SEEDS_DIR)/000001_admin_user.sql ] || \
		(echo "❌ Missing $(FB_SEEDS_DIR)/000001_admin_user.sql — copy from .example and fill in values" && exit 1)
	docker exec -i $(FB_CONTAINER) /usr/local/firebird/bin/isql \
		-bail -u $(FB_USER) -p $(FB_PASSWORD) -ch UTF8 $(FB_DATABASE) < $(FB_SEEDS_DIR)/000001_admin_user.sql

# ── Pruebas de los targets Firebird y del generador de la base de pruebas ──
# Levantan contenedores Firebird DESECHABLES propios (nombre *-desechable; los
# scripts se niegan a borrar cualquier otro) con bases vacías/sintéticas.
# Nunca tocan mueblera-firebird, la base de dev ni el artefacto publicado.
# Sin docker se saltan solos. FB_TEST_IMAGES elige las imágenes (FB4 y FB5 por
# defecto). Deliberadamente NO está en lefthook ni en CI: se corre a mano al
# tocar los targets fb-* o scripts/make-test-db.sh.
FB_TEST_IMAGES  ?= jacobalberty/firebird:v4.0 firebirdsql/firebird:5.0.4
FB_TEST_SCRIPTS ?= scripts/makefile-migrate_test.sh scripts/make-test-db_test.sh

# El resultado NO depende de `set -e`: se revisa el exit de cada prueba Y su
# salida — una prueba que imprime una línea FAIL hace fallar el target aunque
# salga con 0. Guardado por el caso 8 de scripts/makefile-migrate_test.sh.
test-makefile: ## Test fb-migrate/fb-snapshot/fb-restore targets and make-test-db.sh on throwaway *-desechable Firebird containers (FB4+FB5)
	@failed=""; \
	for img in $(FB_TEST_IMAGES); do \
		for t in $(FB_TEST_SCRIPTS); do \
			echo "═══ $$img · $$t"; \
			log=$$(mktemp); \
			FB_IMAGE=$$img CONTAINER=msp-test-makefile-$$(basename $$t .sh | tr '_' '-')-desechable \
				"$$t" >"$$log" 2>&1; \
			rc=$$?; \
			cat "$$log"; \
			if [ "$$rc" -ne 0 ]; then \
				failed="$$failed $$img·$$t(exit=$$rc)"; \
			elif grep -q '^FAIL' "$$log"; then \
				failed="$$failed $$img·$$t(imprimió FAIL)"; \
			fi; \
			rm -f "$$log"; \
		done; \
	done; \
	if [ -n "$$failed" ]; then echo "❌ test-makefile falló:$$failed"; exit 1; fi; \
	echo "✔ test-makefile"

# ── Firebird integration tests (against the real Microsip dev DB) ───
# Tests connect to the same Firebird container the API uses in dev
# (`mueblera-firebird`) via the FB_* env vars from `.env`. There is no
# separate test database — the Microsip schema can't be recreated from
# scratch, so test writes MUST live inside a RunInTx that rolls back
# (see fbtestutil.WithTestTransaction). No DDL allowed.

test-firebird: ## Run platform Firebird integration tests against the dev Microsip DB (requires FB_DATABASE)
	@[ -n "$(FB_DATABASE)" ] || (echo "❌ FB_DATABASE not set — start mueblera-firebird and source .env first" && exit 1)
	$(GO) test ./internal/platform/firebird/... ./internal/platform/fbtestutil/... -race -count=1 -timeout 120s

# -p 1 NO es cosmético. FOLIOS_CAJAS es un contador de Microsip, y como todas
# estas pruebas corren dentro de una transacción que SIEMPRE revierte, el
# contador nunca avanza: cada corrida acuña EXACTAMENTE el mismo folio
# (hoy Y00002216, con la serie Y en 2216 y el máximo comprometido en Y00002215).
# ventas/infra/ventfb y ventas/infra/venthttp lo acuñan los dos; en paralelo
# chocan contra el índice único de DOCTOS_PV.FOLIO y sale un
# "duplicate FOLIO" intermitente que NO es residuo comprometido — no existe
# ninguna fila con ese folio en la base. Es la misma razón por la que el job de
# CI corre -p 1.
#
# Los paquetes de charset (fbcharset + los repositorios que leen catálogos
# legados de Microsip) entraron aquí junto con el arreglo del doble-decode
# Windows-1252: si no corren, la clasificación de charset por columna deja de
# estar verificada contra RDB$FIELDS y una Ñ mal leída vuelve a poder entrar sin
# que nada falle. Todos escriben dentro de fbtestutil.WithTestTransaction, que
# siempre revierte.
test-firebird-all: ## Run ALL Firebird-backed tests: platform, module repos (auth + ventas + cobranza + charset) and the cmd/api composition
	@[ -n "$(FB_DATABASE)" ] || (echo "❌ FB_DATABASE not set — start mueblera-firebird and source .env first" && exit 1)
	$(GO) test ./internal/platform/firebird/... ./internal/platform/fbtestutil/... \
	          ./internal/platform/failedintent/... ./internal/platform/fbcharset/... \
	          ./cmd/api/... \
	          ./internal/auth/infra/firebird/... \
	          ./internal/ventas/infra/ventfb/... ./internal/ventas/infra/venthttp/... \
	          ./internal/ventas/infra/failedintents/... \
	          ./internal/cobranza/infra/ventfb/... ./internal/cobranza/infra/cobranzahttp/... \
	          ./internal/visitas/infra/visitasfb/... ./internal/visitas/infra/visitashttp/... \
	          ./internal/garantias/infra/... \
	          ./internal/clientes/infra/clientesfb/... ./internal/config/infra/configfb/... \
	          ./internal/rutas/infra/rutasfb/... ./internal/microsip/infra/microsipfb/... \
	          ./internal/desempeno/infra/desempenofb/... ./internal/desempeno/infra/desempenohttp/... \
	          -p 1 -race -count=1 -timeout 600s

test-firebird-ventas: ## Run Firebird-backed tests for the venta creation flow (platform + ventas)
	@[ -n "$(FB_DATABASE)" ] || (echo "❌ FB_DATABASE not set — start mueblera-firebird and source .env first" && exit 1)
	$(GO) test ./internal/platform/firebird/... ./internal/platform/fbtestutil/... \
	          ./internal/ventas/infra/ventfb/... ./internal/ventas/infra/venthttp/... \
	          -race -count=1 -timeout 240s

coverage-auth: ## Generate per-package coverage report for the auth module (short mode)
	$(GO) test ./internal/auth/... -count=1 -short -coverprofile=coverage-auth.out -covermode=atomic
	$(GO) tool cover -func=coverage-auth.out | tail -20
	$(GO) tool cover -html=coverage-auth.out -o coverage-auth.html
	@echo "✔ Coverage report: coverage-auth.html"

coverage-auth-full: ## Generate auth coverage INCLUDING Firebird integration tests (requires FB_DATABASE)
	@[ -n "$(FB_DATABASE)" ] || (echo "❌ FB_DATABASE not set — start mueblera-firebird and source .env first" && exit 1)
	$(GO) test ./internal/auth/... -count=1 -coverprofile=coverage-auth.out -covermode=atomic -timeout 180s
	$(GO) tool cover -func=coverage-auth.out | tail -20
	$(GO) tool cover -html=coverage-auth.out -o coverage-auth.html
	@echo "✔ Full coverage report: coverage-auth.html"

coverage-ventas: ## Generate per-package coverage report for the ventas module (unit only — domain + app)
	$(GO) test ./internal/ventas/domain/... ./internal/ventas/app/... -count=1 -coverprofile=coverage-ventas.out -covermode=atomic
	$(GO) tool cover -func=coverage-ventas.out | tail -25
	$(GO) tool cover -html=coverage-ventas.out -o coverage-ventas.html
	@echo "✔ Coverage report: coverage-ventas.html"

coverage-ventas-full: ## Generate ventas coverage INCLUDING Firebird integration tests (requires FB_DATABASE)
	@[ -n "$(FB_DATABASE)" ] || (echo "❌ FB_DATABASE not set — start mueblera-firebird and source .env first" && exit 1)
	$(GO) test ./internal/ventas/... -count=1 -coverprofile=coverage-ventas.out -covermode=atomic -timeout 240s
	$(GO) tool cover -func=coverage-ventas.out | tail -25
	$(GO) tool cover -html=coverage-ventas.out -o coverage-ventas.html
	@echo "✔ Full coverage report: coverage-ventas.html"

# ── Cobertura con piso de verdad (Arreglo B) ─────────────────────────
# A diferencia de los `coverage-*` de arriba —que generan un reporte y NO
# comparan nada—, este target FALLA. Y falla también si falta `FB_DATABASE`, en
# vez de saltarse los tests de Firebird y decir `ok` con `visitasfb` en 0.0%
# contra un piso de 80%, que es lo que hacía hasta hoy.
#
# Make carga `.env` solo, así que las FB_* llegan sin sourcear nada.
coverage-visitas: ## Cobertura de internal/visitas CON pisos que fallan (requiere FB_DATABASE)
	./scripts/go-cover-gate.sh ./internal/visitas/... scripts/cover-floors-visitas.txt

coverage-garantias: ## Cobertura de internal/garantias con pisos obligatorios
	./scripts/go-cover-gate.sh ./internal/garantias/... scripts/cover-floors-garantias.txt

coverage-canal: ## Generate per-package coverage report for the canal module (short mode)
	$(GO) test ./internal/canal/... -count=1 -short -coverprofile=coverage-canal.out -covermode=atomic
	$(GO) tool cover -func=coverage-canal.out | tail -20
	$(GO) tool cover -html=coverage-canal.out -o coverage-canal.html
	@echo "✔ Coverage report: coverage-canal.html"

precommit-strict: ## Full local quality gate before opening a PR — equivalent to a CI run
	@# Strip ambient env so unit tests start from a clean slate (same as a
	@# fresh CI worker). lefthook's test-firebird-ventas step still gets
	@# .env via the nested `make` invocation which re-includes it.
	@env -i HOME="$$HOME" PATH="$$PATH" USER="$$USER" lefthook run pre-push
	@echo ""
	@echo "✔ precommit-strict passed — safe to open PR"

# ── Mutation testing (gremlins) ──────────────────────────────────────
# Slow. Run on demand, not on every PR. Targets focus on packages with
# high business value (domain, app) where false negatives in tests are
# most costly. Config in .gremlins.yaml. Install with:
#   go install github.com/go-gremlins/gremlins/cmd/gremlins@latest
#
# TODOS los targets pasan por `scripts/gremlins-gate.sh`, y esa uniformidad es
# el arreglo, no un refactor de estilo: `gremlins unleash --threshold-efficacy
# N` **sale 0 pase lo que pase** (medido: eficacia 100% contra umbral 101 sale
# 0, por flag y por config). Cada target que invoque el binario directo es un
# target sin compuerta, y dejar cinco así garantizaba que el próximo naciera
# igual. El script hace cumplir dos pisos: la eficacia Y la fracción de
# mutantes EVALUADOS — sin el segundo, un paquete donde expiran 50 de 52
# mutantes reporta 100.00% sobre los 2 que corrieron.
#
# Los pisos: <eficacia> <evaluados>. `auth` y `ventas` conservan el 75% de
# eficacia que ya tenían por defecto (nadie decidió subírselos en este trabajo),
# y su piso de evaluados es 80 — medido hoy bajo esta misma compuerta:
# auth/domain 90%, auth/app 90%, ventas/domain 94%, ventas/app 90%. Ochenta y no
# noventa para dejar margen; un piso pegado al número de hoy se vuelve rojo con
# el primer refactor honesto y termina bajándose para pasar.
GREMLINS_GATE := ./scripts/gremlins-gate.sh
GREMLINS_TMPDIR := TMPDIR=/Volumes/M2-1TB/.go-cache/tmp
test-mutation: test-mutation-domain test-mutation-app test-mutation-ventas-domain test-mutation-ventas-app test-mutation-cobranza-domain test-mutation-cobranza-app test-mutation-visitas-domain test-mutation-visitas-app test-mutation-httpdispatch test-mutation-garantias-domain test-mutation-garantias-app ## Run mutation testing on critical packages

test-mutation-domain: ## Run mutation testing on auth/domain only (gate 75% eficacia + 80% evaluados)
	$(GREMLINS_TMPDIR) $(GREMLINS_GATE) ./internal/auth/domain 75 80

test-mutation-app: ## Run mutation testing on auth/app only (gate 75% eficacia + 80% evaluados)
	$(GREMLINS_TMPDIR) $(GREMLINS_GATE) ./internal/auth/app 75 80

test-mutation-ventas: test-mutation-ventas-domain test-mutation-ventas-app ## Run mutation testing on the ventas module (domain + app)

test-mutation-ventas-domain: ## Run mutation testing on ventas/domain only (gate 75% eficacia + 80% evaluados)
	$(GREMLINS_TMPDIR) $(GREMLINS_GATE) ./internal/ventas/domain 75 80

test-mutation-ventas-app: ## Run mutation testing on ventas/app only (gate 75% eficacia + 80% evaluados)
	$(GREMLINS_TMPDIR) $(GREMLINS_GATE) ./internal/ventas/app 75 80

test-mutation-cobranza: test-mutation-cobranza-domain test-mutation-cobranza-app test-mutation-cobranza-eventbus ## Run mutation testing on the cobranza module (domain + app + eventbus) with 80% kill-ratio gate

# Cobranza maneja pagos a Microsip: kill-ratio 80% (vs default 75%) porque
# un mutante sobreviviente acá podría persistir dinero incorrectamente.
#
# TMPDIR redirige los workdirs de gremlins (que copia el módulo completo
# para cada mutante) al SSD externo. Gremlins usa os.TempDir() — respeta
# TMPDIR, no GOTMPDIR. Sin esto, una corrida de cobranza/app llena ~24 GB
# de /private/tmp y puede explotar el disco interno (jun 2026 incidente).
test-mutation-cobranza-domain: ## Run mutation testing on cobranza/domain only (gate 80%)
	$(GREMLINS_TMPDIR) $(GREMLINS_GATE) ./internal/cobranza/domain 80 90

test-mutation-cobranza-app: ## Run mutation testing on cobranza/app only (gate 80%)
	$(GREMLINS_TMPDIR) $(GREMLINS_GATE) ./internal/cobranza/app 80 90

test-mutation-cobranza-eventbus: ## Run mutation testing on platform/eventbus only (gate 80%)
	$(GREMLINS_TMPDIR) $(GREMLINS_GATE) ./internal/platform/eventbus 80 90

test-mutation-visitas: test-mutation-visitas-domain test-mutation-visitas-app ## Run mutation testing on the visitas module (domain + app) with 80% kill-ratio gate

# Visitas writes MSP_VISITAS (legacy, ~226k prod rows) via the same
# idempotency-key contract as pagos: kill-ratio 80% (vs default 75%) because a
# surviving mutant here could accept/reject a visita write incorrectly.
#
# TMPDIR redirige los workdirs de gremlins al SSD externo (ver comentario en
# test-mutation-cobranza-domain — mismo incidente, mismo fix).
test-mutation-visitas-domain: ## Run mutation testing on visitas/domain only (gate 80% eficacia + 90% evaluados)
	$(GREMLINS_TMPDIR) $(GREMLINS_GATE) ./internal/visitas/domain 80 90

test-mutation-visitas-app: ## Run mutation testing on visitas/app only (gate 80% eficacia + 90% evaluados)
	$(GREMLINS_TMPDIR) $(GREMLINS_GATE) ./internal/visitas/app 80 90

test-mutation-garantias: test-mutation-garantias-domain test-mutation-garantias-app ## Run mutation testing on garantias

test-mutation-garantias-domain: ## Run mutation testing on garantias/domain (80% eficacia + 90% evaluados)
	$(GREMLINS_TMPDIR) $(GREMLINS_GATE) ./internal/garantias/domain 80 90

test-mutation-garantias-app: ## Run mutation testing on garantias/app (80% eficacia + 90% evaluados)
	$(GREMLINS_TMPDIR) $(GREMLINS_GATE) ./internal/garantias/app 80 90

# NOMUTANTS y no un piso: este paquete es plomería de `context` (envuelve el
# RouteContext de chi) y no tiene un solo operador mutable, así que gremlins
# genera CERO mutantes. Este target venía saliendo 0 desde siempre midiendo
# exactamente nada; ahora eso está declarado, y si el paquete gana código
# mutable la compuerta falla pidiendo un piso de verdad.
test-mutation-httpdispatch: ## Run mutation testing on platform/httpdispatch (cero mutantes, declarado)
	$(GREMLINS_TMPDIR) $(GREMLINS_GATE) ./internal/platform/httpdispatch 75 NOMUTANTS

# ── Meilisearch (dev) ────────────────────────────────────────────────
meilisearch-up: ## Start Meilisearch dev container (http://localhost:7700)
	docker compose up -d meilisearch
	@echo "✔ Meilisearch listening on http://localhost:7700"

meilisearch-down: ## Stop and remove the Meilisearch dev container
	docker compose rm -sf meilisearch

# Gate on MEILISEARCH_URL so integration tests are skipped when the
# container is not running (mirrors the FB_DATABASE gate for Firebird tests).
test-meilisearch: ## Run Meilisearch integration tests (requires MEILISEARCH_URL)
	@[ -n "$(MEILISEARCH_URL)" ] || (echo "❌ MEILISEARCH_URL not set — run 'make meilisearch-up' and source .env first" && exit 1)
	$(GO) test ./internal/platform/meilisearch/... ./internal/clientes/infra/clientessearch/... -race -count=1 -timeout 60s

# ── Clean ────────────────────────────────────────────────────────────
clean: ## Remove build artifacts
	rm -rf bin/ tmp/ dist/ coverage.out coverage.html

# ── CI helpers ───────────────────────────────────────────────────────
ci-check: vet lint test-unit ## Run checks expected to pass in CI

# ── Firebase Auth emulator (dev-only; for integration tests) ─────
fb-emu-up: ## Levanta el Firebase Auth emulator en localhost:9099 (Docker).
	@docker compose -f docker/firebase-emulator.yml up -d --build
	@echo ""
	@echo "Firebase Auth emulator listening on http://localhost:9099"
	@echo "Run integration tests with:"
	@echo "  FIREBASE_AUTH_EMULATOR_HOST=localhost:9099 go test -count=1 -v -run Integration ./internal/auth/infra/firebase/..."

fb-emu-down: ## Tumba el Firebase Auth emulator.
	@docker compose -f docker/firebase-emulator.yml down -v

fb-emu-logs: ## Sigue los logs del Firebase Auth emulator.
	@docker compose -f docker/firebase-emulator.yml logs -f
