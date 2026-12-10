package clockwork

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strconv"

	"go.laravel.com/config"
	"go.laravel.com/middleware"
	"go.laravel.com/rate"
	"go.laravel.com/routing"
	"go.laravel.com/web"
)

const (
	defaultCount = 10
	maxCount     = 100
)

type endpoints struct {
	storage *storage
	key     string
	token   string
}

func (e endpoints) routes(route *routing.Router, _ *config.Config) {
	route.Post(apiPath+"/auth", e.authenticate).
		Middleware(middleware.Throttle{Limit: rate.PerMinute(10), Bucket: "clockwork.auth"})
	api := route.Prefix(apiPath).Where("id", validID).Where("count", routing.Number)
	if e.token != "" {
		api = api.Middleware(requireToken{token: e.token})
	}

	api.Get("/latest", e.showLatest)
	api.Get("/{id}", e.show)
	api.Get("/{id}/extended", e.show)
	api.Get("/{id}/next/{count?}", e.showNext)
	api.Get("/{id}/previous/{count?}", e.showPrevious)
}

func (e endpoints) show(r *web.Request) *web.Response {
	body, ok := e.storage.find(r.PathValue("id"))
	if !ok {
		return web.Abort(http.StatusNotFound)
	}

	return web.JSON(json.RawMessage(body))
}

func (e endpoints) showLatest(*web.Request) *web.Response {
	body, ok := e.storage.latest()
	if !ok {
		return web.Abort(http.StatusNotFound)
	}

	return web.JSON(json.RawMessage(body))
}

func (e endpoints) showNext(r *web.Request) *web.Response {
	return list(e.storage.after(r.PathValue("id"), count(r)))
}

func (e endpoints) showPrevious(r *web.Request) *web.Response {
	return list(e.storage.before(r.PathValue("id"), count(r)))
}

func count(r *web.Request) int {
	text := r.PathValue("count")
	if text == "" {
		return defaultCount
	}
	n, err := strconv.Atoi(text)
	if err != nil {
		return maxCount
	}

	return min(n, maxCount)
}

func list(bodies [][]byte) *web.Response {
	requests := make([]json.RawMessage, len(bodies))
	for i, body := range bodies {
		requests[i] = body
	}

	return web.JSON(requests)
}

// authenticate answers the extension's login with a token it then sends in
// X-Clockwork-Auth. The token is an HMAC of the password under APP_KEY: it
// can't be turned back into the password, and it stays valid until either
// changes.
func (e endpoints) authenticate(r *web.Request) *web.Response {
	if e.token == "" {
		return web.Abort(http.StatusNotFound)
	}
	input, err := r.Bind[struct {
		Password string `json:"password"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	if !hmac.Equal([]byte(authenticationToken(e.key, input.Password)), []byte(e.token)) {
		return authenticationRequired("The password is incorrect.")
	}

	return web.JSON(map[string]string{"token": e.token})
}

type requireToken struct {
	token string
}

func (m requireToken) Handle(r *web.Request, next web.Next) *web.Response {
	if !hmac.Equal([]byte(r.Header.Get("X-Clockwork-Auth")), []byte(m.token)) {
		return authenticationRequired("Authentication required.")
	}

	return next(r)
}

func authenticationRequired(message string) *web.Response {
	return web.JSON(map[string]any{"message": message, "requires": []string{"password"}}).
		WithStatus(http.StatusForbidden)
}

func authenticationToken(key, password string) string {
	mac := hmac.New(sha256.New, []byte(key))
	mac.Write([]byte("clockwork:" + password))

	return hex.EncodeToString(mac.Sum(nil))
}
