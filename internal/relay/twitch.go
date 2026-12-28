package relay

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/castwright/spritewright/internal/panel"
)

func (s *Server) redirectURL() string { return s.cfg.PublicURL + "/login/callback" }

// login sends a viewer to Twitch. It asks for no permissions: who they are is
// all there is to know.
func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	channel := r.URL.Query().Get("channel")
	if s.channels[channel] == nil {
		s.page(w, http.StatusNotFound, "There's no panel at that address.")
		return
	}
	in := signIn{State: randomToken(), Next: "/c/" + channel + "/", Expires: s.now().Add(signInFor).Unix()}
	s.setCookie(w, stateCookie, s.seal(stateCookie, in), signInFor)
	q := url.Values{
		"client_id": {s.cfg.Twitch.ClientID}, "redirect_uri": {s.redirectURL()},
		"response_type": {"code"}, "state": {in.State},
	}
	http.Redirect(w, r, s.twitchAuth+"/oauth2/authorize?"+q.Encode(), http.StatusSeeOther)
}

func (s *Server) callback(w http.ResponseWriter, r *http.Request) {
	var in signIn
	c, err := r.Cookie(stateCookie)
	s.setCookie(w, stateCookie, "", 0)
	q := r.URL.Query()
	if err != nil || !s.open(stateCookie, c.Value, &in) || s.now().Unix() > in.Expires ||
		subtle.ConstantTimeCompare([]byte(q.Get("state")), []byte(in.State)) != 1 {
		s.page(w, http.StatusBadRequest, "That sign-in ran out. Go back to the panel and try again.")
		return
	}
	if q.Get("code") == "" { // they said no
		http.Redirect(w, r, in.Next, http.StatusSeeOther)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	v, err := s.whoIs(ctx, q.Get("code"))
	if err != nil {
		s.log("sign-in: %v", err)
		s.page(w, http.StatusBadGateway, "Twitch didn't confirm who you are. Go back to the panel and try again.")
		return
	}
	s.setCookie(w, sessionCookie, s.seal(sessionCookie, session{Viewer: v, Expires: s.now().Add(sessionFor).Unix()}), sessionFor)
	// They've just said who they want to be here.
	s.setCookie(w, chatCookie+strings.Trim(strings.TrimPrefix(in.Next, "/c/"), "/"), "", 0)
	http.Redirect(w, r, in.Next, http.StatusSeeOther)
}

// whoIs trades a sign-in's code for who it was, then drops Twitch's token.
func (s *Server) whoIs(ctx context.Context, code string) (panel.Viewer, error) {
	token, err := s.token(ctx, url.Values{
		"code": {code}, "grant_type": {"authorization_code"}, "redirect_uri": {s.redirectURL()},
	})
	if err != nil {
		return panel.Viewer{}, fmt.Errorf("token: %w", err)
	}
	return s.lookUp(ctx, token, nil)
}

// token asks Twitch for one, as this relay's app.
func (s *Server) token(ctx context.Context, form url.Values) (string, error) {
	form.Set("client_id", s.cfg.Twitch.ClientID)
	form.Set("client_secret", s.cfg.Twitch.secret)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.twitchAuth+"/oauth2/token", strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	var got struct {
		AccessToken string `json:"access_token"`
	}
	if err := s.fetch(req, &got); err != nil {
		return "", err
	}
	if got.AccessToken == "" {
		return "", errors.New("twitch sent an empty one")
	}
	return got.AccessToken, nil
}

// lookUp is the one viewer query finds, or whoever token belongs to without one.
func (s *Server) lookUp(ctx context.Context, token string, query url.Values) (panel.Viewer, error) {
	var users struct {
		Data []struct {
			Login   string `json:"login"`
			Display string `json:"display_name"`
		} `json:"data"`
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.twitchAPI+"/helix/users?"+query.Encode(), nil)
	if err != nil {
		return panel.Viewer{}, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Client-Id", s.cfg.Twitch.ClientID)
	if err := s.fetch(req, &users); err != nil {
		return panel.Viewer{}, fmt.Errorf("users: %w", err)
	}
	if len(users.Data) != 1 || users.Data[0].Login == "" {
		return panel.Viewer{}, errors.New("users: nobody came back")
	}
	u := users.Data[0]
	// By login, as chat knows Twitch viewers.
	return panel.Viewer{Platform: "twitch", ID: strings.ToLower(u.Login), Name: u.Display}, nil
}

// errToken is Twitch turning a token down.
var errToken = errors.New("twitch answered 401")

// fetch never puts Twitch's answer in the error: it could hold a token.
func (s *Server) fetch(req *http.Request, into any) error {
	res, err := s.web.Do(req)
	if err != nil {
		var u *url.Error
		if errors.As(err, &u) {
			err = u.Err
		}
		return err
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusUnauthorized {
		return errToken
	}
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("twitch answered %d", res.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(into)
}
