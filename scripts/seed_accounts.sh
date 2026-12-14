#!/usr/bin/env bash
# 造本地测试账号：普通客户 6 个、VIP 4 个、柜员 4 个、管理员 2 个，密码统一 12345678。
# 特殊角色的邀请口令从 config/config.yaml 的 register 段读取，读不到就用环境变量覆盖。
# 已存在的账号会返回冲突，脚本忽略该结果继续，因此可以重复执行。
set -u

BASE="${BASE:-http://127.0.0.1:8080}"
PASS="${PASS:-12345678}"
CONFIG="${CONFIG:-config/config.yaml}"

# 从配置文件里取某个键的值，避免把口令写死在脚本里。
# 只认形如 "  vip_code: \"xxx\"" 这一种写法，够用且不会误读其它字段。
read_code() {
  local key="$1"
  if [ ! -f "$CONFIG" ]; then
    echo ""
    return
  fi
  grep -E "^[[:space:]]*${key}:" "$CONFIG" | head -1 | sed -E 's/.*:[[:space:]]*"?([^"]*)"?.*/\1/'
}

VIP_CODE="${VIP_CODE:-$(read_code vip_code)}"
TELLER_CODE="${TELLER_CODE:-$(read_code teller_code)}"
ADMIN_CODE="${ADMIN_CODE:-$(read_code admin_code)}"

if [ -z "$VIP_CODE" ] || [ -z "$TELLER_CODE" ] || [ -z "$ADMIN_CODE" ]; then
  echo "没读到注册口令，检查 $CONFIG 的 register 段，或用 VIP_CODE/TELLER_CODE/ADMIN_CODE 环境变量传入"
  exit 1
fi

# register 发一次注册请求，成功与「已存在」都算通过。
register() {
  local username="$1"
  local role="$2"
  local code="${3:-}"
  local payload

  # 口令字段为空时不要拼进 JSON，否则普通客户注册会因为多余的 invite_code 让人误解。
  if [ -n "$code" ]; then
    payload=$(printf '{"username":"%s","password":"%s","role":"%s","invite_code":"%s"}' \
      "$username" "$PASS" "$role" "$code")
  else
    payload=$(printf '{"username":"%s","password":"%s","role":"%s"}' "$username" "$PASS" "$role")
  fi

  local resp
  resp=$(curl -s -X POST "$BASE/api/register" -H 'Content-Type: application/json' -d "$payload")
  case "$resp" in
    *'"code":0'*) echo "  新建 $username（$role）" ;;
    *用户名*|*已存在*|*conflict*|*Conflict*) echo "  已存在 $username（$role），跳过" ;;
    *) echo "  失败 $username：$resp" ;;
  esac
}

echo "目标后端：$BASE"

for i in 1 2 3 4 5 6; do
  register "cust_0$i" normal
done

# 特殊角色各造 4 个（管理员 2 个），够 4 个标签页同角色多开。
for i in 1 2 3 4; do
  register "vip_0$i" vip "$VIP_CODE"
done
for i in 1 2 3 4; do
  register "teller_0$i" teller "$TELLER_CODE"
done
for i in 1 2; do
  register "admin_0$i" admin "$ADMIN_CODE"
done

echo "完成。全部账号密码：$PASS"
