package nativeengine

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/JediWattson/gossamer/internal/browser"
	"github.com/JediWattson/gossamer/internal/dom"
	browserruntime "github.com/JediWattson/gossamer/internal/runtime"
	"github.com/JediWattson/gossamer/internal/runtime/memory"
)

const (
	nativeElementFormOwner uint64 = 15_000 + iota
	nativeElementFormElements
	nativeElementSelectOptions
	nativeHTMLCollectionItem
	nativeHTMLCollectionNamedItem
	nativeHTMLFormElementReset
	nativeHTMLFormElementCheckValidity
	nativeHTMLFormElementReportValidity
	nativeHTMLFormElementSubmit
	nativeHTMLFormElementRequestSubmit
	nativeFormDataConstructor
	nativeFormDataAppend
	nativeFormDataDelete
	nativeFormDataGet
	nativeFormDataGetAll
	nativeFormDataHas
	nativeFormDataSet
	nativeFormDataKeys
	nativeFormDataValues
	nativeFormDataEntries
	nativeFormDataForEach
	nativeElementDefaultCheckedGet
	nativeElementDefaultCheckedSet
	nativeElementDefaultSelectedGet
	nativeElementDefaultSelectedSet
	nativeElementFormIndeterminateGet
	nativeElementFormIndeterminateSet
)

const (
	formCollectionOwnerProperty = "\x00gossamer.form-collection.owner"
	formDataEntriesProperty     = "\x00gossamer.form-data.entries"
	bindingFormDataPrototype    = "\x00gossamer.form-data.prototype"
	bindingFormDataConstructor  = "\x00gossamer.form-data.constructor"
)

func (realm *Realm) elementFormValueGet(context *browserruntime.TaskContext, this memory.Value, _ []memory.Value) (memory.Value, error) {
	handle, host, err := realm.formOperands(context, this)
	if err != nil {
		return memory.Value{}, err
	}
	value, err := host.FormValue(handle)
	if err != nil {
		return memory.Value{}, err
	}
	return newString(context, value)
}

func (realm *Realm) elementFormValueSet(context *browserruntime.TaskContext, this memory.Value, arguments []memory.Value) (memory.Value, error) {
	handle, host, err := realm.formOperands(context, this)
	if err != nil {
		return memory.Value{}, err
	}
	value, err := stringArgument(context, arguments, 0)
	if err != nil {
		return memory.Value{}, err
	}
	return memory.UndefinedValue(), host.SetFormValue(handle, value)
}

func (realm *Realm) elementFormCheckedGet(context *browserruntime.TaskContext, this memory.Value, _ []memory.Value) (memory.Value, error) {
	handle, host, err := realm.formOperands(context, this)
	if err != nil {
		return memory.Value{}, err
	}
	checked, err := host.FormChecked(handle)
	return memory.BoolValue(checked), err
}

func (realm *Realm) elementFormCheckedSet(context *browserruntime.TaskContext, this memory.Value, arguments []memory.Value) (memory.Value, error) {
	handle, host, err := realm.formOperands(context, this)
	if err != nil {
		return memory.Value{}, err
	}
	return memory.UndefinedValue(), host.SetFormChecked(handle, truthy(argument(arguments, 0)))
}

func (realm *Realm) elementFormIndeterminateGet(context *browserruntime.TaskContext, this memory.Value, _ []memory.Value) (memory.Value, error) {
	handle, host, err := realm.formOperands(context, this)
	if err != nil {
		return memory.Value{}, err
	}
	indeterminate, err := host.FormIndeterminate(handle)
	return memory.BoolValue(indeterminate), err
}

func (realm *Realm) elementFormIndeterminateSet(context *browserruntime.TaskContext, this memory.Value, arguments []memory.Value) (memory.Value, error) {
	handle, host, err := realm.formOperands(context, this)
	if err != nil {
		return memory.Value{}, err
	}
	return memory.UndefinedValue(), host.SetFormIndeterminate(handle, truthy(argument(arguments, 0)))
}

func (realm *Realm) elementFormSelectedGet(context *browserruntime.TaskContext, this memory.Value, _ []memory.Value) (memory.Value, error) {
	handle, host, err := realm.formOperands(context, this)
	if err != nil {
		return memory.Value{}, err
	}
	selected, err := host.FormSelected(handle)
	return memory.BoolValue(selected), err
}

func (realm *Realm) elementFormSelectedSet(context *browserruntime.TaskContext, this memory.Value, arguments []memory.Value) (memory.Value, error) {
	handle, host, err := realm.formOperands(context, this)
	if err != nil {
		return memory.Value{}, err
	}
	return memory.UndefinedValue(), host.SetFormSelected(handle, truthy(argument(arguments, 0)))
}

func (realm *Realm) elementFormSelectedIndexGet(context *browserruntime.TaskContext, this memory.Value, _ []memory.Value) (memory.Value, error) {
	handle, host, err := realm.formOperands(context, this)
	if err != nil {
		return memory.Value{}, err
	}
	index, err := host.FormSelectedIndex(handle)
	return memory.NumberValue(float64(index)), err
}

