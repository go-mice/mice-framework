package config

import (
	"errors"
	"reflect"
	"strings"
)

// Error describes configuration problems in user-facing terms.
type Error struct {
	Problems []string
}

func (e *Error) Error() string {
	return "invalid configuration:\n  - " + strings.Join(e.Problems, "\n  - ")
}

func missingSectionError(prefix string, types ...reflect.Type) error {
	typ := reflect.Type(nil)
	if len(types) > 0 {
		typ = types[0]
	}
	return &Error{Problems: []string{describedPath(prefix, typ) + " is missing" + expectedObjectFields(typ)}}
}

func combineErrors(errs ...error) error {
	seen := make(map[string]struct{})
	var problems []string
	for _, err := range errs {
		if err == nil {
			continue
		}
		var configErr *Error
		if !errors.As(err, &configErr) {
			return err
		}
		for _, problem := range configErr.Problems {
			if _, ok := seen[problem]; ok {
				continue
			}
			seen[problem] = struct{}{}
			problems = append(problems, problem)
		}
	}
	if len(problems) == 0 {
		return nil
	}
	return &Error{Problems: problems}
}
