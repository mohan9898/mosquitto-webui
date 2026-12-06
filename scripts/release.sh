#!/usr/bin/env bash
# 发布一键脚本：版本号修改 -> 变更摘要(手动确认) -> API 推送 -> 创建 Release -> 等 CI -> 列资产
#
# 用法:
#   ./scripts/release.sh <webui版本> <release版本> [选项]
# 示例:
#   ./scripts/release.sh 1.2.6 2.3.12                # dry-run：只改版本号+打印变更摘要，不推送
#   ./scripts/release.sh 1.2.6 2.3.12 --push         # 确认无误后真正推送 main + 创建 Release
#   ./scripts/release.sh 1.2.6 2.3.12 --push --wait  # 推送后自动等待 CI 构建并列出资产
#
# 选项:
#   --push          真正执行推送（默认 dry-run，先看摘要再决定）
#   --message "..." 自定义提交/Release 说明（默认自动生成）
#   --build         额外本地构建 amd64 产物（默认不构建，以 CI 产物为准，省时间）
#   --wait          推送后轮询 CI 至完成并打印资产下载链接（dry-run 下无效）
#
# token 来源: 环境变量 GITHUB_TOKEN 优先，否则自动从会话记录提取（仅存内存，不落盘）
set -euo pipefail

OWNER=mohan9898
REPO=mosquitto-webui
BRANCH=main
API="https://api.github.com/repos/$OWNER/$REPO"
APIG="https://api.github.com"
JSONL=/root/.codebuddy/projects/workspace/2f8a7d30-9c21-4f0b-1d8c-ec184b092000.jsonl

WEBUI_VER=${1:?用法: release.sh <webui版本> <release版本> [选项]}
REL_VER=${2:?缺少 release 版本，如 2.3.12}
shift 2 || true

PUSH=0 BUILD=0 WAIT=0 MESSAGE=""
while [ $# -gt 0 ]; do
  case "$1" in
    --push) PUSH=1 ;;
    --build) BUILD=1 ;;
    --wait) WAIT=1 ;;
    --message) shift; MESSAGE=${1:?--message 后需跟内容} ;;
    *) echo "未知选项: $1" >&2; exit 1 ;;
  esac
  shift
done

# ---------- token（不落盘） ----------
if [ -n "${GITHUB_TOKEN:-}" ]; then
  TOKEN=$GITHUB_TOKEN
else
  TOKEN=$(grep -ao 'ghp_[A-Za-z0-9]\{20,\}' "$JSONL" 2>/dev/null | tail -1 || true)
fi
[ -n "$TOKEN" ] || { echo "✗ 未找到 token：设置 GITHUB_TOKEN 环境变量" >&2; exit 1; }
code=""
for i in 0 1 2 3; do
  code=$(curl -sS -o /dev/null -w '%{http_code}' -H "Authorization: Bearer $TOKEN" "$APIG/user" 2>/dev/null || echo 000)
  { [ "$code" = "200" ] || [ "$code" = "401" ]; } && break
  sleep $(( 2**i > 15 ? 15 : 2**i ))
done
case "$code" in
  200) echo "✓ token 有效" ;;
  *)   echo "✗ token 校验失败 (HTTP $code)" >&2; exit 1 ;;
esac

cd "$(dirname "$0")/.."

# ---------- API 层：502/503 自动指数退避重试 ----------
# api METHOD PATH [JSON_BODY] [EXPECT_JQ]
# EXPECT_JQ: 从响应提取的 jq 表达式，结果为空/null 视为请求失败（GitHub 502 时
#            会返回 {"message":"Server Error"} JSON，必须靠字段校验识别）
api() {
  local m=$1 p=$2 b=${3:-} expect=${4:-} i out val
  for i in 0 1 2 3 4 5; do
    if [ -n "$b" ]; then
      out=$(curl -sS --max-time 60 -X "$m" -H "Authorization: Bearer $TOKEN" \
        -H "Accept: application/vnd.github+json" -H "Content-Type: application/json" \
        -d "$b" "$API$p" 2>&1) || out=""
    else
      out=$(curl -sS --max-time 60 -X "$m" -H "Authorization: Bearer $TOKEN" \
        -H "Accept: application/vnd.github+json" "$API$p" 2>&1) || out=""
    fi
    if [ -n "$expect" ]; then
      val=$(printf '%s' "$out" | jq -r "$expect" 2>/dev/null || true)
      ok=$([ -n "$val" ] && [ "$val" != "null" ] && echo 1 || echo 0)
    else
      ok=1
    fi
    if [ "$ok" = 1 ] && ! printf '%s' "$out" | grep -qiE 'connection reset|timed? out|empty reply'; then
      printf '%s' "$out"; return 0
    fi
    echo "  · API $m $p 暂时失败(第$((i+1))次)，退避重试..." >&2
    sleep $(( 2**i > 30 ? 30 : 2**i ))
  done
  echo "✗ API 连续失败: $m $p — 最后响应: ${out:0:200}" >&2; exit 1
}
jget() { jq -r "$1" 2>/dev/null || true; }

