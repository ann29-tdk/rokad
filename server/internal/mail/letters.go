package mail

import (
	"bytes"
	"fmt"
	"html/template"
)

var page = template.Must(template.New("letter").Parse(`<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width"><title>{{.Subject}}</title></head>
<body style="margin:0;padding:24px 12px;background:#f1efea;font-family:'Noto Sans','Segoe UI',Arial,sans-serif;color:#1c1b22">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0"><tr><td align="center">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="max-width:460px;background:#ffffff">
<tr><td style="background:#a3172a;padding:18px 28px 14px;color:#f8ece5;font-size:30px;font-weight:800;line-height:1.1" lang="hi">रोकड़</td></tr>
<tr><td style="background:#a3172a;padding:0 0 8px;font-size:0;line-height:0"><div style="border-top:2px dashed #f8ece5;font-size:0;line-height:0">&nbsp;</div></td></tr>
<tr><td style="padding:28px 28px 8px;font-size:17px;line-height:1.55">{{range .Before}}<p style="margin:0 0 14px">{{.}}</p>{{end}}</td></tr>
{{if .Code}}<tr><td style="padding:4px 28px 12px"><div style="font-size:42px;font-weight:700;letter-spacing:10px;line-height:1.2;font-family:'Courier New',monospace">{{.Code}}</div></td></tr>{{end}}
<tr><td style="padding:8px 28px 30px;font-size:15px;line-height:1.55;color:#63616c">{{range .After}}<p style="margin:0 0 10px">{{.}}</p>{{end}}</td></tr>
</table></td></tr></table></body></html>`))

type letter struct {
	Subject string
	Code    string
	Before  []string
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
