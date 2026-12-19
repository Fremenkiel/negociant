package credentials

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
)

type Credentials struct {
	credentialsPath,
	tokenPath					string
}

func NewCredentials(credentialsPath, tokenPath string) *Credentials {
	return &Credentials{
		credentialsPath: credentialsPath,
		tokenPath: tokenPath,
	}
}

func (c *Credentials) CredentialsPath() string { return c.credentialsPath }
func (c *Credentials) TokenPath() string { return c.tokenPath }

// Returns an HTTP client for the Google APIs.
// Uses the saved token. If there is no token, it asks the user to sign in once.
func (c *Credentials) GoogleClient(ctx context.Context, scopes ...string) (*http.Client, error) {
	b, err := os.ReadFile(c.credentialsPath)
	if err != nil {
		return nil, err
	}

	config, err := google.ConfigFromJSON(b, scopes...)
	if err != nil {
		return nil, err
	}

	token, err := c.loadToken()
	if err != nil {
		token, err = tokenFromWeb(ctx, config)
		if err != nil {
			return nil, err
		}

		if err := c.saveToken(token); err != nil {
			return nil, err
		}
	}

	return config.Client(ctx, token), nil
}

func (c *Credentials) loadToken() (*oauth2.Token, error) {
	f, err := os.Open(c.tokenPath)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	token := &oauth2.Token{}
	err = json.NewDecoder(f).Decode(token)

	return token, err
}

func (c *Credentials) saveToken(token *oauth2.Token) error {
	f, err := os.OpenFile(c.tokenPath, os.O_RDWR|os.O_CREATE|os.O_TRUNC, 0600)
	if err != nil {
		return err
	}
	defer f.Close()

	return json.NewEncoder(f).Encode(token)
}

// Starts a local server for the redirect, prints the sign in link
// and waits for Google to send the code back.
func tokenFromWeb(ctx context.Context, config *oauth2.Config) (*oauth2.Token, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	config.RedirectURL = fmt.Sprintf("http://localhost:%d", ln.Addr().(*net.TCPAddr).Port)

	state := rand.Text()

	codeCh := make(chan string, 1)
	errCh := make(chan error, 1)
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("state") != state {
			http.Error(w, "invalid state", http.StatusBadRequest)
			return
		}

		if e := q.Get("error"); e != "" {
			http.Error(w, "authorization failed: "+e, http.StatusBadRequest)
			errCh <- errors.New("authorization failed: " + e)
			return
		}

		fmt.Fprintln(w, "Authorization complete. You can close this tab.")
		codeCh <- q.Get("code")
	})}
	go srv.Serve(ln)
	defer srv.Shutdown(context.Background())

	fmt.Printf("Open the following link in your browser to authorize:\n%v\n", config.AuthCodeURL(state, oauth2.AccessTypeOffline))

	select {
	case code := <-codeCh:
		return config.Exchange(ctx, code)
	case err := <-errCh:
		return nil, err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}
