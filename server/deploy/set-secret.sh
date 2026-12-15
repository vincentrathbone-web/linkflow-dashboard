#!/bin/bash
# Sets one secret in /home/controll1/apps/linkflow/.env without showing it on screen or saving it
# anywhere else. Run on vmcloud1 as root: bash set-secret.sh GOOGLE_CLIENT_SECRET
# The owner pastes the value from the password manager; it is never typed into a chat or the repo.
set -euo pipefail
key="${1:?usage: set-secret.sh KEY}"
envf=/home/controll1/apps/linkflow/.env
case "$key" in
	GOOGLE_CLIENT_SECRET|YOUVERSION_APP_KEY|GITHUB_TOKEN) ;;
	*) echo "Unknown key: $key"; exit 1 ;;
esac
[ -f "$envf" ] || { echo "Missing $envf"; exit 1; }
read -r -s -p "Paste the value for $key (it will not show), then press Enter: " val
echo
val="$(printf '%s' "$val" | tr -d '\r' | sed -e 's/^[[:space:]]*//' -e 's/[[:space:]]*$//')"
[ -n "$val" ] || { echo "Nothing pasted; nothing changed."; exit 1; }
case "$val" in
	*\"*|*\'*|*\\*|*'$'*|*' '*) echo "The value has a quote, backslash, dollar or space; nothing changed."; exit 1 ;;
esac
tmp="$(mktemp "$envf.XXXXXX")"
grep -v "^$key=" "$envf" > "$tmp" || true
printf '%s=%s\n' "$key" "$val" >> "$tmp"
chown controll1:controll1 "$tmp"
chmod 600 "$tmp"
mv "$tmp" "$envf"
unset val
echo "Saved $key in $envf (value hidden). Restart the app: systemctl restart linkflow"
