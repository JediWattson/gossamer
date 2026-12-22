package compiler

import (
	"fmt"

	"github.com/JediWattson/gossamer/internal/js/ast"
	"github.com/JediWattson/gossamer/internal/js/lexer"
)

// lowerGeneratorBody lowers any synchronous (function*) or asynchronous
// (async function*) generator body into an explicit numbered-state machine
// backed by ordinary RegionStore closures. All local variables are hoisted to
// the generator closure so they survive arbitrary yield / yield* / await
// suspension points, loops, switches, and nested try/catch/finally blocks.
func lowerGeneratorBody(body *ast.BlockStatement, async bool) (*ast.BlockStatement, error) {
	if body == nil {
		return nil, fmt.Errorf("generator Function has no body")
	}
	span := body.Span()
	prefix := fmt.Sprintf("\x00gossamer.gen.%d.", span.Start.Offset)

	b := &genBuilder{
		async:          async,
		span:           span,
		prefix:         prefix,
		thisName:       prefix + "this",
		stateName:      prefix + "state",
		sentName:       prefix + "sent",
		modeName:       prefix + "mode",
		runningName:    prefix + "running",
		abruptTypeName: prefix + "abruptType",
		abruptValName:  prefix + "abruptVal",
		abruptTgtName:  prefix + "abruptTgt",
		delegateName:   prefix + "delegate",
		delegateNext:   prefix + "delegateNext",
		awaitTagName:   prefix + "awaitTag",
		queueName:      prefix + "queue",
	}

	// Pass 1: alpha-rename & lift all local declarations + lexical `this`.
	renamedBody, err := b.liftDeclarations(body)
	if err != nil {
		return nil, err
	}

	// Pass 2: emit basic blocks / states.
	entry := b.newState()
	b.setCurrent(entry)
	if err := b.lowerStatementList(renamedBody.Body); err != nil {
		return nil, err
	}
	// Normal falloff completes generator with undefined.
	b.emit(b.assignState(span, -1))
	b.emit(genReturn(span, genResult(span, genUndefined(span), true)))

	return b.assemble()
}

type genBlock struct {
	id    int
	stmts []ast.Statement
}

type genTryEntry struct {
	tryStart     int
	tryEnd       int
	catchStart   int // -1 if no catch
	catchEnd     int
	catchVar     string
	finallyStart int // -1 if no finally
	afterFinally int
}

type genLoopTarget struct {
	label         string
	breakState    int
	continueState int // -1 for switch or non-loop labeled statements
}

type genBuilder struct {
	async          bool
	span           lexer.Span
	prefix         string
	thisName       string
	stateName      string
	sentName       string
	modeName       string
	runningName    string
	abruptTypeName string
	abruptValName  string
	abruptTgtName  string
	delegateName   string
	delegateNext   string
	awaitTagName   string
	queueName      string

	usesThis     bool
	usesDelegate bool
	usesAwait    bool
	hoistedVars  []string
	hoistedFuncs []*ast.FunctionDeclaration
	nextTemp     int
	nextVar      int

	blocks  []*genBlock
	current *genBlock
	tries   []genTryEntry
	targets []genLoopTarget
}

func (b *genBuilder) newState() int {
	id := len(b.blocks)
	b.blocks = append(b.blocks, &genBlock{id: id})
	return id
}

func (b *genBuilder) setCurrent(id int) {
	b.current = b.blocks[id]
}

func (b *genBuilder) currentID() int {
	return b.current.id
}

func (b *genBuilder) emit(stmts ...ast.Statement) {
	b.current.stmts = append(b.current.stmts, stmts...)
}

func (b *genBuilder) newTemp(tag string) string {
	b.nextTemp++
	name := fmt.Sprintf("%st.%s.%d", b.prefix, tag, b.nextTemp)
	b.hoistedVars = append(b.hoistedVars, name)
	return name
}

func (b *genBuilder) newHoistedVar(orig string) string {
	b.nextVar++
	name := fmt.Sprintf("%sv.%d.%s", b.prefix, b.nextVar, orig)
	b.hoistedVars = append(b.hoistedVars, name)
	return name
}

func (b *genBuilder) ident(span lexer.Span, name string) *ast.Identifier {
	return &ast.Identifier{Base: ast.Base{Range: span}, Name: name}
}

func (b *genBuilder) assignState(span lexer.Span, target int) ast.Statement {
	return genExprStmt(span, genAssign(span, b.ident(span, b.stateName), genInt(span, target)))
}

func (b *genBuilder) emitJump(span lexer.Span, target int) {
	b.emit(b.assignState(span, target), &ast.ContinueStatement{Base: ast.Base{Range: span}})
}

func (b *genBuilder) emitDispatchJump(span lexer.Span, target int) {
	if len(b.tries) == 0 {
		b.emitJump(span, target)
		return
	}
	b.emit(
		genExprStmt(span, genCall(span, b.ident(span, b.prefix+"dispatchJump"), genInt(span, target))),
		&ast.ContinueStatement{Base: ast.Base{Range: span}},
	)
}

func (b *genBuilder) emitDispatchReturn(span lexer.Span, value ast.Expression) {
	if len(b.tries) == 0 {
		b.emit(
			b.assignState(span, -1),
			genReturn(span, genResult(span, value, true)),
		)
		return
	}
	valTemp := b.newTemp("ret")
	b.emit(
		genExprStmt(span, genAssign(span, b.ident(span, valTemp), value)),
		&ast.IfStatement{
			Base:       ast.Base{Range: span},
			Test:       genCall(span, b.ident(span, b.prefix+"dispatchReturn"), b.ident(span, valTemp)),
			Consequent: &ast.ContinueStatement{Base: ast.Base{Range: span}},
		},
		genReturn(span, genResult(span, b.ident(span, valTemp), true)),
	)
}

func (b *genBuilder) emitResumeCheck(span lexer.Span) {
	// On resume after a yield:
	// if (__mode === 1) { const __e = __sent; __mode = 0; throw __e; }
	// if (__mode === 2) { const __v = __sent; __mode = 0; dispatchReturn(__v); }
	errName := b.prefix + "re"
	retName := b.prefix + "rv"
	modeIdent := b.ident(span, b.modeName)
	sentIdent := b.ident(span, b.sentName)

	throwBranch := &ast.BlockStatement{
		Base: ast.Base{Range: span},
		Body: []ast.Statement{
			genVar(span, ast.VariableConst, errName, sentIdent),
			genExprStmt(span, genAssign(span, modeIdent, genInt(span, 0))),
			&ast.ThrowStatement{Base: ast.Base{Range: span}, Argument: b.ident(span, errName)},
		},
	}
	retBranchStmts := []ast.Statement{
		genVar(span, ast.VariableConst, retName, sentIdent),
		genExprStmt(span, genAssign(span, modeIdent, genInt(span, 0))),
	}
	if len(b.tries) == 0 {
		retBranchStmts = append(retBranchStmts,
			b.assignState(span, -1),
			genReturn(span, genResult(span, b.ident(span, retName), true)),
		)
	} else {
		retBranchStmts = append(retBranchStmts,
			&ast.IfStatement{
				Base:       ast.Base{Range: span},
				Test:       genCall(span, b.ident(span, b.prefix+"dispatchReturn"), b.ident(span, retName)),
				Consequent: &ast.ContinueStatement{Base: ast.Base{Range: span}},
			},
			genReturn(span, genResult(span, b.ident(span, retName), true)),
		)
	}

	b.emit(
		&ast.IfStatement{
			Base:       ast.Base{Range: span},
			Test:       genBin(span, lexer.StrictEqual, modeIdent, genInt(span, 1)),
			Consequent: throwBranch,
		},
		&ast.IfStatement{
			Base:       ast.Base{Range: span},
			Test:       genBin(span, lexer.StrictEqual, modeIdent, genInt(span, 2)),
			Consequent: &ast.BlockStatement{Base: ast.Base{Range: span}, Body: retBranchStmts},
		},
	)
}

func (b *genBuilder) emitAwaitSuspend(span lexer.Span, value ast.Expression) ast.Expression {
	b.usesAwait = true
	resumeState := b.newState()
	b.emit(
		b.assignState(span, resumeState),
		genReturn(span, &ast.ObjectLiteral{
			Base: ast.Base{Range: span},
			Properties: []*ast.ObjectProperty{
				{Base: ast.Base{Range: span}, Key: "__await", Value: b.ident(span, b.awaitTagName)},
				{Base: ast.Base{Range: span}, Key: "value", Value: value},
			},
		}),
	)
	b.setCurrent(resumeState)
	// On resume from await: __mode === 1 means promise rejected; __mode === 0 means fulfilled.
	errName := b.prefix + "ae"
	b.emit(&ast.IfStatement{
		Base: ast.Base{Range: span},
		Test: genBin(span, lexer.StrictEqual, b.ident(span, b.modeName), genInt(span, 1)),
		Consequent: &ast.BlockStatement{
			Base: ast.Base{Range: span},
			Body: []ast.Statement{
				genVar(span, ast.VariableConst, errName, b.ident(span, b.sentName)),
				genExprStmt(span, genAssign(span, b.ident(span, b.modeName), genInt(span, 0))),
				&ast.ThrowStatement{Base: ast.Base{Range: span}, Argument: b.ident(span, errName)},
			},
		},
	})
	resTemp := b.newTemp("aw")
	b.emit(genExprStmt(span, genAssign(span, b.ident(span, resTemp), b.ident(span, b.sentName))))
	return b.ident(span, resTemp)
}

// ---------- Pass 1: Scope & Declaration Lifting ----------

type genRenameScope struct {
	parent  *genRenameScope
	mapping map[string]string // orig -> hoisted (or "" when shadowed by a nested function)
	isRoot  bool
}

func (s *genRenameScope) lookup(name string) (string, bool) {
	for cur := s; cur != nil; cur = cur.parent {
		if renamed, ok := cur.mapping[name]; ok {
			if renamed == "" {
				return "", false
			}
			return renamed, true
		}
	}
	return "", false
}

func (s *genRenameScope) root() *genRenameScope {
	cur := s
	for cur.parent != nil && !cur.isRoot {
		cur = cur.parent
	}
	return cur
}

func (b *genBuilder) liftDeclarations(body *ast.BlockStatement) (*ast.BlockStatement, error) {
	rootScope := &genRenameScope{mapping: make(map[string]string), isRoot: true}
	// Pre-scan var and hoisted function declarations in the generator body.
	b.collectVarAndFuncDecls(body.Body, rootScope)
	stmts, err := b.renameStatements(body.Body, rootScope, false)
	if err != nil {
		return nil, err
	}
	return &ast.BlockStatement{Base: body.Base, Body: stmts}, nil
}

func (b *genBuilder) collectVarAndFuncDecls(stmts []ast.Statement, root *genRenameScope) {
	for _, stmt := range stmts {
		switch s := stmt.(type) {
		case nil:
		case *ast.VariableDeclaration:
			if s.Kind == ast.VariableVar {
				for _, decl := range s.Declarations {
					for _, id := range decl.BindingIdentifiers() {
						if _, exists := root.mapping[id.Name]; !exists {
							root.mapping[id.Name] = b.newHoistedVar(id.Name)
						}
					}
				}
			}
		case *ast.FunctionDeclaration:
			if s.Name != nil {
				if _, exists := root.mapping[s.Name.Name]; !exists {
					root.mapping[s.Name.Name] = b.newHoistedVar(s.Name.Name)
				}
			}
		case *ast.BlockStatement:
			b.collectVarAndFuncDecls(s.Body, root)
		case *ast.IfStatement:
			b.collectVarAndFuncDecls([]ast.Statement{s.Consequent, s.Alternate}, root)
		case *ast.WhileStatement:
			b.collectVarAndFuncDecls([]ast.Statement{s.Body}, root)
		case *ast.DoWhileStatement:
			b.collectVarAndFuncDecls([]ast.Statement{s.Body}, root)
		case *ast.ForStatement:
			if s.InitDeclaration != nil {
				b.collectVarAndFuncDecls([]ast.Statement{s.InitDeclaration}, root)
			}
			b.collectVarAndFuncDecls([]ast.Statement{s.Body}, root)
		case *ast.ForInStatement:
			if s.LeftDeclaration != nil {
				b.collectVarAndFuncDecls([]ast.Statement{s.LeftDeclaration}, root)
			}
			b.collectVarAndFuncDecls([]ast.Statement{s.Body}, root)
		case *ast.SwitchStatement:
			for _, c := range s.Cases {
				b.collectVarAndFuncDecls(c.Consequent, root)
			}
		case *ast.LabeledStatement:
			b.collectVarAndFuncDecls([]ast.Statement{s.Body}, root)
		case *ast.TryStatement:
			if s.Body != nil {
				b.collectVarAndFuncDecls(s.Body.Body, root)
			}
			if s.Handler != nil && s.Handler.Body != nil {
				b.collectVarAndFuncDecls(s.Handler.Body.Body, root)
			}
			if s.Finalizer != nil {
				b.collectVarAndFuncDecls(s.Finalizer.Body, root)
			}
		}
	}
}

func (b *genBuilder) declareBlockLexicals(stmts []ast.Statement, scope *genRenameScope) {
	for _, stmt := range stmts {
		switch s := stmt.(type) {
		case *ast.VariableDeclaration:
			if s.Kind != ast.VariableVar {
				for _, decl := range s.Declarations {
					for _, id := range decl.BindingIdentifiers() {
						if _, exists := scope.mapping[id.Name]; !exists {
							scope.mapping[id.Name] = b.newHoistedVar(id.Name)
						}
					}
				}
			}
		case *ast.ClassDeclaration:
			if s.Name != nil {
				if _, exists := scope.mapping[s.Name.Name]; !exists {
					scope.mapping[s.Name.Name] = b.newHoistedVar(s.Name.Name)
				}
			}
		}
	}
}

func (b *genBuilder) renameStatements(stmts []ast.Statement, scope *genRenameScope, inNestedFunc bool) ([]ast.Statement, error) {
	if !inNestedFunc {
		b.declareBlockLexicals(stmts, scope)
	}
	out := make([]ast.Statement, 0, len(stmts))
	for _, stmt := range stmts {
		r, err := b.renameStatement(stmt, scope, inNestedFunc)
		if err != nil {
			return nil, err
		}
		if r != nil {
			out = append(out, r)
		}
	}
	return out, nil
}

