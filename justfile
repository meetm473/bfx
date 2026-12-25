web:
	cd web && npm ci && npm run build

lint:
	golangci-lint --config ./.github/.golangci.yaml run --fix ./...
	cd web && npm run lint
	cd web && npm run check

ui-dist: web
	rm -rf internal/web/dist
	mkdir -p internal/web/dist
	cp -r web/dist/. internal/web/dist/

build: ui-dist
	mkdir -p build
	go build -trimpath -o build/bfx .

run: build
	./build/bfx

dev:
	cd web && npm run dev

test: ui-dist
	go test ./...
	cd web && npm run test

docker:
	docker build -t bfx .

compose-up:
	docker compose up --build

compose-down:
	docker compose down
