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
	name          compactValue
	environment   compactValue
	lexicalThis   compactValue
	Code          []byte
	CodeHash      uint64
	Locations     SourceLocationTable
	Constants     []Value
	captures      []compactValue
	NativeID      uint64
	Arity         uint32
	Kind          FunctionKind
	Constructible bool
	ThisMode      FunctionThisMode
}

func (store *Store) cloneFunctionSnapshotLocked(function functionStorage) Function {
	var captures []Value
	if len(function.captures) > 0 {
		captures = make([]Value, len(function.captures))
		for index, packed := range function.captures {
			captures[index] = store.unpackValueLocked(packed)
		}
	}
	return Function{
		ObjectHeader:  store.snapshotObjectHeaderLocked(function.header),
		Kind:          function.Kind,
		Name:          store.unpackValueLocked(function.name),
		Environment:   store.unpackValueLocked(function.environment),
		Arity:         function.Arity,
		Constructible: function.Constructible,
		ThisMode:      function.ThisMode,
		LexicalThis:   store.unpackValueLocked(function.lexicalThis),
		Code:          append([]byte(nil), function.Code...),
		CodeHash:      function.CodeHash,
		Locations:     function.Locations.clone(),
		Constants:     append([]Value(nil), function.Constants...),
		Captures:      captures,
		NativeID:      function.NativeID,
	}
}

// loadFunctionLocked returns the immutable execution fields without cloning
// Code, Locations, or Constants. When captures is empty (all ordinary bytecode
// closures and un-bound native functions), it performs zero heap allocations.
func (store *Store) loadFunctionLocked(function functionStorage) Function {
	var captures []Value
	if len(function.captures) > 0 {
		captures = make([]Value, len(function.captures))
		for index, packed := range function.captures {
			captures[index] = store.unpackValueLocked(packed)
		}
	}
	return Function{
		Kind:          function.Kind,
		Name:          store.unpackValueLocked(function.name),
		Environment:   store.unpackValueLocked(function.environment),
		Arity:         function.Arity,
		Constructible: function.Constructible,
		ThisMode:      function.ThisMode,
		LexicalThis:   store.unpackValueLocked(function.lexicalThis),
		Code:          function.Code,
		CodeHash:      function.CodeHash,
		Locations:     function.Locations,
		Constants:     function.Constants,
		Captures:      captures,
		NativeID:      function.NativeID,
	}
}

func (store *Store) storeFunctionLocked(function Function, shareCode, shareConstants bool) functionStorage {
	codeHash := function.CodeHash
	if codeHash == 0 && len(function.Code) > 0 {
		codeHash = HashBytecode(function.Code)
	}
	var captures []compactValue
	if len(function.Captures) > 0 {
		captures = make([]compactValue, len(function.Captures))
		for index, capture := range function.Captures {
			captures[index] = store.packValueLocked(capture)
		}
	}
	stored := functionStorage{
		Kind:          function.Kind,
		name:          store.packValueLocked(function.Name),
		environment:   store.packValueLocked(function.Environment),
		Arity:         function.Arity,
		Constructible: function.Constructible,
		ThisMode:      function.ThisMode,
		lexicalThis:   store.packValueLocked(function.LexicalThis),
		CodeHash:      codeHash,
		captures:      captures,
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