func (b *genBuilder) renameStatement(stmt ast.Statement, scope *genRenameScope, inNestedFunc bool) (ast.Statement, error) {
	if stmt == nil {
		return nil, nil
	}
	switch s := stmt.(type) {
	case *ast.EmptyStatement:
		return s, nil
	case *ast.BlockStatement:
		child := &genRenameScope{parent: scope, mapping: make(map[string]string)}
		stmts, err := b.renameStatements(s.Body, child, inNestedFunc)
		if err != nil {
			return nil, err
		}
		return &ast.BlockStatement{Base: s.Base, Body: stmts}, nil
	case *ast.ExpressionStatement:
		expr, err := b.renameExpr(s.Expression, scope, inNestedFunc)
		if err != nil {
			return nil, err
		}
		return &ast.ExpressionStatement{Base: s.Base, Expression: expr}, nil
	case *ast.VariableDeclaration:
		if inNestedFunc {
			decls := make([]*ast.VariableDeclarator, len(s.Declarations))
			for i, d := range s.Declarations {
				for _, id := range d.BindingIdentifiers() {
					scope.mapping[id.Name] = ""
				}
				initExpr, err := b.renameExpr(d.Init, scope, true)
				if err != nil {
					return nil, err
				}
				decls[i] = &ast.VariableDeclarator{
					Base: d.Base, Name: d.Name, ArrayPattern: d.ArrayPattern,
					ObjectPattern: d.ObjectPattern, Pattern: d.Pattern, Init: initExpr,
				}
			}
			return &ast.VariableDeclaration{Base: s.Base, Kind: s.Kind, Declarations: decls}, nil
		}
		// Inside generator: turn declarations into assignments to hoisted vars!
		exprs := make([]ast.Expression, 0, len(s.Declarations))
		for _, d := range s.Declarations {
			if d.Init == nil {
				// Re-entering a loop block resets let/var? For `let x;` without init, set to undefined.
				if s.Kind != ast.VariableVar && d.Name != nil {
					if renamed, ok := scope.lookup(d.Name.Name); ok {
						exprs = append(exprs, genAssign(d.Span(), b.ident(d.Span(), renamed), genUndefined(d.Span())))
					}
				}
				continue
			}
			initExpr, err := b.renameExpr(d.Init, scope, false)
			if err != nil {
				return nil, err
			}
			target, err := b.declaratorToAssignTarget(d, scope)
			if err != nil {
				return nil, err
			}
			exprs = append(exprs, genAssign(d.Span(), target, initExpr))
		}
		if len(exprs) == 0 {
			return &ast.EmptyStatement{Base: s.Base}, nil
		}
		if len(exprs) == 1 {
			return &ast.ExpressionStatement{Base: s.Base, Expression: exprs[0]}, nil
		}
		return &ast.ExpressionStatement{
			Base:       s.Base,
			Expression: &ast.SequenceExpression{Base: s.Base, Expressions: exprs},
		}, nil
	case *ast.FunctionDeclaration:
		if inNestedFunc {
			if s.Name != nil {
				scope.mapping[s.Name.Name] = ""
			}
			fnScope := &genRenameScope{parent: scope, mapping: make(map[string]string)}
			for _, p := range s.Parameters {
				fnScope.mapping[p.Name] = ""
			}
			bodyStmts, err := b.renameStatements(s.Body.Body, fnScope, true)
			if err != nil {
				return nil, err
			}
			return &ast.FunctionDeclaration{
				Base: s.Base, Name: s.Name, Parameters: s.Parameters,
				Body: &ast.BlockStatement{Base: s.Body.Base, Body: bodyStmts}, Async: s.Async, Generator: s.Generator,
			}, nil
		}
		// Hoist function declaration to generator top!
		renamedName := s.Name.Name
		if r, ok := scope.lookup(s.Name.Name); ok {
			renamedName = r
		}
		fnScope := &genRenameScope{parent: scope, mapping: make(map[string]string)}
		for _, p := range s.Parameters {
			fnScope.mapping[p.Name] = ""
		}
		bodyStmts, err := b.renameStatements(s.Body.Body, fnScope, true)
		if err != nil {
			return nil, err
		}
		b.hoistedFuncs = append(b.hoistedFuncs, &ast.FunctionDeclaration{
			Base: s.Base, Name: b.ident(s.Name.Span(), renamedName), Parameters: s.Parameters,
			Body: &ast.BlockStatement{Base: s.Body.Base, Body: bodyStmts}, Async: s.Async, Generator: s.Generator,
		})
		return &ast.EmptyStatement{Base: s.Base}, nil
	case *ast.ClassDeclaration:
		if inNestedFunc {
			if s.Name != nil {
				scope.mapping[s.Name.Name] = ""
			}
			superExpr, err := b.renameExpr(s.SuperClass, scope, true)
			if err != nil {
				return nil, err
			}
			elems, err := b.renameClassElements(s.Elements, scope)
			if err != nil {
				return nil, err
			}
			return &ast.ClassDeclaration{
				Base: s.Base, Name: s.Name, SuperClass: superExpr, SuperBinding: s.SuperBinding, Elements: elems,
			}, nil
		}
		renamedName := s.Name.Name
		if r, ok := scope.lookup(s.Name.Name); ok {
			renamedName = r
		}
		superExpr, err := b.renameExpr(s.SuperClass, scope, false)
		if err != nil {
			return nil, err
		}
		elems, err := b.renameClassElements(s.Elements, scope)
		if err != nil {
			return nil, err
		}
		classExpr := &ast.ClassExpression{
			Base: s.Base, Name: s.Name, SuperClass: superExpr, SuperBinding: s.SuperBinding, Elements: elems,
		}
		return genExprStmt(s.Span(), genAssign(s.Span(), b.ident(s.Name.Span(), renamedName), classExpr)), nil
	case *ast.ReturnStatement:
		arg, err := b.renameExpr(s.Argument, scope, inNestedFunc)
		if err != nil {
			return nil, err
		}
		return &ast.ReturnStatement{Base: s.Base, Argument: arg}, nil
	case *ast.ThrowStatement:
		arg, err := b.renameExpr(s.Argument, scope, inNestedFunc)
		if err != nil {
			return nil, err
		}
		return &ast.ThrowStatement{Base: s.Base, Argument: arg}, nil
	case *ast.IfStatement:
		test, err := b.renameExpr(s.Test, scope, inNestedFunc)
		if err != nil {
			return nil, err
		}
		cons, err := b.renameStatement(s.Consequent, scope, inNestedFunc)
		if err != nil {
			return nil, err
		}
		alt, err := b.renameStatement(s.Alternate, scope, inNestedFunc)
		if err != nil {
			return nil, err
		}
		return &ast.IfStatement{Base: s.Base, Test: test, Consequent: cons, Alternate: alt}, nil
	case *ast.WhileStatement:
		test, err := b.renameExpr(s.Test, scope, inNestedFunc)
		if err != nil {
			return nil, err
		}
		body, err := b.renameStatement(s.Body, scope, inNestedFunc)
		if err != nil {
			return nil, err
		}
		return &ast.WhileStatement{Base: s.Base, Test: test, Body: body}, nil
	case *ast.DoWhileStatement:
		body, err := b.renameStatement(s.Body, scope, inNestedFunc)
		if err != nil {
			return nil, err
		}
		test, err := b.renameExpr(s.Test, scope, inNestedFunc)
		if err != nil {
			return nil, err
		}
		return &ast.DoWhileStatement{Base: s.Base, Body: body, Test: test}, nil
	case *ast.ForStatement:
		loopScope := &genRenameScope{parent: scope, mapping: make(map[string]string)}
		var initDecl *ast.VariableDeclaration
		var initExpr ast.Expression
		if s.InitDeclaration != nil {
			if inNestedFunc {
				st, err := b.renameStatement(s.InitDeclaration, loopScope, true)
				if err != nil {
					return nil, err
				}
				initDecl = st.(*ast.VariableDeclaration)
			} else {
				if s.InitDeclaration.Kind != ast.VariableVar {
					for _, d := range s.InitDeclaration.Declarations {
						for _, id := range d.BindingIdentifiers() {
							loopScope.mapping[id.Name] = b.newHoistedVar(id.Name)
						}
					}
				}
				st, err := b.renameStatement(s.InitDeclaration, loopScope, false)
				if err != nil {
					return nil, err
				}
				if es, ok := st.(*ast.ExpressionStatement); ok {
					initExpr = es.Expression
				}
			}
		} else if s.InitExpression != nil {
			var err error
			initExpr, err = b.renameExpr(s.InitExpression, loopScope, inNestedFunc)
			if err != nil {
				return nil, err
			}
		}
		test, err := b.renameExpr(s.Test, loopScope, inNestedFunc)
		if err != nil {
			return nil, err
		}
		update, err := b.renameExpr(s.Update, loopScope, inNestedFunc)
		if err != nil {
			return nil, err
		}
		body, err := b.renameStatement(s.Body, loopScope, inNestedFunc)
		if err != nil {
			return nil, err
		}
		return &ast.ForStatement{
			Base: s.Base, InitDeclaration: initDecl, InitExpression: initExpr,
			Test: test, Update: update, Body: body,
		}, nil
	case *ast.ForInStatement:
		right, err := b.renameExpr(s.Right, scope, inNestedFunc)
		if err != nil {
			return nil, err
		}
		loopScope := &genRenameScope{parent: scope, mapping: make(map[string]string)}
		var leftDecl *ast.VariableDeclaration
		var leftExpr ast.Expression
		if s.LeftDeclaration != nil {
			if inNestedFunc {
				for _, d := range s.LeftDeclaration.Declarations {
					for _, id := range d.BindingIdentifiers() {
						loopScope.mapping[id.Name] = ""
					}
				}
				leftDecl = s.LeftDeclaration
			} else {
				if s.LeftDeclaration.Kind != ast.VariableVar {
					for _, d := range s.LeftDeclaration.Declarations {
						for _, id := range d.BindingIdentifiers() {
							loopScope.mapping[id.Name] = b.newHoistedVar(id.Name)
						}
					}
				}
				target, err := b.declaratorToAssignTarget(s.LeftDeclaration.Declarations[0], loopScope)
				if err != nil {
					return nil, err
				}
				leftExpr = target
			}
		} else if s.LeftExpression != nil {
			leftExpr, err = b.renameExpr(s.LeftExpression, loopScope, inNestedFunc)
			if err != nil {
				return nil, err
			}
		}
		body, err := b.renameStatement(s.Body, loopScope, inNestedFunc)
		if err != nil {
			return nil, err
		}
		return &ast.ForInStatement{
			Base: s.Base, LeftDeclaration: leftDecl, LeftExpression: leftExpr,
			Right: right, Body: body, Of: s.Of, Await: s.Await,
		}, nil
	case *ast.SwitchStatement:
		disc, err := b.renameExpr(s.Discriminant, scope, inNestedFunc)
		if err != nil {
			return nil, err
		}
		switchScope := &genRenameScope{parent: scope, mapping: make(map[string]string)}
		if !inNestedFunc {
			for _, c := range s.Cases {
				b.declareBlockLexicals(c.Consequent, switchScope)
			}
		}
		cases := make([]*ast.SwitchCase, len(s.Cases))
		for i, c := range s.Cases {
			test, err := b.renameExpr(c.Test, switchScope, inNestedFunc)
			if err != nil {
				return nil, err
			}
			cons := make([]ast.Statement, 0, len(c.Consequent))
			for _, cs := range c.Consequent {
				rs, err := b.renameStatement(cs, switchScope, inNestedFunc)
				if err != nil {
					return nil, err
				}
				if rs != nil {
					cons = append(cons, rs)
				}
			}
			cases[i] = &ast.SwitchCase{Base: c.Base, Test: test, Consequent: cons}
		}
		return &ast.SwitchStatement{Base: s.Base, Discriminant: disc, Cases: cases}, nil
	case *ast.LabeledStatement:
		body, err := b.renameStatement(s.Body, scope, inNestedFunc)
		if err != nil {
			return nil, err
		}
		return &ast.LabeledStatement{Base: s.Base, Label: s.Label, Body: body}, nil
	case *ast.BreakStatement, *ast.ContinueStatement:
		return s, nil
	case *ast.TryStatement:
		tryBlock, err := b.renameStatement(s.Body, scope, inNestedFunc)
		if err != nil {
			return nil, err
		}
		var handler *ast.CatchClause
		if s.Handler != nil {
			catchScope := &genRenameScope{parent: scope, mapping: make(map[string]string)}
			var param *ast.Identifier
			if s.Handler.Parameter != nil {
				if inNestedFunc {
					catchScope.mapping[s.Handler.Parameter.Name] = ""
					param = s.Handler.Parameter
				} else {
					hoisted := b.newHoistedVar(s.Handler.Parameter.Name)
					catchScope.mapping[s.Handler.Parameter.Name] = hoisted
					param = b.ident(s.Handler.Parameter.Span(), hoisted)
				}
			}
			catchBody, err := b.renameStatement(s.Handler.Body, catchScope, inNestedFunc)
			if err != nil {
				return nil, err
			}
			handler = &ast.CatchClause{Base: s.Handler.Base, Parameter: param, Body: catchBody.(*ast.BlockStatement)}
		}
		var finalizer *ast.BlockStatement
		if s.Finalizer != nil {
			fin, err := b.renameStatement(s.Finalizer, scope, inNestedFunc)
			if err != nil {
				return nil, err
			}
			finalizer = fin.(*ast.BlockStatement)
		}
		return &ast.TryStatement{Base: s.Base, Body: tryBlock.(*ast.BlockStatement), Handler: handler, Finalizer: finalizer}, nil
	default:
		return stmt, nil
	}
}

func (b *genBuilder) declaratorToAssignTarget(d *ast.VariableDeclarator, scope *genRenameScope) (ast.Expression, error) {
	if d.Pattern != nil {
		return b.bindingPatternToAssignTarget(d.Pattern, scope)
	}
	if d.Name != nil {
		name := d.Name.Name
		if r, ok := scope.lookup(name); ok {
			name = r
		}
		return b.ident(d.Name.Span(), name), nil
	}
	if d.ArrayPattern != nil {
		elems := make([]ast.Expression, len(d.ArrayPattern))
		for i, id := range d.ArrayPattern {
			if id == nil {
				continue
			}
			name := id.Name
			if r, ok := scope.lookup(name); ok {
				name = r
			}
			elems[i] = b.ident(id.Span(), name)
		}
		return &ast.ArrayLiteral{Base: d.Base, Elements: elems}, nil
	}
	if d.ObjectPattern != nil {
		props := make([]*ast.ObjectProperty, len(d.ObjectPattern))
		for i, p := range d.ObjectPattern {
			name := p.Binding.Name
			if r, ok := scope.lookup(name); ok {
				name = r
			}
			var val ast.Expression = b.ident(p.Binding.Span(), name)
			if p.Default != nil {
				def, err := b.renameExpr(p.Default, scope, false)
				if err != nil {
					return nil, err
				}
				val = genAssign(p.Span(), val, def)
			}
			props[i] = &ast.ObjectProperty{Base: p.Base, Key: p.Key, Value: val}
		}
		return &ast.ObjectLiteral{Base: d.Base, Properties: props}, nil
	}
	return nil, fmt.Errorf("generator: unsupported variable declarator")
}

func (b *genBuilder) bindingPatternToAssignTarget(p *ast.BindingPattern, scope *genRenameScope) (ast.Expression, error) {
	if p.Name != nil {
		name := p.Name.Name
		if r, ok := scope.lookup(name); ok {
			name = r
		}
		return b.ident(p.Name.Span(), name), nil
	}
	if p.Array != nil {
		elems := make([]ast.Expression, len(p.Array))
		for i, elem := range p.Array {
			if elem == nil {
				continue
			}
			target, err := b.bindingPatternToAssignTarget(elem.Pattern, scope)
			if err != nil {
				return nil, err
			}
			if elem.Rest {
				elems[i] = &ast.SpreadElement{Base: elem.Base, Argument: target}
			} else if elem.Default != nil {
				def, err := b.renameExpr(elem.Default, scope, false)
				if err != nil {
					return nil, err
				}
				elems[i] = genAssign(elem.Span(), target, def)
			} else {
				elems[i] = target
			}
		}
		return &ast.ArrayLiteral{Base: p.Base, Elements: elems}, nil
	}
	props := make([]*ast.ObjectProperty, len(p.Object))
	for i, prop := range p.Object {
		target, err := b.bindingPatternToAssignTarget(prop.Pattern, scope)
		if err != nil {
			return nil, err
		}
		if prop.Rest {
			props[i] = &ast.ObjectProperty{Base: prop.Base, Value: target, Spread: true}
			continue
		}
		if prop.Default != nil {
			def, err := b.renameExpr(prop.Default, scope, false)
			if err != nil {
				return nil, err
			}
			target = genAssign(prop.Span(), target, def)
		}
		props[i] = &ast.ObjectProperty{Base: prop.Base, Key: prop.Key, Value: target}
	}
	return &ast.ObjectLiteral{Base: p.Base, Properties: props}, nil
}

func (b *genBuilder) renameClassElements(elements []*ast.ClassElement, scope *genRenameScope) ([]*ast.ClassElement, error) {
	out := make([]*ast.ClassElement, len(elements))
	for i, el := range elements {
		keyExpr, err := b.renameExpr(el.KeyExpression, scope, false)
		if err != nil {
			return nil, err
		}
		valExpr, err := b.renameExpr(el.Value, scope, true)
		if err != nil {
			return nil, err
		}
		var fn *ast.FunctionExpression
		if el.Function != nil {
			renamedFn, err := b.renameExpr(el.Function, scope, true)
			if err != nil {
				return nil, err
			}
			fn = renamedFn.(*ast.FunctionExpression)
		}
		out[i] = &ast.ClassElement{
			Base: el.Base, Kind: el.Kind, Key: el.Key, KeyExpression: keyExpr,
			Computed: el.Computed, Private: el.Private, Static: el.Static,
			Function: fn, Value: valExpr,
		}
	}
	return out, nil
}

