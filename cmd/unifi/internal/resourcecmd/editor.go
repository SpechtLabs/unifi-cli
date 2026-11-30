package resourcecmd

import "github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"

// Editor opens the file at path for the user to edit and returns when they
// are done. It is the launcher every command shares; tests replace it with a
// function that rewrites the file.
type Editor = support.Editor
