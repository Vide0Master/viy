package wire

import "regexp"

// ContainerName is a Docker container name or id. Both sides check it: it
// becomes part of a path in the Docker API.
var ContainerName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,127}$`)
