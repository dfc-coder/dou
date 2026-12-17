package runtime

import (
	"fmt"
	"unicode/utf8"
)

func validateProgramArgs(args []string) error {
	for i, arg := range args {
		if !utf8.ValidString(arg) {
			return fmt.Errorf("runtime: program argument %d is not valid UTF-8", i)
		}
	}
	return nil
}
