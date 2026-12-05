#!/usr/bin/env bash
# willy detect: a read-only look at what is already installed. Prints one JSON object to stdout.
# It changes nothing: no installs, no network, no writes. /willy-setup reads its output and
# offers to install only what is missing.
set -u

json_str() { # escape a value for JSON
  local s=${1-}
  s=${s//\\/\\\\}; s=${s//\"/\\\"}; s=${s//$'\n'/ }; s=${s//$'\t'/ }
  printf '"%s"' "$s"
}
have() { command -v "$1" >/dev/null 2>&1; }
first_line() { "$@" 2>/dev/null | head -n 1; }

os=$(uname -s 2>/dev/null || echo unknown)
arch=$(uname -m 2>/dev/null || echo unknown)
os_version=""
glibc=""
libc="unknown"
distro=""
case "$os" in
  Darwin)
    os=macos
    os_version=$(sw_vers -productVersion 2>/dev/null || echo "")
    libc=n/a
    ;;
  Linux)
    os=linux
    if [ -r /etc/os-release ]; then
      # shellcheck disable=SC1091
      distro=$(. /etc/os-release && echo "${ID:-}")
      # shellcheck disable=SC1091
      os_version=$(. /etc/os-release && echo "${VERSION_ID:-}")
    fi
    if ldd --version 2>&1 | head -n 1 | grep -qi musl; then
      libc=musl
    else
      libc=glibc
      glibc=$(ldd --version 2>/dev/null | head -n 1 | grep -oE '[0-9]+\.[0-9]+$' || echo "")
    fi
    ;;
esac
case "$arch" in
  x86_64 | amd64) arch=x64 ;;
  aarch64 | arm64) arch=arm64 ;;
esac

