COMPOSE = docker compose --env-file .env -f deploy/compose.yaml

.PHONY: test-rbac test-payroll test-procurement demo-finance test-finance-cycle test-integrations-offline demo-outpatient demo-outpatient-full test-journey test-journey-full help env up down status logs db migrate api worker web check check-integration db-check test-db bootstrap-admin backup restore-check seed-t03 seed-t03-check pilot-check pilot-dry-run

PILOT_MANIFEST ?= deploy/pilot/fixtures/migration-synthetic.json

help:
	@printf '%s\n' 'Aluraya development commands:' '  make test-rbac        Verify menus, actions and API access in a disposable demo facility' '  make test-payroll     Rehearse attendance, payroll, bank matching and posting in an isolated DB' '  make test-procurement  Rehearse purchases through bank matching and posting in an isolated DB' '  make demo-finance     Add four synthetic asset accounts and a prior demo period' '  make test-finance-cycle  Test the outpatient journey, assets, cash flow, closing and reopening' '  make test-integrations-offline  Check integrations without contacting partners' '  make demo-outpatient  Prepare the local outpatient demo prerequisites' '  make demo-outpatient-full  Add synthetic supporting services for the four-service demo' '  make test-journey-full  Exercise four services, task alerts and the ledger in an isolated DB' '  make test-journey    Run an isolated registration-to-ledger test' '  make env         Copy synthetic .env.example if .env does not exist' '  make up          Build and start the local container stack' '  make db          Start only PostgreSQL' '  make migrate     Apply reviewed SQL migrations through migrator role' '  make down        Stop containers; preserve all database/file volumes' '  make status      List service status' '  make logs        Follow application logs' '  make api         Run Go API on host (export DATABASE_URL first)' '  make worker      Run Go worker on host (export DATABASE_URL first)' '  make web         Run Next.js development server' '  make check       Lint/typecheck/build web; Go vet/test/race' '  make db-check    Verify runtime role restrictions against the local DB' '  make bootstrap-admin  Create the initial admin (requires explicit credentials)' '  make backup      Development DB and private-file backup (not production DR)' '  make restore-check BACKUP_DIR=...  Restore a backup to a separate check DB'

env:
	node deploy/init-env.mjs

up:
	$(COMPOSE) up --build --detach

down:
	$(COMPOSE) down

status:
	$(COMPOSE) ps

logs:
	$(COMPOSE) logs --follow api worker web

db:
	$(COMPOSE) up --detach db

migrate:
	$(COMPOSE) run --rm migrate

api:
	cd backend && go run ./cmd/api

worker:
	cd backend && go run ./cmd/worker

web:
	PORT=$${PORT:-3100} npm run web:dev

check:
	npm run web:lint
	npm run web:typecheck
	npm run web:test
	npm run web:build
	node --test deploy/backup-crypto.test.mjs
	node --test deploy/seed-t03.test.mjs
	node --test tests/t12-ops.test.mjs
	cd backend && go vet ./...
	cd backend && go test -race ./...

check-integration: test-db
	node --env-file=.env deploy/check-backend.mjs

db-check:
	$(COMPOSE) exec -T db sh -c 'PGPASSWORD="$$POSTGRES_RUNTIME_PASSWORD" psql --host=127.0.0.1 --username=aluraya_runtime --dbname="$$POSTGRES_DB" --set=ON_ERROR_STOP=1' < deploy/postgres/check-runtime.sql

test-db:
	./deploy/test-db.sh

bootstrap-admin:
	./deploy/bootstrap-admin.sh

backup:
	./deploy/backup-dev.sh

restore-check:
	./deploy/restore-check.sh "$(BACKUP_DIR)"

seed-t03-check:
	node deploy/seed-t03.mjs --validate-only

seed-t03:
	node --env-file=.env deploy/seed-t03.mjs

pilot-check:
	node --test tests/t12-ops.test.mjs
	node tests/t12-smoke.mjs

pilot-dry-run:
	node deploy/pilot/validate.mjs "$(PILOT_MANIFEST)"

demo-outpatient:
	node --env-file=.env deploy/seed-outpatient-demo.mjs

demo-outpatient-full: demo-outpatient
	node --env-file=.env deploy/seed-outpatient-extended.mjs

test-rbac:
	node --env-file=.env tests/outpatient-journey.mjs --rbac

test-journey:
	node --env-file=.env tests/outpatient-journey.mjs

test-journey-full:
	node --env-file=.env tests/outpatient-journey.mjs --complete

demo-finance:
	node --env-file=.env deploy/seed-outpatient-demo.mjs --finance

test-finance-cycle:
	node --env-file=.env tests/outpatient-journey.mjs --finance

test-payroll:
	node --env-file=.env tests/payroll-cycle.mjs

test-procurement:
	node --env-file=.env tests/procurement-cycle.mjs

test-integrations-offline:
	node tests/external-integrations.mjs
