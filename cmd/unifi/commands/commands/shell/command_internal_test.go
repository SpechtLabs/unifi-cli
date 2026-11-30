package shell

import (
	"errors"
	"fmt"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// Being interrupted or killed is a normal way to leave a shell: it must
// not turn into a failing command, like it does not for the dashboard.
func TestProgramError(t *testing.T) {
	cases := []struct {
		name    string
		runErr  error
		wantErr bool
	}{
		{name: "a clean exit", runErr: nil},
		{name: "interrupted", runErr: tea.ErrInterrupted},
		{name: "killed by a signal or an ended context", runErr: tea.ErrProgramKilled},
		{name: "killed, wrapped", runErr: fmt.Errorf("%w: context canceled", tea.ErrProgramKilled)},
		{name: "a real failure", runErr: errors.New("could not open the terminal"), wantErr: true},
		{name: "a panic in the program", runErr: tea.ErrProgramPanic, wantErr: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := programError(tc.runErr); (got != nil) != tc.wantErr {
				t.Errorf("programError(%v) = %v, wantErr %v", tc.runErr, got, tc.wantErr)
			}
		})
	}
}