func (realm *Realm) elementFormSelectedIndexSet(context *browserruntime.TaskContext, this memory.Value, arguments []memory.Value) (memory.Value, error) {
	handle, host, err := realm.formOperands(context, this)
	if err != nil {
		return memory.Value{}, err
	}
	index, err := integerArgument(arguments, 0)
	if err != nil {
		return memory.Value{}, err
	}
	return memory.UndefinedValue(), host.SetFormSelectedIndex(handle, index)
}

func (realm *Realm) elementFormOwner(context *browserruntime.TaskContext, this memory.Value, _ []memory.Value) (memory.Value, error) {
	handle, host, err := realm.formOperands(context, this)
	if err != nil {
		return memory.Value{}, err
	}
	owner, found, err := host.FormOwner(handle)
	if err != nil || !found {
		return memory.NullValue(), err
	}
	return realm.wrappedNodeValue(context, owner)
}

func (realm *Realm) htmlFormReset(context *browserruntime.TaskContext, this memory.Value, _ []memory.Value) (memory.Value, error) {
	handle, host, err := realm.formOperands(context, this)
	if err != nil {
		return memory.Value{}, err
	}
	return memory.UndefinedValue(), host.ResetForm(handle)
}

func (realm *Realm) elementReflectedBoolean(attribute string, setter bool) browserruntime.NativeFunction {
	return func(context *browserruntime.TaskContext, this memory.Value, arguments []memory.Value) (memory.Value, error) {
		handle, err := realm.unwrapNode(context, this)
		if err != nil {
			return memory.Value{}, err
		}
		if !setter {
			_, found, err := realm.host.GetAttribute(handle, attribute)
			return memory.BoolValue(found), err
		}
		if truthy(argument(arguments, 0)) {
			return memory.UndefinedValue(), realm.host.SetAttribute(handle, attribute, "")
		}
		return memory.UndefinedValue(), realm.host.RemoveAttribute(handle, attribute)
	}
}

func (realm *Realm) elementFormCollection(kind dom.FormCollectionKind) browserruntime.NativeFunction {
	return func(context *browserruntime.TaskContext, this memory.Value, _ []memory.Value) (memory.Value, error) {
		handle, host, err := realm.formOperands(context, this)
		if err != nil {
			return memory.Value{}, err
		}
		key, err := newString(context, formCollectionCacheKey(handle, kind))
		if err != nil {
			return memory.Value{}, err
		}
		var collection memory.Ref
		if cached, found, cacheErr := context.MapGet(realm.bindings.collectionCache, key); cacheErr != nil {
			return memory.Value{}, cacheErr
		} else if found && cached.IsRef() {
			collection = cached.Ref()
		} else {
			collection, err = context.NewArray(0)
			if err != nil {
				return memory.Value{}, err
			}
			if err := context.SetPrototype(collection, memory.RefValue(realm.bindings.htmlCollectionPrototype)); err != nil {
				return memory.Value{}, err
			}
			class := hostClassFormElements
			if kind == dom.SelectOptionCollection {
				class = hostClassSelectOptions
			}
			record, err := context.NewHostObject(memory.HostObject{Class: class, Scope: uint64(handle.Document), Identity: uint64(handle.Node)})
			if err != nil {
				return memory.Value{}, err
			}
			if err := defineData(context, collection, hostRecordProperty, memory.RefValue(record), false, false, false); err != nil {
				return memory.Value{}, err
			}
			if err := defineData(context, collection, formCollectionOwnerProperty, this, false, false, false); err != nil {
				return memory.Value{}, err
			}
			if err := context.MapSet(realm.bindings.collectionCache, key, memory.RefValue(collection)); err != nil {
				return memory.Value{}, err
			}
		}
		handles, err := host.FormControlNodes(handle, kind)
		if err != nil {
			return memory.Value{}, err
		}
		if err := realm.replaceNodeArrayContents(context, collection, handles); err != nil {
			return memory.Value{}, err
		}
		return memory.RefValue(collection), nil
	}
}

func (realm *Realm) htmlCollectionNamedItem(context *browserruntime.TaskContext, this memory.Value, arguments []memory.Value) (memory.Value, error) {
	if !this.IsRef() {
		return memory.Value{}, fmt.Errorf("%w: invalid HTMLCollection receiver", browserruntime.ErrOperandType)
	}
	name, err := stringArgument(context, arguments, 0)
	if err != nil {
		return memory.Value{}, err
	}
	value, found, err := realm.formCollectionNamedProperty(context, this.Ref(), name)
	if err != nil || found {
		return value, err
	}
	return memory.NullValue(), nil
}

