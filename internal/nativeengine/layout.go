package nativeengine

import (
	"fmt"
	"strings"
	"unicode"

	"github.com/JediWattson/gossamer/internal/browser"
	"github.com/JediWattson/gossamer/internal/dom"
	browserruntime "github.com/JediWattson/gossamer/internal/runtime"
	"github.com/JediWattson/gossamer/internal/runtime/memory"
)

const computedStylePseudoProperty = "\x00gossamer.computed.pseudo"

func validateComputedStylePseudo(pseudo string) bool {
	if pseudo == "" {
		return true
	}
	switch strings.ToLower(pseudo) {
	case ":before", ":after", ":first-line", ":first-letter":
		return true
	}
	if !strings.HasPrefix(pseudo, "::") || len(pseudo) <= 2 {
		return false
	}
	ident := pseudo[2:]
	switch strings.ToLower(ident) {
	case "part", "slotted":
		return false
	}
	for index, r := range ident {
		if index == 0 {
			if !(unicode.IsLetter(r) || r == '_' || r == '-') {
				return false
			}
			continue
		}
		if !(unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '-') {
			return false
		}
	}
	return true
}

func (realm *Realm) globalGetComputedStyle(context *browserruntime.TaskContext, _ memory.Value, arguments []memory.Value) (memory.Value, error) {
	handle, err := realm.unwrapNode(context, argument(arguments, 0))
	if err != nil {
		return memory.Value{}, err
	}
	metadata, err := realm.nodeMetadata(context, argument(arguments, 0))
	if err != nil {
		return memory.Value{}, err
	}
	if metadata.Type != browser.DOMElementNode {
		return memory.Value{}, fmt.Errorf("%w: getComputedStyle requires an Element", browserruntime.ErrOperandType)
	}
	pseudo := ""
	if len(arguments) > 1 && argument(arguments, 1).Kind() != memory.ValueNull && argument(arguments, 1).Kind() != memory.ValueUndefined {
		pseudo, err = stringArgument(context, arguments, 1)
		if err != nil {
			return memory.Value{}, err
		}
	}
	if !validateComputedStylePseudo(pseudo) {
		return memory.Value{}, fmt.Errorf("%w: invalid pseudo-element %q", browserruntime.ErrOperandType, pseudo)
	}
	host, ok := realm.host.(browser.DOMComputedStyleHost)
	if !ok {
		return memory.Value{}, fmt.Errorf("nativeengine: browser host does not expose computed style")
	}
	if _, err := host.ComputedStylePropertyNames(handle, pseudo); err != nil {
		return memory.Value{}, err
	}
	ref, err := realm.newHostWrapperLocked(context, memory.HostObject{
		Class: hostClassComputedStyle, Scope: uint64(handle.Document), Identity: uint64(handle.Node),
	}, realm.bindings.stylePrototype)
	if err != nil {
		return memory.Value{}, err
	}
	if err := defineData(context, ref, hostFacadeOwnerProperty, argument(arguments, 0), false, false, false); err != nil {
		return memory.Value{}, err
	}
	if pseudo != "" {
		pseudoValue, strErr := newString(context, pseudo)
		if strErr != nil {
			return memory.Value{}, strErr
		}
		if err := defineData(context, ref, computedStylePseudoProperty, pseudoValue, false, false, false); err != nil {
			return memory.Value{}, err
		}
	}
	return memory.RefValue(ref), nil
}

func (realm *Realm) computedStylePseudo(context *browserruntime.TaskContext, object memory.Ref) (string, error) {
	value, found, err := ownValue(context, object, computedStylePseudoProperty)
	if err != nil || !found || !value.IsRef() {
		return "", err
	}
	return context.DerefString(value.Ref())
}

func (realm *Realm) computedStyleCSSText(context *browserruntime.TaskContext, this memory.Value, _ []memory.Value) (memory.Value, error) {
	if _, _, _, err := realm.computedStyleOperands(context, this); err != nil {
		return memory.Value{}, err
	}
	return newString(context, "")
}

