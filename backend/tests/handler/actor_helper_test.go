package handler_test

import (
	"net/http"

	"github.com/moh-uganda/cbhi/backend/internal/middleware"
	"github.com/moh-uganda/cbhi/backend/internal/model"
)

type actorTokenStub struct{ username string }

func (s actorTokenStub) Verify(string) (model.Principal, error) {
	return model.Principal{UserID: 7, Username: s.username}, nil
}

// serveAs runs handler as an authenticated user.
func serveAs(username string, handler http.HandlerFunc, w http.ResponseWriter, r *http.Request) {
	r.Header.Set("Authorization", "Bearer test")
	middleware.Authenticate(actorTokenStub{username: username})(handler).ServeHTTP(w, r)
}
