package mail

import (
	"bytes"
	"fmt"
	"html/template"
	"strconv"
	"time"
)

var page = template.Must(template.New("letter").Parse(`<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width"><title>{{.Subject}}</title></head>
<body style="margin:0;padding:24px 12px;background:#f1efea;font-family:'Noto Sans','Segoe UI',Arial,sans-serif;color:#1c1b22">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0"><tr><td align="center">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="max-width:460px;background:#ffffff">
<tr><td style="background:#a3172a;padding:18px 28px 14px;color:#f8ece5;font-size:30px;font-weight:800;line-height:1.1" lang="hi">रोकड़</td></tr>
<tr><td style="background:#a3172a;padding:0 0 8px;font-size:0;line-height:0"><div style="border-top:2px dashed #f8ece5;font-size:0;line-height:0">&nbsp;</div></td></tr>
<tr><td style="padding:28px 28px 8px;font-size:17px;line-height:1.55">{{range .Before}}<p style="margin:0 0 14px">{{.}}</p>{{end}}</td></tr>
{{if .Code}}<tr><td style="padding:4px 28px 12px"><div style="font-size:42px;font-weight:700;letter-spacing:10px;line-height:1.2;font-family:'Courier New',monospace">{{.Code}}</div></td></tr>{{end}}
{{if .Facts}}<tr><td style="padding:2px 28px 14px"><table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="border-bottom:1px solid #dfddd6">{{range .Facts}}<tr><td style="border-top:1px solid #dfddd6;padding:9px 14px 9px 0;font-size:15px;line-height:1.4;color:#63616c;white-space:nowrap;vertical-align:top">{{.Name}}</td><td width="100%" style="border-top:1px solid #dfddd6;padding:9px 0;font-size:16px;line-height:1.4;font-weight:600">{{.Value}}</td></tr>{{end}}</table></td></tr>{{end}}
<tr><td style="padding:8px 28px 30px;font-size:15px;line-height:1.55;color:#63616c">{{range .After}}<p style="margin:0 0 10px">{{.}}</p>{{end}}</td></tr>
</table></td></tr></table></body></html>`))

type fact struct{ Name, Value string }

type letter struct {
	Subject string
	Code    string
	Before  []string
	Facts   []fact
	After   []string
}

func (l letter) to(address string) Message {
	var html bytes.Buffer
	page.Execute(&html, l)
	var text bytes.Buffer
	for _, p := range l.Before {
		fmt.Fprintf(&text, "%s\n\n", p)
	}
	if l.Code != "" {
		fmt.Fprintf(&text, "%s\n\n", l.Code)
	}
	for i, f := range l.Facts {
		fmt.Fprintf(&text, "%s: %s\n", f.Name, f.Value)
		if i == len(l.Facts)-1 {
			text.WriteByte('\n')
		}
	}
	for _, p := range l.After {
		fmt.Fprintf(&text, "%s\n\n", p)
	}
	return Message{To: address, Subject: l.Subject, Text: text.String(), HTML: html.String()}
}

func JoinCode(to, name, code string, minutes int) Message {
	return letter{
		Subject: code + " is your Rokad code",
		Code:    code,
		Before:  []string{"Hello " + name + ",", "Enter this code to open your cash book:"},
		After: []string{
			fmt.Sprintf("It works for %d minutes, in the window where you signed up.", minutes),
			"If you did not ask for this, ignore this email and no account is made.",
		},
	}.to(to)
}

func AlreadyJoined(to, name string) Message {
	return letter{
		Subject: "You already have a Rokad account",
		Before:  []string{"Hello " + name + ",", "Someone, probably you, tried to sign up with this email. It already has a cash book, so no code is needed."},
		After: []string{
			"Go back and choose Sign in. If the password has slipped your mind, choose Forgot password there.",
			"If this was not you, nothing has changed and you can ignore this email.",
		},
	}.to(to)
}

func ResetCode(to, name, code string, minutes int) Message {
	return letter{
		Subject: code + " is your Rokad password code",
		Code:    code,
		Before:  []string{"Hello " + name + ",", "Enter this code to choose a new password:"},
		After: []string{
			fmt.Sprintf("It works for %d minutes. Every device is signed out once the password changes.", minutes),
			"If you did not ask for this, your password is still the same and you can ignore this email.",
		},
	}.to(to)
}

func CloseCode(to, name, code string, minutes int) Message {
	return letter{
		Subject: code + " is your code to delete your Rokad account",
		Code:    code,
		Before:  []string{"Hello " + name + ",", "Enter this code to delete your account and everything in it:"},
		After: []string{
			fmt.Sprintf("It works for %d minutes. Save the whole book first if you may want it back.", minutes),
			"If you did not ask for this, someone is signed in to your account. Do not share the code, change your password and sign out your other devices.",
		},
	}.to(to)
}

type Event struct {
	Device string
	Place  string
	When   time.Time
}

func (e Event) device() string {
	if e.Place == "" {
		return e.Device
	}
	return e.Device + ", " + e.Place
}

func (e Event) time() fact { return fact{"Time", e.When.Format("2 January 2006, 3:04 pm MST")} }