func (b *genBuilder) renameExpr(expr ast.Expression, scope *genRenameScope, inNestedFunc bool) (ast.Expression, error) {
	if expr == nil {
		return nil, nil
	}
	switch e := expr.(type) {
	case *ast.Identifier:
		if renamed, ok := scope.lookup(e.Name); ok {
			return b.ident(e.Span(), renamed), nil
		}
		return e, nil
	case *ast.ThisExpression:
		if !inNestedFunc {
			b.usesThis = true
			return b.ident(e.Span(), b.thisName), nil
		}
		return e, nil
	case *ast.NumberLiteral, *ast.BigIntLiteral, *ast.StringLiteral, *ast.BoolLiteral, *ast.NullLiteral, *ast.RegExpLiteral, *ast.ImportMetaExpression:
		return e, nil
	case *ast.TemplateLiteral:
		exprs := make([]ast.Expression, len(e.Expressions))
		for i, sub := range e.Expressions {
			r, err := b.renameExpr(sub, scope, inNestedFunc)
			if err != nil {
				return nil, err
			}
			exprs[i] = r
		}
		return &ast.TemplateLiteral{Base: e.Base, Quasis: e.Quasis, Expressions: exprs}, nil
	case *ast.DynamicImportExpression:
		src, err := b.renameExpr(e.Source, scope, inNestedFunc)
		if err != nil {
			return nil, err
		}
		return &ast.DynamicImportExpression{Base: e.Base, Source: src}, nil
	case *ast.AwaitExpression:
		arg, err := b.renameExpr(e.Argument, scope, inNestedFunc)
		if err != nil {
			return nil, err
		}
		return &ast.AwaitExpression{Base: e.Base, Argument: arg}, nil
	case *ast.YieldExpression:
		arg, err := b.renameExpr(e.Argument, scope, inNestedFunc)
		if err != nil {
			return nil, err
		}
		return &ast.YieldExpression{Base: e.Base, Argument: arg, Delegate: e.Delegate}, nil
	case *ast.ArrayLiteral:
		elems := make([]ast.Expression, len(e.Elements))
		for i, el := range e.Elements {
			r, err := b.renameExpr(el, scope, inNestedFunc)
			if err != nil {
				return nil, err
			}
			elems[i] = r
		}
		return &ast.ArrayLiteral{Base: e.Base, Elements: elems}, nil
	case *ast.SpreadElement:
		arg, err := b.renameExpr(e.Argument, scope, inNestedFunc)
		if err != nil {
			return nil, err
		}
		return &ast.SpreadElement{Base: e.Base, Argument: arg}, nil
	case *ast.ObjectLiteral:
		props := make([]*ast.ObjectProperty, len(e.Properties))
		for i, p := range e.Properties {
			keyExpr, err := b.renameExpr(p.KeyExpression, scope, inNestedFunc)
			if err != nil {
				return nil, err
			}
			val, err := b.renameExpr(p.Value, scope, inNestedFunc)
			if err != nil {
				return nil, err
			}
			props[i] = &ast.ObjectProperty{
				Base: p.Base, Key: p.Key, KeyExpression: keyExpr, Value: val,
				Shorthand: false, Computed: p.Computed, Spread: p.Spread, Accessor: p.Accessor,
			}
		}
		return &ast.ObjectLiteral{Base: e.Base, Properties: props}, nil
	case *ast.UnaryExpression:
		arg, err := b.renameExpr(e.Argument, scope, inNestedFunc)
		if err != nil {
			return nil, err
		}
		return &ast.UnaryExpression{Base: e.Base, Operator: e.Operator, Argument: arg}, nil
	case *ast.UpdateExpression:
		arg, err := b.renameExpr(e.Argument, scope, inNestedFunc)
		if err != nil {
			return nil, err
		}
		return &ast.UpdateExpression{Base: e.Base, Operator: e.Operator, Argument: arg, Prefix: e.Prefix}, nil
	case *ast.BinaryExpression:
		l, err := b.renameExpr(e.Left, scope, inNestedFunc)
		if err != nil {
			return nil, err
		}
		r, err := b.renameExpr(e.Right, scope, inNestedFunc)
		if err != nil {
			return nil, err
		}
		return &ast.BinaryExpression{Base: e.Base, Operator: e.Operator, Left: l, Right: r}, nil
	case *ast.ConditionalExpression:
		t, err := b.renameExpr(e.Test, scope, inNestedFunc)
		if err != nil {
			return nil, err
		}
		c, err := b.renameExpr(e.Consequent, scope, inNestedFunc)
		if err != nil {
			return nil, err
		}
		a, err := b.renameExpr(e.Alternate, scope, inNestedFunc)
		if err != nil {
			return nil, err
		}
		return &ast.ConditionalExpression{Base: e.Base, Test: t, Consequent: c, Alternate: a}, nil
	case *ast.AssignmentExpression:
		l, err := b.renameExpr(e.Left, scope, inNestedFunc)
		if err != nil {
			return nil, err
		}
		r, err := b.renameExpr(e.Right, scope, inNestedFunc)
		if err != nil {
			return nil, err
		}
		return &ast.AssignmentExpression{Base: e.Base, Operator: e.Operator, Left: l, Right: r}, nil
	case *ast.SequenceExpression:
		exprs := make([]ast.Expression, len(e.Expressions))
		for i, sub := range e.Expressions {
			r, err := b.renameExpr(sub, scope, inNestedFunc)
			if err != nil {
				return nil, err
			}
			exprs[i] = r
		}
		return &ast.SequenceExpression{Base: e.Base, Expressions: exprs}, nil
	case *ast.MemberExpression:
		obj, err := b.renameExpr(e.Object, scope, inNestedFunc)
		if err != nil {
			return nil, err
		}
		prop := e.Property
		if e.Computed {
			prop, err = b.renameExpr(e.Property, scope, inNestedFunc)
			if err != nil {
				return nil, err
			}
		}
		return &ast.MemberExpression{Base: e.Base, Object: obj, Property: prop, Computed: e.Computed, Optional: e.Optional}, nil
	case *ast.CallExpression:
		callee, err := b.renameExpr(e.Callee, scope, inNestedFunc)
		if err != nil {
			return nil, err
		}
		args := make([]ast.Expression, len(e.Arguments))
		for i, a := range e.Arguments {
			r, err := b.renameExpr(a, scope, inNestedFunc)
			if err != nil {
				return nil, err
			}
			args[i] = r
		}
		return &ast.CallExpression{Base: e.Base, Callee: callee, Arguments: args, Optional: e.Optional}, nil
	case *ast.NewExpression:
		callee, err := b.renameExpr(e.Callee, scope, inNestedFunc)
		if err != nil {
			return nil, err
		}
		args := make([]ast.Expression, len(e.Arguments))
		for i, a := range e.Arguments {
			r, err := b.renameExpr(a, scope, inNestedFunc)
			if err != nil {
				return nil, err
			}
			args[i] = r
		}
		return &ast.NewExpression{Base: e.Base, Callee: callee, Arguments: args}, nil
	case *ast.FunctionExpression:
		fnScope := &genRenameScope{parent: scope, mapping: make(map[string]string)}
		if e.Name != nil {
			fnScope.mapping[e.Name.Name] = ""
		}
		for _, p := range e.Parameters {
			fnScope.mapping[p.Name] = ""
		}
		bodyStmts, err := b.renameStatements(e.Body.Body, fnScope, true)
		if err != nil {
			return nil, err
		}
		return &ast.FunctionExpression{
			Base: e.Base, Name: e.Name, Parameters: e.Parameters,
			Body: &ast.BlockStatement{Base: e.Body.Base, Body: bodyStmts}, Async: e.Async, Generator: e.Generator,
		}, nil
	case *ast.ArrowFunctionExpression:
		// Arrow functions inherit lexical `this` from the generator!
		fnScope := &genRenameScope{parent: scope, mapping: make(map[string]string)}
		for _, p := range e.Parameters {
			fnScope.mapping[p.Name] = ""
		}
		var body *ast.BlockStatement
		var bodyExpr ast.Expression
		if e.Body != nil {
			stmts, err := b.renameArrowStatements(e.Body.Body, fnScope, inNestedFunc)
			if err != nil {
				return nil, err
			}
			body = &ast.BlockStatement{Base: e.Body.Base, Body: stmts}
		} else {
			var err error
			bodyExpr, err = b.renameArrowExpr(e.Expression, fnScope, inNestedFunc)
			if err != nil {
				return nil, err
			}
		}
		return &ast.ArrowFunctionExpression{
			Base: e.Base, Parameters: e.Parameters, Body: body, Expression: bodyExpr, Async: e.Async,
		}, nil
	case *ast.ClassExpression:
		clsScope := scope
		if e.Name != nil {
			clsScope = &genRenameScope{parent: scope, mapping: map[string]string{e.Name.Name: ""}}
		}
		superExpr, err := b.renameExpr(e.SuperClass, clsScope, inNestedFunc)
		if err != nil {
			return nil, err
		}
		elems, err := b.renameClassElements(e.Elements, clsScope)
		if err != nil {
			return nil, err
		}
		return &ast.ClassExpression{
			Base: e.Base, Name: e.Name, SuperClass: superExpr, SuperBinding: e.SuperBinding, Elements: elems,
		}, nil
	default:
		return expr, nil
	}
}

// renameArrowStatements / renameArrowExpr keep `inNestedFunc = true` for
// declarations/yields while still rewriting lexical `this` if not already
// inside a non-arrow nested function.
func (b *genBuilder) renameArrowStatements(stmts []ast.Statement, scope *genRenameScope, alreadyInFunc bool) ([]ast.Statement, error) {
	renamed, err := b.renameStatements(stmts, scope, true)
	if err != nil || alreadyInFunc {
		return renamed, err
	}
	return b.rewriteLexicalThisInStatements(renamed), nil
}

func (b *genBuilder) renameArrowExpr(expr ast.Expression, scope *genRenameScope, alreadyInFunc bool) (ast.Expression, error) {
	renamed, err := b.renameExpr(expr, scope, true)
	if err != nil || alreadyInFunc {
		return renamed, err
	}
	return b.rewriteLexicalThisInExpr(renamed), nil
}

func (b *genBuilder) rewriteLexicalThisInStatements(stmts []ast.Statement) []ast.Statement {
	out := make([]ast.Statement, len(stmts))
	for i, st := range stmts {
		out[i] = b.rewriteLexicalThisInStmt(st)
	}
	return out
}

func (b *genBuilder) rewriteLexicalThisInStmt(stmt ast.Statement) ast.Statement {
	switch s := stmt.(type) {
	case nil:
		return nil
	case *ast.BlockStatement:
		return &ast.BlockStatement{Base: s.Base, Body: b.rewriteLexicalThisInStatements(s.Body)}
	case *ast.ExpressionStatement:
		return &ast.ExpressionStatement{Base: s.Base, Expression: b.rewriteLexicalThisInExpr(s.Expression)}
	case *ast.ReturnStatement:
		return &ast.ReturnStatement{Base: s.Base, Argument: b.rewriteLexicalThisInExpr(s.Argument)}
	case *ast.ThrowStatement:
		return &ast.ThrowStatement{Base: s.Base, Argument: b.rewriteLexicalThisInExpr(s.Argument)}
	case *ast.VariableDeclaration:
		decls := make([]*ast.VariableDeclarator, len(s.Declarations))
		for i, d := range s.Declarations {
			decls[i] = &ast.VariableDeclarator{
				Base: d.Base, Name: d.Name, ArrayPattern: d.ArrayPattern,
				ObjectPattern: d.ObjectPattern, Pattern: d.Pattern, Init: b.rewriteLexicalThisInExpr(d.Init),
			}
		}
		return &ast.VariableDeclaration{Base: s.Base, Kind: s.Kind, Declarations: decls}
	case *ast.IfStatement:
		return &ast.IfStatement{Base: s.Base, Test: b.rewriteLexicalThisInExpr(s.Test), Consequent: b.rewriteLexicalThisInStmt(s.Consequent), Alternate: b.rewriteLexicalThisInStmt(s.Alternate)}
	case *ast.WhileStatement:
		return &ast.WhileStatement{Base: s.Base, Test: b.rewriteLexicalThisInExpr(s.Test), Body: b.rewriteLexicalThisInStmt(s.Body)}
	case *ast.DoWhileStatement:
		return &ast.DoWhileStatement{Base: s.Base, Body: b.rewriteLexicalThisInStmt(s.Body), Test: b.rewriteLexicalThisInExpr(s.Test)}
	case *ast.ForStatement:
		var initDecl *ast.VariableDeclaration
		if s.InitDeclaration != nil {
			initDecl = b.rewriteLexicalThisInStmt(s.InitDeclaration).(*ast.VariableDeclaration)
		}
		return &ast.ForStatement{Base: s.Base, InitDeclaration: initDecl, InitExpression: b.rewriteLexicalThisInExpr(s.InitExpression), Test: b.rewriteLexicalThisInExpr(s.Test), Update: b.rewriteLexicalThisInExpr(s.Update), Body: b.rewriteLexicalThisInStmt(s.Body)}
	case *ast.ForInStatement:
		return &ast.ForInStatement{Base: s.Base, LeftDeclaration: s.LeftDeclaration, LeftExpression: b.rewriteLexicalThisInExpr(s.LeftExpression), Right: b.rewriteLexicalThisInExpr(s.Right), Body: b.rewriteLexicalThisInStmt(s.Body), Of: s.Of, Await: s.Await}
	case *ast.TryStatement:
		var handler *ast.CatchClause
		if s.Handler != nil {
			handler = &ast.CatchClause{Base: s.Handler.Base, Parameter: s.Handler.Parameter, Body: b.rewriteLexicalThisInStmt(s.Handler.Body).(*ast.BlockStatement)}
		}
		var fin *ast.BlockStatement
		if s.Finalizer != nil {
			fin = b.rewriteLexicalThisInStmt(s.Finalizer).(*ast.BlockStatement)
		}
		return &ast.TryStatement{Base: s.Base, Body: b.rewriteLexicalThisInStmt(s.Body).(*ast.BlockStatement), Handler: handler, Finalizer: fin}
	default:
		return stmt
	}
}

func (b *genBuilder) rewriteLexicalThisInExpr(expr ast.Expression) ast.Expression {
	switch e := expr.(type) {
	case nil:
		return nil
	case *ast.ThisExpression:
		b.usesThis = true
		return b.ident(e.Span(), b.thisName)
	case *ast.MemberExpression:
		prop := e.Property
		if e.Computed {
			prop = b.rewriteLexicalThisInExpr(prop)
		}
		return &ast.MemberExpression{Base: e.Base, Object: b.rewriteLexicalThisInExpr(e.Object), Property: prop, Computed: e.Computed, Optional: e.Optional}
	case *ast.CallExpression:
		args := make([]ast.Expression, len(e.Arguments))
		for i, a := range e.Arguments {
			args[i] = b.rewriteLexicalThisInExpr(a)
		}
		return &ast.CallExpression{Base: e.Base, Callee: b.rewriteLexicalThisInExpr(e.Callee), Arguments: args, Optional: e.Optional}
	case *ast.BinaryExpression:
		return &ast.BinaryExpression{Base: e.Base, Operator: e.Operator, Left: b.rewriteLexicalThisInExpr(e.Left), Right: b.rewriteLexicalThisInExpr(e.Right)}
	case *ast.UnaryExpression:
		return &ast.UnaryExpression{Base: e.Base, Operator: e.Operator, Argument: b.rewriteLexicalThisInExpr(e.Argument)}
	case *ast.AssignmentExpression:
		return &ast.AssignmentExpression{Base: e.Base, Operator: e.Operator, Left: b.rewriteLexicalThisInExpr(e.Left), Right: b.rewriteLexicalThisInExpr(e.Right)}
	case *ast.ConditionalExpression:
		return &ast.ConditionalExpression{Base: e.Base, Test: b.rewriteLexicalThisInExpr(e.Test), Consequent: b.rewriteLexicalThisInExpr(e.Consequent), Alternate: b.rewriteLexicalThisInExpr(e.Alternate)}
	case *ast.ArrayLiteral:
		elems := make([]ast.Expression, len(e.Elements))
		for i, el := range e.Elements {
			elems[i] = b.rewriteLexicalThisInExpr(el)
		}
		return &ast.ArrayLiteral{Base: e.Base, Elements: elems}
	case *ast.ObjectLiteral:
		props := make([]*ast.ObjectProperty, len(e.Properties))
		for i, p := range e.Properties {
			props[i] = &ast.ObjectProperty{Base: p.Base, Key: p.Key, KeyExpression: b.rewriteLexicalThisInExpr(p.KeyExpression), Value: b.rewriteLexicalThisInExpr(p.Value), Computed: p.Computed, Spread: p.Spread, Accessor: p.Accessor}
		}
		return &ast.ObjectLiteral{Base: e.Base, Properties: props}
	case *ast.TemplateLiteral:
		exprs := make([]ast.Expression, len(e.Expressions))
		for i, sub := range e.Expressions {
			exprs[i] = b.rewriteLexicalThisInExpr(sub)
		}
		return &ast.TemplateLiteral{Base: e.Base, Quasis: e.Quasis, Expressions: exprs}
	case *ast.ArrowFunctionExpression:
		var body *ast.BlockStatement
		if e.Body != nil {
			body = &ast.BlockStatement{Base: e.Body.Base, Body: b.rewriteLexicalThisInStatements(e.Body.Body)}
		}
		return &ast.ArrowFunctionExpression{Base: e.Base, Parameters: e.Parameters, Body: body, Expression: b.rewriteLexicalThisInExpr(e.Expression), Async: e.Async}
	default:
		return expr
	}
}

// ---------- Pass 2: Statement & Expression State-Machine Lowering ----------

func (b *genBuilder) exprSuspends(expr ast.Expression) bool {
	if expr == nil {
		return false
	}
	switch e := expr.(type) {
	case *ast.YieldExpression:
		return true
	case *ast.AwaitExpression:
		return b.async
	case *ast.SequenceExpression:
		for _, sub := range e.Expressions {
			if b.exprSuspends(sub) {
				return true
			}
		}
	case *ast.ArrayLiteral:
		for _, el := range e.Elements {
			if b.exprSuspends(el) {
				return true
			}
		}
	case *ast.SpreadElement:
		return b.exprSuspends(e.Argument)
	case *ast.ObjectLiteral:
		for _, p := range e.Properties {
			if b.exprSuspends(p.KeyExpression) || b.exprSuspends(p.Value) {
				return true
			}
		}
	case *ast.TemplateLiteral:
		for _, sub := range e.Expressions {
			if b.exprSuspends(sub) {
				return true
			}
		}
	case *ast.UnaryExpression:
		return b.exprSuspends(e.Argument)
	case *ast.UpdateExpression:
		return b.exprSuspends(e.Argument)
	case *ast.BinaryExpression:
		return b.exprSuspends(e.Left) || b.exprSuspends(e.Right)
	case *ast.ConditionalExpression:
		return b.exprSuspends(e.Test) || b.exprSuspends(e.Consequent) || b.exprSuspends(e.Alternate)
	case *ast.AssignmentExpression:
		return b.exprSuspends(e.Left) || b.exprSuspends(e.Right)
	case *ast.MemberExpression:
		return b.exprSuspends(e.Object) || (e.Computed && b.exprSuspends(e.Property))
	case *ast.CallExpression:
		if b.exprSuspends(e.Callee) {
			return true
		}
		for _, a := range e.Arguments {
			if b.exprSuspends(a) {
				return true
			}
		}
	case *ast.NewExpression:
		if b.exprSuspends(e.Callee) {
			return true
		}
		for _, a := range e.Arguments {
			if b.exprSuspends(a) {
				return true
			}
		}
	case *ast.DynamicImportExpression:
		return b.exprSuspends(e.Source)
	case *ast.ClassExpression:
		if b.exprSuspends(e.SuperClass) {
			return true
		}
		for _, el := range e.Elements {
			if b.exprSuspends(el.KeyExpression) {
				return true
			}
		}
	}
	return false
}

func (b *genBuilder) stmtSuspends(stmt ast.Statement) bool {
	switch s := stmt.(type) {
	case nil, *ast.EmptyStatement, *ast.FunctionDeclaration, *ast.BreakStatement, *ast.ContinueStatement:
		return false
	case *ast.ExpressionStatement:
		return b.exprSuspends(s.Expression)
	case *ast.ReturnStatement:
		return true
	case *ast.ThrowStatement:
		return b.exprSuspends(s.Argument)
	case *ast.BlockStatement:
		for _, child := range s.Body {
			if b.stmtSuspends(child) {
				return true
			}
		}
	case *ast.IfStatement:
		return b.exprSuspends(s.Test) || b.stmtSuspends(s.Consequent) || b.stmtSuspends(s.Alternate)
	case *ast.WhileStatement:
		return b.exprSuspends(s.Test) || b.stmtSuspends(s.Body)
	case *ast.DoWhileStatement:
		return b.stmtSuspends(s.Body) || b.exprSuspends(s.Test)
	case *ast.ForStatement:
		return b.exprSuspends(s.InitExpression) || b.exprSuspends(s.Test) || b.exprSuspends(s.Update) || b.stmtSuspends(s.Body)
	case *ast.ForInStatement:
		return s.Await || b.exprSuspends(s.Right) || b.exprSuspends(s.LeftExpression) || b.stmtSuspends(s.Body)
	case *ast.SwitchStatement:
		if b.exprSuspends(s.Discriminant) {
			return true
		}
		for _, c := range s.Cases {
			if b.exprSuspends(c.Test) {
				return true
			}
			for _, child := range c.Consequent {
				if b.stmtSuspends(child) {
					return true
				}
			}
		}
	case *ast.LabeledStatement:
		return b.stmtSuspends(s.Body)
	case *ast.TryStatement:
		if b.stmtSuspends(s.Body) {
			return true
		}
		if s.Handler != nil && b.stmtSuspends(s.Handler.Body) {
			return true
		}
		if s.Finalizer != nil && b.stmtSuspends(s.Finalizer) {
			return true
		}
	}
	return false
}

