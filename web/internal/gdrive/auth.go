// Package gdrive: Google Drive as a source of photos. Sign-in (OAuth with PKCE on a loopback address),
// walking a folder, downloading files for the scan and a size-capped cache of originals for viewing.
package gdrive

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"golang.org/x/oauth2"
)

// ClientID, ClientSecret: the Google Cloud "Desktop app" client, set at build time (see
// desktop/gdrive-keys.sh). For an installed app Google does not treat the secret as one: PKCE guards the sign-in.
var ClientID, ClientSecret string

// driveScope: the scan only reads folders and files.
const driveScope = "https://www.googleapis.com/auth/drive.readonly"

// granted: the consent covers reading Drive. Full "drive" counts too: older sign-ins asked for it.
func granted(scope string) bool {
	return slices.ContainsFunc(strings.Fields(scope), func(s string) bool {
		return s == driveScope || s == "https://www.googleapis.com/auth/drive"
	})
}

// ErrRelogin: the sign-in expired or was revoked (in testing mode Google drops it after 7 days).
var ErrRelogin = errors.New("вход в Google Drive устарел: подключи его заново")

// Enabled: this build knows its Google client.
func Enabled() bool { return ClientID != "" }

func config(redirect string) *oauth2.Config {
	return &oauth2.Config{
		ClientID:     ClientID,
		ClientSecret: ClientSecret,
		Scopes:       []string{driveScope},
		Endpoint: oauth2.Endpoint{
			AuthURL:  "https://accounts.google.com/o/oauth2/auth",
			TokenURL: "https://oauth2.googleapis.com/token",
		},
		RedirectURL: redirect,
	}
}

// Connect signs in: opens Google's page in the browser and waits (up to 5 minutes) for it to come back to a
// one-off address on 127.0.0.1; the token is saved to tokenPath.
func Connect(ctx context.Context, tokenPath string, open func(url string)) error {
	if !Enabled() {
		return errors.New("в этой сборке Google Drive не настроен")
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	conf := config(fmt.Sprintf("http://127.0.0.1:%d/", ln.Addr().(*net.TCPAddr).Port))
	verifier, state := oauth2.GenerateVerifier(), oauth2.GenerateVerifier()
	codes, fails := make(chan string, 1), make(chan error, 1)
	srv := &http.Server{ReadHeaderTimeout: 10 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("state") != state {
			http.Error(w, "не тот запрос", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if e := q.Get("error"); e != "" {
			fmt.Fprint(w, "<p>Вход отменён. Можно закрыть вкладку.</p>")
			select {
			case fails <- fmt.Errorf("вход в Google отменён (%s)", e):
			default:
			}
			return
		}
		if !granted(q.Get("scope")) { // the user unticked Drive on the consent screen
			fmt.Fprint(w, "<p>Доступ к Google Drive не выдан. Вернись в Mediasorter, войди ещё раз и поставь галочку у Google Drive.</p>")
			select {
			case fails <- errors.New("доступ к Google Drive не выдан: войди ещё раз и поставь галочку у Google Drive"):
			default:
			}
			return
		}
		fmt.Fprint(w, "<p>Готово, Google Drive подключён. Вкладку можно закрыть и вернуться в Mediasorter.</p>")
		select {
		case codes <- q.Get("code"):
		default:
		}
	})}
	go srv.Serve(ln)
	defer srv.Close()
	open(conf.AuthCodeURL(state, oauth2.AccessTypeOffline, oauth2.S256ChallengeOption(verifier),
		oauth2.SetAuthURLParam("prompt", "consent"))) // consent: Google sends a refresh token every time
	var code string
	select {
	case code = <-codes:
	case err := <-fails:
		return err
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(5 * time.Minute):
		return errors.New("не дождался входа в Google: попробуй ещё раз")
	}
	tok, err := conf.Exchange(ctx, code, oauth2.VerifierOption(verifier))
	if err != nil {
		return fmt.Errorf("вход в Google: %w", err)
	}
	return saveToken(tokenPath, tok)
}

// Connected: a sign-in is saved (it may still have expired: then a call fails with ErrRelogin).
func Connected(tokenPath string) bool {
	_, err := os.Stat(tokenPath)
	return err == nil
}

func saveToken(path string, t *oauth2.Token) error {
	b, err := json.Marshal(t)
	if err != nil {
		return err
	}
	tmp := path + ".tmp" // a reader never sees a half-written token
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// tokenFunc: an oauth2.TokenSource from a function.
type tokenFunc func() (*oauth2.Token, error)

func (f tokenFunc) Token() (*oauth2.Token, error) { return f() }

// client: HTTP client that signs requests; a refreshed token is saved, an expired sign-in is forgotten.
func client(tokenPath string) (*http.Client, error) {
	b, err := os.ReadFile(tokenPath)
	if err != nil {
		return nil, errors.New("Google Drive не подключён")
	}
	var tok oauth2.Token
	if err := json.Unmarshal(b, &tok); err != nil {
		return nil, err
	}
	src := config("").TokenSource(context.Background(), &tok)
	var mu sync.Mutex
	last := tok.AccessToken
	save := tokenFunc(func() (*oauth2.Token, error) {
		t, err := src.Token()
		if err != nil {
			if strings.Contains(err.Error(), "invalid_grant") {
				var now oauth2.Token // only if no newer sign-in replaced the file meanwhile
				if b, err := os.ReadFile(tokenPath); err == nil && json.Unmarshal(b, &now) == nil && now.RefreshToken == tok.RefreshToken {
					_ = os.Remove(tokenPath)
				}
				return nil, ErrRelogin
			}
			return nil, err
		}
		mu.Lock()
		defer mu.Unlock()
		if t.AccessToken != last {
			last = t.AccessToken
			_ = saveToken(tokenPath, t)
		}
		return t, nil
	})
	return oauth2.NewClient(context.Background(), save), nil
}