func (realm *Realm) htmlCollectionItem(context *browserruntime.TaskContext, this memory.Value, arguments []memory.Value) (memory.Value, error) {
	if !this.IsRef() {
		return memory.Value{}, fmt.Errorf("%w: invalid HTMLCollection receiver", browserruntime.ErrOperandType)
	}
	if _, found, err := realm.htmlCollectionRecord(context, this.Ref()); err != nil {
		return memory.Value{}, err
	} else if !found {
		return memory.Value{}, fmt.Errorf("%w: invalid HTMLCollection receiver", browserruntime.ErrOperandType)
	}
	index := 0
	var err error
	if len(arguments) != 0 {
		index, err = integerArgument(arguments, 0)
		if err != nil {
			return memory.Value{}, err
		}
	}
	if index < 0 || uint64(index) > uint64(^uint32(0)) {
		return memory.NullValue(), nil
	}
	value, found, err := context.ArrayElement(this.Ref(), uint32(index))
	if err != nil || found {
		return value, err
	}
	return memory.NullValue(), nil
}

func (realm *Realm) formCollectionNamedProperty(context *browserruntime.TaskContext, collection memory.Ref, name string) (memory.Value, bool, error) {
	if name == "" {
		return memory.Value{}, false, nil
	}
	record, found, err := realm.htmlCollectionRecord(context, collection)
	if err != nil || !found {
		return memory.Value{}, false, err
	}
	host, err := realm.elementHost()
	if err != nil {
		return memory.Value{}, false, err
	}
	var handles []browser.NodeHandle
	if record.Class == hostClassChildrenCollection {
		handle := browser.NodeHandle{Document: browser.DocumentGeneration(record.Scope), Node: dom.NodeID(record.Identity)}
		handles, err = host.ChildNodes(handle, true)
	} else {
		handle, kind, idErr := formCollectionIdentity(record)
		if idErr != nil {
			return memory.Value{}, false, idErr
		}
		handles, err = host.FormControlNodes(handle, kind)
	}
	if err != nil {
		return memory.Value{}, false, err
	}
	var named browser.NodeHandle
	for _, candidate := range handles {
		id, idFound, attrErr := realm.host.GetAttribute(candidate, "id")
		if attrErr != nil {
			return memory.Value{}, false, attrErr
		}
		if idFound && id == name {
			return realm.namedCollectionNodeValue(context, candidate)
		}
		if named == (browser.NodeHandle{}) {
			candidateName, nameFound, attrErr := realm.host.GetAttribute(candidate, "name")
			if attrErr != nil {
				return memory.Value{}, false, attrErr
			}
			if nameFound && candidateName == name {
				named = candidate
			}
		}
	}
	if named != (browser.NodeHandle{}) {
		return realm.namedCollectionNodeValue(context, named)
	}
	return memory.Value{}, false, nil
}

func (realm *Realm) namedCollectionNodeValue(context *browserruntime.TaskContext, handle browser.NodeHandle) (memory.Value, bool, error) {
	value, err := realm.wrappedNodeValue(context, handle)
	return value, err == nil, err
}

func (realm *Realm) htmlCollectionRecord(context *browserruntime.TaskContext, collection memory.Ref) (memory.HostObject, bool, error) {
	record, facade, err := realm.facadeRecord(context, collection)
	if err != nil || !facade {
		return memory.HostObject{}, false, err
	}
	if record.Class != hostClassFormElements && record.Class != hostClassSelectOptions && record.Class != hostClassChildrenCollection {
		return memory.HostObject{}, false, nil
	}
	return record, true, nil
}

func (realm *Realm) formCollectionRecord(context *browserruntime.TaskContext, collection memory.Ref) (memory.HostObject, bool, error) {
	record, facade, err := realm.facadeRecord(context, collection)
	if err != nil || !facade {
		return memory.HostObject{}, false, err
	}
	if record.Class != hostClassFormElements && record.Class != hostClassSelectOptions {
		return memory.HostObject{}, false, nil
	}
	return record, true, nil
}

func formCollectionIdentity(record memory.HostObject) (browser.NodeHandle, dom.FormCollectionKind, error) {
	kind := dom.FormElementCollection
	if record.Class == hostClassSelectOptions {
		kind = dom.SelectOptionCollection
	} else if record.Class != hostClassFormElements {
		return browser.NodeHandle{}, 0, fmt.Errorf("nativeengine: invalid form collection class %d", record.Class)
	}
	return browser.NodeHandle{Document: browser.DocumentGeneration(record.Scope), Node: dom.NodeID(record.Identity)}, kind, nil
}

func formCollectionCacheKey(handle browser.NodeHandle, kind dom.FormCollectionKind) string {
	return fmt.Sprintf("form:%d:%s", kind, nodeCacheKey(handle))
}

func (realm *Realm) elementSelectionStartGet(context *browserruntime.TaskContext, this memory.Value, _ []memory.Value) (memory.Value, error) {
	start, _, _, err := realm.formSelection(context, this)
	return memory.NumberValue(float64(start)), err
}

func (realm *Realm) elementSelectionEndGet(context *browserruntime.TaskContext, this memory.Value, _ []memory.Value) (memory.Value, error) {
	_, end, _, err := realm.formSelection(context, this)
	return memory.NumberValue(float64(end)), err
}