func (b *genBuilder) lowerStatementList(stmts []ast.Statement) error {
	for _, stmt := range stmts {
		if err := b.lowerStatement(stmt, ""); err != nil {
			return err
		}
	}
	return nil
}

func (b *genBuilder) lowerStatement(stmt ast.Statement, label string) error {
	if stmt == nil {
		return nil
	}
	switch s := stmt.(type) {
	case *ast.EmptyStatement:
		return nil
	case *ast.BlockStatement:
		if label != "" {
			endState := b.newState()
			b.targets = append(b.targets, genLoopTarget{label: label, breakState: endState, continueState: -1})
			err := b.lowerStatementList(s.Body)
			b.targets = b.targets[:len(b.targets)-1]
			if err != nil {
				return err
			}
			b.emitJump(s.Span(), endState)
			b.setCurrent(endState)
			return nil
		}
		return b.lowerStatementList(s.Body)
	case *ast.LabeledStatement:
		return b.lowerStatement(s.Body, s.Label.Name)
	case *ast.ExpressionStatement:
		expr, err := b.lowerExpr(s.Expression)
		if err != nil {
			return err
		}
		if expr != nil {
			b.emit(genExprStmt(s.Span(), expr))
		}
		return nil
	case *ast.ReturnStatement:
		var val ast.Expression = genUndefined(s.Span())
		if s.Argument != nil {
			var err error
			val, err = b.lowerExpr(s.Argument)
			if err != nil {
				return err
			}
			if b.async {
				val = b.emitAwaitSuspend(s.Span(), val)
			}
		}
		b.emitDispatchReturn(s.Span(), val)
		dead := b.newState()
		b.setCurrent(dead)
		return nil
	case *ast.ThrowStatement:
		arg, err := b.lowerExpr(s.Argument)
		if err != nil {
			return err
		}
		b.emit(&ast.ThrowStatement{Base: s.Base, Argument: arg})
		dead := b.newState()
		b.setCurrent(dead)
		return nil
	case *ast.BreakStatement:
		target, err := b.findTarget(s.Label, false)
		if err != nil {
			return err
		}
		b.emitDispatchJump(s.Span(), target.breakState)
		dead := b.newState()
		b.setCurrent(dead)
		return nil
	case *ast.ContinueStatement:
		target, err := b.findTarget(s.Label, true)
		if err != nil {
			return err
		}
		b.emitDispatchJump(s.Span(), target.continueState)
		dead := b.newState()
		b.setCurrent(dead)
		return nil
	case *ast.IfStatement:
		test, err := b.lowerExpr(s.Test)
		if err != nil {
			return err
		}
		if !b.stmtSuspends(s.Consequent) && !b.stmtSuspends(s.Alternate) && !containsBreakOrContinue(s) {
			b.emit(&ast.IfStatement{Base: s.Base, Test: test, Consequent: s.Consequent, Alternate: s.Alternate})
			return nil
		}
		consState := b.newState()
		altState := b.newState()
		mergeState := b.newState()
		if s.Alternate == nil {
			b.emit(&ast.IfStatement{
				Base: s.Base, Test: test,
				Consequent: &ast.BlockStatement{Base: s.Base, Body: []ast.Statement{b.assignState(s.Span(), consState), &ast.ContinueStatement{Base: s.Base}}},
				Alternate:  &ast.BlockStatement{Base: s.Base, Body: []ast.Statement{b.assignState(s.Span(), mergeState), &ast.ContinueStatement{Base: s.Base}}},
			})
		} else {
			b.emit(&ast.IfStatement{
				Base: s.Base, Test: test,
				Consequent: &ast.BlockStatement{Base: s.Base, Body: []ast.Statement{b.assignState(s.Span(), consState), &ast.ContinueStatement{Base: s.Base}}},
				Alternate:  &ast.BlockStatement{Base: s.Base, Body: []ast.Statement{b.assignState(s.Span(), altState), &ast.ContinueStatement{Base: s.Base}}},
			})
		}
		b.setCurrent(consState)
		if err := b.lowerStatement(s.Consequent, ""); err != nil {
			return err
		}
		b.emitJump(s.Span(), mergeState)
		if s.Alternate != nil {
			b.setCurrent(altState)
			if err := b.lowerStatement(s.Alternate, ""); err != nil {
				return err
			}
			b.emitJump(s.Span(), mergeState)
		}
		b.setCurrent(mergeState)
		return nil
	case *ast.WhileStatement:
		testState := b.newState()
		bodyState := b.newState()
		endState := b.newState()
		b.emitJump(s.Span(), testState)

		b.setCurrent(testState)
		test, err := b.lowerExpr(s.Test)
		if err != nil {
			return err
		}
		b.emit(&ast.IfStatement{
			Base: s.Base, Test: test,
			Consequent: &ast.BlockStatement{Base: s.Base, Body: []ast.Statement{b.assignState(s.Span(), bodyState), &ast.ContinueStatement{Base: s.Base}}},
			Alternate:  &ast.BlockStatement{Base: s.Base, Body: []ast.Statement{b.assignState(s.Span(), endState), &ast.ContinueStatement{Base: s.Base}}},
		})

		b.setCurrent(bodyState)
		b.targets = append(b.targets, genLoopTarget{label: label, breakState: endState, continueState: testState})
		err = b.lowerStatement(s.Body, "")
		b.targets = b.targets[:len(b.targets)-1]
		if err != nil {
			return err
		}
		b.emitJump(s.Span(), testState)
		b.setCurrent(endState)
		return nil
	case *ast.DoWhileStatement:
		bodyState := b.newState()
		testState := b.newState()
		endState := b.newState()
		b.emitJump(s.Span(), bodyState)

		b.setCurrent(bodyState)
		b.targets = append(b.targets, genLoopTarget{label: label, breakState: endState, continueState: testState})
		err := b.lowerStatement(s.Body, "")
		b.targets = b.targets[:len(b.targets)-1]
		if err != nil {
			return err
		}
		b.emitJump(s.Span(), testState)

		b.setCurrent(testState)
		test, err := b.lowerExpr(s.Test)
		if err != nil {
			return err
		}
		b.emit(&ast.IfStatement{
			Base: s.Base, Test: test,
			Consequent: &ast.BlockStatement{Base: s.Base, Body: []ast.Statement{b.assignState(s.Span(), bodyState), &ast.ContinueStatement{Base: s.Base}}},
			Alternate:  &ast.BlockStatement{Base: s.Base, Body: []ast.Statement{b.assignState(s.Span(), endState), &ast.ContinueStatement{Base: s.Base}}},
		})
		b.setCurrent(endState)
		return nil
	case *ast.ForStatement:
		if s.InitExpression != nil {
			initExpr, err := b.lowerExpr(s.InitExpression)
			if err != nil {
				return err
			}
			b.emit(genExprStmt(s.Span(), initExpr))
		}
		testState := b.newState()
		bodyState := b.newState()
		updateState := b.newState()
		endState := b.newState()
		b.emitJump(s.Span(), testState)

		b.setCurrent(testState)
		if s.Test != nil {
			test, err := b.lowerExpr(s.Test)
			if err != nil {
				return err
			}
			b.emit(&ast.IfStatement{
				Base: s.Base, Test: test,
				Consequent: &ast.BlockStatement{Base: s.Base, Body: []ast.Statement{b.assignState(s.Span(), bodyState), &ast.ContinueStatement{Base: s.Base}}},
				Alternate:  &ast.BlockStatement{Base: s.Base, Body: []ast.Statement{b.assignState(s.Span(), endState), &ast.ContinueStatement{Base: s.Base}}},
			})
		} else {
			b.emitJump(s.Span(), bodyState)
		}

		b.setCurrent(bodyState)
		b.targets = append(b.targets, genLoopTarget{label: label, breakState: endState, continueState: updateState})
		err := b.lowerStatement(s.Body, "")
		b.targets = b.targets[:len(b.targets)-1]
		if err != nil {
			return err
		}
		b.emitJump(s.Span(), updateState)

		b.setCurrent(updateState)
		if s.Update != nil {
			upd, err := b.lowerExpr(s.Update)
			if err != nil {
				return err
			}
			b.emit(genExprStmt(s.Span(), upd))
		}
		b.emitJump(s.Span(), testState)
		b.setCurrent(endState)
		return nil
	case *ast.ForInStatement:
		if s.Of {
			return b.lowerForOf(s, label)
		}
		return b.lowerForIn(s, label)
	case *ast.SwitchStatement:
		return b.lowerSwitch(s, label)
	case *ast.TryStatement:
		return b.lowerTry(s)
	default:
		return fmt.Errorf("generator: unsupported statement %T", stmt)
	}
}

func (b *genBuilder) lowerForOf(s *ast.ForInStatement, label string) error {
	span := s.Span()
	rightExpr, err := b.lowerExpr(s.Right)
	if err != nil {
		return err
	}
	iterableTemp := b.newTemp("iterable")
	iterTemp := b.newTemp("iter")
	doneTemp := b.newTemp("done")
	stepTemp := b.newTemp("step")

	b.emit(
		genExprStmt(span, genAssign(span, b.ident(span, iterableTemp), rightExpr)),
		genExprStmt(span, genAssign(span, b.ident(span, doneTemp), &ast.BoolLiteral{Base: ast.Base{Range: span}, Value: false})),
	)
	if s.Await {
		// const fn = iterable[Symbol.asyncIterator] || iterable[Symbol.iterator]; iter = fn.call(iterable);
		fnTemp := b.newTemp("iterfn")
		asyncSym := genMember(span, b.ident(span, "Symbol"), "asyncIterator")
		syncSym := genMember(span, b.ident(span, "Symbol"), "iterator")
		getAsync := &ast.MemberExpression{Base: ast.Base{Range: span}, Object: b.ident(span, iterableTemp), Property: asyncSym, Computed: true}
		getSync := &ast.MemberExpression{Base: ast.Base{Range: span}, Object: b.ident(span, iterableTemp), Property: syncSym, Computed: true}
		b.emit(
			genExprStmt(span, genAssign(span, b.ident(span, fnTemp), genBin(span, lexer.Nullish, getAsync, getSync))),
			genExprStmt(span, genAssign(span, b.ident(span, iterTemp), genCall(span, genMember(span, b.ident(span, fnTemp), "call"), b.ident(span, iterableTemp)))),
		)
	} else {
		syncSym := genMember(span, b.ident(span, "Symbol"), "iterator")
		getIter := &ast.MemberExpression{Base: ast.Base{Range: span}, Object: b.ident(span, iterableTemp), Property: syncSym, Computed: true}
		b.emit(genExprStmt(span, genAssign(span, b.ident(span, iterTemp), genCall(span, getIter))))
	}

	// Wrap loop body with try/finally so abrupt exit closes iterator via .return().
	tryStart := b.newState()
	b.emitJump(span, tryStart)

	entryIdx := len(b.tries)
	b.tries = append(b.tries, genTryEntry{
		tryStart:     tryStart,
		catchStart:   -1,
		finallyStart: -1,
	})

	nextState := tryStart
	bodyState := b.newState()
	exitLoopState := b.newState()

	b.setCurrent(nextState)
	var stepVal ast.Expression = genCall(span, genMember(span, b.ident(span, iterTemp), "next"))
	if s.Await {
		stepVal = b.emitAwaitSuspend(span, stepVal)
	}
	b.emit(genExprStmt(span, genAssign(span, b.ident(span, stepTemp), stepVal)))
	b.emit(&ast.IfStatement{
		Base: ast.Base{Range: span},
		Test: genMember(span, b.ident(span, stepTemp), "done"),
		Consequent: &ast.BlockStatement{
			Base: ast.Base{Range: span},
			Body: []ast.Statement{
				genExprStmt(span, genAssign(span, b.ident(span, doneTemp), &ast.BoolLiteral{Base: ast.Base{Range: span}, Value: true})),
				b.assignState(span, exitLoopState),
				&ast.ContinueStatement{Base: ast.Base{Range: span}},
			},
		},
	})
	var valExpr ast.Expression = genMember(span, b.ident(span, stepTemp), "value")
	if s.Await {
		// Wait: for-await over sync iterator of promises must await step.value!
		// Awaiting an already-resolved value is a no-op microtask, matching ECMA-262 AsyncFromSyncIterator.
		valExpr = b.emitAwaitSuspend(span, valExpr)
	}
	b.emit(genExprStmt(span, genAssign(span, s.LeftExpression, valExpr)))
	b.emitJump(span, bodyState)

	b.setCurrent(bodyState)
	b.targets = append(b.targets, genLoopTarget{label: label, breakState: exitLoopState, continueState: nextState})
	err = b.lowerStatement(s.Body, "")
	b.targets = b.targets[:len(b.targets)-1]
	if err != nil {
		return err
	}
	b.emitJump(span, nextState)

	// Normal exit from try jumps to finally.
	b.setCurrent(exitLoopState)
	tryEnd := b.newState()
	finallyStart := tryEnd
	b.emit(genExprStmt(span, genAssign(span, b.ident(span, b.abruptTypeName), genInt(span, 0))))
	b.emitJump(span, finallyStart)

	b.setCurrent(finallyStart)
	retFnTemp := b.newTemp("closefn")
	b.emit(&ast.IfStatement{
		Base: ast.Base{Range: span},
		Test: &ast.UnaryExpression{Base: ast.Base{Range: span}, Operator: lexer.Bang, Argument: b.ident(span, doneTemp)},
		Consequent: &ast.BlockStatement{
			Base: ast.Base{Range: span},
			Body: []ast.Statement{
				genExprStmt(span, genAssign(span, b.ident(span, retFnTemp), genMember(span, b.ident(span, iterTemp), "return"))),
			},
		},
	})
	closeCheck := &ast.BinaryExpression{
		Base: ast.Base{Range: span}, Operator: lexer.AndAnd,
		Left: &ast.UnaryExpression{Base: ast.Base{Range: span}, Operator: lexer.Bang, Argument: b.ident(span, doneTemp)},
		Right: genBin(span, lexer.StrictEqual,
			&ast.UnaryExpression{Base: ast.Base{Range: span}, Operator: lexer.Typeof, Argument: b.ident(span, retFnTemp)},
			&ast.StringLiteral{Base: ast.Base{Range: span}, Value: "function"},
		),
	}
	if s.Await {
		closeBody := b.newState()
		closeAfter := b.newState()
		b.emit(&ast.IfStatement{
			Base: ast.Base{Range: span}, Test: closeCheck,
			Consequent: &ast.BlockStatement{Base: ast.Base{Range: span}, Body: []ast.Statement{b.assignState(span, closeBody), &ast.ContinueStatement{Base: ast.Base{Range: span}}}},
			Alternate:  &ast.BlockStatement{Base: ast.Base{Range: span}, Body: []ast.Statement{b.assignState(span, closeAfter), &ast.ContinueStatement{Base: ast.Base{Range: span}}}},
		})
		b.setCurrent(closeBody)
		b.emitAwaitSuspend(span, genCall(span, genMember(span, b.ident(span, retFnTemp), "call"), b.ident(span, iterTemp)))
		b.emitJump(span, closeAfter)
		b.setCurrent(closeAfter)
	} else {
		b.emit(&ast.IfStatement{
			Base: ast.Base{Range: span}, Test: closeCheck,
			Consequent: genExprStmt(span, genCall(span, genMember(span, b.ident(span, retFnTemp), "call"), b.ident(span, iterTemp))),
		})
	}
	afterFinally := b.newState()
	b.tries[entryIdx].tryEnd = tryEnd
	b.tries[entryIdx].finallyStart = finallyStart
	b.tries[entryIdx].afterFinally = afterFinally

	b.emitFinallyEnd(span, afterFinally)
	b.setCurrent(afterFinally)
	return nil
}

func (b *genBuilder) lowerForIn(s *ast.ForInStatement, label string) error {
	span := s.Span()
	rightExpr, err := b.lowerExpr(s.Right)
	if err != nil {
		return err
	}
	keysTemp := b.newTemp("keys")
	idxTemp := b.newTemp("idx")
	kName := b.prefix + "k"

	b.emit(
		genExprStmt(span, genAssign(span, b.ident(span, keysTemp), &ast.ArrayLiteral{Base: ast.Base{Range: span}})),
		genExprStmt(span, genAssign(span, b.ident(span, idxTemp), genInt(span, 0))),
		&ast.ForInStatement{
			Base: ast.Base{Range: span},
			LeftDeclaration: &ast.VariableDeclaration{
				Base: ast.Base{Range: span}, Kind: ast.VariableConst,
				Declarations: []*ast.VariableDeclarator{{Base: ast.Base{Range: span}, Name: b.ident(span, kName)}},
			},
			Right: rightExpr,
			Body:  genExprStmt(span, genCall(span, genMember(span, b.ident(span, keysTemp), "push"), b.ident(span, kName))),
		},
	)

	testState := b.newState()
	bodyState := b.newState()
	endState := b.newState()
	b.emitJump(span, testState)

	b.setCurrent(testState)
	b.emit(&ast.IfStatement{
		Base: ast.Base{Range: span},
		Test: genBin(span, lexer.Less, b.ident(span, idxTemp), genMember(span, b.ident(span, keysTemp), "length")),
		Consequent: &ast.BlockStatement{
			Base: ast.Base{Range: span},
			Body: []ast.Statement{
				genExprStmt(span, genAssign(span, s.LeftExpression, &ast.MemberExpression{
					Base: ast.Base{Range: span}, Object: b.ident(span, keysTemp), Property: b.ident(span, idxTemp), Computed: true,
				})),
				genExprStmt(span, genAssign(span, b.ident(span, idxTemp), genBin(span, lexer.Plus, b.ident(span, idxTemp), genInt(span, 1)))),
				b.assignState(span, bodyState),
				&ast.ContinueStatement{Base: ast.Base{Range: span}},
			},
		},
		Alternate: &ast.BlockStatement{
			Base: ast.Base{Range: span},
			Body: []ast.Statement{
				b.assignState(span, endState),
				&ast.ContinueStatement{Base: ast.Base{Range: span}},
			},
		},
	})

	b.setCurrent(bodyState)
	b.targets = append(b.targets, genLoopTarget{label: label, breakState: endState, continueState: testState})
	err = b.lowerStatement(s.Body, "")
	b.targets = b.targets[:len(b.targets)-1]
	if err != nil {
		return err
	}
	b.emitJump(span, testState)
	b.setCurrent(endState)
	return nil
}