func (realm *Realm) computedStyleLength(context *browserruntime.TaskContext, this memory.Value, _ []memory.Value) (memory.Value, error) {
	handle, pseudo, host, err := realm.computedStyleOperands(context, this)
	if err != nil {
		return memory.Value{}, err
	}
	names, err := host.ComputedStylePropertyNames(handle, pseudo)
	return memory.NumberValue(float64(len(names))), err
}

func (realm *Realm) computedStyleGetPropertyValue(context *browserruntime.TaskContext, this memory.Value, arguments []memory.Value) (memory.Value, error) {
	handle, pseudo, host, err := realm.computedStyleOperands(context, this)
	if err != nil {
		return memory.Value{}, err
	}
	name, err := stringArgument(context, arguments, 0)
	if err != nil {
		return memory.Value{}, err
	}
	value, _, err := host.ComputedStyleProperty(handle, pseudo, name)
	if err != nil {
		return memory.Value{}, err
	}
	return newString(context, value)
}

func (realm *Realm) computedStyleGetPropertyPriority(context *browserruntime.TaskContext, this memory.Value, _ []memory.Value) (memory.Value, error) {
	if _, _, _, err := realm.computedStyleOperands(context, this); err != nil {
		return memory.Value{}, err
	}
	return newString(context, "")
}

func (realm *Realm) computedStyleItem(context *browserruntime.TaskContext, this memory.Value, arguments []memory.Value) (memory.Value, error) {
	handle, pseudo, host, err := realm.computedStyleOperands(context, this)
	if err != nil {
		return memory.Value{}, err
	}
	index, err := integerArgument(arguments, 0)
	if err != nil {
		return memory.Value{}, err
	}
	names, err := host.ComputedStylePropertyNames(handle, pseudo)
	if err != nil {
		return memory.Value{}, err
	}
	if index < 0 || index >= len(names) {
		return newString(context, "")
	}
	return newString(context, names[index])
}

func (realm *Realm) computedStyleOperands(context *browserruntime.TaskContext, this memory.Value) (browser.NodeHandle, string, browser.DOMComputedStyleHost, error) {
	if !this.IsRef() {
		return browser.NodeHandle{}, "", nil, fmt.Errorf("%w: invalid computed style receiver", browserruntime.ErrOperandType)
	}
	record, facade, err := realm.facadeRecord(context, this.Ref())
	if err != nil || !facade || record.Class != hostClassComputedStyle {
		return browser.NodeHandle{}, "", nil, fmt.Errorf("%w: invalid computed style receiver", browserruntime.ErrOperandType)
	}
	host, ok := realm.host.(browser.DOMComputedStyleHost)
	if !ok {
		return browser.NodeHandle{}, "", nil, fmt.Errorf("nativeengine: browser host does not expose computed style")
	}
	pseudo, err := realm.computedStylePseudo(context, this.Ref())
	if err != nil {
		return browser.NodeHandle{}, "", nil, err
	}
	return browser.NodeHandle{Document: browser.DocumentGeneration(record.Scope), Node: dom.NodeID(record.Identity)}, pseudo, host, nil
}

func (realm *Realm) elementGetBoundingClientRect(context *browserruntime.TaskContext, this memory.Value, _ []memory.Value) (memory.Value, error) {
	handle, host, err := realm.geometryOperands(context, this)
	if err != nil {
		return memory.Value{}, err
	}
	geometry, err := host.ElementGeometry(handle)
	if err != nil {
		return memory.Value{}, err
	}
	return realm.newDOMRect(context, geometry.Rect)
}

