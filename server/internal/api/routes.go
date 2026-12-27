package api

import "net/http"

func Routes() []Route {
	created := status(http.StatusCreated)
	accepted := status(http.StatusAccepted)
	megabytes := func(n int64) option { return upTo(n << 20) }
	return []Route{
		on("GET /api/health", "Server", "Check that the server and database answer", healthy, bare, codes("busy")),
		on("GET /api/start", "Server", "What the app needs before anything else, including who is signed in", start, open),
		on("GET /api/openapi.json", "Server", "This description of the API", describe, bare),

		on("POST /api/letters", "Server", "Send the emails that are waiting. An answer with X-Letters: waiting asks for this call", sendLetters, open),

		on("POST /api/join", "Account", "Ask for an account and send the email code", joinStart, open, accepted, codes("invalid", "signups_closed", "email_taken", "mail_failed", "too_many")),
		on("POST /api/join/confirm", "Account", "Open the account with the code from the email", joinConfirm, open, created, codes("invalid", "wrong_code", "code_expired", "start_again", "email_taken", "too_many")),
		on("POST /api/join/resend", "Account", "Send a new sign-up code", resend(join), open, accepted, codes("invalid", "start_again", "mail_failed", "too_many")),
		on("POST /api/forgot", "Account", "Send a code to choose a new password", forgot, open, accepted, codes("invalid", "mail_failed", "too_many")),
		on("POST /api/forgot/resend", "Account", "Send a new password code", resend(reset), open, accepted, codes("invalid", "start_again", "too_many")),
		on("POST /api/forgot/confirm", "Account", "Set the new password with the code. An account with an authenticator app gets a ticket for the second step instead", resetPassword, open, codes("invalid", "wrong_code", "code_expired", "start_again", "too_many")),
		on("POST /api/sample", "Account", "Open a sample book that lasts a day", openSample, open, created, codes("samples_closed", "too_many")),
		on("PATCH /api/me", "Account", "Change name, payday, theme or the emails about sign-ins", editProfile, codes("invalid")),
		on("POST /api/me/password", "Account", "Change the password", changePassword, codes("invalid", "sample_account", "too_many")),
		on("POST /api/me/close/code", "Account", "Send the code that deletes the account", askToClose, accepted, codes("sample_account", "mail_failed", "too_many")),
		on("POST /api/me/close/resend", "Account", "Send a new code that deletes the account", resend(closing), accepted, codes("invalid", "start_again", "mail_failed", "too_many")),
		on("POST /api/me/close", "Account", "Delete the account and everything in it, with the emailed code, or with the password on a server without mail", closeAccount, codes("invalid", "wrong_code", "code_expired", "start_again", "too_many")),

		on("POST /api/sign-in", "Signing in", "Sign in with email and password. An account with an authenticator app gets a ticket for the second step instead", signIn, open, codes("invalid", "wrong_login", "too_many")),
		on("POST /api/sign-in/second", "Signing in", "Finish signing in with the authenticator app or a backup code", finishSignIn, open, codes("invalid", "wrong_code", "start_again", "too_many")),
		on("POST /api/sign-in/passkey", "Signing in", "Ask for a challenge that a passkey can sign", askPasskey, open, codes("too_many")),
		on("POST /api/sign-in/passkey/confirm", "Signing in", "Sign in with the answer of a passkey", signInPasskey, open, codes("invalid", "wrong_passkey", "start_again", "too_many")),
		on("POST /api/scan", "Signing in", "Start a sign-in that a signed-in phone can approve by scanning", startScan, open, created, codes("too_many")),
		on("POST /api/scan/check", "Signing in", "See what the phone answered, and sign in once it said yes", checkScan, open, codes("invalid")),
		on("POST /api/scan/open", "Signing in", "See which device is asking, on the phone that scanned", openScan, codes("invalid", "sample_account", "scan_gone")),
		on("POST /api/scan/answer", "Signing in", "Let the other device in with the number on its screen, any other number turns it away", answerScan, codes("invalid", "sample_account", "scan_gone")),
		on("POST /api/sign-out", "Signing in", "Sign out on this device", signOut),
		on("POST /api/sign-out-others", "Signing in", "Sign out on every other device", signOutOthers),

		on("GET /api/devices", "Safety", "Every device that is signed in, with its place", listDevices),
		on("DELETE /api/devices/{id}", "Safety", "Sign out one device", endDevice, codes("not_found")),
		on("GET /api/security", "Safety", "The authenticator app, backup codes and passkeys of the account", readSecurity),
		on("POST /api/authenticator", "Safety", "Start with an authenticator app, which gives the secret for its QR code", startApp, created, codes("invalid", "sample_account", "already_on", "too_many")),
		on("POST /api/authenticator/confirm", "Safety", "Switch the authenticator app on with its first code, which gives ten backup codes", confirmApp, codes("invalid", "wrong_code", "start_again", "already_on")),
		on("POST /api/authenticator/off", "Safety", "Switch the authenticator app off", stopApp, codes("invalid", "sample_account", "already_off", "too_many")),
		on("POST /api/authenticator/codes", "Safety", "Make ten new backup codes", renewSpares, codes("invalid", "sample_account", "already_off", "too_many")),
		on("POST /api/passkeys/new", "Safety", "Ask to add a passkey", askNewPasskey, codes("invalid", "sample_account", "passkeys_full", "too_many")),
		on("POST /api/passkeys", "Safety", "Keep the passkey that the device made", addPasskey, created, codes("invalid", "bad_passkey", "passkey_known", "passkeys_full", "start_again")),
		on("DELETE /api/passkeys/{id}", "Safety", "Remove a passkey", removePasskey, codes("not_found")),

		on("GET /api/months/{month}", "Month", "Everything about one salary month", readMonth, codes("not_found")),
		on("GET /api/years/{year}", "Month", "Twelve months from April, with totals", readYear, codes("not_found")),

		on("GET /api/slips", "Salary", "Every salary slip on record", listSlips),
		on("PUT /api/slips/{month}", "Salary", "Set the salary from a month, or for one month only", putSlip, codes("invalid", "not_found")),
		on("DELETE /api/slips/{month}", "Salary", "Remove a salary slip", deleteSlip, codes("not_found")),

		on("GET /api/categories", "Categories", "All categories with their limits", listCategories),
		on("POST /api/categories", "Categories", "Add a category", addCategory, created, codes("invalid", "name_taken", "no_free_colour")),
		on("PATCH /api/categories/{id}", "Categories", "Rename a category or change its limit", editCategory, codes("invalid", "not_found", "name_taken")),
		on("DELETE /api/categories/{id}", "Categories", "Remove a category and keep its past entries", deleteCategory, codes("not_found")),

		on("GET /api/entries", "Entries", "Search the passbook, newest first", listEntries, codes("invalid")),
		on("POST /api/entries", "Entries", "Add an entry", addEntry, created, codes("invalid", "goal_short")),
		on("GET /api/entries/{id}", "Entries", "Read one entry", readEntry, codes("not_found")),
		on("PATCH /api/entries/{id}", "Entries", "Change an entry", editEntry, codes("invalid", "not_found", "goal_short")),
		on("DELETE /api/entries/{id}", "Entries", "Delete an entry, which can be undone for 30 days", deleteEntry, codes("not_found", "goal_short")),
		on("POST /api/entries/{id}/restore", "Entries", "Undo a delete", restoreEntry, codes("not_found", "goal_short", "already_settled")),
		on("GET /api/entries.csv", "Entries", "Download entries for a spreadsheet", exportEntries, codes("invalid")),
		on("GET /api/words", "Entries", "Words that suggest a category", listWords),

		on("POST /api/statements/read", "Statements", "Read a bank statement in CSV without saving it", readStatement, megabytes(2), codes("unreadable", "too_large")),
		on("POST /api/statements/keep", "Statements", "Add the chosen statement rows", keepStatement, created, megabytes(2), codes("invalid")),

		on("GET /api/bills", "Bills", "Every repeating bill", listBills),
		on("POST /api/bills", "Bills", "Add a repeating bill", addBill, created, codes("invalid")),
		on("PATCH /api/bills/{id}", "Bills", "Change a bill", editBill, codes("invalid", "not_found")),
		on("DELETE /api/bills/{id}", "Bills", "Stop a bill and keep its past entries", deleteBill, codes("not_found")),
		on("POST /api/bills/{id}/pay", "Bills", "Mark a bill paid for a month and add the entry", payBill, created, codes("invalid", "not_found", "already_settled", "bill_not_in_month")),
		on("POST /api/bills/{id}/skip", "Bills", "Skip a bill for a month", skipBill, codes("invalid", "not_found", "already_settled", "bill_not_in_month")),
		on("DELETE /api/bills/{id}/marks/{month}", "Bills", "Undo paying or skipping a bill", unmarkBill, codes("not_found", "goal_short")),

		on("GET /api/goals", "Savings", "Savings goals with balance and pace", listGoals),
		on("POST /api/goals", "Savings", "Add a savings goal", addGoal, created, codes("invalid")),
		on("PATCH /api/goals/{id}", "Savings", "Change a savings goal", editGoal, codes("invalid", "not_found", "goal_short")),
		on("DELETE /api/goals/{id}", "Savings", "Remove an empty savings goal", deleteGoal, codes("not_found", "goal_has_money")),

		on("GET /api/book", "Backup", "Save the whole book as one file", saveBook),
		on("POST /api/book", "Backup", "Open a saved book in an empty account", openBook, megabytes(8), codes("invalid", "not_empty")),
	}
}