func (b *genBuilder) lowerSwitch(s *ast.SwitchStatement, label string) error {
	span := s.Span()
	disc, err := b.lowerExpr(s.Discriminant)
	if err != nil {
		return err
	}
	discTemp := b.newTemp("sw")
	b.emit(genExprStmt(span, genAssign(span, b.ident(span, discTemp), disc)))

	bodyStates := make([]int, len(s.Cases))
	defaultIdx := -1
	for i, c := range s.Cases {
		bodyStates[i] = b.newState()
		if c.Test == nil {
			defaultIdx = i
		}
	}
	endState := b.newState()

	// Evaluate case tests sequentially (supports yield/await in case tests!).
	for i, c := range s.Cases {
		if c.Test == nil {
			continue
		}
		testVal, err := b.lowerExpr(c.Test)
		if err != nil {
			return err
		}
		nextTest := b.newState()
		b.emit(&ast.IfStatement{
			Base: ast.Base{Range: c.Span()},
			Test: genBin(c.Span(), lexer.StrictEqual, b.ident(c.Span(), discTemp), testVal),
			Consequent: &ast.BlockStatement{
				Base: ast.Base{Range: c.Span()},
				Body: []ast.Statement{b.assignState(c.Span(), bodyStates[i]), &ast.ContinueStatement{Base: ast.Base{Range: c.Span()}}},
			},
			Alternate: &ast.BlockStatement{
				Base: ast.Base{Range: c.Span()},
				Body: []ast.Statement{b.assignState(c.Span(), nextTest), &ast.ContinueStatement{Base: ast.Base{Range: c.Span()}}},
			},
		})
		b.setCurrent(nextTest)
	}
	if defaultIdx >= 0 {
		b.emitJump(span, bodyStates[defaultIdx])
	} else {
		b.emitJump(span, endState)
	}

	b.targets = append(b.targets, genLoopTarget{label: label, breakState: endState, continueState: -1})
	for i, c := range s.Cases {
		b.setCurrent(bodyStates[i])
		if err := b.lowerStatementList(c.Consequent); err != nil {
			b.targets = b.targets[:len(b.targets)-1]
			return err
		}
		if i+1 < len(s.Cases) {
			b.emitJump(c.Span(), bodyStates[i+1])
		} else {
			b.emitJump(c.Span(), endState)
		}
	}
	b.targets = b.targets[:len(b.targets)-1]
	b.setCurrent(endState)
	return nil
}

func (b *genBuilder) lowerTry(s *ast.TryStatement) error {
	span := s.Span()
	tryStart := b.newState()
	b.emitJump(span, tryStart)

	entryIdx := len(b.tries)
	b.tries = append(b.tries, genTryEntry{
		tryStart:     tryStart,
		catchStart:   -1,
		finallyStart: -1,
	})

	b.setCurrent(tryStart)
	if err := b.lowerStatementList(s.Body.Body); err != nil {
		return err
	}
	// Save the block that finishes `try` so we can patch its exit jump once we
	// know finallyStart / afterFinally.
	tryExitBlock := b.current
	tryEnd := b.newState()

	catchStart := -1
	catchEnd := -1
	catchVar := ""
	var catchExitBlock *genBlock
	if s.Handler != nil {
		catchStart = tryEnd
		if s.Handler.Parameter != nil {
			catchVar = s.Handler.Parameter.Name
		}
		b.setCurrent(catchStart)
		if err := b.lowerStatementList(s.Handler.Body.Body); err != nil {
			return err
		}
		catchExitBlock = b.current
		catchEnd = b.newState()
	}

	finallyStart := -1
	var afterFinally int
	if s.Finalizer != nil {
		if catchStart >= 0 {
			finallyStart = catchEnd
		} else {
			finallyStart = tryEnd
		}
		// Patch normal exits of try and catch to jump to finallyStart with abruptType=0.
		tryExitBlock.stmts = append(tryExitBlock.stmts,
			genExprStmt(span, genAssign(span, b.ident(span, b.abruptTypeName), genInt(span, 0))),
			b.assignState(span, finallyStart),
			&ast.ContinueStatement{Base: ast.Base{Range: span}},
		)
		if catchExitBlock != nil {
			catchExitBlock.stmts = append(catchExitBlock.stmts,
				genExprStmt(span, genAssign(span, b.ident(span, b.abruptTypeName), genInt(span, 0))),
				b.assignState(span, finallyStart),
				&ast.ContinueStatement{Base: ast.Base{Range: span}},
			)
		}

		b.setCurrent(finallyStart)
		if err := b.lowerStatementList(s.Finalizer.Body); err != nil {
			return err
		}
		afterFinally = b.newState()
		b.emitFinallyEnd(span, afterFinally)
	} else {
		if catchStart >= 0 {
			afterFinally = catchEnd
		} else {
			afterFinally = tryEnd
		}
		tryExitBlock.stmts = append(tryExitBlock.stmts,
			b.assignState(span, afterFinally),
			&ast.ContinueStatement{Base: ast.Base{Range: span}},
		)
		if catchExitBlock != nil {
			catchExitBlock.stmts = append(catchExitBlock.stmts,
				b.assignState(span, afterFinally),
				&ast.ContinueStatement{Base: ast.Base{Range: span}},
			)
		}
	}

	b.tries[entryIdx] = genTryEntry{
		tryStart:     tryStart,
		tryEnd:       tryEnd,
		catchStart:   catchStart,
		catchEnd:     catchEnd,
		catchVar:     catchVar,
		finallyStart: finallyStart,
		afterFinally: afterFinally,
	}
	b.setCurrent(afterFinally)
	return nil
}

func (b *genBuilder) emitFinallyEnd(span lexer.Span, afterFinally int) {
	abruptType := b.ident(span, b.abruptTypeName)
	abruptVal := b.ident(span, b.abruptValName)
	abruptTgt := b.ident(span, b.abruptTgtName)
	eTmp := b.prefix + "fe"
	vTmp := b.prefix + "fv"
	tTmp := b.prefix + "ft"

	b.emit(
		&ast.IfStatement{
			Base: ast.Base{Range: span},
			Test: genBin(span, lexer.StrictEqual, abruptType, genInt(span, 1)),
			Consequent: &ast.BlockStatement{
				Base: ast.Base{Range: span},
				Body: []ast.Statement{
					genVar(span, ast.VariableConst, eTmp, abruptVal),
					genExprStmt(span, genAssign(span, abruptType, genInt(span, 0))),
					genExprStmt(span, genAssign(span, abruptVal, genUndefined(span))),
					b.assignState(span, afterFinally),
					&ast.ThrowStatement{Base: ast.Base{Range: span}, Argument: b.ident(span, eTmp)},
				},
			},
		},
		&ast.IfStatement{
			Base: ast.Base{Range: span},
			Test: genBin(span, lexer.StrictEqual, abruptType, genInt(span, 2)),
			Consequent: &ast.BlockStatement{
				Base: ast.Base{Range: span},
				Body: []ast.Statement{
					genVar(span, ast.VariableConst, vTmp, abruptVal),
					genExprStmt(span, genAssign(span, abruptType, genInt(span, 0))),
					genExprStmt(span, genAssign(span, abruptVal, genUndefined(span))),
					b.assignState(span, afterFinally),
					&ast.IfStatement{
						Base:       ast.Base{Range: span},
						Test:       genCall(span, b.ident(span, b.prefix+"dispatchReturn"), b.ident(span, vTmp)),
						Consequent: &ast.ContinueStatement{Base: ast.Base{Range: span}},
					},
					genReturn(span, genResult(span, b.ident(span, vTmp), true)),
				},
			},
		},
		&ast.IfStatement{
			Base: ast.Base{Range: span},
			Test: genBin(span, lexer.StrictEqual, abruptType, genInt(span, 3)),
			Consequent: &ast.BlockStatement{
				Base: ast.Base{Range: span},
				Body: []ast.Statement{
					genVar(span, ast.VariableConst, tTmp, abruptTgt),
					genExprStmt(span, genAssign(span, abruptType, genInt(span, 0))),
					genExprStmt(span, genAssign(span, abruptTgt, genInt(span, -1))),
					b.assignState(span, afterFinally),
					genExprStmt(span, genCall(span, b.ident(span, b.prefix+"dispatchJump"), b.ident(span, tTmp))),
					&ast.ContinueStatement{Base: ast.Base{Range: span}},
				},
			},
		},
		b.assignState(span, afterFinally),
		&ast.ContinueStatement{Base: ast.Base{Range: span}},
	)
}

func (b *genBuilder) findTarget(label *ast.Identifier, isContinue bool) (genLoopTarget, error) {
	for i := len(b.targets) - 1; i >= 0; i-- {
		t := b.targets[i]
		if label != nil {
			if t.label != label.Name {
				continue
			}
			if isContinue && t.continueState < 0 {
				return genLoopTarget{}, fmt.Errorf("continue label %q does not target a loop", label.Name)
			}
			return t, nil
		}
		if isContinue && t.continueState < 0 {
			continue
		}
		return t, nil
	}
	if isContinue {
		return genLoopTarget{}, fmt.Errorf("illegal continue statement in generator")
	}
	return genLoopTarget{}, fmt.Errorf("illegal break statement in generator")
}

func (b *genBuilder) lowerExpr(expr ast.Expression) (ast.Expression, error) {
	if expr == nil || !b.exprSuspends(expr) {
		return expr, nil
	}
	span := expr.Span()
	switch e := expr.(type) {
	case *ast.AwaitExpression:
		arg, err := b.lowerExpr(e.Argument)
		if err != nil {
			return nil, err
		}
		return b.emitAwaitSuspend(span, arg), nil

	case *ast.YieldExpression:
		var arg ast.Expression = genUndefined(span)
		if e.Argument != nil {
			var err error
			arg, err = b.lowerExpr(e.Argument)
			if err != nil {
				return nil, err
			}
		}
		if e.Delegate {
			return b.lowerYieldDelegate(span, arg)
		}
		if b.async {
			// Async generator yields the awaited value!
			arg = b.emitAwaitSuspend(span, arg)
		}
		resumeState := b.newState()
		b.emit(
			b.assignState(span, resumeState),
			genReturn(span, genResult(span, arg, false)),
		)
		b.setCurrent(resumeState)
		b.emitResumeCheck(span)
		resTemp := b.newTemp("y")
		b.emit(genExprStmt(span, genAssign(span, b.ident(span, resTemp), b.ident(span, b.sentName))))
		return b.ident(span, resTemp), nil

	case *ast.SequenceExpression:
		var last ast.Expression
		for _, sub := range e.Expressions {
			var err error
			last, err = b.lowerExpr(sub)
			if err != nil {
				return nil, err
			}
			if sub != e.Expressions[len(e.Expressions)-1] && last != nil {
				b.emit(genExprStmt(sub.Span(), last))
			}
		}
		return last, nil

	case *ast.UnaryExpression:
		arg, err := b.lowerExpr(e.Argument)
		if err != nil {
			return nil, err
		}
		return &ast.UnaryExpression{Base: e.Base, Operator: e.Operator, Argument: arg}, nil

	case *ast.UpdateExpression:
		arg, err := b.lowerExpr(e.Argument)
		if err != nil {
			return nil, err
		}
		return &ast.UpdateExpression{Base: e.Base, Operator: e.Operator, Argument: arg, Prefix: e.Prefix}, nil

	case *ast.BinaryExpression:
		if e.Operator == lexer.AndAnd || e.Operator == lexer.OrOr || e.Operator == lexer.Nullish {
			if !b.exprSuspends(e.Right) {
				l, err := b.lowerExpr(e.Left)
				if err != nil {
					return nil, err
				}
				return &ast.BinaryExpression{Base: e.Base, Operator: e.Operator, Left: l, Right: e.Right}, nil
			}
			l, err := b.lowerExpr(e.Left)
			if err != nil {
				return nil, err
			}
			resTemp := b.newTemp("sc")
			b.emit(genExprStmt(span, genAssign(span, b.ident(span, resTemp), l)))
			rhsState := b.newState()
			mergeState := b.newState()
			var cond ast.Expression
			switch e.Operator {
			case lexer.AndAnd:
				cond = b.ident(span, resTemp)
			case lexer.OrOr:
				cond = &ast.UnaryExpression{Base: ast.Base{Range: span}, Operator: lexer.Bang, Argument: b.ident(span, resTemp)}
			case lexer.Nullish:
				cond = genBin(span, lexer.OrOr,
					genBin(span, lexer.StrictEqual, b.ident(span, resTemp), &ast.NullLiteral{Base: ast.Base{Range: span}}),
					genBin(span, lexer.StrictEqual, b.ident(span, resTemp), genUndefined(span)),
				)
			}
			b.emit(&ast.IfStatement{
				Base: ast.Base{Range: span}, Test: cond,
				Consequent: &ast.BlockStatement{Base: ast.Base{Range: span}, Body: []ast.Statement{b.assignState(span, rhsState), &ast.ContinueStatement{Base: ast.Base{Range: span}}}},
				Alternate:  &ast.BlockStatement{Base: ast.Base{Range: span}, Body: []ast.Statement{b.assignState(span, mergeState), &ast.ContinueStatement{Base: ast.Base{Range: span}}}},
			})
			b.setCurrent(rhsState)
			r, err := b.lowerExpr(e.Right)
			if err != nil {
				return nil, err
			}
			b.emit(genExprStmt(span, genAssign(span, b.ident(span, resTemp), r)))
			b.emitJump(span, mergeState)
			b.setCurrent(mergeState)
			return b.ident(span, resTemp), nil
		}
		l, err := b.lowerExpr(e.Left)
		if err != nil {
			return nil, err
		}
		if b.exprSuspends(e.Right) {
			l = b.spill(e.Left.Span(), l)
		}
		r, err := b.lowerExpr(e.Right)
		if err != nil {
			return nil, err
		}
		return &ast.BinaryExpression{Base: e.Base, Operator: e.Operator, Left: l, Right: r}, nil

	case *ast.ConditionalExpression:
		test, err := b.lowerExpr(e.Test)
		if err != nil {
			return nil, err
		}
		if !b.exprSuspends(e.Consequent) && !b.exprSuspends(e.Alternate) {
			return &ast.ConditionalExpression{Base: e.Base, Test: test, Consequent: e.Consequent, Alternate: e.Alternate}, nil
		}
		resTemp := b.newTemp("cond")
		consState := b.newState()
		altState := b.newState()
		mergeState := b.newState()
		b.emit(&ast.IfStatement{
			Base: ast.Base{Range: span}, Test: test,
			Consequent: &ast.BlockStatement{Base: ast.Base{Range: span}, Body: []ast.Statement{b.assignState(span, consState), &ast.ContinueStatement{Base: ast.Base{Range: span}}}},
			Alternate:  &ast.BlockStatement{Base: ast.Base{Range: span}, Body: []ast.Statement{b.assignState(span, altState), &ast.ContinueStatement{Base: ast.Base{Range: span}}}},
		})
		b.setCurrent(consState)
		cVal, err := b.lowerExpr(e.Consequent)
		if err != nil {
			return nil, err
		}
		b.emit(genExprStmt(span, genAssign(span, b.ident(span, resTemp), cVal)))
		b.emitJump(span, mergeState)

		b.setCurrent(altState)
		aVal, err := b.lowerExpr(e.Alternate)
		if err != nil {
			return nil, err
		}
		b.emit(genExprStmt(span, genAssign(span, b.ident(span, resTemp), aVal)))
		b.emitJump(span, mergeState)

		b.setCurrent(mergeState)
		return b.ident(span, resTemp), nil

	case *ast.AssignmentExpression:
		left := e.Left
		if mem, ok := left.(*ast.MemberExpression); ok {
			obj, err := b.lowerExpr(mem.Object)
			if err != nil {
				return nil, err
			}
			if b.exprSuspends(e.Right) || (mem.Computed && b.exprSuspends(mem.Property)) {
				obj = b.spill(mem.Object.Span(), obj)
			}
			prop := mem.Property
			if mem.Computed {
				prop, err = b.lowerExpr(mem.Property)
				if err != nil {
					return nil, err
				}
				if b.exprSuspends(e.Right) {
					prop = b.spill(mem.Property.Span(), prop)
				}
			}
			left = &ast.MemberExpression{Base: mem.Base, Object: obj, Property: prop, Computed: mem.Computed, Optional: mem.Optional}
		}
		if e.Operator != lexer.Assign && b.exprSuspends(e.Right) {
			if e.Operator == lexer.AndAndAssign || e.Operator == lexer.OrOrAssign || e.Operator == lexer.NullishAssign {
				cur := b.spill(span, left)
				resTemp := b.newTemp("la")
				b.emit(genExprStmt(span, genAssign(span, b.ident(span, resTemp), cur)))
				rhsState := b.newState()
				mergeState := b.newState()
				var cond ast.Expression
				switch e.Operator {
				case lexer.AndAndAssign:
					cond = cur
				case lexer.OrOrAssign:
					cond = &ast.UnaryExpression{Base: ast.Base{Range: span}, Operator: lexer.Bang, Argument: cur}
				case lexer.NullishAssign:
					cond = genBin(span, lexer.OrOr,
						genBin(span, lexer.StrictEqual, cur, &ast.NullLiteral{Base: ast.Base{Range: span}}),
						genBin(span, lexer.StrictEqual, cur, genUndefined(span)),
					)
				}
				b.emit(&ast.IfStatement{
					Base: ast.Base{Range: span}, Test: cond,
					Consequent: &ast.BlockStatement{Base: ast.Base{Range: span}, Body: []ast.Statement{b.assignState(span, rhsState), &ast.ContinueStatement{Base: ast.Base{Range: span}}}},
					Alternate:  &ast.BlockStatement{Base: ast.Base{Range: span}, Body: []ast.Statement{b.assignState(span, mergeState), &ast.ContinueStatement{Base: ast.Base{Range: span}}}},
				})
				b.setCurrent(rhsState)
				r, err := b.lowerExpr(e.Right)
				if err != nil {
					return nil, err
				}
				b.emit(genExprStmt(span, genAssign(span, b.ident(span, resTemp), genAssign(span, left, r))))
				b.emitJump(span, mergeState)
				b.setCurrent(mergeState)
				return b.ident(span, resTemp), nil
			}
			oldVal := b.spill(span, left)
			r, err := b.lowerExpr(e.Right)
			if err != nil {
				return nil, err
			}
			binOp := compoundAssignToBinaryOp(e.Operator)
			return genAssign(span, left, genBin(span, binOp, oldVal, r)), nil
		}
		r, err := b.lowerExpr(e.Right)
		if err != nil {
			return nil, err
		}
		return &ast.AssignmentExpression{Base: e.Base, Operator: e.Operator, Left: left, Right: r}, nil

	case *ast.MemberExpression:
		obj, err := b.lowerExpr(e.Object)
		if err != nil {
			return nil, err
		}
		prop := e.Property
		if e.Computed && b.exprSuspends(e.Property) {
			obj = b.spill(e.Object.Span(), obj)
			prop, err = b.lowerExpr(e.Property)
			if err != nil {
				return nil, err
			}
		}
		return &ast.MemberExpression{Base: e.Base, Object: obj, Property: prop, Computed: e.Computed, Optional: e.Optional}, nil

	case *ast.CallExpression:
		anyArgSuspends := false
		for _, a := range e.Arguments {
			if b.exprSuspends(a) {
				anyArgSuspends = true
				break
			}
		}
		var callee ast.Expression
		if mem, ok := e.Callee.(*ast.MemberExpression); ok && anyArgSuspends {
			obj, err := b.lowerExpr(mem.Object)
			if err != nil {
				return nil, err
			}
			obj = b.spill(mem.Object.Span(), obj)
			prop := mem.Property
			if mem.Computed {
				prop, err = b.lowerExpr(mem.Property)
				if err != nil {
					return nil, err
				}
				prop = b.spill(mem.Property.Span(), prop)
			}
			callee = &ast.MemberExpression{Base: mem.Base, Object: obj, Property: prop, Computed: mem.Computed, Optional: mem.Optional}
		} else {
			var err error
			callee, err = b.lowerExpr(e.Callee)
			if err != nil {
				return nil, err
			}
			if anyArgSuspends {
				callee = b.spill(e.Callee.Span(), callee)
			}
		}
		args := make([]ast.Expression, len(e.Arguments))
		for i, a := range e.Arguments {
			val, err := b.lowerExpr(a)
			if err != nil {
				return nil, err
			}
			if b.sliceSuspends(e.Arguments[i+1:]) {
				val = b.spill(a.Span(), val)
			}
			args[i] = val
		}
		return &ast.CallExpression{Base: e.Base, Callee: callee, Arguments: args, Optional: e.Optional}, nil

	case *ast.NewExpression:
		anyArgSuspends := b.sliceSuspends(e.Arguments)
		callee, err := b.lowerExpr(e.Callee)
		if err != nil {
			return nil, err
		}
		if anyArgSuspends {
			callee = b.spill(e.Callee.Span(), callee)
		}
		args := make([]ast.Expression, len(e.Arguments))
		for i, a := range e.Arguments {
			val, err := b.lowerExpr(a)
			if err != nil {
				return nil, err
			}
			if b.sliceSuspends(e.Arguments[i+1:]) {
				val = b.spill(a.Span(), val)
			}
			args[i] = val
		}
		return &ast.NewExpression{Base: e.Base, Callee: callee, Arguments: args}, nil

	case *ast.ArrayLiteral:
		elems := make([]ast.Expression, len(e.Elements))
		for i, el := range e.Elements {
			if el == nil {
				continue
			}
			val, err := b.lowerExpr(el)
			if err != nil {
				return nil, err
			}
			if b.sliceSuspends(e.Elements[i+1:]) {
				if sp, ok := val.(*ast.SpreadElement); ok {
					val = &ast.SpreadElement{Base: sp.Base, Argument: b.spill(sp.Argument.Span(), sp.Argument)}
				} else {
					val = b.spill(el.Span(), val)
				}
			}
			elems[i] = val
		}
		return &ast.ArrayLiteral{Base: e.Base, Elements: elems}, nil

	case *ast.SpreadElement:
		arg, err := b.lowerExpr(e.Argument)
		if err != nil {
			return nil, err
		}
		return &ast.SpreadElement{Base: e.Base, Argument: arg}, nil

	case *ast.ObjectLiteral:
		props := make([]*ast.ObjectProperty, len(e.Properties))
		for i, p := range e.Properties {
			laterSuspends := false
			for _, rem := range e.Properties[i+1:] {
				if b.exprSuspends(rem.KeyExpression) || b.exprSuspends(rem.Value) {
					laterSuspends = true
					break
				}
			}
			keyExpr := p.KeyExpression
			if p.Computed {
				var err error
				keyExpr, err = b.lowerExpr(p.KeyExpression)
				if err != nil {
					return nil, err
				}
				if b.exprSuspends(p.Value) || laterSuspends {
					keyExpr = b.spill(p.KeyExpression.Span(), keyExpr)
				}
			}
			val, err := b.lowerExpr(p.Value)
			if err != nil {
				return nil, err
			}
			if laterSuspends {
				val = b.spill(p.Value.Span(), val)
			}
			props[i] = &ast.ObjectProperty{
				Base: p.Base, Key: p.Key, KeyExpression: keyExpr, Value: val,
				Computed: p.Computed, Spread: p.Spread, Accessor: p.Accessor,
			}
		}
		return &ast.ObjectLiteral{Base: e.Base, Properties: props}, nil

	case *ast.TemplateLiteral:
		exprs := make([]ast.Expression, len(e.Expressions))
		for i, sub := range e.Expressions {
			val, err := b.lowerExpr(sub)
			if err != nil {
				return nil, err
			}
			if b.sliceSuspends(e.Expressions[i+1:]) {
				val = b.spill(sub.Span(), val)
			}
			exprs[i] = val
		}
		return &ast.TemplateLiteral{Base: e.Base, Quasis: e.Quasis, Expressions: exprs}, nil

	case *ast.DynamicImportExpression:
		src, err := b.lowerExpr(e.Source)
		if err != nil {
			return nil, err
		}
		return &ast.DynamicImportExpression{Base: e.Base, Source: src}, nil

	default:
		return expr, nil
	}
}

