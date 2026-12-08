package paperdesk

import "errors"

var errRegularLimit = errors.New("regular file exceeds size limit")
var errNotRegular = errors.New("selected file is not a regular file")
var errSourceChanged = errors.New("selected file changed while reading")