func (realm *Realm) elementSelectionDirectionGet(context *browserruntime.TaskContext, this memory.Value, _ []memory.Value) (memory.Value, error) {
	_, _, direction, err := realm.formSelection(context, this)
	if err != nil {
		return memory.Value{}, err
	}
	return newString(context, direction)
}

func (realm *Realm) elementSelectionStartSet(context *browserruntime.TaskContext, this memory.Value, arguments []memory.Value) (memory.Value, error) {
	start, err := integerArgument(arguments, 0)
	if err != nil {
		return memory.Value{}, err
	}
	_, end, direction, err := realm.formSelection(context, this)
	if err != nil {
		return memory.Value{}, err
	}
	return realm.setFormSelection(context, this, start, end, direction)
}

func (realm *Realm) elementSelectionEndSet(context *browserruntime.TaskContext, this memory.Value, arguments []memory.Value) (memory.Value, error) {
	end, err := integerArgument(arguments, 0)
	if err != nil {
		return memory.Value{}, err
	}
	start, _, direction, err := realm.formSelection(context, this)
	if err != nil {
		return memory.Value{}, err
	}
	return realm.setFormSelection(context, this, start, end, direction)
}

func (realm *Realm) elementSelectionDirectionSet(context *browserruntime.TaskContext, this memory.Value, arguments []memory.Value) (memory.Value, error) {
	direction, err := stringArgument(context, arguments, 0)
	if err != nil {
		return memory.Value{}, err
	}
	start, end, _, err := realm.formSelection(context, this)
	if err != nil {
		return memory.Value{}, err
	}
	return realm.setFormSelection(context, this, start, end, direction)
}

func (realm *Realm) elementSetSelectionRange(context *browserruntime.TaskContext, this memory.Value, arguments []memory.Value) (memory.Value, error) {
	start, err := integerArgument(arguments, 0)
	if err != nil {
		return memory.Value{}, err
	}
	end, err := integerArgument(arguments, 1)
	if err != nil {
		return memory.Value{}, err
	}
	direction := "none"
	if len(arguments) > 2 {
		direction, err = stringArgument(context, arguments, 2)
		if err != nil {
			return memory.Value{}, err
		}
	}
	return realm.setFormSelection(context, this, start, end, direction)
}

func (realm *Realm) elementSelect(context *browserruntime.TaskContext, this memory.Value, _ []memory.Value) (memory.Value, error) {
	handle, host, err := realm.formOperands(context, this)
	if err != nil {
		return memory.Value{}, err
	}
	value, err := host.FormValue(handle)
	if err != nil {
		return memory.Value{}, err
	}
	return memory.UndefinedValue(), host.SetFormSelection(handle, 0, len([]rune(value)), "none")
}

func (realm *Realm) formSelection(context *browserruntime.TaskContext, this memory.Value) (int, int, string, error) {
	handle, host, err := realm.formOperands(context, this)
	if err != nil {
		return 0, 0, "", err
	}
	return host.FormSelection(handle)
}

func (realm *Realm) setFormSelection(context *browserruntime.TaskContext, this memory.Value, start, end int, direction string) (memory.Value, error) {
	handle, host, err := realm.formOperands(context, this)
	if err != nil {
		return memory.Value{}, err
	}
	return memory.UndefinedValue(), host.SetFormSelection(handle, start, end, direction)
}

func (realm *Realm) elementFocus(context *browserruntime.TaskContext, this memory.Value, _ []memory.Value) (memory.Value, error) {
	handle, host, err := realm.formOperands(context, this)
	if err != nil {
		return memory.Value{}, err
	}
	return memory.UndefinedValue(), host.Focus(handle)
}

func (realm *Realm) elementBlur(context *browserruntime.TaskContext, this memory.Value, _ []memory.Value) (memory.Value, error) {
	handle, host, err := realm.formOperands(context, this)
	if err != nil {
		return memory.Value{}, err
	}
	return memory.UndefinedValue(), host.Blur(handle)
}

func (realm *Realm) documentActiveElement(context *browserruntime.TaskContext, this memory.Value, _ []memory.Value) (memory.Value, error) {
	if _, err := realm.unwrapNode(context, this); err != nil {
		return memory.Value{}, err
	}
	host, err := realm.elementHost()
	if err != nil {
		return memory.Value{}, err
	}
	handle, found, err := host.ActiveElement()
	if err != nil || !found {
		return memory.NullValue(), err
	}
	return realm.wrappedNodeValue(context, handle)
}

func (realm *Realm) elementContentEditableGet(context *browserruntime.TaskContext, this memory.Value, _ []memory.Value) (memory.Value, error) {
	handle, _, err := realm.formOperands(context, this)
	if err != nil {
		return memory.Value{}, err
	}
	value, found, err := realm.host.GetAttribute(handle, "contenteditable")
	if err != nil {
		return memory.Value{}, err
	}
	if !found {
		return newString(context, "inherit")
	}
	switch strings.ToLower(value) {
	case "", "true":
		return newString(context, "true")
	case "false":
		return newString(context, "false")
	case "plaintext-only":
		return newString(context, "plaintext-only")
	default:
		return newString(context, "inherit")
	}
}