func (b *genBuilder) lowerYieldDelegate(span lexer.Span, iterable ast.Expression) (ast.Expression, error) {
	b.usesDelegate = true
	if !b.async {
		// Sync yield*: attach sub-iterator to __delegate and let the step loop drive it.
		resumeState := b.newState()
		syncSym := genMember(span, b.ident(span, "Symbol"), "iterator")
		getIter := &ast.MemberExpression{Base: ast.Base{Range: span}, Object: iterable, Property: syncSym, Computed: true}
		b.emit(
			genExprStmt(span, genAssign(span, b.ident(span, b.delegateName), genCall(span, getIter))),
			genExprStmt(span, genAssign(span, b.ident(span, b.delegateNext), genInt(span, resumeState))),
			genExprStmt(span, genAssign(span, b.ident(span, b.modeName), genInt(span, 0))),
			genExprStmt(span, genAssign(span, b.ident(span, b.sentName), genUndefined(span))),
			&ast.ContinueStatement{Base: ast.Base{Range: span}},
		)
		b.setCurrent(resumeState)
		resTemp := b.newTemp("yd")
		b.emit(genExprStmt(span, genAssign(span, b.ident(span, resTemp), b.ident(span, b.sentName))))
		return b.ident(span, resTemp), nil
	}

	// Async yield*: lower directly into an explicit state-machine loop using emitAwaitSuspend!
	iterableTemp := b.newTemp("ydObj")
	iterTemp := b.newTemp("ydIt")
	fnTemp := b.newTemp("ydFn")
	stepTemp := b.newTemp("ydStep")
	resTemp := b.newTemp("ydRes")
	mTemp := b.newTemp("ydM")
	aTemp := b.newTemp("ydA")

	asyncSym := genMember(span, b.ident(span, "Symbol"), "asyncIterator")
	syncSym := genMember(span, b.ident(span, "Symbol"), "iterator")
	getAsync := &ast.MemberExpression{Base: ast.Base{Range: span}, Object: b.ident(span, iterableTemp), Property: asyncSym, Computed: true}
	getSync := &ast.MemberExpression{Base: ast.Base{Range: span}, Object: b.ident(span, iterableTemp), Property: syncSym, Computed: true}

	b.emit(
		genExprStmt(span, genAssign(span, b.ident(span, iterableTemp), iterable)),
		genExprStmt(span, genAssign(span, b.ident(span, fnTemp), genBin(span, lexer.Nullish, getAsync, getSync))),
		genExprStmt(span, genAssign(span, b.ident(span, iterTemp), genCall(span, genMember(span, b.ident(span, fnTemp), "call"), b.ident(span, iterableTemp)))),
		genExprStmt(span, genAssign(span, b.ident(span, mTemp), genInt(span, 0))),
		genExprStmt(span, genAssign(span, b.ident(span, aTemp), genUndefined(span))),
	)

	loopState := b.newState()
	throwState := b.newState()
	retState := b.newState()
	nextState := b.newState()
	checkStepState := b.newState()
	yieldValState := b.newState()
	doneState := b.newState()

	b.emitJump(span, loopState)

	// Dispatch based on mTemp (0=next, 1=throw, 2=return)
	b.setCurrent(loopState)
	b.emit(
		&ast.IfStatement{
			Base:       ast.Base{Range: span},
			Test:       genBin(span, lexer.StrictEqual, b.ident(span, mTemp), genInt(span, 1)),
			Consequent: &ast.BlockStatement{Base: ast.Base{Range: span}, Body: []ast.Statement{b.assignState(span, throwState), &ast.ContinueStatement{Base: ast.Base{Range: span}}}},
		},
		&ast.IfStatement{
			Base:       ast.Base{Range: span},
			Test:       genBin(span, lexer.StrictEqual, b.ident(span, mTemp), genInt(span, 2)),
			Consequent: &ast.BlockStatement{Base: ast.Base{Range: span}, Body: []ast.Statement{b.assignState(span, retState), &ast.ContinueStatement{Base: ast.Base{Range: span}}}},
		},
	)
	b.emitJump(span, nextState)

	// next branch
	b.setCurrent(nextState)
	stepVal := b.emitAwaitSuspend(span, genCall(span, genMember(span, b.ident(span, iterTemp), "next"), b.ident(span, aTemp)))
	b.emit(genExprStmt(span, genAssign(span, b.ident(span, stepTemp), stepVal)))
	b.emitJump(span, checkStepState)

	// throw branch
	b.setCurrent(throwState)
	throwFn := b.newTemp("ydThrow")
	retCloseFn := b.newTemp("ydRetClose")
	b.emit(
		genExprStmt(span, genAssign(span, b.ident(span, throwFn), genMember(span, b.ident(span, iterTemp), "throw"))),
	)
	hasThrowState := b.newState()
	noThrowState := b.newState()
	b.emit(&ast.IfStatement{
		Base:       ast.Base{Range: span},
		Test:       genBin(span, lexer.StrictEqual, &ast.UnaryExpression{Base: ast.Base{Range: span}, Operator: lexer.Typeof, Argument: b.ident(span, throwFn)}, &ast.StringLiteral{Base: ast.Base{Range: span}, Value: "function"}),
		Consequent: &ast.BlockStatement{Base: ast.Base{Range: span}, Body: []ast.Statement{b.assignState(span, hasThrowState), &ast.ContinueStatement{Base: ast.Base{Range: span}}}},
		Alternate:  &ast.BlockStatement{Base: ast.Base{Range: span}, Body: []ast.Statement{b.assignState(span, noThrowState), &ast.ContinueStatement{Base: ast.Base{Range: span}}}},
	})
	b.setCurrent(hasThrowState)
	tStep := b.emitAwaitSuspend(span, genCall(span, genMember(span, b.ident(span, throwFn), "call"), b.ident(span, iterTemp), b.ident(span, aTemp)))
	b.emit(genExprStmt(span, genAssign(span, b.ident(span, stepTemp), tStep)))
	b.emitJump(span, checkStepState)

	b.setCurrent(noThrowState)
	b.emit(genExprStmt(span, genAssign(span, b.ident(span, retCloseFn), genMember(span, b.ident(span, iterTemp), "return"))))
	closeBeforeThrow := b.newState()
	throwNoMethod := b.newState()
	b.emit(&ast.IfStatement{
		Base:       ast.Base{Range: span},
		Test:       genBin(span, lexer.StrictEqual, &ast.UnaryExpression{Base: ast.Base{Range: span}, Operator: lexer.Typeof, Argument: b.ident(span, retCloseFn)}, &ast.StringLiteral{Base: ast.Base{Range: span}, Value: "function"}),
		Consequent: &ast.BlockStatement{Base: ast.Base{Range: span}, Body: []ast.Statement{b.assignState(span, closeBeforeThrow), &ast.ContinueStatement{Base: ast.Base{Range: span}}}},
		Alternate:  &ast.BlockStatement{Base: ast.Base{Range: span}, Body: []ast.Statement{b.assignState(span, throwNoMethod), &ast.ContinueStatement{Base: ast.Base{Range: span}}}},
	})
	b.setCurrent(closeBeforeThrow)
	b.emitAwaitSuspend(span, genCall(span, genMember(span, b.ident(span, retCloseFn), "call"), b.ident(span, iterTemp)))
	b.emitJump(span, throwNoMethod)
	b.setCurrent(throwNoMethod)
	b.emit(&ast.ThrowStatement{
		Base: ast.Base{Range: span},
		Argument: &ast.NewExpression{
			Base: ast.Base{Range: span}, Callee: b.ident(span, "TypeError"),
			Arguments: []ast.Expression{&ast.StringLiteral{Base: ast.Base{Range: span}, Value: "The iterator does not provide a 'throw' method"}},
		},
	})

	// return branch
	b.setCurrent(retState)
	retFn := b.newTemp("ydRet")
	b.emit(genExprStmt(span, genAssign(span, b.ident(span, retFn), genMember(span, b.ident(span, iterTemp), "return"))))
	hasRetState := b.newState()
	noRetState := b.newState()
	b.emit(&ast.IfStatement{
		Base:       ast.Base{Range: span},
		Test:       genBin(span, lexer.StrictEqual, &ast.UnaryExpression{Base: ast.Base{Range: span}, Operator: lexer.Typeof, Argument: b.ident(span, retFn)}, &ast.StringLiteral{Base: ast.Base{Range: span}, Value: "function"}),
		Consequent: &ast.BlockStatement{Base: ast.Base{Range: span}, Body: []ast.Statement{b.assignState(span, hasRetState), &ast.ContinueStatement{Base: ast.Base{Range: span}}}},
		Alternate:  &ast.BlockStatement{Base: ast.Base{Range: span}, Body: []ast.Statement{b.assignState(span, noRetState), &ast.ContinueStatement{Base: ast.Base{Range: span}}}},
	})
	b.setCurrent(noRetState)
	noRetVal := b.emitAwaitSuspend(span, b.ident(span, aTemp))
	b.emitDispatchReturn(span, noRetVal)

	b.setCurrent(hasRetState)
	rStep := b.emitAwaitSuspend(span, genCall(span, genMember(span, b.ident(span, retFn), "call"), b.ident(span, iterTemp), b.ident(span, aTemp)))
	b.emit(genExprStmt(span, genAssign(span, b.ident(span, stepTemp), rStep)))
	retDoneState := b.newState()
	b.emit(&ast.IfStatement{
		Base:       ast.Base{Range: span},
		Test:       genMember(span, b.ident(span, stepTemp), "done"),
		Consequent: &ast.BlockStatement{Base: ast.Base{Range: span}, Body: []ast.Statement{b.assignState(span, retDoneState), &ast.ContinueStatement{Base: ast.Base{Range: span}}}},
		Alternate:  &ast.BlockStatement{Base: ast.Base{Range: span}, Body: []ast.Statement{b.assignState(span, yieldValState), &ast.ContinueStatement{Base: ast.Base{Range: span}}}},
	})
	b.setCurrent(retDoneState)
	finalRetVal := b.emitAwaitSuspend(span, genMember(span, b.ident(span, stepTemp), "value"))
	b.emitDispatchReturn(span, finalRetVal)

	// checkStepState
	b.setCurrent(checkStepState)
	b.emit(&ast.IfStatement{
		Base: ast.Base{Range: span},
		Test: genMember(span, b.ident(span, stepTemp), "done"),
		Consequent: &ast.BlockStatement{
			Base: ast.Base{Range: span},
			Body: []ast.Statement{
				genExprStmt(span, genAssign(span, b.ident(span, resTemp), genMember(span, b.ident(span, stepTemp), "value"))),
				b.assignState(span, doneState),
				&ast.ContinueStatement{Base: ast.Base{Range: span}},
			},
		},
	})
	b.emitJump(span, yieldValState)

	// yieldValState: await step.value and yield it to caller
	b.setCurrent(yieldValState)
	awaitedVal := b.emitAwaitSuspend(span, genMember(span, b.ident(span, stepTemp), "value"))
	resumeAfterYield := b.newState()
	b.emit(
		b.assignState(span, resumeAfterYield),
		genReturn(span, genResult(span, awaitedVal, false)),
	)
	b.setCurrent(resumeAfterYield)
	b.emit(
		genExprStmt(span, genAssign(span, b.ident(span, mTemp), b.ident(span, b.modeName))),
		genExprStmt(span, genAssign(span, b.ident(span, aTemp), b.ident(span, b.sentName))),
		genExprStmt(span, genAssign(span, b.ident(span, b.modeName), genInt(span, 0))),
	)
	b.emitJump(span, loopState)

	b.setCurrent(doneState)
	return b.ident(span, resTemp), nil
}

