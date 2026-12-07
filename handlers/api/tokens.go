package api

import (
	"net/http"
	"strconv"

	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/internal/access"
	"app/models"
)

// Tokens lists every access token. A token's text is a credential: a guest who
// could read the list would sign in as an admin, so the list is admin-only.
func Tokens(r *web.Request) *web.Response {
	if access.IdentityOf(r).Role != access.RoleAdmin {
		return web.Abortf(http.StatusForbidden, "%s", "only an admin can read the access tokens")
	}

	tokens, err := access.List(r)
	if err != nil {
		return web.Fail(err)
	}

	// An admin may read any token again; that is the point of keeping the text.
	texts := access.Texts(r)

	type listed struct {
		models.AccessToken
		Text string `json:"text,omitempty"`
	}

	out := make([]listed, 0, len(tokens))
	for _, token := range tokens {
		out = append(out, listed{AccessToken: token, Text: texts[token.ID]})
	}

	return web.JSON(map[string]any{"tokens": out, "enabled": len(tokens) > 0})
}

// StoreToken mints a token and returns its text once. It is the only time the
// text exists outside the person's copy.
func StoreToken(r *web.Request) *web.Response {
	form, err := r.Validate[tokenInput]()
	if err != nil {
		return web.Fail(err)
	}

	// The first token closes the miner, so it has to be an admin token and it
	// signs its creator in. Otherwise the person who turns access on is the
	// first one locked out.
	//
	// Only the machine or its own network may create it: an instance that is
	// open on a public address would otherwise hand the admin role to whoever
	// asks first.
	bootstrap := !access.Any(r)
	if bootstrap {
		if !access.LocalPeer(r) {
			return web.Abortf(http.StatusForbidden, "%s",
				"create the first token from the machine that runs the miner, or set TRUSTED_PROXIES")
		}

		form.Role = models.RoleAdmin
	}

	token, plain, err := access.Issue(r, form.Name, form.Role)
	if err != nil {
		return web.Fail(err)
	}

	if log := access.Logger(r); log != nil {
		log.Info("access token %q issued with role %s", token.Name, token.Role)
	}

	res := web.JSON(map[string]any{"token": token, "text": plain, "bootstrap": bootstrap}).
		WithStatus(http.StatusCreated)

	if bootstrap {
		res = res.WithCookie(access.SessionCookie(r, token.Hash))
	}

	return res
}

// UpdateToken renames a token. The text and the role stay as they are: a name is
// a label for the person reading the list.
func UpdateToken(r *web.Request) *web.Response {
	token, err := model.FromRoute[models.AccessToken](r, "token")
	if err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[renameInput]()
	if err != nil {
		return web.Fail(err)
	}

	if err := access.Rename(r, token.ID, form.Name); err != nil {
		return web.Fail(err)
	}

	if log := access.Logger(r); log != nil {
		log.Info("access token %d renamed to %q", token.ID, form.Name)
	}

	renamed, err := model.Find[models.AccessToken](r, token.ID)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(renamed)
}

// DestroyToken revokes a token, so its text stops working at once.
func DestroyToken(r *web.Request) *web.Response {
	token, err := model.FromRoute[models.AccessToken](r, "token")
	if err != nil {
		return web.Fail(err)
	}

	id := strconv.FormatInt(token.ID, 10)

	if err := access.Revoke(r, token.ID); err != nil {
		return web.Fail(err)
	}

	if log := access.Logger(r); log != nil {
		log.Info("access token %s revoked", id)
	}

	return web.JSON(map[string]any{"ok": true})
}

// renameInput is the only field a token lets a person change.
type renameInput struct {
	Name string `json:"name" validate:"required"`
}

// tokenInput is one new token.
type tokenInput struct {
	Name string `json:"name" validate:"required"`
	Role string `json:"role" validate:"required,in:admin,guest"`
}
