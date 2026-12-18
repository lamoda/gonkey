package mocks

func WrapError(err error, service string) error { return &Error{error: err, ServiceName: service} }
func WrapConstraint(err error) error            { return &RequestConstraintError{error: err} }