func (e Event) facts(first ...fact) []fact {
	out := append(first, fact{"Device", e.Device})
	if e.Place != "" {
		out = append(out, fact{"Place", e.Place})
	}
	return append(out, e.time())
}

func (e Event) hint(after ...string) []string {
	if e.Place == "" {
		return after
	}
	return append(after, "The place is worked out from the network, so it can be a town nearby.")
}

func Welcome(to, name string, e Event) Message {
	return letter{
		Subject: "Your Rokad account is open",
		Before:  []string{"Hello " + name + ",", "Your email is confirmed and your cash book is open. Start with your salary on the Plan page."},
		Facts:   e.facts(),
		After: e.hint(
			"You get an email when a device signs in or out, and when your password changes. The Account page has a switch for the sign-in ones.",
			"If you did not open this account, someone can read your email. Change its password first.",
		),
	}.to(to)
}

func PasswordChanged(to, name string, e Event) Message {
	return letter{
		Subject: "Your Rokad password was changed",
		Before:  []string{"Hello " + name + ",", "Your password was changed, and every other device was signed out."},
		Facts:   e.facts(),
		After: e.hint(
			"If this was you, there is nothing to do.",
			"If it was not, choose Forgot password on the sign-in page right away. Then check who else can read this mailbox.",
		),
	}.to(to)
}

func SignedIn(to, name, how string, e Event) Message {
	return letter{
		Subject: "New sign-in to Rokad on " + e.Device,
		Before:  []string{"Hello " + name + ",", "Your cash book was opened on a device."},
		Facts:   append(e.facts(), fact{"Opened with", how}),
		After: e.hint(
			"If this was you, there is nothing to do.",
			"If it was not, open Rokad, sign that device out under Your devices on the Account page, and change your password.",
		),
	}.to(to)
}

func SignedOut(to, name string, ended []Event, from Event, here bool) Message {
	l := letter{Subject: "Signed out of Rokad on " + ended[0].Device, Before: []string{"Hello " + name + ","}}
	if here {
		l.Before = append(l.Before, "You signed out of your cash book on this device.")
		l.Facts = from.facts()
	} else {
		l.Before = append(l.Before, "This device was signed out of your cash book.")
		if len(ended) > 1 {
			l.Subject = "Signed out of Rokad on " + strconv.Itoa(len(ended)) + " devices"
			l.Before[1] = "These devices were signed out of your cash book."
		}
		for _, d := range ended {
			l.Facts = append(l.Facts, fact{"Signed out", d.device()})
		}
		l.Facts = append(l.Facts, fact{"Asked from", from.device()}, from.time())
	}
	l.After = from.hint("Nobody can open your book there without signing in again.", "If this was not you, change your password.")
	return l.to(to)
}

func SecondStepOn(to, name string, e Event) Message {
	return letter{
		Subject: "Rokad now asks for a second code",
		Before:  []string{"Hello " + name + ",", "Signing in with your password now also needs the 6 digits from your authenticator app."},
		Facts:   e.facts(),
		After: e.hint(
			"Keep your backup codes somewhere safe. Each one works once, for the day your phone is not with you.",
			"If this was not you, open Rokad on a device that is still signed in, switch the authenticator app off and change your password.",
		),
	}.to(to)
}

func SecondStepOff(to, name string, e Event) Message {
	return letter{
		Subject: "Rokad no longer asks for a second code",
		Before:  []string{"Hello " + name + ",", "The authenticator app was switched off. Your password alone now opens your cash book."},
		Facts:   e.facts(),
		After:   e.hint("If this was not you, change your password right away and set the app up again."),
	}.to(to)
}

func NewSpares(to, name string, e Event) Message {
	return letter{
		Subject: "You have new Rokad backup codes",
		Before:  []string{"Hello " + name + ",", "Ten new backup codes were made for your account. The old ones no longer work."},
		Facts:   e.facts(),
		After:   e.hint("If this was not you, change your password and make new codes once more."),
	}.to(to)
}

func PasskeyAdded(to, name, passkey string, e Event) Message {
	return letter{
		Subject: "A passkey was added to your Rokad account",
		Before:  []string{"Hello " + name + ",", "You can now sign in with this passkey instead of your password."},
		Facts:   e.facts(fact{"Passkey", passkey}),
		After:   e.hint("If this was not you, remove the passkey on the Account page and change your password."),
	}.to(to)
}

func PasskeyRemoved(to, name, passkey string, e Event) Message {
	return letter{
		Subject: "A passkey was removed from your Rokad account",
		Before:  []string{"Hello " + name + ",", "This passkey no longer opens your cash book."},
		Facts:   e.facts(fact{"Passkey", passkey}),
		After:   e.hint("Your device may still list it, so delete it there as well.", "If this was not you, change your password."),
	}.to(to)
}

func Closed(to, name string, e Event) Message {
	return letter{
		Subject: "Your Rokad account is deleted",
		Before:  []string{"Hello " + name + ",", "Your account is deleted, along with every entry, bill, savings goal and salary slip in it."},
		Facts:   e.facts(),
		After: e.hint(
			"This is the last email from Rokad. You can open a new book with this address at any time.",
			"If this was not you, someone can read this mailbox. Change its password.",
		),
	}.to(to)
}
