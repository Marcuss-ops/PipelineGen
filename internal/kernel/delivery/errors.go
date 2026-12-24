package delivery

import "errors"

var errDestinationParentMismatch = errors.New("delivery: uploaded file parent does not match resolved destination")
