package main

import (
	"encoding/xml"
	"errors"
	"io"
	"strings"
)

type protocolReply struct {
	HasCode                                       bool
	Code, Ticket, Keep, Term, KeepRetry, Interval string
}

func parseReply(payload string) (protocolReply, error) {
	var out protocolReply
	if len(payload) > 2<<20 {
		return out, errors.New("reply exceeds size limit")
	}
	invalid := errors.New("invalid structured reply")
	doc := struct {
		XMLName xml.Name `xml:"response"`
		Fields  []struct {
			XMLName xml.Name
			Raw     string `xml:",innerxml"`
			Text    string `xml:",chardata"`
		} `xml:",any"`
	}{}
	dec := xml.NewDecoder(strings.NewReader(payload))
	if err := dec.Decode(&doc); err != nil || doc.XMLName.Space != "" {
		return out, invalid
	}
	for {
		tok, e := dec.Token()
		if e == io.EOF {
			break
		}
		if e != nil {
			return out, invalid
		}
		chars, ok := tok.(xml.CharData)
		if !ok || strings.TrimSpace(string(chars)) != "" {
			return out, invalid
		}
	}
	seen := map[string]bool{}
	for _, f := range doc.Fields {
		var v *string
		switch f.XMLName.Local {
		case "response-code":
			out.HasCode = true
			v = &out.Code
		case "ticket":
			v = &out.Ticket
		case "keep-url":
			v = &out.Keep
		case "term-url":
			v = &out.Term
		case "keep-retry":
			v = &out.KeepRetry
		case "interval":
			v = &out.Interval
		default:
			continue
		}
		if f.XMLName.Space != "" || seen[f.XMLName.Local] || (strings.Contains(f.Raw, "<") && !(strings.HasPrefix(f.Raw, "<![CDATA[") && strings.HasSuffix(f.Raw, "]]>") && strings.Count(f.Raw, "]]>") == 1)) {
			return protocolReply{}, invalid
		}
		seen[f.XMLName.Local] = true
		*v = strings.TrimSpace(f.Text)
	}
	return out, nil
}
