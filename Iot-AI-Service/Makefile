.PHONY: build run clean tidy test vet

# AI 智能问答服务：方舟 SSE + Agent 工具 + 会话落库（鉴权委托用户服务）
MODULE := ai
BIN    := bin/ai-service

build:
	go build -o $(BIN) ./cmd/server

run:
	go run ./cmd/server

# 拉起依赖（首次构建后执行；GOPROXY 建议设为 goproxy.cn）
tidy:
	go mod tidy

# 单测：config 的 init() 按相对路径读 configs/config.yaml、mysql 的 init() 会连库比对表结构，
# 而 go test 的测试进程工作目录是被测包目录，直接 go test ./... 会 init 失败 panic。
# 因此先编译测试二进制，再回到模块根目录逐个执行（本地需已建 iot-ai-server 库）。
test:
	@set -e; for pkg in $$(go list -f '{{if or .TestGoFiles .XTestGoFiles}}{{.ImportPath}}{{end}}' ./...); do \
		out=/tmp/$$(echo $$pkg | tr '/' '_').test; \
		go test -c -o $$out $$pkg; \
		echo "==> $$pkg"; $$out; \
	done

vet:
	go vet ./...

clean:
	rm -rf bin/
