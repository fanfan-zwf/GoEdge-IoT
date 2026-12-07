.PHONY: build run clean tidy

# 用户服务：登录认证 + 登录用户 + RBAC 权限 + 操作日志
MODULE := user
BIN    := bin/user-service

build:
	go build -o $(BIN) ./cmd/server

run:
	go run ./cmd/server

# 拉起依赖（首次构建后执行；GOPROXY 建议设为 goproxy.cn）
tidy:
	go mod tidy

clean:
	rm -rf bin/
