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

		on("POST /api/join", "Account", "Ask for an account and send the email code", joinStart, open, accepted, codes("invalid", "signups_closed", "email_taken", "mail_failed", "too_many")),
		on("POST /api/join/confirm", "Account", "Open the account with the code from the email", joinConfirm, open, created, codes("invalid", "wrong_code", "code_expired", "start_again", "email_taken", "too_many")),
		on("POST /api/join/resend", "Account", "Send a new sign-up code", resend(join), open, accepted, codes("invalid", "start_again", "mail_failed", "too_many")),
		on("POST /api/sign-in", "Account", "Sign in with email and password", signIn, open, codes("invalid", "wrong_login", "too_many")),
		on("POST /api/forgot", "Account", "Send a code to choose a new password", forgot, open, accepted, codes("invalid", "mail_failed", "too_many")),
		on("POST /api/forgot/resend", "Account", "Send a new password code", resend(reset), open, accepted, codes("invalid", "start_again", "too_many")),
		on("POST /api/forgot/confirm", "Account", "Set the new password with the code", resetPassword, open, codes("invalid", "wrong_code", "code_expired", "start_again", "too_many")),
		on("POST /api/sample", "Account", "Open a sample book that lasts a day", openSample, open, created, codes("samples_closed", "too_many")),
		on("POST /api/sign-out", "Account", "Sign out on this device", signOut),
		on("POST /api/sign-out-others", "Account", "Sign out on every other device", signOutOthers),
		on("PATCH /api/me", "Account", "Change name, payday or theme", editProfile, codes("invalid")),
		on("POST /api/me/password", "Account", "Change the password", changePassword, codes("invalid", "sample_account", "too_many")),
		on("POST /api/me/close", "Account", "Delete the account and everything in it", closeAccount, codes("invalid", "too_many")),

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
