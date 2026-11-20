SHELL := /bin/bash
-include .env
export GRAFANA_PORT MATOMO_VIEW_TOKEN MATOMO_CLOUD_URL MATOMO_CLOUD_TOKEN
MAGE := $(shell command -v mage || echo $(shell go env GOPATH)/bin/mage)

ARCH := $(shell uname -m)
ifeq ($(ARCH),arm64)
  BACKEND_TARGET := build:linuxARM64
else ifeq ($(ARCH),aarch64)
  BACKEND_TARGET := build:linuxARM64
else
  BACKEND_TARGET := build:linux
endif

.PHONY: dev build build-frontend build-backend matomo bootstrap seed reseed down clean logs \
	test test-integration security e2e matomo6 matomo6-down dashboard seed-live pdc

## dev: build the plugin, start and seed Matomo (first run ~5 min), start Grafana
dev: build matomo
	./scripts/dev/seed.sh --if-empty
	@# re-read .env: bootstrap may just have created the view token
	set -a; . ./.env; set +a; docker compose up -d --build grafana
	@echo "Grafana: http://localhost:$${GRAFANA_PORT:-3000}  Matomo: http://localhost:$${MATOMO_PORT:-8080}"

build: build-frontend build-backend

node_modules: package-lock.json
	npm ci
	@touch node_modules

build-frontend: node_modules
	npm run build
	@# A signed MANIFEST.txt is bound to the signing root URL; locally it would make
	@# Grafana reject the plugin as invalidly signed. Unsigned plugins are allowed in dev.
	@rm -f dist/MANIFEST.txt

build-backend:
	@test -x $(MAGE) || go install github.com/magefile/mage@latest
	$(MAGE) -v $(BACKEND_TARGET)

## matomo: start Matomo + MariaDB and install/configure it headless (sites, users, tokens)
matomo:
	docker compose up -d matomo
	./scripts/dev/bootstrap.sh

## seed: import another 90 days of synthetic visits and archive (duplicates on a seeded instance)
seed:
	./scripts/dev/seed.sh

## reseed: wipe Matomo and seed from scratch
reseed: clean matomo
	./scripts/dev/seed.sh

## down: stop the stack, keep data
down:
	docker compose down

## clean: stop the stack and delete Matomo/MariaDB data (tokens in .env become invalid)
clean:
	docker compose down -v

logs:
	docker compose logs -f grafana matomo

test:
	go test ./pkg/...
	npm run typecheck
	npm run lint
	npm run test:ci

## test-integration: run against the instances in .env (local, optional 6.x stack, Cloud)
test-integration:
	set -a; . ./.env; \
	if [ -f .env.matomo6 ]; then eval "$$(grep -E '^MATOMO_(URL|VIEW_TOKEN|SCOPED_TOKEN)=' .env.matomo6 | sed -E 's/^MATOMO_/MATOMO6_/')"; fi; \
	set +a; go test -tags integration ./pkg/... -run Integration -v -count=1

## security: gosec and govulncheck as run by the Grafana plugin validator
security:
	go run github.com/securego/gosec/v2/cmd/gosec@latest -quiet -nosec=true ./pkg/...
	go run golang.org/x/vuln/cmd/govulncheck@latest ./...

## e2e: Playwright tests against the running dev stack
e2e:
	GRAFANA_URL=http://localhost:$${GRAFANA_PORT:-3000} npm run e2e

## seed-live: track synthetic visits continuously (real-time panels, alert demo); Ctrl-C stops
seed-live:
	python3 -I scripts/dev/seed_live.py $(ARGS)

## pdc: dev stack with Grafana routing data source traffic through a SOCKS5 proxy (like PDC)
pdc: build matomo
	./scripts/dev/seed.sh --if-empty
	set -a; . ./.env; set +a; docker compose -f docker-compose.yaml -f docker-compose.pdc.yaml up -d --build grafana
	@echo "Grafana with SOCKS5 proxy: http://localhost:$${GRAFANA_PORT:-3000} (enable \"Secure Socks Proxy\" in the data source)"

## dashboard: regenerate the bundled "Matomo Overview" dashboard
dashboard:
	python3 -I scripts/dev/gen_dashboard.py
	npx prettier --write src/dashboards

## matomo6: second Matomo with the 6.x pre-release on port 8086 (token scopes)
matomo6:
	docker compose -f docker-compose.matomo6.yaml up -d --build
	@test -f .env.matomo6 || { sed -e 's#^MATOMO_PORT=.*#MATOMO_PORT=8086#' -e 's#^MATOMO_URL=.*#MATOMO_URL=http://localhost:8086/#' .env.example > .env.matomo6; chmod 600 .env.matomo6; }
	ENV_FILE=.env.matomo6 COMPOSE_FILE_PATH=docker-compose.matomo6.yaml ./scripts/dev/bootstrap.sh

matomo6-down:
	docker compose -f docker-compose.matomo6.yaml down