func (realm *Realm) elementGetClientRects(context *browserruntime.TaskContext, this memory.Value, _ []memory.Value) (memory.Value, error) {
	handle, host, err := realm.geometryOperands(context, this)
	if err != nil {
		return memory.Value{}, err
	}
	geometry, err := host.ElementGeometry(handle)
	if err != nil {
		return memory.Value{}, err
	}
	array, err := context.NewArray(uint32(len(geometry.ClientRects)))
	if err != nil {
		return memory.Value{}, err
	}
	for index, rect := range geometry.ClientRects {
		value, err := realm.newDOMRect(context, rect)
		if err != nil {
			return memory.Value{}, err
		}
		if err := context.SetArrayElement(array, uint32(index), value); err != nil {
			return memory.Value{}, err
		}
	}
	return memory.RefValue(array), nil
}

func (realm *Realm) elementGeometryValue(property string) browserruntime.NativeFunction {
	return func(context *browserruntime.TaskContext, this memory.Value, _ []memory.Value) (memory.Value, error) {
		handle, host, err := realm.geometryOperands(context, this)
		if err != nil {
			return memory.Value{}, err
		}
		geometry, err := host.ElementGeometry(handle)
		if err != nil {
			return memory.Value{}, err
		}
		values := map[string]float64{
			"clientWidth": geometry.ClientWidth, "clientHeight": geometry.ClientHeight,
			"offsetWidth": geometry.OffsetWidth, "offsetHeight": geometry.OffsetHeight,
			"scrollWidth": geometry.ScrollWidth, "scrollHeight": geometry.ScrollHeight,
			"scrollLeft": geometry.ScrollLeft, "scrollTop": geometry.ScrollTop,
		}
		return memory.NumberValue(values[property]), nil
	}
}

func (realm *Realm) elementScrollSet(vertical bool) browserruntime.NativeFunction {
	return func(context *browserruntime.TaskContext, this memory.Value, arguments []memory.Value) (memory.Value, error) {
		handle, host, err := realm.geometryOperands(context, this)
		if err != nil {
			return memory.Value{}, err
		}
		value := argument(arguments, 0)
		if value.Kind() != memory.ValueNumber {
			return memory.Value{}, fmt.Errorf("%w: scroll offset must be a Number", browserruntime.ErrOperandType)
		}
		geometry, err := host.ElementGeometry(handle)
		if err != nil {
			return memory.Value{}, err
		}
		x, y := geometry.ScrollLeft, geometry.ScrollTop
		if vertical {
			y = value.Number()
		} else {
			x = value.Number()
		}
		_, err = host.ScrollElement(handle, x, y)
		return memory.UndefinedValue(), err
	}
}

func (realm *Realm) elementScrollIntoView(context *browserruntime.TaskContext, this memory.Value, arguments []memory.Value) (memory.Value, error) {
	handle, host, err := realm.geometryOperands(context, this)
	if err != nil {
		return memory.Value{}, err
	}
	options, err := scrollIntoViewOptions(context, argument(arguments, 0))
	if err != nil {
		return memory.Value{}, err
	}
	_, err = host.ScrollIntoView(handle, options)
	return memory.UndefinedValue(), err
}

func scrollIntoViewOptions(context *browserruntime.TaskContext, value memory.Value) (browser.ScrollIntoViewOptions, error) {
	options := browser.DefaultScrollIntoViewOptions()
	if value.Kind() == memory.ValueUndefined {
		return options, nil
	}
	if value.IsRef() {
		kind, err := context.HeapKind(value.Ref())
		if err != nil {
			return options, err
		}
		if kind == memory.HeapObject {
			block, err := scrollAlignmentOption(context, value.Ref(), "block", options.Block)
			if err != nil {
				return options, err
			}
			inline, err := scrollAlignmentOption(context, value.Ref(), "inline", options.Inline)
			if err != nil {
				return options, err
			}
			options.Block, options.Inline = block, inline
			return options, nil
		}
	}
	if !truthy(value) {
		options.Block = browser.ScrollAlignEnd
	}
	return options, nil
}