tool_path() { have "$1" && command -v "$1" || echo ""; }
# Where a tool came from: mise, homebrew, or other. Used so setup never installs over a managed tool.
source_of() {
  local p=$1
  [ -z "$p" ] && { echo ""; return; }
  local real
  real=$(readlink -f "$p" 2>/dev/null || python3 -c 'import os,sys;print(os.path.realpath(sys.argv[1]))' "$p" 2>/dev/null || echo "$p")
  case "$real" in
    */mise/installs/* | */mise/shims/*) echo mise ;;
    */Cellar/* | */homebrew/* | */linuxbrew/*) echo homebrew ;;
    *) echo other ;;
  esac
}

brew_path=$(tool_path brew)
mise_path=$(tool_path mise)
steward_path=$(tool_path steward)

wacli_path=$(tool_path wacli)
wacli_version=""
wacli_auth=""
wacli_fts=""
wacli_messages=""
wacli_revoked=""
if [ -n "$wacli_path" ]; then
  wacli_version=$(first_line wacli --version | grep -oE '[0-9]+\.[0-9]+\.[0-9]+' || echo "")
  doctor=$(wacli --read-only doctor 2>/dev/null || true)
  field() { printf '%s\n' "$doctor" | awk -v k="$1" '$1==k {print $2; exit}'; }
  wacli_auth=$(field AUTHENTICATED)
  wacli_fts=$(field FTS5)
  wacli_messages=$(field MESSAGES)
  wacli_revoked=$(field SESSION_REVOKED)
fi
if [ -n "${WACLI_STORE_DIR:-}" ]; then
  store=$WACLI_STORE_DIR
elif [ "$os" = linux ] && [ ! -d "$HOME/.wacli" ]; then
  store=${XDG_STATE_HOME:-$HOME/.local/state}/wacli
else
  store=$HOME/.wacli
fi
store_exists=false
[ -d "$store" ] && store_exists=true

claude_path=$(tool_path claude)
claude_version=""
[ -n "$claude_path" ] && claude_version=$(first_line claude --version | grep -oE '[0-9]+\.[0-9]+\.[0-9]+' || echo "")

# Local model servers, for a brief written on this computer (willy engine use ollama|lmstudio|llamacpp).
ollama_path=$(tool_path ollama)
lms_path=$(tool_path lms)
[ -z "$lms_path" ] && [ -x "$HOME/.lmstudio/bin/lms" ] && lms_path=$HOME/.lmstudio/bin/lms
lmstudio_app=false
[ -d "/Applications/LM Studio.app" ] && lmstudio_app=true
llama_server_path=$(tool_path llama-server)

ffmpeg_path=$(tool_path ffmpeg)
whisper_path=$(tool_path whisper-cli)
[ -z "$whisper_path" ] && whisper_path=$(tool_path whisper-cpp)

willy_path=$(tool_path willy)
config_dir=${XDG_CONFIG_HOME:-$HOME/.config}/willy
config_exists=false
[ -f "$config_dir/config.toml" ] && config_exists=true

sync_job="" brief_job=""
case "$os" in
  macos)
    uid=$(id -u)
    launchctl print "gui/$uid/dev.willy.sync" >/dev/null 2>&1 && sync_job=installed
    launchctl print "gui/$uid/dev.willy.brief" >/dev/null 2>&1 && brief_job=installed
    ;;
  linux)
    if have systemctl; then
      [ "$(systemctl --user is-enabled willy-sync.service 2>/dev/null)" = enabled ] && sync_job=installed
      [ "$(systemctl --user is-enabled willy-brief.timer 2>/dev/null)" = enabled ] && brief_job=installed
    fi
    ;;
esac

tz=""
if [ "$os" = macos ]; then
  tz=$(readlink /etc/localtime 2>/dev/null | sed 's#.*/zoneinfo/##')
elif have timedatectl; then
  tz=$(timedatectl show -p Timezone --value 2>/dev/null)
fi
[ -z "$tz" ] && [ -r /etc/timezone ] && tz=$(cat /etc/timezone)

bool() { [ -n "$1" ] && echo true || echo false; }

cat <<EOF
{
  "os": $(json_str "$os"),
  "os_version": $(json_str "$os_version"),
  "arch": $(json_str "$arch"),
  "distro": $(json_str "$distro"),
  "libc": $(json_str "$libc"),
  "glibc": $(json_str "$glibc"),
  "timezone": $(json_str "$tz"),
  "homebrew": {"present": $(bool "$brew_path"), "path": $(json_str "$brew_path")},
  "mise": {"present": $(bool "$mise_path"), "path": $(json_str "$mise_path")},
  "steward": {"present": $(bool "$steward_path"), "path": $(json_str "$steward_path")},
  "wacli": {
    "present": $(bool "$wacli_path"), "path": $(json_str "$wacli_path"), "source": $(json_str "$(source_of "$wacli_path")"),
    "version": $(json_str "$wacli_version"), "authenticated": $(json_str "$wacli_auth"),
    "session_revoked": $(json_str "$wacli_revoked"), "fts5": $(json_str "$wacli_fts"),
    "messages": $(json_str "$wacli_messages"), "store": $(json_str "$store"), "store_exists": $store_exists
  },
  "claude": {"present": $(bool "$claude_path"), "path": $(json_str "$claude_path"), "version": $(json_str "$claude_version")},
  "local_models": {
    "ollama": $(bool "$ollama_path"), "lmstudio_cli": $(bool "$lms_path"), "lmstudio_app": $lmstudio_app,
    "llama_server": $(bool "$llama_server_path")
  },
  "ffmpeg": {"present": $(bool "$ffmpeg_path"), "path": $(json_str "$ffmpeg_path"), "source": $(json_str "$(source_of "$ffmpeg_path")")},
  "whisper": {"present": $(bool "$whisper_path"), "path": $(json_str "$whisper_path"), "source": $(json_str "$(source_of "$whisper_path")")},
  "willy": {"present": $(bool "$willy_path"), "path": $(json_str "$willy_path"), "config": $(json_str "$config_dir/config.toml"), "config_exists": $config_exists},
  "jobs": {"sync": $(json_str "$sync_job"), "brief": $(json_str "$brief_job")}
}
EOF