func (realm *Realm) elementContentEditableSet(context *browserruntime.TaskContext, this memory.Value, arguments []memory.Value) (memory.Value, error) {
	handle, _, err := realm.formOperands(context, this)
	if err != nil {
		return memory.Value{}, err
	}
	raw, err := stringArgument(context, arguments, 0)
	if err != nil {
		return memory.Value{}, err
	}
	switch strings.ToLower(raw) {
	case "", "true":
		return memory.UndefinedValue(), realm.host.SetAttribute(handle, "contenteditable", "true")
	case "false":
		return memory.UndefinedValue(), realm.host.SetAttribute(handle, "contenteditable", "false")
	case "plaintext-only":
		return memory.UndefinedValue(), realm.host.SetAttribute(handle, "contenteditable", "plaintext-only")
	case "inherit":
		return memory.UndefinedValue(), realm.host.RemoveAttribute(handle, "contenteditable")
	default:
		exception, createErr := realm.newDOMExceptionValue(context, "SyntaxError", "Invalid contentEditable value")
		if createErr != nil {
			return memory.Value{}, createErr
		}
		return memory.Value{}, browserruntime.Throw(exception)
	}
}

func (realm *Realm) elementIsContentEditableGet(context *browserruntime.TaskContext, this memory.Value, _ []memory.Value) (memory.Value, error) {
	handle, host, err := realm.formOperands(context, this)
	if err != nil {
		return memory.Value{}, err
	}
	current := handle
	for {
		value, found, attrErr := realm.host.GetAttribute(current, "contenteditable")
		if attrErr == nil && found {
			switch strings.ToLower(value) {
			case "", "true", "plaintext-only":
				return memory.BoolValue(true), nil
			case "false":
				return memory.BoolValue(false), nil
			}
		}
		parent, hasParent, parentErr := host.RelatedNode(current, browser.RelationParentElement)
		if parentErr != nil || !hasParent {
			break
		}
		current = parent
	}
	return memory.BoolValue(false), nil
}

func (realm *Realm) documentScrollingElement(context *browserruntime.TaskContext, this memory.Value, _ []memory.Value) (memory.Value, error) {
	if _, err := realm.unwrapNode(context, this); err != nil {
		return memory.Value{}, err
	}
	return realm.relatedNodeValue(context, memory.RefValue(realm.bindings.document), browser.RelationDocumentElement)
}

func (realm *Realm) formOperands(context *browserruntime.TaskContext, this memory.Value) (browser.NodeHandle, browser.DOMElementHost, error) {
	handle, err := realm.unwrapNode(context, this)
	if err != nil {
		return browser.NodeHandle{}, nil, err
	}
	host, err := realm.elementHost()
	if err != nil {
		return browser.NodeHandle{}, nil, err
	}
	if host == nil {
		return browser.NodeHandle{}, nil, fmt.Errorf("nativeengine: form host is unavailable")
	}
	return handle, host, nil
}

func (realm *Realm) htmlFormCheckValidity(context *browserruntime.TaskContext, this memory.Value, _ []memory.Value) (memory.Value, error) {
	handle, host, err := realm.formOperands(context, this)
	if err != nil {
		return memory.Value{}, err
	}
	valid, invalid, err := host.FormValidity(handle)
	if err != nil {
		return memory.Value{}, err
	}
	for _, control := range invalid {
		if err := realm.dispatchSyntheticFormEventLocked(context, control, browser.InputInvalid, memory.NullValue()); err != nil {
			return memory.Value{}, err
		}
	}
	return memory.BoolValue(valid), nil
}

func (realm *Realm) htmlFormSubmit(context *browserruntime.TaskContext, this memory.Value, _ []memory.Value) (memory.Value, error) {
	handle, host, err := realm.formOperands(context, this)
	if err != nil {
		return memory.Value{}, err
	}
	return memory.UndefinedValue(), host.SubmitForm(handle, browser.NodeHandle{})
}

