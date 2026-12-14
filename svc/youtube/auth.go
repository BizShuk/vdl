package youtube

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/bizshuk/vdl/pkg/config"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
	ytapi "google.golang.org/api/youtube/v3"
)

const (
	defaultClientSecretName = "youtube_client_secret.json"
	defaultTokenName        = "youtube_token.json"
	envClientSecretKey      = "VDL_YOUTUBE_CLIENT_SECRET"
	envTokenFileKey         = "VDL_YOUTUBE_TOKEN_FILE"

	// SECRETS_DIR holds credentials under the config dir (gosdk config layout).
	SECRETS_DIR = "secrets"
)

// ResolveClientSecretPath resolves the OAuth 2.0 client secret JSON path from
// explicit flag value, environment/.env setting, or ~/.config/vdl/secrets/youtube_client_secret.json.
func ResolveClientSecretPath(override string) (string, error) {
	if p := expandHome(strings.TrimSpace(override)); p != "" {
		return p, nil
	}
	if p := expandHome(config.GetSetting(envClientSecretKey)); p != "" {
		return p, nil
	}
	dir, err := config.Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, SECRETS_DIR, defaultClientSecretName), nil
}

// ResolveTokenPath resolves the OAuth 2.0 token cache path from explicit flag
// value, environment/.env setting, or ~/.config/vdl/secrets/youtube_token.json.
func ResolveTokenPath(override string) (string, error) {
	if p := expandHome(strings.TrimSpace(override)); p != "" {
		return p, nil
	}
	if p := expandHome(config.GetSetting(envTokenFileKey)); p != "" {
		return p, nil
	}
	dir, err := config.Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, SECRETS_DIR, defaultTokenName), nil
}

// Authenticate builds an OAuth 2.0 HTTP client for YouTube video uploads and
// metadata modifications, reusing or refreshing the cached token when possible
// and launching a local loopback flow otherwise.
func Authenticate(ctx context.Context, clientSecretPath, tokenPath string, stderr io.Writer) (*http.Client, error) {
	secretBytes, err := os.ReadFile(clientSecretPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("OAuth client secret not found at %s; download Desktop OAuth credentials from Google Cloud Console or set --client-secret / %s", clientSecretPath, envClientSecretKey)
		}
		return nil, fmt.Errorf("read OAuth client secret %s: %w", clientSecretPath, err)
	}

	oauthCfg, err := google.ConfigFromJSON(secretBytes, ytapi.YoutubeScope)
	if err != nil {
		return nil, fmt.Errorf("parse OAuth client secret %s: %w", clientSecretPath, err)
	}

	tok, err := loadToken(tokenPath)
	if err == nil {
		ts := oauthCfg.TokenSource(ctx, tok)
		fresh, refreshErr := ts.Token()
		if refreshErr == nil {
			if fresh.AccessToken != tok.AccessToken || fresh.RefreshToken != tok.RefreshToken {
				_ = saveToken(tokenPath, fresh)
			}
			return oauth2.NewClient(ctx, &savingTokenSource{base: ts, path: tokenPath, last: fresh}), nil
		}
	}

	tok, err = runLoopbackAuth(ctx, oauthCfg, stderr)
	if err != nil {
		return nil, err
	}
	if err := saveToken(tokenPath, tok); err != nil {
		return nil, err
	}

	ts := oauthCfg.TokenSource(ctx, tok)
	return oauth2.NewClient(ctx, &savingTokenSource{base: ts, path: tokenPath, last: tok}), nil
}

func runLoopbackAuth(ctx context.Context, cfg *oauth2.Config, stderr io.Writer) (*oauth2.Token, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("start local OAuth callback listener: %w", err)
	}
	defer ln.Close()

	state, err := randomHex(16)
	if err != nil {
		return nil, fmt.Errorf("generate OAuth state: %w", err)
	}
	verifier := oauth2.GenerateVerifier()

	localCfg := *cfg
	localCfg.RedirectURL = fmt.Sprintf("http://%s/", ln.Addr().String())
	authURL := localCfg.AuthCodeURL(
		state,
		oauth2.AccessTypeOffline,
		oauth2.S256ChallengeOption(verifier),
	)

	fmt.Fprintf(stderr, "Open this URL in your browser to authorize vdl:\n\n%s\n\n", authURL)

	codeCh := make(chan string, 1)
	errCh := make(chan error, 1)
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if oauthErr := q.Get("error"); oauthErr != "" {
			http.Error(w, "Authorization denied: "+oauthErr, http.StatusBadRequest)
			select {
			case errCh <- fmt.Errorf("OAuth authorization failed: %s", oauthErr):
			default:
			}
			return
		}
		if q.Get("state") != state {
			http.Error(w, "Invalid OAuth state", http.StatusBadRequest)
			return
		}
		code := q.Get("code")
		if code == "" {
			http.Error(w, "Missing authorization code", http.StatusBadRequest)
			return
		}
		fmt.Fprintln(w, "Authorization successful. You can close this window and return to vdl.")
		select {
		case codeCh <- code:
		default:
		}
	})

	srv := &http.Server{Handler: mux}
	go func() {
		if serveErr := srv.Serve(ln); serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			select {
			case errCh <- fmt.Errorf("OAuth callback server: %w", serveErr):
			default:
			}
		}
	}()
	defer srv.Close()

	var code string
	select {
	case code = <-codeCh:
	case serveErr := <-errCh:
		return nil, serveErr
	case <-ctx.Done():
		return nil, ctx.Err()
	}

	tok, err := localCfg.Exchange(ctx, code, oauth2.VerifierOption(verifier))
	if err != nil {
		return nil, fmt.Errorf("exchange OAuth code: %w", err)
	}
	return tok, nil
}

func loadToken(path string) (*oauth2.Token, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var tok oauth2.Token
	if err := json.NewDecoder(f).Decode(&tok); err != nil {
		return nil, err
	}
	if tok.AccessToken == "" && tok.RefreshToken == "" {
		return nil, errors.New("empty cached OAuth token")
	}
	return &tok, nil
}

func saveToken(path string, tok *oauth2.Token) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("create token directory: %w", err)
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return fmt.Errorf("save OAuth token %s: %w", path, err)
	}
	defer f.Close()

	if err := json.NewEncoder(f).Encode(tok); err != nil {
		return fmt.Errorf("encode OAuth token %s: %w", path, err)
	}
	return nil
}

type savingTokenSource struct {
	base oauth2.TokenSource
	path string
	mu   sync.Mutex
	last *oauth2.Token
}

func (s *savingTokenSource) Token() (*oauth2.Token, error) {
	tok, err := s.base.Token()
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.last == nil || tok.AccessToken != s.last.AccessToken || tok.RefreshToken != s.last.RefreshToken {
		_ = saveToken(s.path, tok)
		s.last = tok
	}
	return tok, nil
}

func randomHex(nBytes int) (string, error) {
	buf := make([]byte, nBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func expandHome(path string) string {
	if path == "" {
		return ""
	}
	if path == "~" {
		if home, err := os.UserHomeDir(); err == nil {
			return home
		}
		return path
	}
	if strings.HasPrefix(path, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, path[2:])
		}
	}
	return path
}
