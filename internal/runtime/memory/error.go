package memory

type ErrorKind uint8

const (
	ErrorGeneric ErrorKind = iota + 1
	ErrorEval
	ErrorRange
	ErrorReference
	ErrorSyntax
	ErrorType
	ErrorURI
	ErrorAggregate
)

func (kind ErrorKind) Name() string {
	switch kind {
	case ErrorGeneric:
		return "Error"
	case ErrorEval:
		return "EvalError"
	case ErrorRange:
		return "RangeError"
	case ErrorReference:
		return "ReferenceError"
	case ErrorSyntax:
		return "SyntaxError"
	case ErrorType:
		return "TypeError"
	case ErrorURI:
		return "URIError"
	case ErrorAggregate:
		return "AggregateError"
	default:
		return ""
	}
}

type ErrorObject struct {
	ObjectHeader
	Kind     ErrorKind
	Message  Value
	Stack    Value
	Cause    Value
	HasCause bool
	Errors   []Value
}

type errorStorage struct {
	header   objectHeader
	message  compactValue
	stack    compactValue
	cause    compactValue
	errors   []compactValue
	Kind     ErrorKind
	HasCause bool
}

func (store *Store) cloneErrorSnapshotLocked(value errorStorage) ErrorObject {
	var errors []Value
	if len(value.errors) > 0 {
		errors = make([]Value, len(value.errors))
		for index, packed := range value.errors {
			errors[index] = store.unpackValueLocked(packed)
		}
	}
	return ErrorObject{
		ObjectHeader: store.snapshotObjectHeaderLocked(value.header),
		Kind:         value.Kind,
		Message:      store.unpackValueLocked(value.message),
		Stack:        store.unpackValueLocked(value.stack),
		Cause:        store.unpackValueLocked(value.cause),
		HasCause:     value.HasCause,
		Errors:       errors,
	}
}