func (b *genBuilder) spill(span lexer.Span, expr ast.Expression) ast.Expression {
	t := b.newTemp("sp")
	b.emit(genExprStmt(span, genAssign(span, b.ident(span, t), expr)))
	return b.ident(span, t)
}

func (b *genBuilder) sliceSuspends(exprs []ast.Expression) bool {
	for _, e := range exprs {
		if b.exprSuspends(e) {
			return true
		}
	}
	return false
}

func containsBreakOrContinue(stmt ast.Statement) bool {
	switch s := stmt.(type) {
	case nil:
		return false
	case *ast.BreakStatement, *ast.ContinueStatement:
		return true
	case *ast.BlockStatement:
		for _, c := range s.Body {
			if containsBreakOrContinue(c) {
				return true
			}
		}
	case *ast.IfStatement:
		return containsBreakOrContinue(s.Consequent) || containsBreakOrContinue(s.Alternate)
	case *ast.LabeledStatement:
		return containsBreakOrContinue(s.Body)
	case *ast.TryStatement:
		if containsBreakOrContinue(s.Body) {
			return true
		}
		if s.Handler != nil && containsBreakOrContinue(s.Handler.Body) {
			return true
		}
		if s.Finalizer != nil && containsBreakOrContinue(s.Finalizer) {
			return true
		}
	}
	return false
}

func compoundAssignToBinaryOp(op lexer.Kind) lexer.Kind {
	switch op {
	case lexer.PlusAssign:
		return lexer.Plus
	case lexer.MinusAssign:
		return lexer.Minus
	case lexer.StarAssign:
		return lexer.Star
	case lexer.SlashAssign:
		return lexer.Slash
	case lexer.PercentAssign:
		return lexer.Percent
	case lexer.StarStarAssign:
		return lexer.StarStar
	case lexer.AmpersandAssign:
		return lexer.Ampersand
	case lexer.PipeAssign:
		return lexer.Pipe
	case lexer.CaretAssign:
		return lexer.Caret
	case lexer.ShiftLeftAssign:
		return lexer.ShiftLeft
	case lexer.ShiftRightAssign:
		return lexer.ShiftRight
	case lexer.UnsignedShiftRightAssign:
		return lexer.UnsignedShiftRight
	default:
		return op
	}
}

// ---------- Assembly of Generator Closure & Iterator Object ----------

func (b *genBuilder) assemble() (*ast.BlockStatement, error) {
	span := b.span
	body := make([]ast.Statement, 0, 16+len(b.hoistedVars)+len(b.hoistedFuncs))

	if b.usesThis {
		body = append(body, genVar(span, ast.VariableConst, b.thisName, &ast.ThisExpression{Base: ast.Base{Range: span}}))
	}
	body = append(body,
		genVar(span, ast.VariableLet, b.stateName, genInt(span, 0)),
		genVar(span, ast.VariableLet, b.sentName, genUndefined(span)),
		genVar(span, ast.VariableLet, b.modeName, genInt(span, 0)),
	)
	if !b.async {
		body = append(body, genVar(span, ast.VariableLet, b.runningName, &ast.BoolLiteral{Base: ast.Base{Range: span}, Value: false}))
	}
	if len(b.tries) > 0 {
		body = append(body,
			genVar(span, ast.VariableLet, b.abruptTypeName, genInt(span, 0)),
			genVar(span, ast.VariableLet, b.abruptValName, genUndefined(span)),
			genVar(span, ast.VariableLet, b.abruptTgtName, genInt(span, -1)),
		)
	}
	if b.usesDelegate && !b.async {
		body = append(body,
			genVar(span, ast.VariableLet, b.delegateName, &ast.NullLiteral{Base: ast.Base{Range: span}}),
			genVar(span, ast.VariableLet, b.delegateNext, genInt(span, -1)),
		)
	}
	if b.async && b.usesAwait {
		body = append(body, genVar(span, ast.VariableConst, b.awaitTagName, &ast.ObjectLiteral{Base: ast.Base{Range: span}}))
	}
	for _, v := range b.hoistedVars {
		body = append(body, &ast.VariableDeclaration{
			Base: ast.Base{Range: span}, Kind: ast.VariableLet,
			Declarations: []*ast.VariableDeclarator{{Base: ast.Base{Range: span}, Name: b.ident(span, v)}},
		})
	}
	for _, fn := range b.hoistedFuncs {
		body = append(body, fn)
	}

	if len(b.tries) > 0 {
		body = append(body, b.buildDispatchThrowFunc(), b.buildDispatchReturnFunc(), b.buildDispatchJumpFunc())
	}

	stepFnName := b.prefix + "step"
	body = append(body, b.buildStepFunc(stepFnName))

	iteratorName := b.prefix + "iterator"
	iteratorIdent := b.ident(span, iteratorName)

	if !b.async {
		argName := b.prefix + "arg"
		argIdent := b.ident(span, argName)
		mkMethod := func(mode int) *ast.FunctionExpression {
			return &ast.FunctionExpression{
				Base:       ast.Base{Range: span},
				Parameters: []*ast.Identifier{argIdent},
				Body: &ast.BlockStatement{
					Base: ast.Base{Range: span},
					Body: []ast.Statement{genReturn(span, genCall(span, b.ident(span, stepFnName), genInt(span, mode), argIdent))},
				},
			}
		}
		iterObj := &ast.ObjectLiteral{
			Base: ast.Base{Range: span},
			Properties: []*ast.ObjectProperty{
				{Base: ast.Base{Range: span}, Key: "next", Value: mkMethod(0)},
				{Base: ast.Base{Range: span}, Key: "throw", Value: mkMethod(1)},
				{Base: ast.Base{Range: span}, Key: "return", Value: mkMethod(2)},
			},
		}
		selfIter := &ast.FunctionExpression{
			Base: ast.Base{Range: span},
			Body: &ast.BlockStatement{Base: ast.Base{Range: span}, Body: []ast.Statement{genReturn(span, &ast.ThisExpression{Base: ast.Base{Range: span}})}},
		}
		body = append(body,
			genVar(span, ast.VariableConst, iteratorName, iterObj),
			genExprStmt(span, genAssign(span, &ast.MemberExpression{
				Base: ast.Base{Range: span}, Object: iteratorIdent, Property: genMember(span, b.ident(span, "Symbol"), "iterator"), Computed: true,
			}, selfIter)),
			genReturn(span, iteratorIdent),
		)
	} else {
		driveFnName := b.prefix + "drive"
		enqueueFnName := b.prefix + "enqueue"
		body = append(body,
			genVar(span, ast.VariableLet, b.queueName, genCall(span, genMember(span, b.ident(span, "Promise"), "resolve"))),
			b.buildAsyncDriveFunc(driveFnName, stepFnName),
			b.buildAsyncEnqueueFunc(enqueueFnName, driveFnName),
		)
		argName := b.prefix + "arg"
		argIdent := b.ident(span, argName)
		mkMethod := func(mode int) *ast.FunctionExpression {
			return &ast.FunctionExpression{
				Base:       ast.Base{Range: span},
				Parameters: []*ast.Identifier{argIdent},
				Body: &ast.BlockStatement{
					Base: ast.Base{Range: span},
					Body: []ast.Statement{genReturn(span, genCall(span, b.ident(span, enqueueFnName), genInt(span, mode), argIdent))},
				},
			}
		}
		iterObj := &ast.ObjectLiteral{
			Base: ast.Base{Range: span},
			Properties: []*ast.ObjectProperty{
				{Base: ast.Base{Range: span}, Key: "next", Value: mkMethod(0)},
				{Base: ast.Base{Range: span}, Key: "throw", Value: mkMethod(1)},
				{Base: ast.Base{Range: span}, Key: "return", Value: mkMethod(2)},
			},
		}
		selfIter := &ast.FunctionExpression{
			Base: ast.Base{Range: span},
			Body: &ast.BlockStatement{Base: ast.Base{Range: span}, Body: []ast.Statement{genReturn(span, &ast.ThisExpression{Base: ast.Base{Range: span}})}},
		}
		body = append(body,
			genVar(span, ast.VariableConst, iteratorName, iterObj),
			genExprStmt(span, genAssign(span, &ast.MemberExpression{
				Base: ast.Base{Range: span}, Object: iteratorIdent, Property: genMember(span, b.ident(span, "Symbol"), "asyncIterator"), Computed: true,
			}, selfIter)),
			genReturn(span, iteratorIdent),
		)
	}

	return &ast.BlockStatement{Base: ast.Base{Range: span}, Body: body}, nil
}

func (b *genBuilder) buildDispatchThrowFunc() *ast.FunctionDeclaration {
	span := b.span
	errParam := b.ident(span, b.prefix+"err")
	st := b.ident(span, b.stateName)
	stmts := make([]ast.Statement, 0, len(b.tries)*2+2)

	for i := len(b.tries) - 1; i >= 0; i-- {
		t := b.tries[i]
		inTry := genBin(span, lexer.AndAnd, genBin(span, lexer.GreaterEqual, st, genInt(span, t.tryStart)), genBin(span, lexer.Less, st, genInt(span, t.tryEnd)))
		if t.catchStart >= 0 {
			cons := make([]ast.Statement, 0, 4)
			if t.catchVar != "" {
				cons = append(cons, genExprStmt(span, genAssign(span, b.ident(span, t.catchVar), errParam)))
			}
			cons = append(cons,
				genExprStmt(span, genAssign(span, b.ident(span, b.abruptTypeName), genInt(span, 0))),
				b.assignState(span, t.catchStart),
				genReturn(span, &ast.BoolLiteral{Base: ast.Base{Range: span}, Value: true}),
			)
			stmts = append(stmts, &ast.IfStatement{Base: ast.Base{Range: span}, Test: inTry, Consequent: &ast.BlockStatement{Base: ast.Base{Range: span}, Body: cons}})
		}
		if t.finallyStart >= 0 {
			cond := inTry
			if t.catchStart >= 0 {
				inCatch := genBin(span, lexer.AndAnd, genBin(span, lexer.GreaterEqual, st, genInt(span, t.catchStart)), genBin(span, lexer.Less, st, genInt(span, t.catchEnd)))
				cond = genBin(span, lexer.OrOr, inTry, inCatch)
			}
			stmts = append(stmts, &ast.IfStatement{
				Base: ast.Base{Range: span}, Test: cond,
				Consequent: &ast.BlockStatement{
					Base: ast.Base{Range: span},
					Body: []ast.Statement{
						genExprStmt(span, genAssign(span, b.ident(span, b.abruptTypeName), genInt(span, 1))),
						genExprStmt(span, genAssign(span, b.ident(span, b.abruptValName), errParam)),
						b.assignState(span, t.finallyStart),
						genReturn(span, &ast.BoolLiteral{Base: ast.Base{Range: span}, Value: true}),
					},
				},
			})
		}
	}
	stmts = append(stmts,
		b.assignState(span, -1),
		genReturn(span, &ast.BoolLiteral{Base: ast.Base{Range: span}, Value: false}),
	)
	return &ast.FunctionDeclaration{
		Base: ast.Base{Range: span}, Name: b.ident(span, b.prefix+"dispatchThrow"),
		Parameters: []*ast.Identifier{errParam},
		Body:       &ast.BlockStatement{Base: ast.Base{Range: span}, Body: stmts},
	}
}

func (b *genBuilder) buildDispatchReturnFunc() *ast.FunctionDeclaration {
	span := b.span
	valParam := b.ident(span, b.prefix+"val")
	st := b.ident(span, b.stateName)
	stmts := make([]ast.Statement, 0, len(b.tries)+2)

	for i := len(b.tries) - 1; i >= 0; i-- {
		t := b.tries[i]
		if t.finallyStart < 0 {
			continue
		}
		end := t.tryEnd
		if t.catchStart >= 0 {
			end = t.catchEnd
		}
		cond := genBin(span, lexer.AndAnd, genBin(span, lexer.GreaterEqual, st, genInt(span, t.tryStart)), genBin(span, lexer.Less, st, genInt(span, end)))
		stmts = append(stmts, &ast.IfStatement{
			Base: ast.Base{Range: span}, Test: cond,
			Consequent: &ast.BlockStatement{
				Base: ast.Base{Range: span},
				Body: []ast.Statement{
					genExprStmt(span, genAssign(span, b.ident(span, b.abruptTypeName), genInt(span, 2))),
					genExprStmt(span, genAssign(span, b.ident(span, b.abruptValName), valParam)),
					b.assignState(span, t.finallyStart),
					genReturn(span, &ast.BoolLiteral{Base: ast.Base{Range: span}, Value: true}),
				},
			},
		})
	}
	stmts = append(stmts,
		b.assignState(span, -1),
		genReturn(span, &ast.BoolLiteral{Base: ast.Base{Range: span}, Value: false}),
	)
	return &ast.FunctionDeclaration{
		Base: ast.Base{Range: span}, Name: b.ident(span, b.prefix+"dispatchReturn"),
		Parameters: []*ast.Identifier{valParam},
		Body:       &ast.BlockStatement{Base: ast.Base{Range: span}, Body: stmts},
	}
}

func (b *genBuilder) buildDispatchJumpFunc() *ast.FunctionDeclaration {
	span := b.span
	tgtParam := b.ident(span, b.prefix+"tgt")
	st := b.ident(span, b.stateName)
	stmts := make([]ast.Statement, 0, len(b.tries)+1)

	for i := len(b.tries) - 1; i >= 0; i-- {
		t := b.tries[i]
		if t.finallyStart < 0 {
			continue
		}
		end := t.tryEnd
		if t.catchStart >= 0 {
			end = t.catchEnd
		}
		inProtected := genBin(span, lexer.AndAnd, genBin(span, lexer.GreaterEqual, st, genInt(span, t.tryStart)), genBin(span, lexer.Less, st, genInt(span, end)))
		targetOutside := genBin(span, lexer.OrOr, genBin(span, lexer.Less, tgtParam, genInt(span, t.tryStart)), genBin(span, lexer.GreaterEqual, tgtParam, genInt(span, t.afterFinally)))
		stmts = append(stmts, &ast.IfStatement{
			Base: ast.Base{Range: span}, Test: genBin(span, lexer.AndAnd, inProtected, targetOutside),
			Consequent: &ast.BlockStatement{
				Base: ast.Base{Range: span},
				Body: []ast.Statement{
					genExprStmt(span, genAssign(span, b.ident(span, b.abruptTypeName), genInt(span, 3))),
					genExprStmt(span, genAssign(span, b.ident(span, b.abruptTgtName), tgtParam)),
					b.assignState(span, t.finallyStart),
					genReturn(span, genUndefined(span)),
				},
			},
		})
	}
	stmts = append(stmts, genExprStmt(span, genAssign(span, st, tgtParam)))
	return &ast.FunctionDeclaration{
		Base: ast.Base{Range: span}, Name: b.ident(span, b.prefix+"dispatchJump"),
		Parameters: []*ast.Identifier{tgtParam},
		Body:       &ast.BlockStatement{Base: ast.Base{Range: span}, Body: stmts},
	}
}

