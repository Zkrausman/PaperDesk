package paperdesk

import (
	"os"
	"runtime"
)

// Windows FileMode exposes DOS read-only bits, not the ACL. Native tests
// check a regular file; private profile-folder ACL is a deployment requirement.
func privateTestMode(i os.FileInfo) bool {
	return i != nil && i.Mode().IsRegular() && (runtime.GOOS == "windows" || i.Mode().Perm() == 0600)
}
