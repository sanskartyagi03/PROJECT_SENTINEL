.PHONY: up down rebuild toxic-latency toxic-drop toxic-reset load-test

up:
	docker compose up --build

down:
	docker compose down -v

rebuild:
	docker compose build --no-cache

toxic-latency:
	@curl -sS -X POST http://localhost:8474/proxies/primary-api/toxics -H 'Content-Type: application/json' \
		-d '{"name":"latency","type":"latency","stream":"downstream","toxicity":1.0,"attributes":{"latency":500}}'

toxic-drop:
	@curl -sS -X POST http://localhost:8474/proxies/primary-api/toxics -H 'Content-Type: application/json' \
		-d '{"name":"drop","type":"reset_peer","stream":"downstream","toxicity":0.2,"attributes":{}}'

toxic-reset:
	@curl -sS -X DELETE http://localhost:8474/proxies/primary-api || true
	@curl -sS -X POST http://localhost:8474/proxies -H 'Content-Type: application/json' \
		-d '{"name":"primary-api","listen":"0.0.0.0:8083","upstream":"primary-api:8081","enabled":true}'

load-test:
	@docker run --rm -i --network host grafana/k6 run - < scripts/load-test.js
