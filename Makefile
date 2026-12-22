ifeq ($(OS),Windows_NT)
  BINARY_NAME := traction.exe
  MKDIR_BIN := if not exist bin mkdir bin
  SET_CGO := set CGO_ENABLED=0&&
  RM_RF := rmdir /s /q
else
  BINARY_NAME := traction
  MKDIR_BIN := mkdir -p bin
  SET_CGO := CGO_ENABLED=0
  RM_RF := rm -rf
endif

.PHONY: all build build-web build-go demo dev-backend dev-frontend test clean docker

all: build

build-web:
	cd web && npm install --legacy-peer-deps && npm run build

build-go:
	$(MKDIR_BIN)
	$(SET_CGO) go build -trimpath -ldflags="-s -w" -o bin/$(BINARY_NAME) ./cmd/traction

build: build-web build-go

test:
	$(SET_CGO) go test ./...
	node --test internal/sdk/sdk.test.mjs

demo:
	go run ./cmd/traction demo

dev-backend:
	go run ./cmd/traction

dev-frontend:
	cd web && npm run dev

docker:
	docker build -t traction:latest .

clean:
	$(RM_RF) bin data
