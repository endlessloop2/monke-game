.PHONY: play host web run test deps

play: web ## Juega en este equipo: http://127.0.0.1:8080
	go run ./cmd/server

host: web ## Igual, pero abierto a tu red local: tablet y amigos
	go run ./cmd/server -addr 0.0.0.0:8080

web:
	GOOS=js GOARCH=wasm go build -ldflags="-s -w" -o web/monke.wasm ./cmd/monke
	gzip -kf web/monke.wasm
	cp "$$(go env GOROOT)/lib/wasm/wasm_exec.js" web/

run: ## Versión nativa en solitario (antes, una vez: make deps)
	go run ./cmd/monke

test:
	go test ./assets ./internal/world ./internal/sim ./internal/sound ./internal/server ./internal/netplay ./internal/client

deps: ## Bibliotecas gráficas para la versión nativa en Kubuntu
	sudo apt install gcc libc6-dev libgl1-mesa-dev libxcursor-dev libxi-dev libxinerama-dev libxrandr-dev libxxf86vm-dev libasound2-dev pkg-config
