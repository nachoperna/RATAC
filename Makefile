# Variable para acortar los comandos de ejecución en Docker
DB_URL = postgres://admin:password@db:5432/RATAC_DB?sslmode=disable&search_path=public
DB_URL_TEST = postgres://admin:password@db_test:5432/RATAC_DB_TEST?sslmode=disable

MIGRATE_DOCKER = docker run --rm -v "$(PWD)/$(MIGRATIONS_DIR):/migrations:z" --network ratac_default migrate/migrate

DOCKER_EXEC = docker compose exec app
DOCKER_EXEC_PROD = docker compose exec app-prod
MIGRATIONS_DIR=./DB/migrations
ATLAS_DOCKER = docker run --rm -v "$(PWD):/src:z" -w /src --network ratac_default arigaio/atlas:1.3.3-alpine
ATLAS_DIR    = file://DB/migrations?format=golang-migrate
ATLAS_DEV    = postgres://admin:password@db:5432/dev?sslmode=disable&search_path=public
name ?= $(shell date +%Y%m%d%H%M%S)

# Variables para herramientas de generación efímeras (con permisos corregidos)
SQLC_DOCKER = docker run --rm -u $(shell id -u):$(shell id -g) -v "$(PWD):/src:z" -w /src sqlc/sqlc:1.28.0
TEMPL_DOCKER = docker run --rm -u $(shell id -u):$(shell id -g) -v "$(PWD):/app:z" -w /app ghcr.io/a-h/templ:v0.3.1020

# Corrige ownership de artefactos generados que hayan quedado como root
fix-perms:
	docker run --rm -v "$(PWD):/src:z" alpine sh -c 'chown -R "$(shell id -u):$(shell id -g)" /src/DB/sqlc /src/views 2>/dev/null || true'

# Fuerza el build para aplicar cambios en el Dockerfile/requirements
bdocker:
	docker compose up -d --build

# Levanta los contenedores 
udocker:
	docker compose up -d db

# Levante base de datos de testing
up-dbtest:
	docker compose up -d db_test

down-dbtest:
	docker compose down -v db_test

up-devApp:
	docker compose up -d app

up-prodApp:
	docker compose --profile production --profile observability up -d \
	app-prod db beyla prometheus grafana tempo node-exporter

build-prodApp: schema-apply
	docker compose --profile production --profile observability up -d --build \
	app-prod db beyla prometheus grafana tempo node-exporter

down-appdocker:
	docker compose down app

restart-appdocker:
	docker compose restart app beyla
	#
# Baja los contenedores y borra los volúmenes (limpieza total de la DB)
dvdocker:
	docker compose down -v 

# Baja los contenedores normalmente
ddocker:
	docker compose --profile "*" down

# Aplica cambios de schema.sql directamente a la DB activa
schema-apply: udocker wait
	docker compose exec -T db psql -U admin -d postgres -c "DROP DATABASE IF EXISTS dev WITH (FORCE)" -c "CREATE DATABASE dev"
	docker compose exec -T db psql -U admin -d RATAC_DB -v ON_ERROR_STOP=1 < DB/migrations/foreign_keys_not_valid.sql
	$(ATLAS_DOCKER) schema apply \
		-u "$(DB_URL)" \
		--env local \
		--auto-approve

# Aplica el esquema a la DB y actualiza el código generado (sqlc/templ)
schema-sync-all: schema-apply dependencias

# Crear una nueva migración
# Uso: make migrate-create name=nombre_migracion
migrate-hash:
	$(ATLAS_DOCKER) migrate hash --dir "$(ATLAS_DIR)"

migrate-diff: udocker wait
	docker compose exec -T db psql -U admin -d postgres -c "DROP DATABASE IF EXISTS dev WITH (FORCE)" -c "CREATE DATABASE dev"
	$(ATLAS_DOCKER) migrate diff $(name) --dir "$(ATLAS_DIR)" --to "file://DB/schema/schema.sql" --dev-url "$(ATLAS_DEV)"
	docker compose exec -T db psql -U admin -d postgres -c "DROP DATABASE IF EXISTS dev WITH (FORCE)"

migrate-sync: migrate-diff
	$(MAKE) migrate-up

migrate-up:
	$(MIGRATE_DOCKER) -path=/migrations -database "$(DB_URL)" up

migrate-up-test:
	$(MIGRATE_DOCKER) -path=/migrations -database "$(DB_URL_TEST)" up

migrate-down:
	$(MIGRATE_DOCKER) -path=/migrations -database "$(DB_URL)" down

migrate-create:
	$(MIGRATE_DOCKER) create -ext sql -dir /migrations -seq $(name)

# Revertir todas las migraciones
migrate-reset:
	$(MIGRATE_DOCKER) -path=/migrations -database "$(DB_URL)" down -all

# Borra copia de imagenes antiguas
clean-images:
	docker system prune -f

# PROCESAMIENTO: Ahora corre dentro del contenedor usando las dependencias de Python instaladas
procesarjsons: udocker wait up-devApp wait
	$(DOCKER_EXEC) ./ProcesadoJsons/eliminar_duplicados.sh
	$(DOCKER_EXEC) python3 ./ProcesadoJsons/diag_to_json.py
	$(DOCKER_EXEC) go run ./ProcesadoJsons/json_to_bd.go 
	$(MAKE) down-appdocker

procesarjsons-prod: udocker wait up-prodApp wait
	$(DOCKER_EXEC_PROD) ./ProcesadoJsons/eliminar_duplicados.sh
	$(DOCKER_EXEC_PROD) python3 ./ProcesadoJsons/diag_to_json.py
	$(DOCKER_EXEC_PROD) go run ./ProcesadoJsons/json_to_bd.go 
	$(MAKE) ddocker

# Ejecución local (por si querés probar algo fuera de Docker, requiere dependencias locales)
run:
	go run ./main.go 

wait:
	@sleep 2

dependencias: fix-perms
	$(SQLC_DOCKER) generate
	$(TEMPL_DOCKER) generate

# Acceso directo a la terminal de la base de datos PostgreSQL
sql-directo:
	docker exec -it RATAC_db psql -U admin -d RATAC_DB 

# Útil para ver qué está pasando dentro del contenedor en tiempo real
logs:
	docker compose logs -f app

# Alias para levantar todo el entorno
server: udocker wait dependencias run

emptyJSONS:
	rm -rf JSONS/

# Ejecuta los tests de Go dentro del contenedor
test-go:
	go test ./... -v

# Ejecuta los tests de Python dentro del contenedor
test-python:
	$(DOCKER_EXEC) pytest ./ProcesadoJsons/ -v

# Ejecuta todos los tests dentro del contenedor
test: on_test test-go test-python down-appdocker down-dbtest

# Levanta toda la infraestructura en Docker y arranca el servidor backend
on: udocker wait up-appdocker wait

on_test: up-dbtest wait up-appdocker wait

off: ddocker
	-sudo fuser -k 8080/tcp 2>/dev/null || true

pipeline-cicd:
	act push --rm

.PHONY: run udocker dvdocker ddocker procesarjsons sql-directo logs server bdocker wait clean-images emptyJSONs dependencias fix-perms test test-go test-python on off