func scrollAlignmentOption(context *browserruntime.TaskContext, object memory.Ref, name string, fallback browser.ScrollAlignment) (browser.ScrollAlignment, error) {
	key, err := context.NewString(name)
	if err != nil {
		return fallback, err
	}
	value, found, err := context.GetOwnProperty(object, key)
	if err != nil || !found || value.Kind() == memory.ValueUndefined {
		return fallback, err
	}
	keyword, err := valueString(context, value)
	if err != nil {
		return fallback, err
	}
	switch keyword {
	case "start":
		return browser.ScrollAlignStart, nil
	case "center":
		return browser.ScrollAlignCenter, nil
	case "end":
		return browser.ScrollAlignEnd, nil
	case "nearest":
		return browser.ScrollAlignNearest, nil
	default:
		return fallback, fmt.Errorf("%w: invalid scrollIntoView %s alignment %q", browserruntime.ErrOperandType, name, keyword)
	}
}

func (realm *Realm) windowGeometryValue(property string) browserruntime.NativeFunction {
	return func(_ *browserruntime.TaskContext, _ memory.Value, _ []memory.Value) (memory.Value, error) {
		host, ok := realm.host.(browser.DOMGeometryHost)
		if !ok {
			return memory.Value{}, fmt.Errorf("nativeengine: browser host does not expose viewport geometry")
		}
		geometry, err := host.ViewportGeometry()
		if err != nil {
			return memory.Value{}, err
		}
		values := map[string]float64{
			"innerWidth": geometry.InnerWidth, "innerHeight": geometry.InnerHeight,
			"devicePixelRatio": geometry.DevicePixelRatio,
			"scrollX":          geometry.ScrollX, "scrollY": geometry.ScrollY,
		}
		return memory.NumberValue(values[property]), nil
	}
}

func (realm *Realm) visualViewportConstant(val float64) browserruntime.NativeFunction {
	return func(_ *browserruntime.TaskContext, _ memory.Value, _ []memory.Value) (memory.Value, error) {
		return memory.NumberValue(val), nil
	}
}

func (realm *Realm) newVisualViewport(context *browserruntime.TaskContext) (memory.Ref, error) {
	object, err := context.NewHeapObject()
	if err != nil {
		return memory.Ref{}, err
	}
	for _, accessor := range []struct {
		name   string
		getter uint64
	}{
		{"width", nativeWindowInnerWidth},
		{"height", nativeWindowInnerHeight},
		{"offsetLeft", nativeVisualViewportZero},
		{"offsetTop", nativeVisualViewportZero},
		{"pageLeft", nativeWindowScrollX},
		{"pageTop", nativeWindowScrollY},
		{"scale", nativeVisualViewportScale},
	} {
		getter, err := realm.newAccessorFunction(context, "get "+accessor.name, accessor.getter, 0)
		if err != nil {
			return memory.Ref{}, err
		}
		if err := defineAccessor(context, object, accessor.name, memory.RefValue(getter), memory.UndefinedValue()); err != nil {
			return memory.Ref{}, err
		}
	}
	addListener, err := realm.newNativeFunction(context, "addEventListener", 2, nativeEventTargetAdd)
	if err != nil {
		return memory.Ref{}, err
	}
	removeListener, err := realm.newNativeFunction(context, "removeEventListener", 2, nativeEventTargetRemove)
	if err != nil {
		return memory.Ref{}, err
	}
	dispatch, err := realm.newNativeFunction(context, "dispatchEvent", 1, nativeEventTargetDispatch)
	if err != nil {
		return memory.Ref{}, err
	}
	for _, prop := range []struct {
		name  string
		value memory.Value
		write bool
	}{
		{"onresize", memory.NullValue(), true},
		{"onscroll", memory.NullValue(), true},
		{"onscrollend", memory.NullValue(), true},
		{"addEventListener", memory.RefValue(addListener), false},
		{"removeEventListener", memory.RefValue(removeListener), false},
		{"dispatchEvent", memory.RefValue(dispatch), false},
	} {
		if err := defineData(context, object, prop.name, prop.value, prop.write, true, true); err != nil {
			return memory.Ref{}, err
		}
	}
	return object, nil
}

