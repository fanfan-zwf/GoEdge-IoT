#!/usr/bin/env bash
# Iot-Collector-Service 停止脚本（优雅退出 + 兜底清理）
# 用法: ./stop.sh
#   1. 先停 run.sh 记录的 PID（SIGTERM → 超时 SIGKILL）
#   2. 兜底清理「本项目 bin/collector-service 进程」「siemens-worker 子进程」
#      与「监听 API 端口的进程」，覆盖手工 nohup/setsid 启动、PID 文件丢失、
#      worker 残留、旧进程残留等情况
#   3. 最后确认端口已释放，避免下次启动报 address already in use

# 若被 sh/dash 调用（如 `sh stop.sh`），自动改用 bash 重新执行。
if [ -z "${BASH_VERSION:-}" ]; then exec bash "$0" "$@"; fi

# 不用 set -e：清理过程中 pgrep/ss 找不到目标属于正常情况，不应中断脚本
set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
cd "$SCRIPT_DIR"

BIN_NAME="collector-service"
BIN_PATH="$SCRIPT_DIR/bin/$BIN_NAME"
WORKER_NAME="siemens-worker"
WORKER_PATH="$SCRIPT_DIR/bin/$WORKER_NAME"
PID_FILE="$SCRIPT_DIR/$BIN_NAME.pid"
CONFIG_FILE="$SCRIPT_DIR/configs/config.yaml"
# 服务内部优雅退出预算为 15s，这里留冗余再等一等才强制
GRACE_TIMEOUT=20

# 先读配置：端口以 config.yaml 的 API.post 为准；
# 读不到时只警告，仍用 PID 文件/进程名兜底清理，只是不再按端口查进程、不做端口校验
PORT=""
if [ -f "$CONFIG_FILE" ]; then
  PORT="$(awk '/^API:/{api=1} api && /^[[:space:]]*post:/{print $2; exit}' "$CONFIG_FILE" 2>/dev/null | tr -dc '0-9')"
fi
if [ -z "$PORT" ]; then
  echo "警告: 无法从 $CONFIG_FILE 读取 API 端口，将仅按 PID 文件/进程名清理"
fi

declare -A PIDS=()

add_pid() {
  local pid="${1:-}"
  [[ "$pid" =~ ^[0-9]+$ ]] || return
  [[ "$pid" == "$$" ]] && return
  kill -0 "$pid" 2>/dev/null || return
  PIDS["$pid"]=1
}

# 1) run.sh 记录的 PID
if [ -f "$PID_FILE" ]; then
  add_pid "$(cat "$PID_FILE" 2>/dev/null || true)"
fi

# 2) 本项目主进程与 snap7 worker 子进程（手工启动、PID 文件丢失、worker 残留都能命中）
while read -r pid; do add_pid "$pid"; done < <(pgrep -f "bin/$BIN_NAME" 2>/dev/null || true)
while read -r pid; do add_pid "$pid"; done < <(pgrep -f "bin/$WORKER_NAME" 2>/dev/null || true)

# 3) 监听 API 端口的进程（被其他方式/旧二进制占用时）
if [ -n "$PORT" ]; then
  while read -r pid; do add_pid "$pid"; done < <(
    ss -ltnpH "sport = :$PORT" 2>/dev/null | grep -oE 'pid=[0-9]+' | cut -d= -f2 || true
  )
fi

if [ ${#PIDS[@]} -eq 0 ]; then
  rm -f "$PID_FILE"
  if [ -n "$PORT" ]; then
    echo "$BIN_NAME 未在运行（端口 $PORT 空闲）"
  else
    echo "$BIN_NAME 未在运行"
  fi
  exit 0
fi

echo "发现待停止进程: ${!PIDS[*]}"
echo "发送 SIGTERM，等待优雅退出（最多 ${GRACE_TIMEOUT}s）..."
for pid in "${!PIDS[@]}"; do
  kill -TERM "$pid" 2>/dev/null || true
done

# 轮询等待全部退出（主进程优雅退出时会一并收尾 worker）
deadline=$(( $(date +%s) + GRACE_TIMEOUT ))
alive=()
while :; do
  alive=()
  for pid in "${!PIDS[@]}"; do
    if kill -0 "$pid" 2>/dev/null; then alive+=("$pid"); fi
  done
  [ ${#alive[@]} -eq 0 ] && break
  [ "$(date +%s)" -ge "$deadline" ] && break
  sleep 0.5
done

if [ ${#alive[@]} -gt 0 ]; then
  echo "优雅退出超时 (${GRACE_TIMEOUT}s)，发送 SIGKILL: ${alive[*]}"
  for pid in "${alive[@]}"; do
    kill -KILL "$pid" 2>/dev/null || true
  done
  sleep 1
fi

# 最终确认端口释放（否则下次 run.sh 会 bind 失败）
if [ -n "$PORT" ] && ss -ltnH "sport = :$PORT" 2>/dev/null | grep -q .; then
  rm -f "$PID_FILE"
  echo "警告: 端口 $PORT 仍被占用，请手动检查: ss -ltnp 'sport = :$PORT'"
  exit 1
fi

rm -f "$PID_FILE"
if [ -n "$PORT" ]; then
  echo "已停止 $BIN_NAME 与 $WORKER_NAME（如存在），端口 $PORT 已释放"
else
  echo "已停止 $BIN_NAME 与 $WORKER_NAME（如存在）"
fi