func (realm *Realm) htmlFormRequestSubmit(context *browserruntime.TaskContext, this memory.Value, arguments []memory.Value) (memory.Value, error) {
	handle, host, err := realm.formOperands(context, this)
	if err != nil {
		return memory.Value{}, err
	}
	var submitterHandle browser.NodeHandle
	submitterValue := memory.NullValue()
	if arg := argument(arguments, 0); arg.Kind() != memory.ValueUndefined && arg.Kind() != memory.ValueNull {
		submitterHandle, err = realm.unwrapNode(context, arg)
		if err != nil {
			return memory.Value{}, err
		}
		submitterValue = arg
	}
	if err := host.MarkFormUserValidityForSubmission(handle); err != nil {
		return memory.Value{}, err
	}
	noValidate, err := host.HasAttribute(handle, "novalidate")
	if err != nil {
		return memory.Value{}, err
	}
	if !noValidate && submitterHandle.Node != dom.InvalidNodeID {
		noValidate, err = host.HasAttribute(submitterHandle, "formnovalidate")
		if err != nil {
			return memory.Value{}, err
		}
	}
	if !noValidate {
		valid, invalid, err := host.FormValidity(handle)
		if err != nil {
			return memory.Value{}, err
		}
		if !valid {
			for _, control := range invalid {
				if err := realm.dispatchSyntheticFormEventLocked(context, control, browser.InputInvalid, memory.NullValue()); err != nil {
					return memory.Value{}, err
				}
			}
			return memory.UndefinedValue(), nil
		}
	}
	prevented, err := realm.dispatchSubmitEventLocked(context, handle, submitterValue)
	if err != nil {
		return memory.Value{}, err
	}
	if prevented {
		return memory.UndefinedValue(), nil
	}
	return memory.UndefinedValue(), host.SubmitForm(handle, submitterHandle)
}

func (realm *Realm) dispatchSyntheticFormEventLocked(context *browserruntime.TaskContext, target browser.NodeHandle, eventType browser.InputEventType, submitter memory.Value) error {
	input := browser.InputEvent{Type: eventType, Target: target}
	event, err := realm.newInputEvent(context, input)
	if err != nil {
		return err
	}
	if eventType == browser.InputSubmit {
		if err := defineData(context, event, "submitter", submitter, true, true, true); err != nil {
			return err
		}
	}
	_, err = realm.dispatchEventObjectLocked(
		context, nodeEventTarget(target), event, eventType.String(), inputEventBubbles(eventType), inputEventCancelable(eventType),
	)
	return err
}

func (realm *Realm) dispatchSubmitEventLocked(context *browserruntime.TaskContext, form browser.NodeHandle, submitter memory.Value) (bool, error) {
	input := browser.InputEvent{Type: browser.InputSubmit, Target: form}
	event, err := realm.newInputEvent(context, input)
	if err != nil {
		return false, err
	}
	if err := defineData(context, event, "submitter", submitter, true, true, true); err != nil {
		return false, err
	}
	return realm.dispatchEventObjectLocked(
		context, nodeEventTarget(form), event, browser.InputSubmit.String(), true, true,
	)
}

type formDataPair struct {
	Name  string `json:"n"`
	Value string `json:"v"`
}

func (realm *Realm) newFormDataConstructor(context *browserruntime.TaskContext) (memory.Ref, memory.Ref, error) {
	name, err := newString(context, "FormData")
	if err != nil {
		return memory.Ref{}, memory.Ref{}, err
	}
	constructor, err := context.NewNativeConstructor(name, memory.RefValue(realm.active.Global), 0, nativeFormDataConstructor)
	if err != nil {
		return memory.Ref{}, memory.Ref{}, err
	}
	prototype, err := constructorPrototype(context, constructor, "FormData")
	if err != nil {
		return memory.Ref{}, memory.Ref{}, err
	}
	if err := context.SetPrototype(prototype, memory.RefValue(realm.active.ObjectPrototype)); err != nil {
		return memory.Ref{}, memory.Ref{}, err
	}
	for _, method := range []struct {
		name  string
		arity uint32
		id    uint64
	}{
		{"append", 2, nativeFormDataAppend},
		{"delete", 1, nativeFormDataDelete},
		{"get", 1, nativeFormDataGet},
		{"getAll", 1, nativeFormDataGetAll},
		{"has", 1, nativeFormDataHas},
		{"set", 2, nativeFormDataSet},
		{"keys", 0, nativeFormDataKeys},
		{"values", 0, nativeFormDataValues},
		{"entries", 0, nativeFormDataEntries},
		{"forEach", 1, nativeFormDataForEach},
	} {
		fn, err := realm.newNativeFunction(context, method.name, method.arity, method.id)
		if err != nil {
			return memory.Ref{}, memory.Ref{}, err
		}
		if err := defineData(context, prototype, method.name, memory.RefValue(fn), true, false, true); err != nil {
			return memory.Ref{}, memory.Ref{}, err
		}
		if method.id == nativeFormDataEntries {
			if err := context.DefineProperty(prototype, realm.active.SymbolIterator, memory.DataProperty(memory.RefValue(fn), true, false, true)); err != nil {
				return memory.Ref{}, memory.Ref{}, err
			}
		}
	}
	tag, err := newString(context, "FormData")
	if err != nil {
		return memory.Ref{}, memory.Ref{}, err
	}
	if err := context.DefineProperty(prototype, realm.active.SymbolToStringTag, memory.DataProperty(tag, false, false, true)); err != nil {
		return memory.Ref{}, memory.Ref{}, err
	}
	return constructor, prototype, nil
}

