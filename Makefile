SERVICES := pkg auth catalog gateway media
COMPOSE  := docker compose -f deploy/compose/docker-compose.yml

.PHONY: help up down clean logs ps build test lint fmt e2e web-dev diagrams report slides k8s

help: ## Список команд
	@grep -E '^[a-z0-9-]+:.*##' $(MAKEFILE_LIST) | awk -F ':.*## ' '{printf "  %-10s %s\n", $$1, $$2}'

up: ## Собрать и запустить весь стенд (http://localhost:3000)
	$(COMPOSE) up -d --build --wait

down: ## Остановить стенд (данные сохраняются)
	$(COMPOSE) down

clean: ## Остановить стенд и удалить данные
	$(COMPOSE) down -v

logs: ## Журналы сервисов
	$(COMPOSE) logs -f --tail=100

ps: ## Состояние контейнеров
	$(COMPOSE) ps

build: ## Собрать все сервисы и клиент
	@for s in $(SERVICES); do (cd services/$$s && go build ./...) || exit 1; done
	cd web && npm run build

test: ## Модульные тесты
	@for s in $(SERVICES); do echo "== $$s"; (cd services/$$s && go test ./...) || exit 1; done

lint: ## Статический анализ
	@for s in $(SERVICES); do echo "== $$s"; (cd services/$$s && test -z "$$(gofmt -l .)" && go vet ./...) || exit 1; done
	cd web && npm run lint

fmt: ## Форматирование Go-кода
	gofmt -w services

e2e: ## Сквозной сценарий на запущенном стенде
	./scripts/e2e.sh

web-dev: ## Dev-сервер клиента (API: стенд на :8080; для kind — GATEWAY_URL=http://localhost:8088)
	cd web && npm run dev

diagrams: ## Сгенерировать PNG из PlantUML
	./scripts/diagrams.sh

report: ## Собрать пояснительную записку в .docx
	./scripts/build_report.sh

slides: ## Собрать презентацию для защиты (.pptx)
	.venv/bin/python scripts/build_presentation.py

k8s: ## Развернуть в локальном кластере kind (http://localhost:8088)
	./scripts/k8s-deploy.sh
