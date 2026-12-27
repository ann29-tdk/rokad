package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"rokad/internal/store"
)

type apiError struct {
	Status  int               `json:"-"`
	Code    string            `json:"code"`
	Message string            `json:"message"`
	Fields  map[string]string `json:"fields,omitempty"`
	Wait    int               `json:"wait,omitempty"`
}

type errorBody struct {
	Error *apiError `json:"error"`
}

func (e *apiError) Error() string { return e.Code }

var (
	errNotFound   = &apiError{Status: http.StatusNotFound, Code: "not_found", Message: "That record is not here any more."}
	errNoRoute    = &apiError{Status: http.StatusNotFound, Code: "no_route", Message: "There is nothing at this address."}
	errSignedOut  = &apiError{Status: http.StatusUnauthorized, Code: "signed_out", Message: "Sign in to continue."}
	errWrongLogin = &apiError{Status: http.StatusUnauthorized, Code: "wrong_login", Message: "That email and password do not match."}
	errCrossSite  = &apiError{Status: http.StatusForbidden, Code: "cross_site", Message: "This request came from another site and was stopped."}
	errClosed     = &apiError{Status: http.StatusForbidden, Code: "signups_closed", Message: "New accounts are closed on this server."}
	errSampleOnly = &apiError{Status: http.StatusForbidden, Code: "sample_account", Message: "The sample book has no sign-in to change. Create your own account first."}
	errNoSamples  = &apiError{Status: http.StatusForbidden, Code: "samples_closed", Message: "The sample book is switched off on this server."}
	errMail       = &apiError{Status: http.StatusBadGateway, Code: "mail_failed", Message: "The email could not be sent. Check the address, then try again in a minute."}
	errCodeGone   = &apiError{Status: http.StatusGone, Code: "code_expired", Message: "This code no longer works. Ask for a new one."}
	errCodeStart  = &apiError{Status: http.StatusGone, Code: "start_again", Message: "This request has expired. Start again."}
	errPasskey    = &apiError{Status: http.StatusUnauthorized, Code: "wrong_passkey", Message: "That passkey does not open an account here. Sign in with your password instead."}
	errNewPasskey = &apiError{Status: http.StatusUnprocessableEntity, Code: "bad_passkey", Message: "This device made a passkey that Rokad cannot use. Try another device or browser."}
	errScanGone   = &apiError{Status: http.StatusGone, Code: "scan_gone", Message: "This sign-in request has run out. Show a new code on the other screen."}
	errBusy       = &apiError{Status: http.StatusServiceUnavailable, Code: "busy", Message: "The server is busy. Try again in a moment."}
	errInternal   = &apiError{Status: http.StatusInternalServerError, Code: "server_error", Message: "Something broke on the server. Nothing was changed."}
)

var storeErrors = []struct {
	from error
	to   *apiError
}{
	{store.ErrNotFound, errNotFound},
	{store.ErrTaken, &apiError{Status: http.StatusConflict, Code: "name_taken", Message: "That name is already in use.", Fields: map[string]string{"name": "That name is already in use."}}},
	{store.ErrFull, &apiError{Status: http.StatusConflict, Code: "no_free_colour", Message: "All eight colours are in use. Rename or remove a category first."}},
	{store.ErrGoalShort, &apiError{Status: http.StatusConflict, Code: "goal_short", Message: "That goal does not hold this much money.", Fields: map[string]string{"amount": "That goal does not hold this much money."}}},
	{store.ErrGoalMoney, &apiError{Status: http.StatusConflict, Code: "goal_has_money", Message: "Take the money out before removing this goal."}},
	{store.ErrMarked, &apiError{Status: http.StatusConflict, Code: "already_settled", Message: "This bill is already settled for the month."}},
	{store.ErrOutside, &apiError{Status: http.StatusConflict, Code: "bill_not_in_month", Message: "This bill does not run in that month."}},
	{store.ErrNotEmpty, &apiError{Status: http.StatusConflict, Code: "not_empty", Message: "A saved book can only be opened in an empty account."}},
	{store.ErrNoCategory, invalid(map[string]string{"category_id": "Choose a category from the list."})},
	{store.ErrNoGoal, invalid(map[string]string{"goal_id": "Choose a savings goal from the list."})},
	{store.ErrOn, &apiError{Status: http.StatusConflict, Code: "already_on", Message: "The authenticator app is already on."}},
	{store.ErrOff, &apiError{Status: http.StatusConflict, Code: "already_off", Message: "The authenticator app is not on."}},
	{store.ErrPasskeys, &apiError{Status: http.StatusConflict, Code: "passkeys_full", Message: "Ten passkeys are saved already. Remove one first."}},
	{store.ErrKnownPasskey, &apiError{Status: http.StatusConflict, Code: "passkey_known", Message: "This passkey is already saved."}},
	{store.ErrCursor, invalid(map[string]string{"after": "This page marker is not valid."})},
	{context.DeadlineExceeded, errBusy},
}

func invalid(fields map[string]string) *apiError {
	return &apiError{Status: http.StatusUnprocessableEntity, Code: "invalid", Message: "Some details need another look.", Fields: fields}
}

func badJSON(message string) *apiError {
	return &apiError{Status: http.StatusBadRequest, Code: "bad_json", Message: message}
}

func tooMany(wait int) *apiError {
	return &apiError{Status: http.StatusTooManyRequests, Code: "too_many", Message: "Too many tries. Wait a little and try again.", Wait: max(1, wait)}
}

func asAPIError(err error) (*apiError, bool) {
	var known *apiError
	if errors.As(err, &known) {
		return known, true
	}
	for _, m := range storeErrors {
		if errors.Is(err, m.from) {
			return m.to, true
		}
	}
	return errInternal, false
}

func writeError(w http.ResponseWriter, e *apiError) {
	h := w.Header()
	h.Set("Content-Type", jsonType)
	h.Set("Cache-Control", "no-store")
	if e.Wait > 0 {
		h.Set(retryAfter, strconv.Itoa(e.Wait))
	}
	w.WriteHeader(e.Status)
	json.NewEncoder(w).Encode(errorBody{e})
}