func (realm *Realm) formDataConstructor(context *browserruntime.TaskContext, this memory.Value, arguments []memory.Value) (memory.Value, error) {
	if !this.IsRef() {
		return memory.Value{}, fmt.Errorf("%w: FormData constructor requires new", browserruntime.ErrOperandType)
	}
	var pairs []formDataPair
	if formArg := argument(arguments, 0); formArg.Kind() != memory.ValueUndefined && formArg.Kind() != memory.ValueNull {
		formHandle, host, err := realm.formOperands(context, formArg)
		if err != nil {
			return memory.Value{}, err
		}
		var submitterHandle browser.NodeHandle
		if subArg := argument(arguments, 1); subArg.Kind() != memory.ValueUndefined && subArg.Kind() != memory.ValueNull {
			submitterHandle, err = realm.unwrapNode(context, subArg)
			if err != nil {
				return memory.Value{}, err
			}
		}
		entries, err := host.FormData(formHandle, submitterHandle)
		if err != nil {
			return memory.Value{}, err
		}
		pairs = make([]formDataPair, len(entries))
		for index, entry := range entries {
			pairs[index] = formDataPair{Name: entry.Name, Value: entry.Value}
		}
	}
	return memory.UndefinedValue(), setFormDataEntries(context, this.Ref(), pairs)
}

func readFormDataEntries(context *browserruntime.TaskContext, this memory.Value) ([]formDataPair, memory.Ref, error) {
	if !this.IsRef() {
		return nil, memory.Ref{}, fmt.Errorf("%w: incompatible FormData receiver", browserruntime.ErrOperandType)
	}
	raw, found, err := ownValue(context, this.Ref(), formDataEntriesProperty)
	if err != nil || !found || !raw.IsRef() {
		return nil, memory.Ref{}, fmt.Errorf("%w: incompatible FormData receiver", browserruntime.ErrOperandType)
	}
	text, err := context.DerefString(raw.Ref())
	if err != nil {
		return nil, memory.Ref{}, err
	}
	var pairs []formDataPair
	if text != "" {
		if err := json.Unmarshal([]byte(text), &pairs); err != nil {
			return nil, memory.Ref{}, err
		}
	}
	return pairs, this.Ref(), nil
}

func setFormDataEntries(context *browserruntime.TaskContext, object memory.Ref, pairs []formDataPair) error {
	if pairs == nil {
		pairs = []formDataPair{}
	}
	encoded, err := json.Marshal(pairs)
	if err != nil {
		return err
	}
	value, err := newString(context, string(encoded))
	if err != nil {
		return err
	}
	return defineData(context, object, formDataEntriesProperty, value, true, false, false)
}

func (realm *Realm) formDataAppend(context *browserruntime.TaskContext, this memory.Value, arguments []memory.Value) (memory.Value, error) {
	pairs, object, err := readFormDataEntries(context, this)
	if err != nil {
		return memory.Value{}, err
	}
	name, err := stringArgument(context, arguments, 0)
	if err != nil {
		return memory.Value{}, err
	}
	value, err := stringArgument(context, arguments, 1)
	if err != nil {
		return memory.Value{}, err
	}
	pairs = append(pairs, formDataPair{Name: name, Value: value})
	return memory.UndefinedValue(), setFormDataEntries(context, object, pairs)
}

func (realm *Realm) formDataDelete(context *browserruntime.TaskContext, this memory.Value, arguments []memory.Value) (memory.Value, error) {
	pairs, object, err := readFormDataEntries(context, this)
	if err != nil {
		return memory.Value{}, err
	}
	name, err := stringArgument(context, arguments, 0)
	if err != nil {
		return memory.Value{}, err
	}
	filtered := pairs[:0]
	for _, pair := range pairs {
		if pair.Name != name {
			filtered = append(filtered, pair)
		}
	}
	return memory.UndefinedValue(), setFormDataEntries(context, object, filtered)
}

func (realm *Realm) formDataGet(context *browserruntime.TaskContext, this memory.Value, arguments []memory.Value) (memory.Value, error) {
	pairs, _, err := readFormDataEntries(context, this)
	if err != nil {
		return memory.Value{}, err
	}
	name, err := stringArgument(context, arguments, 0)
	if err != nil {
		return memory.Value{}, err
	}
	for _, pair := range pairs {
		if pair.Name == name {
			return newString(context, pair.Value)
		}
	}
	return memory.NullValue(), nil
}

func (realm *Realm) formDataGetAll(context *browserruntime.TaskContext, this memory.Value, arguments []memory.Value) (memory.Value, error) {
	pairs, _, err := readFormDataEntries(context, this)
	if err != nil {
		return memory.Value{}, err
	}
	name, err := stringArgument(context, arguments, 0)
	if err != nil {
		return memory.Value{}, err
	}
	matches := make([]string, 0)
	for _, pair := range pairs {
		if pair.Name == name {
			matches = append(matches, pair.Value)
		}
	}
	array, err := context.NewArray(uint32(len(matches)))
	if err != nil {
		return memory.Value{}, err
	}
	for index, match := range matches {
		value, err := newString(context, match)
		if err != nil {
			return memory.Value{}, err
		}
		if err := context.SetArrayElement(array, uint32(index), value); err != nil {
			return memory.Value{}, err
		}
	}
	return memory.RefValue(array), nil
}

