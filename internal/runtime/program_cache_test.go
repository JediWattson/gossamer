package runtime

import (
	"context"
	"errors"
	"testing"

	"github.com/JediWattson/gossamer/internal/runtime/memory"
)

func TestInterpreterCachesDecodedVerifiedBytecodeByContent(t *testing.T) {
	interpreter := NewInterpreter(InterpreterConfig{})
	code := Assemble(
		Instruction{Op: OpUndefined},
		Instruction{Op: OpReturn},
	)
	first, err := interpreter.decodeProgram(code, 0)
	if err != nil {
		t.Fatal(err)
	}
	second, err := interpreter.decodeProgram(append([]byte(nil), code...), 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(first) == 0 || &first[0] != &second[0] {
		t.Fatal("equivalent Function bodies did not share decoded instructions")
	}
	key := bytecodeKey(code, 0)
	cached := interpreter.programs[key][0]
	if len(cached.code) == 0 || &cached.code[0] != &code[0] {
		t.Fatal("decoded cache copied immutable Function bytecode")
	}

	constantCode := Assemble(
		Instruction{Op: OpConstant, A: 0},
		Instruction{Op: OpReturn},
	)
	if _, err := interpreter.decodeProgram(constantCode, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := interpreter.decodeProgram(constantCode, 0); !errors.Is(err, ErrConstantBounds) {
		t.Fatalf("constant-count-specific verification = %v", err)
	}
}

func TestInterpreterBoundsDecodedBytecodeCache(t *testing.T) {
	interpreter := NewInterpreter(InterpreterConfig{})
	for index := 0; index < defaultBytecodeCacheLimit+1; index++ {
		code := Assemble(
			Instruction{Op: OpArgument, A: uint32(index)},
			Instruction{Op: OpReturn},
		)
		if _, err := interpreter.decodeProgram(code, 0); err != nil {
			t.Fatal(err)
		}
	}
	if len(interpreter.programClock) != defaultBytecodeCacheLimit {
		t.Fatalf("program clock entries = %d", len(interpreter.programClock))
	}
	entries := 0
	for _, bucket := range interpreter.programs {
		entries += len(bucket)
	}
	if entries != defaultBytecodeCacheLimit {
		t.Fatalf("program cache entries = %d", entries)
	}
}

func TestPropertyInlineCachesPreserveShadowingAccessorsProxiesAndCrossStoreIsolation(t *testing.T) {
	t.Parallel()

	// Share a single Interpreter across two independent Realms (distinct Stores)
	// so cachedBytecode.propertyIC is exercised across different shape tables too.
	sharedInterpreter := NewInterpreter(InterpreterConfig{})
	readerCode := Assemble(
		Instruction{Op: OpArgument, A: 0},
		Instruction{Op: OpGetPropertyConstant, A: 0},
		Instruction{Op: OpReturn},
	)
	writerCode := Assemble(
		Instruction{Op: OpArgument, A: 0},
		Instruction{Op: OpConstant, A: 0},
		Instruction{Op: OpArgument, A: 1},
		Instruction{Op: OpSetProperty},
		Instruction{Op: OpReturn},
	)
	literalCode := Assemble(
		Instruction{Op: OpNewObject},
		Instruction{Op: OpArgument, A: 0},
		Instruction{Op: OpSetOwnPropertyConstant, A: 0},
		Instruction{Op: OpArgument, A: 1},
		Instruction{Op: OpSetOwnPropertyConstant, A: 1},
		Instruction{Op: OpReturn},
	)

	realmA, err := NewRealm(9901, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer realmA.Close()
	realmB, err := NewRealm(9902, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer realmB.Close()

	_, err = realmA.EnqueueTask(func(tc *TaskContext) error {
		intrinsics, err := sharedInterpreter.Bootstrap(tc)
		if err != nil {
			return err
		}
		kX, _ := tc.NewString("x")
		kY, _ := tc.NewString("y")
		readX, err := tc.NewBytecodeFunction(memory.NullValue(), memory.NullValue(), 1, readerCode, []memory.Value{memory.RefValue(kX)})
		if err != nil {
			return err
		}
		writeX, err := tc.NewBytecodeFunction(memory.NullValue(), memory.NullValue(), 2, writerCode, []memory.Value{memory.RefValue(kX)})
		if err != nil {
			return err
		}
		makePoint, err := tc.NewBytecodeFunction(memory.NullValue(), memory.NullValue(), 2, literalCode, []memory.Value{memory.RefValue(kX), memory.RefValue(kY)})
		if err != nil {
			return err
		}

		// 1. Object-literal transition IC + own-property read/write IC.
		for i := 0; i < 10; i++ {
			pt, err := sharedInterpreter.Execute(tc, makePoint, memory.NumberValue(float64(i)), memory.NumberValue(float64(i*2)))
			if err != nil {
				return err
			}
			got, err := sharedInterpreter.Execute(tc, readX, pt)
			if err != nil || got.Number() != float64(i) {
				t.Fatalf("iter %d own IC read = %#v, %v", i, got, err)
			}
			if _, err := sharedInterpreter.Execute(tc, writeX, pt, memory.NumberValue(float64(i+100))); err != nil {
				return err
			}
			got, err = sharedInterpreter.Execute(tc, readX, pt)
			if err != nil || got.Number() != float64(i+100) {
				t.Fatalf("iter %d own IC write->read = %#v, %v", i, got, err)
			}
		}

		// 2. 1-hop prototype IC hit, followed by own shadowing and SetPrototype invalidation.
		proto1, _ := tc.NewHeapObject()
		_ = tc.SetProperty(proto1, kX, memory.NumberValue(7))
		proto2, _ := tc.NewHeapObject()
		_ = tc.SetProperty(proto2, kX, memory.NumberValue(99))
		child, _ := tc.NewHeapObject()
		_ = tc.SetPrototype(child, memory.RefValue(proto1))

		for i := 0; i < 4; i++ {
			got, err := sharedInterpreter.Execute(tc, readX, memory.RefValue(child))
			if err != nil || got.Number() != 7 {
				t.Fatalf("proto1 IC read = %#v, %v", got, err)
			}
		}
		// Change prototype without changing child's own shape (shape remains 0).
		_ = tc.SetPrototype(child, memory.RefValue(proto2))
		if got, err := sharedInterpreter.Execute(tc, readX, memory.RefValue(child)); err != nil || got.Number() != 99 {
			t.Fatalf("after SetPrototype(proto2) read = %#v, %v, want 99", got, err)
		}
		// Shadow x on child itself.
		_ = tc.SetProperty(child, kX, memory.NumberValue(55))
		if got, err := sharedInterpreter.Execute(tc, readX, memory.RefValue(child)); err != nil || got.Number() != 55 {
			t.Fatalf("after own shadowing read = %#v, %v, want 55", got, err)
		}

		// 3. Reconfigure child.x from data property to getter accessor.
		getterCode := Assemble(
			Instruction{Op: OpConstant, A: 0},
			Instruction{Op: OpReturn},
		)
		getterFn, _ := tc.NewBytecodeFunction(memory.NullValue(), memory.NullValue(), 0, getterCode, []memory.Value{memory.NumberValue(321)})
		_ = tc.DefineProperty(child, kX, memory.AccessorProperty(memory.RefValue(getterFn), memory.UndefinedValue(), true, true))
		if got, err := sharedInterpreter.Execute(tc, readX, memory.RefValue(child)); err != nil || got.Number() != 321 {
			t.Fatalf("after reconfigure to getter read = %#v, %v, want 321", got, err)
		}

		// 4. Proxy get trap must never be bypassed by IC.
		target, _ := tc.NewHeapObject()
		_ = tc.SetProperty(target, kX, memory.NumberValue(1))
		handler, _ := tc.NewHeapObject()
		kGet, _ := tc.NewString("get")
		trapFn, _ := tc.NewBytecodeFunction(memory.NullValue(), memory.NullValue(), 3, getterCode, []memory.Value{memory.NumberValue(888)})
		_ = tc.SetProperty(handler, kGet, memory.RefValue(trapFn))
		kProxy, _ := tc.NewString("Proxy")
		proxyCtor, _, err := tc.ResolveBinding(intrinsics.Global, kProxy)
		if err != nil {
			return err
		}
		constructProxy := Assemble(
			Instruction{Op: OpConstant, A: 0},
			Instruction{Op: OpArgument, A: 0},
			Instruction{Op: OpArgument, A: 1},
			Instruction{Op: OpConstruct, A: 2},
			Instruction{Op: OpReturn},
		)
		makeProxy, _ := tc.NewBytecodeFunction(memory.NullValue(), memory.NullValue(), 2, constructProxy, []memory.Value{proxyCtor})
		proxyVal, err := sharedInterpreter.Execute(tc, makeProxy, memory.RefValue(target), memory.RefValue(handler))
		if err != nil {
			return err
		}
		if got, err := sharedInterpreter.Execute(tc, readX, proxyVal); err != nil || got.Number() != 888 {
			t.Fatalf("proxy trap read = %#v, %v, want 888", got, err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := realmA.RunOne(context.Background()); err != nil {
		t.Fatal(err)
	}

	// 5. Execute the exact same readerCode in realmB where shape ID 1 has property "other" at offset 0 and "x" at offset 1!
	_, err = realmB.EnqueueTask(func(tc *TaskContext) error {
		if _, err := sharedInterpreter.Bootstrap(tc); err != nil {
			return err
		}
		kOther, _ := tc.NewString("other")
		kX, _ := tc.NewString("x")
		obj, _ := tc.NewHeapObject()
		_ = tc.SetProperty(obj, kOther, memory.NumberValue(111))
		_ = tc.SetProperty(obj, kX, memory.NumberValue(222))

		readX, err := tc.NewBytecodeFunction(memory.NullValue(), memory.NullValue(), 1, readerCode, []memory.Value{memory.RefValue(kX)})
		if err != nil {
			return err
		}
		got, err := sharedInterpreter.Execute(tc, readX, memory.RefValue(obj))
		if err != nil || got.Number() != 222 {
			t.Fatalf("cross-Store IC read = %#v, %v, want 222", got, err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := realmB.RunOne(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func BenchmarkInterpreterPropertyIC(b *testing.B) {
	realm, err := NewRealm(9910, nil)
	if err != nil {
		b.Fatal(err)
	}
	defer realm.Close()
	interpreter := NewInterpreter(InterpreterConfig{MaxInstructions: 1_000_000_000})

	// Tight loop reading and updating own properties on an object:
	// arg0.x = arg0.x + arg0.y
	loopCode := Assemble(
		Instruction{Op: OpArgument, A: 0},
		Instruction{Op: OpConstant, A: 0}, // "x"
		Instruction{Op: OpArgument, A: 0},
		Instruction{Op: OpGetPropertyConstant, A: 0}, // arg0.x
		Instruction{Op: OpArgument, A: 0},
		Instruction{Op: OpGetPropertyConstant, A: 1}, // arg0.y
		Instruction{Op: OpAdd},
		Instruction{Op: OpSetProperty},
		Instruction{Op: OpReturn},
	)

	_, err = realm.EnqueueTask(func(tc *TaskContext) error {
		if _, err := interpreter.Bootstrap(tc); err != nil {
			return err
		}
		kX, _ := tc.NewString("x")
		kY, _ := tc.NewString("y")
		obj, _ := tc.NewHeapObject()
		_ = tc.SetProperty(obj, kX, memory.NumberValue(0))
		_ = tc.SetProperty(obj, kY, memory.NumberValue(3))
		fn, err := tc.NewBytecodeFunction(memory.NullValue(), memory.NullValue(), 1, loopCode, []memory.Value{memory.RefValue(kX), memory.RefValue(kY)})
		if err != nil {
			return err
		}
		objVal := memory.RefValue(obj)
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			if _, err := interpreter.ExecuteWithoutCheckpoint(tc, fn, objVal); err != nil {
				b.Fatal(err)
			}
		}
		b.StopTimer()
		return nil
	})
	if err != nil {
		b.Fatal(err)
	}
	if err := realm.RunOne(context.Background()); err != nil {
		b.Fatal(err)
	}
}

func TestBindingInlineCachesPreserveShadowingIndirectImportsAndCrossStoreIsolation(t *testing.T) {
	t.Parallel()

	sharedInterpreter := NewInterpreter(InterpreterConfig{})
	// Reads binding[0] ("x"), adds binding[1] ("step"), stores back into "x", and returns "x".
	code := Assemble(
		Instruction{Op: OpLoadBinding, A: 0},
		Instruction{Op: OpLoadBinding, A: 1},
		Instruction{Op: OpAdd},
		Instruction{Op: OpStoreBinding, A: 0, B: 0},
		Instruction{Op: OpReturn},
	)

	// Realm 1 exercises 0-hop, 1-hop, shadowed inner scope, and indirect binding targets.
	realm1, err := NewRealm(9911, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer realm1.Close()

	_, err = realm1.EnqueueTask(func(tc *TaskContext) error {
		if _, err := sharedInterpreter.Bootstrap(tc); err != nil {
			return err
		}
		kX, _ := tc.NewString("x")
		kStep, _ := tc.NewString("step")
		kOther, _ := tc.NewString("other")

		exportCtx, _ := tc.NewContext(memory.NullValue())
		_ = tc.DeclareBinding(exportCtx, kStep, false)
		_ = tc.InitializeBinding(exportCtx, kStep, memory.NumberValue(5))

		moduleCtx, _ := tc.NewContext(memory.NullValue())
		_ = tc.DeclareBinding(moduleCtx, kX, true)
		_ = tc.InitializeBinding(moduleCtx, kX, memory.NumberValue(10))
		_ = tc.Realm.Store().DeclareIndirectBinding(tc.Owner, moduleCtx, kStep, exportCtx, kStep)

		// Child context without "x"/"step" (1-hop read/write + 1-hop indirect read).
		childCtx, _ := tc.NewContext(memory.RefValue(moduleCtx))
		_ = tc.DeclareBinding(childCtx, kOther, true)
		_ = tc.InitializeBinding(childCtx, kOther, memory.NumberValue(99))

		// Shadowed child context declaring its own "x" (0-hop must override cached 1-hop).
		shadowCtx, _ := tc.NewContext(memory.RefValue(moduleCtx))
		_ = tc.DeclareBinding(shadowCtx, kX, true)
		_ = tc.InitializeBinding(shadowCtx, kX, memory.NumberValue(100))

		// Use distinct String Refs for function constants to verify name-text matching too.
		fnKX, _ := tc.NewString("x")
		fnKStep, _ := tc.NewString("step")
		consts := []memory.Value{memory.RefValue(fnKX), memory.RefValue(fnKStep)}

		fnChild, err := tc.NewBytecodeFunction(memory.NullValue(), memory.RefValue(childCtx), 0, code, consts)
		if err != nil {
			return err
		}
		fnShadow, err := tc.NewBytecodeFunction(memory.NullValue(), memory.RefValue(shadowCtx), 0, code, consts)
		if err != nil {
			return err
		}

		// Warm 1-hop IC twice on fnChild.
		for want := 15.0; want <= 20.0; want += 5.0 {
			got, err := sharedInterpreter.ExecuteWithoutCheckpoint(tc, fnChild)
			if err != nil {
				return err
			}
			if got.Kind() != memory.ValueNumber || got.Number() != want {
				t.Fatalf("fnChild = %v, want %v", got, want)
			}
		}
		// Shadowed environment shares the same cachedBytecode and must hit its own "x".
		gotShadow, err := sharedInterpreter.ExecuteWithoutCheckpoint(tc, fnShadow)
		if err != nil {
			return err
		}
		if gotShadow.Kind() != memory.ValueNumber || gotShadow.Number() != 105 {
			t.Fatalf("fnShadow = %v, want 105", gotShadow)
		}
		// Verify moduleCtx.x was NOT overwritten by fnShadow.
		gotModX, found, err := tc.ResolveBinding(moduleCtx, kX)
		if err != nil || !found || gotModX.Number() != 20 {
			t.Fatalf("moduleCtx.x = %v (found=%v, err=%v), want 20", gotModX, found, err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := realm1.RunOne(context.Background()); err != nil {
		t.Fatal(err)
	}

	// Realm 2 uses the SAME sharedInterpreter with an independent Store/layout table
	// where the child context shadows "x" at layout IDs that could collide with Realm 1.
	realm2, err := NewRealm(9912, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer realm2.Close()

	_, err = realm2.EnqueueTask(func(tc *TaskContext) error {
		if _, err := sharedInterpreter.Bootstrap(tc); err != nil {
			return err
		}
		kX, _ := tc.NewString("x")
		kStep, _ := tc.NewString("step")
		outerCtx, _ := tc.NewContext(memory.NullValue())
		_ = tc.DeclareBinding(outerCtx, kX, true)
		_ = tc.InitializeBinding(outerCtx, kX, memory.NumberValue(1))
		_ = tc.DeclareBinding(outerCtx, kStep, false)
		_ = tc.InitializeBinding(outerCtx, kStep, memory.NumberValue(2))
		innerCtx, _ := tc.NewContext(memory.RefValue(outerCtx))
		_ = tc.DeclareBinding(innerCtx, kX, true)
		_ = tc.InitializeBinding(innerCtx, kX, memory.NumberValue(50))

		fn, err := tc.NewBytecodeFunction(memory.NullValue(), memory.RefValue(innerCtx), 0, code, []memory.Value{memory.RefValue(kX), memory.RefValue(kStep)})
		if err != nil {
			return err
		}
		got, err := sharedInterpreter.ExecuteWithoutCheckpoint(tc, fn)
		if err != nil {
			return err
		}
		if got.Kind() != memory.ValueNumber || got.Number() != 52 {
			t.Fatalf("realm2 fn = %v, want 52", got)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := realm2.RunOne(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func BenchmarkInterpreterBindingIC(b *testing.B) {
	realm, err := NewRealm(9913, nil)
	if err != nil {
		b.Fatal(err)
	}
	defer realm.Close()
	interpreter := NewInterpreter(InterpreterConfig{MaxInstructions: 1_000_000_000})

	// Tight cross-call closure updating a 1-hop outer binding using an indirect import binding:
	// counter = counter + step
	code := Assemble(
		Instruction{Op: OpLoadBinding, A: 0},
		Instruction{Op: OpLoadBinding, A: 1},
		Instruction{Op: OpAdd},
		Instruction{Op: OpStoreBinding, A: 0, B: 0},
		Instruction{Op: OpReturn},
	)

	_, err = realm.EnqueueTask(func(tc *TaskContext) error {
		if _, err := interpreter.Bootstrap(tc); err != nil {
			return err
		}
		kCounter, _ := tc.NewString("counter")
		kStep, _ := tc.NewString("step")
		exportCtx, _ := tc.NewContext(memory.NullValue())
		_ = tc.DeclareBinding(exportCtx, kStep, false)
		_ = tc.InitializeBinding(exportCtx, kStep, memory.NumberValue(1))

		moduleCtx, _ := tc.NewContext(memory.NullValue())
		_ = tc.DeclareBinding(moduleCtx, kCounter, true)
		_ = tc.InitializeBinding(moduleCtx, kCounter, memory.NumberValue(0))
		_ = tc.Realm.Store().DeclareIndirectBinding(tc.Owner, moduleCtx, kStep, exportCtx, kStep)

		closureCtx, _ := tc.NewContext(memory.RefValue(moduleCtx))
		fn, err := tc.NewBytecodeFunction(memory.NullValue(), memory.RefValue(closureCtx), 0, code, []memory.Value{memory.RefValue(kCounter), memory.RefValue(kStep)})
		if err != nil {
			return err
		}
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			if _, err := interpreter.ExecuteWithoutCheckpoint(tc, fn); err != nil {
				b.Fatal(err)
			}
		}
		b.StopTimer()
		return nil
	})
	if err != nil {
		b.Fatal(err)
	}
	if err := realm.RunOne(context.Background()); err != nil {
		b.Fatal(err)
	}
}
