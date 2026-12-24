package folderhierarchy

import (
	"net/url"
	"sort"
)

func sortStrings(s []string)        { sort.Strings(s) }
func urlPathEscape(s string) string { return url.PathEscape(s) }