func (realm *Realm) formDataHas(context *browserruntime.TaskContext, this memory.Value, arguments []memory.Value) (memory.Value, error) {
	pairs, _, err := readFormDataEntries(context, this)
	if err != nil {
		return memory.Value{}, err
	}
	name, err := stringArgument(context, arguments, 0)
	if err != nil {
		return memory.Value{}, err
	}
	for _, pair := range pairs {
		if pair.Name == name {
			return memory.BoolValue(true), nil
		}
	}
	return memory.BoolValue(false), nil
}

func (realm *Realm) formDataSet(context *browserruntime.TaskContext, this memory.Value, arguments []memory.Value) (memory.Value, error) {
	pairs, object, err := readFormDataEntries(context, this)
	if err != nil {
		return memory.Value{}, err
	}
	name, err := stringArgument(context, arguments, 0)
	if err != nil {
		return memory.Value{}, err
	}
	value, err := stringArgument(context, arguments, 1)
	if err != nil {
		return memory.Value{}, err
	}
	replaced := false
	updated := make([]formDataPair, 0, len(pairs)+1)
	for _, pair := range pairs {
		if pair.Name == name {
			if !replaced {
				updated = append(updated, formDataPair{Name: name, Value: value})
				replaced = true
			}
			continue
		}
		updated = append(updated, pair)
	}
	if !replaced {
		updated = append(updated, formDataPair{Name: name, Value: value})
	}
	return memory.UndefinedValue(), setFormDataEntries(context, object, updated)
}

func (realm *Realm) formDataKeys(context *browserruntime.TaskContext, this memory.Value, _ []memory.Value) (memory.Value, error) {
	return realm.formDataIterator(context, this, false, false)
}

func (realm *Realm) formDataValues(context *browserruntime.TaskContext, this memory.Value, _ []memory.Value) (memory.Value, error) {
	return realm.formDataIterator(context, this, true, false)
}

func (realm *Realm) formDataEntries(context *browserruntime.TaskContext, this memory.Value, _ []memory.Value) (memory.Value, error) {
	return realm.formDataIterator(context, this, false, true)
}

func (realm *Realm) formDataIterator(context *browserruntime.TaskContext, this memory.Value, values, entries bool) (memory.Value, error) {
	pairs, _, err := readFormDataEntries(context, this)
	if err != nil {
		return memory.Value{}, err
	}
	array, err := context.NewArray(uint32(len(pairs)))
	if err != nil {
		return memory.Value{}, err
	}
	for index, pair := range pairs {
		var item memory.Value
		if entries {
			entry, err := context.NewArray(2)
			if err != nil {
				return memory.Value{}, err
			}
			name, err := newString(context, pair.Name)
			if err != nil {
				return memory.Value{}, err
			}
			value, err := newString(context, pair.Value)
			if err != nil {
				return memory.Value{}, err
			}
			if err := context.SetArrayElement(entry, 0, name); err != nil {
				return memory.Value{}, err
			}
			if err := context.SetArrayElement(entry, 1, value); err != nil {
				return memory.Value{}, err
			}
			item = memory.RefValue(entry)
		} else if values {
			item, err = newString(context, pair.Value)
		} else {
			item, err = newString(context, pair.Name)
		}
		if err != nil {
			return memory.Value{}, err
		}
		if err := context.SetArrayElement(array, uint32(index), item); err != nil {
			return memory.Value{}, err
		}
	}
	iterator, err := context.NewIterator(array, memory.IteratorArrayValues)
	return memory.RefValue(iterator), err
}

func (realm *Realm) formDataForEach(context *browserruntime.TaskContext, this memory.Value, arguments []memory.Value) (memory.Value, error) {
	pairs, _, err := readFormDataEntries(context, this)
	if err != nil {
		return memory.Value{}, err
	}
	callback := argument(arguments, 0)
	if !callback.IsRef() {
		return memory.Value{}, fmt.Errorf("%w: FormData.forEach callback", browserruntime.ErrOperandType)
	}
	kind, err := context.HeapKind(callback.Ref())
	if err != nil || kind != memory.HeapFunction {
		return memory.Value{}, fmt.Errorf("%w: FormData.forEach callback", browserruntime.ErrOperandType)
	}
	callbackThis := memory.UndefinedValue()
	if len(arguments) > 1 {
		callbackThis = arguments[1]
	}
	for _, pair := range pairs {
		value, err := newString(context, pair.Value)
		if err != nil {
			return memory.Value{}, err
		}
		name, err := newString(context, pair.Name)
		if err != nil {
			return memory.Value{}, err
		}
		if _, err := realm.interpreter.CallWithoutCheckpoint(context, callback.Ref(), callbackThis, value, name, this); err != nil {
			return memory.Value{}, err
		}
	}
	return memory.UndefinedValue(), nil
}
