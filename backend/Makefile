.PHONY: run test vet build build-image deploy

run:
	go run ./cmd/api

test:
	go test ./...

vet:
	go vet ./...

build:
	CGO_ENABLED=0 go build -trimpath -o phygital-api ./cmd/api

build-image:
	CGO_ENABLED=0 GOOS=linux go build -trimpath -o phygital-api ./cmd/api

deploy:
	SSH_HOST=root@80.71.226.126 ./deploy/deploy.sh
