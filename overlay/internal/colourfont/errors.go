package colourfont

import "github.com/akrck02/go-renderer/failure"

// invalid is a colour emoji font that cannot be read: too short, without its bitmap tables or a
// Unicode character map, or with tables that run past its end.
var invalid = failure.Define("colourfont.invalid", "the colour emoji font cannot be read")
