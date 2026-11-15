package model

import "net/url"

type Route struct {
	Prefix   string
	Upstream *url.URL
	Name     string
}

type Identity struct {
	UserID string
	Name   string
}
