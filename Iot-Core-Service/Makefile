.PHONY: build run clean tidy

# 资源服务：媒体 + 组态（鉴权与日志上报用户服务）
MODULE := core
BIN    := bin/core-service

build:
	go build -o $(BIN) ./cmd/server

run:
	go run ./cmd/server

# 拉起依赖（首次构建后执行；GOPROXY 建议设为 goproxy.cn）
tidy:
	go mod tidy

clean:
	rm -rf bin/
