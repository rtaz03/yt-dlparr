package nfo

import (
	"encoding/xml"
	"strings"
)

type Meta struct {
	Title     string
	Plot      string
	Premiered string
	Studio    string
	Site      string
	ID        string
}

type movie struct {
	XMLName   xml.Name  `xml:"movie"`
	Title     string    `xml:"title,omitempty"`
	Plot      string    `xml:"plot,omitempty"`
	Premiered string    `xml:"premiered,omitempty"`
	Studio    string    `xml:"studio,omitempty"`
	UniqueID  *uniqueID `xml:"uniqueid,omitempty"`
}

type uniqueID struct {
	Type    string `xml:"type,attr"`
	Default bool   `xml:"default,attr"`
	Value   string `xml:",chardata"`
}

func Render(m Meta) ([]byte, error) {
	v := movie{Title: m.Title, Plot: m.Plot, Premiered: m.Premiered, Studio: m.Studio}
	if m.Site != "" && m.ID != "" {
		v.UniqueID = &uniqueID{Type: strings.ToLower(m.Site), Default: true, Value: m.ID}
	}
	body, err := xml.MarshalIndent(v, "", "  ")
	if err != nil {
		return nil, err
	}
	out := make([]byte, 0, len(xml.Header)+len(body)+1)
	out = append(out, xml.Header...)
	out = append(out, body...)
	return append(out, '\n'), nil
}
