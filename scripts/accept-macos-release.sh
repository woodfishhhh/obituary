#!/usr/bin/env bash
# Only run on a fresh GitHub-hosted Mac, never on a developer's desktop.
set -euo pipefail
[[ ${GITHUB_ACTIONS:-} == true && ${RUNNER_ENVIRONMENT:-} == github-hosted ]]
ev=$RUNNER_TEMP/evidence
mkdir "$ev"
exec > >(tee "$ev/session.log") 2>&1
set -x
shopt -s nullglob
app=/Applications/FileTomb.app
cli=$app/Contents/MacOS/obit
data="$HOME/Library/Application Support/obituary"
mnt=$RUNNER_TEMP/obit-volume
snap() { screencapture -x "$ev/$1.png"; }
ui() { python3 -c 'import subprocess,sys; sys.exit(subprocess.run(["osascript", *sys.argv[1:]],timeout=12).returncode)' "$@"; }
sw_vers
[[ $(sw_vers -productVersion) == "$EXPECTED_MAJOR".* ]]
[[ $(uname -m) == "$EXPECTED_ARCH" ]]
cd "$RUNNER_TEMP/release"
files=(FileTomb-*-darwin-universal.dmg obituary_*_darwin_universal.dmg)
[[ ${#files[@]} == 1 && -f ${files[0]} ]]
file=${files[0]}
awk -v f="$file" '$2==f {print; n++} END {if(n!=1)exit 1}' checksums.txt > "$ev/dmg.sha256"
shasum -a 256 -c "$ev/dmg.sha256"
mkdir "$mnt"
hdiutil attach "$file" -readonly -nobrowse -mountpoint "$mnt"
ls -la "$mnt/"
[[ -L "$mnt/Applications" && $(readlink "$mnt/Applications") == /Applications ]]
snap mounted
if [[ -d "$mnt/FileTomb.app" ]]; then
  bundle_name=FileTomb.app
else
  bundle_name=Obituary.app
fi
app="/Applications/$bundle_name"
cli=$app/Contents/MacOS/obit
[[ ! -e $app && ! -e $data ]]
ditto "$mnt/$bundle_name" "$app"
hdiutil detach "$mnt"
! mount | grep -F " on $mnt " || exit 1
codesign --verify --deep --strict "$app"
codesign -dv "$app"
bash "$GITHUB_WORKSPACE/scripts/check-macos-target.sh" "$app" | tee "$ev/deployment-targets.txt"
snap installed
if [[ $LANE == gatekeeper ]]; then
  xattr -w com.apple.quarantine "0083;$(printf '%x' "$(date +%s)");Safari;$(uuidgen)" "$app"
  xattr -p com.apple.quarantine "$app"
  spctl --status
  spctl -a -t execute -vv "$app" || echo "assessment exit=$?"
  ui -e 'return system version of (system info)' || true
  open "$app" > "$ev/first-open.log" 2>&1 &
  sleep 4
  pgrep -lx obit-gui || true
  snap first-open
  open 'x-apple.systempreferences:com.apple.preference.security?Privacy' || true
  sleep 3
  snap privacy-security
  echo 'Open Anyway and confirmation are intentionally left to the user.'
  exit 0
fi

# Separate pristine VM: this measures desktop behavior, not Gatekeeper approval.
xattr -l "$app"
trap 'if [[ -f "$data/audit.jsonl" ]]; then cp "$data/audit.jsonl" "$ev/audit.jsonl"; fi' EXIT
open "$app"
sleep 6
pgrep -lx obit-gui
traypid=$(pgrep -x obitd)
[[ $traypid != *$'\n'* ]]
tray="tell application \"System Events\" to tell (first application process whose unix id is $traypid) to "
ui -e "${tray}get description of menu bar item 1 of last menu bar"
snap cold-open
before=$(pgrep -x obit-gui)
open "$app"
sleep 2
after=$(pgrep -x obit-gui)
[[ $before == "$after" && $after != *$'\n'* && $(pgrep -x obitd) == "$traypid" ]]

"$cli" config telemetry off
printf 'calendar fixture\n' > "$HOME/obit-calendar.txt"
printf 'grave-retention fixture\n' > "$HOME/obit-retention.txt"
printf 'notification fixture\n' > "$HOME/obit-notify.txt"
keep="$HOME/obit-retention.txt"
restore="$HOME/obit-notify.txt"
hash() { shasum -a 256 "$1" | cut -d ' ' -f1; }
keep_hash=$(hash "$keep")
restore_hash=$(hash "$restore")
"$cli" mark "$HOME/obit-calendar.txt" 2d
"$cli" bury "$HOME/obit-retention.txt" "$HOME/obit-notify.txt"
"$cli" graveyard --json > "$ev/before.json"
grave() { jq -er --arg p "$1" '[.burials[] | select(.path == $p)] | select(length == 1) | .[0].grave' "$2"; }
payload=$(grave "$keep" "$ev/before.json")
selected=$(grave "$restore" "$ev/before.json")
[[ ! -e $keep && ! -e $restore && $(hash "$payload") == "$keep_hash" && $(hash "$selected") == "$restore_hash" ]]
pkill -TERM -x obit-gui
sleep 2
tray='tell application "System Events" to tell (first application process whose unix id is '
if traypid=$(pgrep -xo obitd); then
  tray="$tray$traypid) to "
  ui -e "${tray}click menu bar item 1 of last menu bar"
  sleep 1
  snap tray-menu
  ui -e "${tray}click menu item \"Open FileTomb\" of menu 1 of menu bar item 1 of last menu bar"
  sleep 2
  pgrep -lx obit-gui
  snap tray-opened-window
fi
for style in light dark; do
  flag=false; [[ $style == light ]] || flag=true
  ui -e "tell application \"System Events\" to tell appearance preferences to set dark mode to $flag" || true
  ui -e 'tell application "System Events" to get dark mode of appearance preferences' || true
  open "$app"
  sleep 2
  snap "$style-calendar-and-menu-bar"
done

svc="gui/$(id -u)/site.woodfish.obituary.tray.supervised"
plist="$HOME/Library/LaunchAgents/site.woodfish.obituary.tray.supervised.plist"
launchctl print "$svc" >/dev/null || echo "initial launchctl exit=$?"
pkill -TERM -x obit-gui
sleep 2
open "$app"
sleep 5
ui -e "tell application \"System Events\" to set frontmost of (first application process whose unix id is $(pgrep -xo obit-gui)) to true" || true
swiftc "$GITHUB_WORKSPACE/scripts/accept-macos-controls.swift" -o "$RUNNER_TEMP/controls"
click() {
  if [[ $1 == Settings ]]; then
    ui "$GITHUB_WORKSPACE/scripts/accept-macos-click.applescript" "$(pgrep -xo obit-gui)" "$1" && return 0
  fi
  for i in 1 2 3 4; do
    snap "settings-$i"
    "$RUNNER_TEMP/controls" "$ev/settings-$i.png" "$1" && return 0
    [[ $1 != Settings ]] || break
    sleep 1
  done
  return 1
}
click Settings || true
sleep 2
click 'Start the tray at sign-in' || true
sleep 2
if [[ -f $plist ]]; then
  plutil -p "$plist"
  launchctl print "$svc" | grep -E 'state =|program =|pid =|/(FileTomb|Obituary)\.app/' || true
  snap login-on
  click 'Start the tray at sign-in' || true
  sleep 2
  [[ ! -e $plist ]] || echo 'FAIL: plist still present'
  launchctl print "$svc" >/dev/null || echo "after toggle off: launchctl exit=$?"
  # Re-enable so obit uninstall --yes verifies tray LaunchAgent teardown below.
  click 'Start the tray at sign-in' || true
  sleep 2
else
  echo 'No login plist after attempted UI toggle'
  launchctl print "$svc" >/dev/null || echo "after attempted enable: launchctl exit=$?"
fi
snap login-off
[[ ! -e $keep && ! -e $restore && $(hash "$payload") == "$keep_hash" && $(hash "$selected") == "$restore_hash" ]]
if traypid=$(pgrep -xo obitd); then
  path="of menu 1 of menu bar item 1 of last menu bar"
  tray="tell application \"System Events\" to tell (first application process whose unix id is $traypid) to "
  ui -e "${tray}click menu bar item 1 of last menu bar" || true
  parent="menu item \"Recently buried (click one to resurrect)\" $path"
  ui -e "${tray}click $parent" || true
  ui -e "${tray}click (first menu item of menu 1 of $parent whose name contains \"obit-notify\")"
fi
sleep 3
"$cli" graveyard --json > "$ev/after.json"
[[ $(grave "$keep" "$ev/after.json") == "$payload" && ! -e $keep && $(hash "$payload") == "$keep_hash" ]]
[[ ! -e $selected && $(hash "$restore") == "$restore_hash" ]]
jq -e --arg p "$restore" 'all(.burials[]; .path != $p)' "$ev/after.json"
snap notification
/usr/bin/log show --last 3m --info --style compact --predicate '(subsystem == "com.apple.UserNotifications" OR process == "usernoted" OR eventMessage BEGINSWITH "obituary notification") AND eventMessage CONTAINS[c] "obituary"' > "$ev/notification.log"
grep -F '[site.woodfish.obituary.tray] Requesting authorization' "$ev/notification.log"
if grep -Eq 'hasError: 1|obituary notification (authorization|delivery):' "$ev/notification.log"; then exit 1; fi

# mode = "recycle": verify real move to macOS Trash in an isolated home.
recycle_data=$RUNNER_TEMP/recycle-data
recycle_cfg=$RUNNER_TEMP/recycle-config
mkdir -p "$recycle_data" "$recycle_cfg"
printf '[graveyard]\nmode = "recycle"\n' > "$recycle_cfg/config.toml"
recycle_name="obit-recycle-fixture-$(date +%s).txt"
recycle_file="$HOME/$recycle_name"
printf 'recycle mode fixture\n' > "$recycle_file"
recycle_hash=$(hash "$recycle_file")
OBIT_HOME="$recycle_data" OBIT_CONFIG_DIR="$recycle_cfg" "$cli" bury "$recycle_file"
[[ ! -e $recycle_file ]]
if [[ -r "$HOME/.Trash" ]]; then
  trashed=("$HOME/.Trash/${recycle_name%.txt}"*.txt)
  [[ ${#trashed[@]} -ge 1 && $(hash "${trashed[0]}") == "$recycle_hash" ]]
  rm -f "${trashed[@]}"
fi

# Userland APFS disk image (no sudo): verify cross-volume graveyard and 64-bit persistent volume UUID serial.
ext_dmg=$RUNNER_TEMP/obit-extvol.dmg
ext_mnt=$RUNNER_TEMP/obit-extvol-mnt
if hdiutil create -size 20m -fs APFS -volname ObitExtVol -ov "$ext_dmg" >/dev/null 2>&1; then
  mkdir -p "$ext_mnt"
  if hdiutil attach "$ext_dmg" -nobrowse -noautoopen -mountpoint "$ext_mnt" >/dev/null 2>&1; then
    ext_data=$RUNNER_TEMP/ext-data
    ext_cfg=$RUNNER_TEMP/ext-config
    mkdir -p "$ext_data" "$ext_cfg"
    ext_file="$ext_mnt/ext-fixture.txt"
    printf 'cross-volume apfs fixture\n' > "$ext_file"
    ext_hash=$(hash "$ext_file")
    OBIT_HOME="$ext_data" OBIT_CONFIG_DIR="$ext_cfg" "$cli" bury "$ext_file"
    [[ ! -e $ext_file ]]
    ext_mnt_real=$(cd "$ext_mnt" && pwd -P)
    OBIT_HOME="$ext_data" OBIT_CONFIG_DIR="$ext_cfg" "$cli" graveyard --json > "$ev/ext-graveyard.json"
    ext_id=$(jq -er '.burials[0].id' "$ev/ext-graveyard.json")
    ext_grave=$(jq -er '.burials[0].grave' "$ev/ext-graveyard.json")
    [[ $ext_grave == "$ext_mnt_real/.obituary/graveyard/"* && $(hash "$ext_grave") == "$ext_hash" ]]
    jq -e '.burials[0].graveId.serial > 2147483647 and .burials[0].graveId.serial == .burials[0].identity.serial' "$ev/ext-graveyard.json"
    OBIT_HOME="$ext_data" OBIT_CONFIG_DIR="$ext_cfg" "$cli" resurrect "$ext_id"
    [[ $(hash "$ext_file") == "$ext_hash" ]]
    OBIT_HOME="$ext_data" OBIT_CONFIG_DIR="$ext_cfg" "$cli" daemon stop || true
    hdiutil detach "$ext_mnt" >/dev/null 2>&1 || hdiutil detach -force "$ext_mnt" >/dev/null 2>&1
  else
    echo 'INFO: userland APFS DMG attach unavailable; cross-volume covered by Go unit tests'
  fi
  rm -f "$ext_dmg"
else
  echo 'INFO: userland APFS DMG create unavailable; cross-volume covered by Go unit tests'
fi

if traypid=$(pgrep -xo obitd); then
  tray="tell application \"System Events\" to tell (first application process whose unix id is $traypid) to "
  ui -e "${tray}click menu bar item 1 of last menu bar" || true
  ui -e "${tray}click menu item \"Quit\" of menu 1 of menu bar item 1 of last menu bar" || true
  sleep 2
fi
"$cli" uninstall --yes
[[ ! -e $plist ]]
! launchctl print "$svc" >/dev/null 2>&1
"$cli" daemon stop || true
pkill -TERM -x obitd || true
pkill -TERM -x obit-gui || true
sleep 2
! pgrep -lx obit-gui || exit 1
! pgrep -lx obitd || exit 1
find "$data" -type f | sort
[[ ! -e $keep && $(hash "$payload") == "$keep_hash" && $(hash "$restore") == "$restore_hash" ]]
shasum -a 256 "$data/store.json" "$data/config.toml" "$payload" > "$ev/preserved.sha256"
# Guard refuses burying bundles under /Applications; remove the test installation directly without touching the data under test.
cp "$cli" "$RUNNER_TEMP/obit"
! OBIT_HOME="$RUNNER_TEMP/uninstall-data" OBIT_CONFIG_DIR="$RUNNER_TEMP/uninstall-config" "$RUNNER_TEMP/obit" bury "$app"
[[ -d $app ]]
[[ $app == /Applications/FileTomb.app || $app == /Applications/Obituary.app ]]
rm -rf "$app"
[[ ! -e $app ]]
shasum -a 256 -c "$ev/preserved.sha256"
snap uninstalled