func (realm *Realm) geometryOperands(context *browserruntime.TaskContext, this memory.Value) (browser.NodeHandle, browser.DOMGeometryHost, error) {
	handle, err := realm.unwrapNode(context, this)
	if err != nil {
		return browser.NodeHandle{}, nil, err
	}
	host, ok := realm.host.(browser.DOMGeometryHost)
	if !ok {
		return browser.NodeHandle{}, nil, fmt.Errorf("nativeengine: browser host does not expose geometry")
	}
	return handle, host, nil
}

func (realm *Realm) domRectConstructor(context *browserruntime.TaskContext, this memory.Value, arguments []memory.Value) (memory.Value, error) {
	if !this.IsRef() {
		return memory.Value{}, fmt.Errorf("%w: DOMRect constructor requires new", browserruntime.ErrOperandType)
	}
	rect := browser.DOMRect{}
	for index, dest := range []*float64{&rect.X, &rect.Y, &rect.Width, &rect.Height} {
		if index >= len(arguments) || arguments[index].Kind() == memory.ValueUndefined {
			continue
		}
		if arguments[index].Kind() == memory.ValueNumber {
			*dest = arguments[index].Number()
		}
	}
	if err := realm.initializeDOMRect(context, this.Ref(), rect); err != nil {
		return memory.Value{}, err
	}
	return memory.UndefinedValue(), nil
}

func (realm *Realm) newDOMRect(context *browserruntime.TaskContext, rect browser.DOMRect) (memory.Value, error) {
	object, err := context.NewHeapObject()
	if err != nil {
		return memory.Value{}, err
	}
	if err := context.SetPrototype(object, memory.RefValue(realm.bindings.domRectPrototype)); err != nil {
		return memory.Value{}, err
	}
	if err := realm.initializeDOMRect(context, object, rect); err != nil {
		return memory.Value{}, err
	}
	return memory.RefValue(object), nil
}

func (realm *Realm) initializeDOMRect(context *browserruntime.TaskContext, object memory.Ref, rect browser.DOMRect) error {
	left, right := rect.X, rect.X+rect.Width
	if left > right {
		left, right = right, left
	}
	top, bottom := rect.Y, rect.Y+rect.Height
	if top > bottom {
		top, bottom = bottom, top
	}
	for _, field := range []struct {
		name  string
		value float64
	}{
		{"x", rect.X}, {"y", rect.Y}, {"width", rect.Width}, {"height", rect.Height},
		{"top", top}, {"right", right}, {"bottom", bottom}, {"left", left},
	} {
		if err := defineData(context, object, field.name, memory.NumberValue(field.value), false, true, false); err != nil {
			return err
		}
	}
	return nil
}

func (realm *Realm) domRectToJSON(context *browserruntime.TaskContext, this memory.Value, _ []memory.Value) (memory.Value, error) {
	if !this.IsRef() {
		return memory.Value{}, fmt.Errorf("%w: invalid DOMRect receiver", browserruntime.ErrOperandType)
	}
	result, err := context.NewHeapObject()
	if err != nil {
		return memory.Value{}, err
	}
	for _, name := range []string{"x", "y", "width", "height", "top", "right", "bottom", "left"} {
		nameRef, err := context.NewString(name)
		if err != nil {
			return memory.Value{}, err
		}
		value, found, err := context.GetOwnProperty(this.Ref(), nameRef)
		if err != nil || !found {
			return memory.Value{}, fmt.Errorf("%w: invalid DOMRect receiver", browserruntime.ErrOperandType)
		}
		if err := defineData(context, result, name, value, true, true, true); err != nil {
			return memory.Value{}, err
		}
	}
	return memory.RefValue(result), nil
}