# ---------- 1. 修改版本号 ----------
sed -i "s/^WEBUI_VERSION=.*/WEBUI_VERSION=\"$WEBUI_VER\"/" packaging/build-deb.sh
echo "✓ 版本号已改为 $WEBUI_VER (packaging/*.sh)"

# ---------- 2. 收集变更（以远端 main 为基准，本地落后也不怕） ----------
echo "→ 获取远端 main 状态..."
base_commit=$(api GET "/git/ref/heads/$BRANCH" "" ".object.sha" | jget '.object.sha' | head -1)
base_tree=$(api GET "/git/commits/$base_commit" "" ".tree.sha" | jget '.tree.sha' | head -1)
[ -n "$base_commit" ] && [ -n "$base_tree" ] || { echo "✗ 获取远端状态失败" >&2; exit 1; }
api GET "/git/trees/$base_tree?recursive=1" "" ".tree[0].sha" > /tmp/.rel_tree.json

# 候选文件：已修改/新增/删除，排除构建产物与根目录包
mapfile -t CAND_RAW < <(git status --porcelain -uall \
  | grep -vE '^(dist|build)/' | grep -vE '\.(deb|tar\.gz|zst|bin)$' || true)

CHANGED=() DELETED=() SKIP=0
for line in "${CAND_RAW[@]:-}"; do
  st=${line:0:2}
  f=$(printf '%s' "$line" | awk '{print $NF}')
  [ -n "$f" ] || continue
  case "$st" in
    "D "*|" D"*|DD)
      # 删除：远端 tree 里存在即需删
      if jq -e --arg p "$f" '.tree[] | select(.path==$p)' /tmp/.rel_tree.json >/dev/null 2>&1; then
        DELETED+=("$f")
      else
        SKIP=$((SKIP+1))
      fi
      ;;
    *)
      local_sha=$(git hash-object "$f")
      remote_sha=$(jq -r --arg p "$f" '.tree[] | select(.path==$p) | .sha' /tmp/.rel_tree.json)
      if [ "$local_sha" = "$remote_sha" ]; then
        SKIP=$((SKIP+1))    # 远端已是同样内容（本地落后的文件自动忽略）
      else
        CHANGED+=("$f")
      fi
      ;;
  esac
done
rm -f /tmp/.rel_tree.json