func (b *genBuilder) buildStepFunc(stepFnName string) *ast.FunctionDeclaration {
	span := b.span
	mParam := b.ident(span, b.prefix+"m")
	aParam := b.ident(span, b.prefix+"a")
	st := b.ident(span, b.stateName)
	mode := b.ident(span, b.modeName)
	sent := b.ident(span, b.sentName)

	cases := make([]*ast.SwitchCase, 0, len(b.blocks))
	for _, blk := range b.blocks {
		if len(blk.stmts) == 0 {
			continue
		}
		cases = append(cases, &ast.SwitchCase{
			Base: ast.Base{Range: span}, Test: genInt(span, blk.id), Consequent: blk.stmts,
		})
	}
	switchStmt := &ast.SwitchStatement{Base: ast.Base{Range: span}, Discriminant: st, Cases: cases}

	tryBody := make([]ast.Statement, 0, 2)
	if b.usesDelegate && !b.async {
		tryBody = append(tryBody, b.buildSyncDelegateDispatch())
	}
	tryBody = append(tryBody, switchStmt)

	catchParam := b.ident(span, b.prefix+"catchErr")
	catchStmts := make([]ast.Statement, 0, 3)
	if b.usesDelegate && !b.async {
		catchStmts = append(catchStmts, genExprStmt(span, genAssign(span, b.ident(span, b.delegateName), &ast.NullLiteral{Base: ast.Base{Range: span}})))
	}
	if len(b.tries) > 0 {
		catchStmts = append(catchStmts,
			&ast.IfStatement{
				Base:       ast.Base{Range: span},
				Test:       genCall(span, b.ident(span, b.prefix+"dispatchThrow"), catchParam),
				Consequent: &ast.ContinueStatement{Base: ast.Base{Range: span}},
			},
			&ast.ThrowStatement{Base: ast.Base{Range: span}, Argument: catchParam},
		)
	} else {
		catchStmts = append(catchStmts,
			b.assignState(span, -1),
			&ast.ThrowStatement{Base: ast.Base{Range: span}, Argument: catchParam},
		)
	}

	loopStmt := &ast.WhileStatement{
		Base: ast.Base{Range: span},
		Test: &ast.BoolLiteral{Base: ast.Base{Range: span}, Value: true},
		Body: &ast.BlockStatement{
			Base: ast.Base{Range: span},
			Body: []ast.Statement{
				&ast.TryStatement{
					Base:    ast.Base{Range: span},
					Body:    &ast.BlockStatement{Base: ast.Base{Range: span}, Body: tryBody},
					Handler: &ast.CatchClause{Base: ast.Base{Range: span}, Parameter: catchParam, Body: &ast.BlockStatement{Base: ast.Base{Range: span}, Body: catchStmts}},
				},
			},
		},
	}

	preStmts := make([]ast.Statement, 0, 8)
	if !b.async {
		preStmts = append(preStmts, &ast.IfStatement{
			Base: ast.Base{Range: span}, Test: b.ident(span, b.runningName),
			Consequent: &ast.ThrowStatement{
				Base: ast.Base{Range: span},
				Argument: &ast.NewExpression{
					Base: ast.Base{Range: span}, Callee: b.ident(span, "TypeError"),
					Arguments: []ast.Expression{&ast.StringLiteral{Base: ast.Base{Range: span}, Value: "Generator is already running"}},
				},
			},
		})
	}

	// Completed state (-1) handling
	preStmts = append(preStmts, &ast.IfStatement{
		Base: ast.Base{Range: span},
		Test: genBin(span, lexer.StrictEqual, st, genInt(span, -1)),
		Consequent: &ast.BlockStatement{
			Base: ast.Base{Range: span},
			Body: []ast.Statement{
				&ast.IfStatement{
					Base:       ast.Base{Range: span},
					Test:       genBin(span, lexer.StrictEqual, mParam, genInt(span, 1)),
					Consequent: &ast.ThrowStatement{Base: ast.Base{Range: span}, Argument: aParam},
				},
				&ast.IfStatement{
					Base:       ast.Base{Range: span},
					Test:       genBin(span, lexer.StrictEqual, mParam, genInt(span, 2)),
					Consequent: genReturn(span, genResult(span, aParam, true)),
				},
				genReturn(span, genResult(span, genUndefined(span), true)),
			},
		},
	})

	// SuspendedStart (state === 0) with throw or return completes immediately.
	preStmts = append(preStmts, &ast.IfStatement{
		Base: ast.Base{Range: span},
		Test: genBin(span, lexer.AndAnd, genBin(span, lexer.StrictEqual, st, genInt(span, 0)), genBin(span, lexer.StrictNotEqual, mParam, genInt(span, 0))),
		Consequent: &ast.BlockStatement{
			Base: ast.Base{Range: span},
			Body: []ast.Statement{
				b.assignState(span, -1),
				&ast.IfStatement{
					Base:       ast.Base{Range: span},
					Test:       genBin(span, lexer.StrictEqual, mParam, genInt(span, 1)),
					Consequent: &ast.ThrowStatement{Base: ast.Base{Range: span}, Argument: aParam},
				},
				genReturn(span, genResult(span, aParam, true)),
			},
		},
	})

	preStmts = append(preStmts,
		genExprStmt(span, genAssign(span, mode, mParam)),
		genExprStmt(span, genAssign(span, sent, aParam)),
	)

	if !b.async {
		preStmts = append(preStmts,
			genExprStmt(span, genAssign(span, b.ident(span, b.runningName), &ast.BoolLiteral{Base: ast.Base{Range: span}, Value: true})),
			&ast.TryStatement{
				Base:      ast.Base{Range: span},
				Body:      &ast.BlockStatement{Base: ast.Base{Range: span}, Body: []ast.Statement{loopStmt}},
				Finalizer: &ast.BlockStatement{Base: ast.Base{Range: span}, Body: []ast.Statement{genExprStmt(span, genAssign(span, b.ident(span, b.runningName), &ast.BoolLiteral{Base: ast.Base{Range: span}, Value: false}))}},
			},
		)
	} else {
		preStmts = append(preStmts, loopStmt)
	}

	return &ast.FunctionDeclaration{
		Base: ast.Base{Range: span}, Name: b.ident(span, stepFnName),
		Parameters: []*ast.Identifier{mParam, aParam},
		Body:       &ast.BlockStatement{Base: ast.Base{Range: span}, Body: preStmts},
	}
}

func (b *genBuilder) buildSyncDelegateDispatch() ast.Statement {
	span := b.span
	del := b.ident(span, b.delegateName)
	delNext := b.ident(span, b.delegateNext)
	mode := b.ident(span, b.modeName)
	sent := b.ident(span, b.sentName)
	stepVar := b.prefix + "ds"
	stepIdent := b.ident(span, stepVar)
	fnVar := b.prefix + "df"
	fnIdent := b.ident(span, fnVar)
	closeVar := b.prefix + "dc"
	closeIdent := b.ident(span, closeVar)
	savedDel := b.prefix + "dd"
	savedDelIdent := b.ident(span, savedDel)

	returnFinish := func(val ast.Expression) []ast.Statement {
		if len(b.tries) == 0 {
			return []ast.Statement{
				b.assignState(span, -1),
				genReturn(span, genResult(span, val, true)),
			}
		}
		return []ast.Statement{
			&ast.IfStatement{
				Base:       ast.Base{Range: span},
				Test:       genCall(span, b.ident(span, b.prefix+"dispatchReturn"), val),
				Consequent: &ast.ContinueStatement{Base: ast.Base{Range: span}},
			},
			genReturn(span, genResult(span, val, true)),
		}
	}

	throwBlock := &ast.BlockStatement{
		Base: ast.Base{Range: span},
		Body: []ast.Statement{
			genVar(span, ast.VariableConst, fnVar, genMember(span, del, "throw")),
			&ast.IfStatement{
				Base: ast.Base{Range: span},
				Test: genBin(span, lexer.StrictNotEqual, &ast.UnaryExpression{Base: ast.Base{Range: span}, Operator: lexer.Typeof, Argument: fnIdent}, &ast.StringLiteral{Base: ast.Base{Range: span}, Value: "function"}),
				Consequent: &ast.BlockStatement{
					Base: ast.Base{Range: span},
					Body: []ast.Statement{
						genVar(span, ast.VariableConst, savedDel, del),
						genVar(span, ast.VariableConst, closeVar, genMember(span, savedDelIdent, "return")),
						genExprStmt(span, genAssign(span, del, &ast.NullLiteral{Base: ast.Base{Range: span}})),
						&ast.IfStatement{
							Base:       ast.Base{Range: span},
							Test:       genBin(span, lexer.StrictEqual, &ast.UnaryExpression{Base: ast.Base{Range: span}, Operator: lexer.Typeof, Argument: closeIdent}, &ast.StringLiteral{Base: ast.Base{Range: span}, Value: "function"}),
							Consequent: genExprStmt(span, genCall(span, genMember(span, closeIdent, "call"), savedDelIdent)),
						},
						&ast.ThrowStatement{
							Base: ast.Base{Range: span},
							Argument: &ast.NewExpression{
								Base: ast.Base{Range: span}, Callee: b.ident(span, "TypeError"),
								Arguments: []ast.Expression{&ast.StringLiteral{Base: ast.Base{Range: span}, Value: "The iterator does not provide a 'throw' method"}},
							},
						},
					},
				},
			},
			genExprStmt(span, genAssign(span, mode, genInt(span, 0))),
			genExprStmt(span, genAssign(span, stepIdent, genCall(span, genMember(span, fnIdent, "call"), del, sent))),
		},
	}

	retBlock := &ast.BlockStatement{
		Base: ast.Base{Range: span},
		Body: []ast.Statement{
			genVar(span, ast.VariableConst, fnVar, genMember(span, del, "return")),
			&ast.IfStatement{
				Base: ast.Base{Range: span},
				Test: genBin(span, lexer.StrictNotEqual, &ast.UnaryExpression{Base: ast.Base{Range: span}, Operator: lexer.Typeof, Argument: fnIdent}, &ast.StringLiteral{Base: ast.Base{Range: span}, Value: "function"}),
				Consequent: &ast.BlockStatement{
					Base: ast.Base{Range: span},
					Body: append([]ast.Statement{
						genExprStmt(span, genAssign(span, del, &ast.NullLiteral{Base: ast.Base{Range: span}})),
						genExprStmt(span, genAssign(span, mode, genInt(span, 0))),
					}, returnFinish(sent)...),
				},
			},
			genExprStmt(span, genAssign(span, mode, genInt(span, 0))),
			genExprStmt(span, genAssign(span, stepIdent, genCall(span, genMember(span, fnIdent, "call"), del, sent))),
			&ast.IfStatement{
				Base: ast.Base{Range: span},
				Test: genMember(span, stepIdent, "done"),
				Consequent: &ast.BlockStatement{
					Base: ast.Base{Range: span},
					Body: append([]ast.Statement{
						genExprStmt(span, genAssign(span, del, &ast.NullLiteral{Base: ast.Base{Range: span}})),
					}, returnFinish(genMember(span, stepIdent, "value"))...),
				},
			},
			genReturn(span, genResult(span, genMember(span, stepIdent, "value"), false)),
		},
	}

	nextBlock := genExprStmt(span, genAssign(span, stepIdent, genCall(span, genMember(span, del, "next"), sent)))

	return &ast.IfStatement{
		Base: ast.Base{Range: span},
		Test: genBin(span, lexer.StrictNotEqual, del, &ast.NullLiteral{Base: ast.Base{Range: span}}),
		Consequent: &ast.BlockStatement{
			Base: ast.Base{Range: span},
			Body: []ast.Statement{
				genVar(span, ast.VariableLet, stepVar, genUndefined(span)),
				&ast.IfStatement{
					Base: ast.Base{Range: span}, Test: genBin(span, lexer.StrictEqual, mode, genInt(span, 1)), Consequent: throwBlock,
					Alternate: &ast.IfStatement{
						Base: ast.Base{Range: span}, Test: genBin(span, lexer.StrictEqual, mode, genInt(span, 2)), Consequent: retBlock,
						Alternate: nextBlock,
					},
				},
				&ast.IfStatement{
					Base: ast.Base{Range: span},
					Test: genMember(span, stepIdent, "done"),
					Consequent: &ast.BlockStatement{
						Base: ast.Base{Range: span},
						Body: []ast.Statement{
							genExprStmt(span, genAssign(span, del, &ast.NullLiteral{Base: ast.Base{Range: span}})),
							genExprStmt(span, genAssign(span, sent, genMember(span, stepIdent, "value"))),
							genExprStmt(span, genAssign(span, mode, genInt(span, 0))),
							genExprStmt(span, genAssign(span, b.ident(span, b.stateName), delNext)),
							&ast.ContinueStatement{Base: ast.Base{Range: span}},
						},
					},
					Alternate: genReturn(span, genResult(span, genMember(span, stepIdent, "value"), false)),
				},
			},
		},
	}
}

func (b *genBuilder) buildAsyncDriveFunc(driveFnName, stepFnName string) *ast.FunctionDeclaration {
	span := b.span
	mParam := b.ident(span, b.prefix+"dm")
	aParam := b.ident(span, b.prefix+"da")
	resParam := b.ident(span, b.prefix+"resolve")
	rejParam := b.ident(span, b.prefix+"reject")
	pumpName := b.prefix + "pump"
	pmParam := b.ident(span, b.prefix+"pm")
	paParam := b.ident(span, b.prefix+"pa")
	outVar := b.prefix + "out"
	outIdent := b.ident(span, outVar)
	errVar := b.ident(span, b.prefix+"pe")
	vParam := b.ident(span, b.prefix+"pv")
	eParam := b.ident(span, b.prefix+"perr")

	pumpBody := []ast.Statement{
		genVar(span, ast.VariableLet, outVar, genUndefined(span)),
		&ast.TryStatement{
			Base: ast.Base{Range: span},
			Body: &ast.BlockStatement{
				Base: ast.Base{Range: span},
				Body: []ast.Statement{genExprStmt(span, genAssign(span, outIdent, genCall(span, b.ident(span, stepFnName), pmParam, paParam)))},
			},
			Handler: &ast.CatchClause{
				Base: ast.Base{Range: span}, Parameter: errVar,
				Body: &ast.BlockStatement{
					Base: ast.Base{Range: span},
					Body: []ast.Statement{
						genExprStmt(span, genCall(span, rejParam, errVar)),
						genReturn(span, genUndefined(span)),
					},
				},
			},
		},
	}
	if b.usesAwait {
		pumpBody = append(pumpBody, &ast.IfStatement{
			Base: ast.Base{Range: span},
			Test: genBin(span, lexer.AndAnd, outIdent, genBin(span, lexer.StrictEqual, genMember(span, outIdent, "__await"), b.ident(span, b.awaitTagName))),
			Consequent: &ast.BlockStatement{
				Base: ast.Base{Range: span},
				Body: []ast.Statement{
					genExprStmt(span, genCall(span, genMember(span, genCall(span, genMember(span, b.ident(span, "Promise"), "resolve"), genMember(span, outIdent, "value")), "then"),
						&ast.ArrowFunctionExpression{
							Base: ast.Base{Range: span}, Parameters: []*ast.Identifier{vParam},
							Expression: genCall(span, b.ident(span, pumpName), genInt(span, 0), vParam),
						},
						&ast.ArrowFunctionExpression{
							Base: ast.Base{Range: span}, Parameters: []*ast.Identifier{eParam},
							Expression: genCall(span, b.ident(span, pumpName), genInt(span, 1), eParam),
						},
					)),
					genReturn(span, genUndefined(span)),
				},
			},
		})
	}
	pumpBody = append(pumpBody, genExprStmt(span, genCall(span, resParam, outIdent)))

	executor := &ast.ArrowFunctionExpression{
		Base:       ast.Base{Range: span},
		Parameters: []*ast.Identifier{resParam, rejParam},
		Body: &ast.BlockStatement{
			Base: ast.Base{Range: span},
			Body: []ast.Statement{
				&ast.FunctionDeclaration{
					Base: ast.Base{Range: span}, Name: b.ident(span, pumpName),
					Parameters: []*ast.Identifier{pmParam, paParam},
					Body:       &ast.BlockStatement{Base: ast.Base{Range: span}, Body: pumpBody},
				},
				genExprStmt(span, genCall(span, b.ident(span, pumpName), mParam, aParam)),
			},
		},
	}

	return &ast.FunctionDeclaration{
		Base: ast.Base{Range: span}, Name: b.ident(span, driveFnName),
		Parameters: []*ast.Identifier{mParam, aParam},
		Body: &ast.BlockStatement{
			Base: ast.Base{Range: span},
			Body: []ast.Statement{genReturn(span, &ast.NewExpression{Base: ast.Base{Range: span}, Callee: b.ident(span, "Promise"), Arguments: []ast.Expression{executor}})},
		},
	}
}

func (b *genBuilder) buildAsyncEnqueueFunc(enqueueFnName, driveFnName string) *ast.FunctionDeclaration {
	span := b.span
	mParam := b.ident(span, b.prefix+"qm")
	aParam := b.ident(span, b.prefix+"qa")
	pVar := b.prefix + "qp"
	pIdent := b.ident(span, pVar)
	queue := b.ident(span, b.queueName)
	noop := &ast.ArrowFunctionExpression{Base: ast.Base{Range: span}, Expression: genUndefined(span)}

	return &ast.FunctionDeclaration{
		Base: ast.Base{Range: span}, Name: b.ident(span, enqueueFnName),
		Parameters: []*ast.Identifier{mParam, aParam},
		Body: &ast.BlockStatement{
			Base: ast.Base{Range: span},
			Body: []ast.Statement{
				genVar(span, ast.VariableConst, pVar, genCall(span, genMember(span, queue, "then"),
					&ast.ArrowFunctionExpression{
						Base:       ast.Base{Range: span},
						Expression: genCall(span, b.ident(span, driveFnName), mParam, aParam),
					},
				)),
				genExprStmt(span, genAssign(span, queue, genCall(span, genMember(span, pIdent, "then"), noop, noop))),
				genReturn(span, pIdent),
			},
		},
	}
}

// ---------- AST Builders ----------

func genInt(span lexer.Span, v int) ast.Expression {
	if v < 0 {
		return &ast.UnaryExpression{
			Base: ast.Base{Range: span}, Operator: lexer.Minus,
			Argument: &ast.NumberLiteral{Base: ast.Base{Range: span}, Value: float64(-v)},
		}
	}
	return &ast.NumberLiteral{Base: ast.Base{Range: span}, Value: float64(v)}
}

func genUndefined(span lexer.Span) ast.Expression {
	return &ast.Identifier{Base: ast.Base{Range: span}, Name: "undefined"}
}

func genMember(span lexer.Span, obj ast.Expression, prop string) ast.Expression {
	return &ast.MemberExpression{
		Base: ast.Base{Range: span}, Object: obj,
		Property: &ast.Identifier{Base: ast.Base{Range: span}, Name: prop},
	}
}

func genCall(span lexer.Span, callee ast.Expression, args ...ast.Expression) ast.Expression {
	return &ast.CallExpression{Base: ast.Base{Range: span}, Callee: callee, Arguments: args}
}

func genAssign(span lexer.Span, left, right ast.Expression) ast.Expression {
	return &ast.AssignmentExpression{Base: ast.Base{Range: span}, Operator: lexer.Assign, Left: left, Right: right}
}

func genBin(span lexer.Span, op lexer.Kind, left, right ast.Expression) ast.Expression {
	return &ast.BinaryExpression{Base: ast.Base{Range: span}, Operator: op, Left: left, Right: right}
}

func genResult(span lexer.Span, value ast.Expression, done bool) ast.Expression {
	return &ast.ObjectLiteral{
		Base: ast.Base{Range: span},
		Properties: []*ast.ObjectProperty{
			{Base: ast.Base{Range: span}, Key: "value", Value: value},
			{Base: ast.Base{Range: span}, Key: "done", Value: &ast.BoolLiteral{Base: ast.Base{Range: span}, Value: done}},
		},
	}
}

func genReturn(span lexer.Span, value ast.Expression) ast.Statement {
	return &ast.ReturnStatement{Base: ast.Base{Range: span}, Argument: value}
}

func genExprStmt(span lexer.Span, expr ast.Expression) ast.Statement {
	return &ast.ExpressionStatement{Base: ast.Base{Range: span}, Expression: expr}
}

func genVar(span lexer.Span, kind ast.VariableKind, name string, init ast.Expression) ast.Statement {
	return &ast.VariableDeclaration{
		Base: ast.Base{Range: span}, Kind: kind,
		Declarations: []*ast.VariableDeclarator{{
			Base: ast.Base{Range: span}, Name: &ast.Identifier{Base: ast.Base{Range: span}, Name: name}, Init: init,
		}},
	}
}
