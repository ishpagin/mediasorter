# Sourced by the build scripts: puts the Google Drive client of the app (web/internal/gdrive) into a Go file
# that lives only for the build, so the keys never show up in a command line.
# GDRIVE_CLIENT_ID / GDRIVE_CLIENT_SECRET come from the environment (CI secrets) or the local keychain helper;
# without them the build simply has no Google Drive button.
[ -n "$GDRIVE_CLIENT_ID" ] || GDRIVE_CLIENT_ID=$("$HOME/scripts/secrets" get gdrive_client_id 2>/dev/null || true)
[ -n "$GDRIVE_CLIENT_SECRET" ] || GDRIVE_CLIENT_SECRET=$("$HOME/scripts/secrets" get gdrive_client_secret 2>/dev/null || true)
GDRIVE_KEYS="$ROOT/web/internal/gdrive/keys_build.go"
trap 'rm -f "$GDRIVE_KEYS"' EXIT
printf 'package gdrive\n\nfunc init() { ClientID, ClientSecret = "%s", "%s" }\n' "$GDRIVE_CLIENT_ID" "$GDRIVE_CLIENT_SECRET" > "$GDRIVE_KEYS"