echo
echo "═══ 发布摘要 (webui $WEBUI_VER / v$REL_VER) ═══"
if [ ${#CHANGED[@]} -eq 0 ] && [ ${#DELETED[@]} -eq 0 ]; then
  echo "· 无需推送的变更（$SKIP 个文件与远端一致）"
else
  echo "待提交 $(( ${#CHANGED[@]} + ${#DELETED[@]} )) 个文件:"
  printf '  M %s\n' "${CHANGED[@]:-}"
  printf '  D %s\n' "${DELETED[@]:-}"
  git diff --stat HEAD -- "${CHANGED[@]:-}" "${DELETED[@]:-}" 2>/dev/null | head -20 || true
fi
[ "$BUILD" = 1 ] && echo "· 将本地构建 amd64 产物" || echo "· 本地不构建（CI 产物为准）"
if [ "$PUSH" = 0 ]; then
  echo
  echo "▶ dry-run 结束，未推送。确认后执行: ./scripts/release.sh $WEBUI_VER $REL_VER --push"
  exit 0
fi

# ---------- 3. 本地构建（可选） ----------
if [ "$BUILD" = 1 ]; then
  echo "→ 本地构建..."
  bash build-deb-amd64.sh
fi

# ---------- 4. 推送 ----------
if [ ${#CHANGED[@]} -gt 0 ]; then
  echo "→ 上传 blob..."
  declare -A BLOB_SHA
  for f in "${CHANGED[@]}"; do
    b64=$(base64 -w0 "$f")
    sha=$(api POST /git/blobs "{\"content\":\"$b64\",\"encoding\":\"base64\"}" ".sha" | jget '.sha' | head -1)
    [ "$sha" = "$(git hash-object "$f")" ] || { echo "✗ blob sha 校验不一致: $f" >&2; exit 1; }
    BLOB_SHA[$f]=$sha
  done
fi
if [ ${#CHANGED[@]} -gt 0 ] || [ ${#DELETED[@]} -gt 0 ]; then
  echo "→ 构建 tree / commit..."
  tree_items=""
  for f in "${CHANGED[@]}"; do
    tree_items+="$(printf '{"path":"%s","mode":"100644","type":"blob","sha":"%s"}' "$f" "${BLOB_SHA[$f]}"),"
  done
  # 删除文件：tree item 用 sha:null 覆盖为空
  for f in "${DELETED[@]}"; do
    tree_items+="$(printf '{"path":"%s","mode":"100644","type":"blob","sha":null}' "$f"),"
  done
  tree_items=${tree_items%,}
  new_tree=$(api POST /git/trees "{\"base_tree\":\"$base_tree\",\"tree\":[$tree_items]}" ".sha" | jget '.sha' | head -1)

  MSG=${MESSAGE:-"chore(release): webui $WEBUI_VER / v$REL_VER"}
  msg_json=$(printf '%s' "$MSG" | jq -Rs .)
  new_commit=$(api POST /git/commits "{\"message\":$msg_json,\"tree\":\"$new_tree\",\"parents\":[\"$base_commit\"]}" ".sha" | jget '.sha' | head -1)

  api PATCH "/git/refs/heads/$BRANCH" "{\"sha\":\"$new_commit\",\"force\":false}" ".object.sha" | jget '.object.sha' | head -1
  echo "✓ main 已推送: ${new_commit:0:7}"
else
  echo "· 内容与远端一致，跳过推送 commit"
fi

# ---------- 5. 创建 Release ----------
api404() { # 同 api，但 404 视为空结果（存在性检查用）
  local out
  out=$(api "$@") && { printf '%s' "$out" | grep -q '"status": *"404"' || printf '%s' "$out"; }
  return 0
}
if [ -n "$(api404 GET "/releases/tags/v$REL_VER" "" ".id")" ]; then
  echo "· Release v$REL_VER 已存在，跳过创建"
else
  rel_body=${MESSAGE:-"发布 webui v$WEBUI_VER"}
  rel_json=$(printf '{"tag_name":"v%s","name":"v%s","body":%s}' "$REL_VER" "$REL_VER" "$(printf '%s' "$rel_body" | jq -Rs .)")
  rel_out=$(api POST /releases "$rel_json" ".html_url // .message")
  rel_url=$(printf '%s' "$rel_out" | jget '.html_url' | head -1)
  if [ -n "$rel_url" ] && [ "$rel_url" != "null" ]; then
    echo "✓ Release 已创建: $rel_url"
  else
    echo "⚠ Release 创建返回: $(printf '%s' "$rel_out" | jget '.message')"
  fi
fi

# ---------- 6. 等 CI（可选） ----------
if [ "$WAIT" = 1 ]; then
  echo "→ 等待 CI 构建（最长 25 分钟）..."
  status="pending"; concl=""
  for i in $(seq 1 50); do
    run=$(api GET "/actions/runs?per_page=10" "" ".total_count")
    # 优先等 tag 触发的构建；tag run 尚未出现时退而看 main 分支 run
    status=$(printf '%s' "$run" | jq -r --arg t "v$REL_VER" '[.workflow_runs[] | select(.head_branch==$t)][0].status // empty')
    concl=$(printf '%s' "$run" | jq -r --arg t "v$REL_VER" '[.workflow_runs[] | select(.head_branch==$t)][0].conclusion // empty')
    if [ -z "$status" ]; then
      status=$(printf '%s' "$run" | jq -r '[.workflow_runs[] | select(.head_branch=="main")][0].status // empty')
      concl=$(printf '%s' "$run" | jq -r '[.workflow_runs[] | select(.head_branch=="main")][0].conclusion // empty')
    fi
    [ "$status" = "completed" ] && break
    sleep 30
  done
  echo "CI 状态: $status / $concl"
  if [ "$concl" = "success" ]; then
    # conclusion success 与资产上传间存在时序差，轮询等资产出现
    rel=""
    for i in $(seq 1 10); do
      rel=$(api GET "/releases/tags/v$REL_VER" "" ".id")
      n=$(printf '%s' "$rel" | jq '.assets | length' 2>/dev/null || echo 0)
      [ "${n:-0}" -ge 1 ] && break
      echo "  · 等待资产上传..."
      sleep 30
    done
    echo "→ Release 资产 (${n:-0} 个):"
    printf '%s' "$rel" | jq -r '.assets[] | "  \(.name)  \(.size)B  \(.browser_download_url)"'
  else
    echo "⚠ CI 未成功，请到 Actions 页面查看日志"
  fi
fi

echo
echo "═══ 完成: webui $WEBUI_VER / v$REL_VER ═══"
