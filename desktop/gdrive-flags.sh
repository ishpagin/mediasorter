# Sourced by the build scripts: the Google Drive client of the app (web/internal/gdrive) as -ldflags.
# GDRIVE_CLIENT_ID / GDRIVE_CLIENT_SECRET come from the environment (CI secrets) or the local keychain helper;
# without them the build simply has no Google Drive button.
[ -n "$GDRIVE_CLIENT_ID" ] || GDRIVE_CLIENT_ID=$("$HOME/scripts/secrets" get gdrive_client_id 2>/dev/null || true)
[ -n "$GDRIVE_CLIENT_SECRET" ] || GDRIVE_CLIENT_SECRET=$("$HOME/scripts/secrets" get gdrive_client_secret 2>/dev/null || true)
GD=github.com/ishpagin/mediasorter/web/internal/gdrive
GDRIVE_LDFLAGS="-X $GD.ClientID=$GDRIVE_CLIENT_ID -X $GD.ClientSecret=$GDRIVE_CLIENT_SECRET"
