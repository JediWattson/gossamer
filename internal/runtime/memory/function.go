package memory

// FunctionKind distinguishes region-owned bytecode from an opaque host
// callback handle. Native IDs are numeric and never carry a Go pointer.
type FunctionKind uint8

const (
	FunctionBytecode FunctionKind = iota + 1
	FunctionNative
)

// FunctionThisMode records whether a bytecode function receives its call-site
// receiver or the lexical receiver captured when an arrow closure is created.
type FunctionThisMode uint8

const (
	FunctionThisDynamic FunctionThisMode = iota
	FunctionThisLexical
)

// SourceSpan identifies the half-open source byte range that emitted one
// bytecode instruction. It is diagnostic metadata, not a heap reference.
type SourceSpan struct {
	Start uint32
	End   uint32
}

// Function is an immutable executable descriptor. Name is null or a String
// Ref; Environment is null or a Context Ref. Constants may contain scalars or
// arbitrary heap Refs.
type Function struct {
	ObjectHeader
	Kind          FunctionKind
	Name          Value
	Environment   Value
	Arity         uint32
	Constructible bool
	ThisMode      FunctionThisMode
	LexicalThis   Value
	Code          []byte
	CodeHash      uint64
	Locations     SourceLocationTable
	Constants     []Value
	Captures      []Value
	NativeID      uint64
}

// HashBytecode computes the FNV-1a 64-bit hash of a bytecode slice.
func HashBytecode(code []byte) uint64 {
	hash := uint64(14695981039346656037)
	for _, value := range code {
		hash ^= uint64(value)
		hash *= 1099511628211
	}
	return hash
}

type functionStorage struct {
	header        objectHeader
	Kind          FunctionKind
	Name          Value
	Environment   Value
	Arity         uint32
	Constructible bool
	ThisMode      FunctionThisMode
	LexicalThis   Value
	Code          []byte
	CodeHash      uint64
	Locations     SourceLocationTable
	Constants     []Value
	Captures      []Value
	NativeID      uint64
}

func (store *Store) cloneFunctionSnapshotLocked(function functionStorage) Function {
	return Function{
		ObjectHeader:  store.snapshotObjectHeaderLocked(function.header),
		Kind:          function.Kind,
		Name:          function.Name,
		Environment:   function.Environment,
		Arity:         function.Arity,
		Constructible: function.Constructible,
		ThisMode:      function.ThisMode,
		LexicalThis:   function.LexicalThis,
		Code:          append([]byte(nil), function.Code...),
		CodeHash:      function.CodeHash,
		Locations:     function.Locations.clone(),
		Constants:     append([]Value(nil), function.Constants...),
		Captures:      append([]Value(nil), function.Captures...),
		NativeID:      function.NativeID,
	}
}

// loadFunction returns the immutable execution fields without cloning their
// backing storage. ObjectHeader is deliberately omitted because executable
// consumers must use the ordinary property APIs for mutable Function object
// state.
func loadFunction(function functionStorage) Function {
	return Function{
		Kind:          function.Kind,
		Name:          function.Name,
		Environment:   function.Environment,
		Arity:         function.Arity,
		Constructible: function.Constructible,
		ThisMode:      function.ThisMode,
		LexicalThis:   function.LexicalThis,
		Code:          function.Code,
		CodeHash:      function.CodeHash,
		Locations:     function.Locations,
		Constants:     function.Constants,
		Captures:      function.Captures,
		NativeID:      function.NativeID,
	}
}

func storeFunction(function Function, shareCode, shareConstants bool) functionStorage {
	codeHash := function.CodeHash
	if codeHash == 0 && len(function.Code) > 0 {
		codeHash = HashBytecode(function.Code)
	}
	stored := functionStorage{
		Kind:          function.Kind,
		Name:          function.Name,
		Environment:   function.Environment,
		Arity:         function.Arity,
		Constructible: function.Constructible,
		ThisMode:      function.ThisMode,
		LexicalThis:   function.LexicalThis,
		CodeHash:      codeHash,
		Captures:      append([]Value(nil), function.Captures...),
		NativeID:      function.NativeID,
	}
	if shareCode {
		stored.Code = function.Code
		stored.Locations = function.Locations
	} else {
		stored.Code = append([]byte(nil), function.Code...)
		stored.Locations = function.Locations.clone()
	}
	if shareConstants {
		stored.Constants = function.Constants
	} else {
		stored.Constants = append([]Value(nil), function.Constants...)
	}
	return stored
}

func equalValues(left, right []Value) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}
