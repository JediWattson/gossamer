package nativeengine

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/JediWattson/gossamer/internal/browser"
	"github.com/JediWattson/gossamer/internal/dom"
	browserruntime "github.com/JediWattson/gossamer/internal/runtime"
	"github.com/JediWattson/gossamer/internal/runtime/memory"
)

const (
	nativeDocumentGetElementByID uint64 = 10_000 + iota
	nativeDocumentCreateElement
	nativeDocumentCreateTextNode
	nativeDocumentElement
	nativeDocumentHead
	nativeDocumentBody
	nativeNodeType
	nativeNodeName
	nativeNodeParent
	nativeNodeFirstChild
	nativeNodeLastChild
	nativeNodePreviousSibling
	nativeNodeNextSibling
	nativeNodeTextContentGet
	nativeNodeTextContentSet
	nativeNodeChildNodes
	nativeNodeAppendChild
	nativeNodeInsertBefore
	nativeNodeRemoveChild
	nativeNodeContains
	nativeNodeCloneNode
	nativeElementLocalName
	nativeElementChildren
	nativeElementGetAttribute
	nativeElementSetAttribute
	nativeElementRemoveAttribute
	nativeElementHasAttribute
	nativeElementToggleAttribute
	nativeElementIDGet
	nativeElementIDSet
	nativeElementQuerySelector
	nativeElementQuerySelectorAll
	nativeElementMatches
	nativeElementClosest
	nativeDocumentCreateElementNS
	nativeDocumentCreateDocumentFragment
	nativeDocumentDefaultView
	nativeDocumentBaseURI
	nativeDocumentReadyState
	nativeNodeParentElement
	nativeNodeOwnerDocument
	nativeNodeNamespaceURI
	nativeNodePrefix
	nativeNodeIsConnected
	nativeNodeValueGet
	nativeNodeValueSet
	nativeNodeReplaceChild
	nativeNodeNormalize
	nativeTextSplitText
	nativeElementGetAttributeNames
	nativeElementClassNameGet
	nativeElementClassNameSet
	nativeElementClassList
	nativeElementDataset
	nativeElementInnerHTMLGet
	nativeElementInnerHTMLSet
	nativeElementInsertAdjacentHTML
	nativeElementStyle
	nativeClassListValue
	nativeClassListLength
	nativeClassListAdd
	nativeClassListRemove
	nativeClassListContains
	nativeClassListToggle
	nativeClassListItem
	nativeClassListToString
	nativeStyleCSSTextGet
	nativeStyleCSSTextSet
	nativeStyleLength
	nativeStyleGetPropertyValue
	nativeStyleGetPropertyPriority
	nativeStyleSetProperty
	nativeStyleRemoveProperty
	nativeStyleItem
	nativeElementFormValueGet
	nativeElementFormValueSet
	nativeElementFormCheckedGet
	nativeElementFormCheckedSet
	nativeElementFormSelectedGet
	nativeElementFormSelectedSet
	nativeElementFormSelectedIndexGet
	nativeElementFormSelectedIndexSet
	nativeElementSelectionStartGet
	nativeElementSelectionStartSet
	nativeElementSelectionEndGet
	nativeElementSelectionEndSet
	nativeElementSelectionDirectionGet
	nativeElementSelectionDirectionSet
	nativeElementSetSelectionRange
	nativeElementSelect
	nativeElementFocus
	nativeElementBlur
	nativeDocumentActiveElement
	nativeDocumentScrollingElement
	nativeGlobalGetComputedStyle
	nativeComputedStyleCSSText
	nativeComputedStyleLength
	nativeComputedStyleGetPropertyValue
	nativeComputedStyleGetPropertyPriority
	nativeComputedStyleItem
	nativeElementGetBoundingClientRect
	nativeElementGetClientRects
	nativeElementClientWidth
	nativeElementClientHeight
	nativeElementOffsetWidth
	nativeElementOffsetHeight
	nativeElementScrollWidth
	nativeElementScrollHeight
	nativeElementScrollLeftGet
	nativeElementScrollLeftSet
	nativeElementScrollTopGet
	nativeElementScrollTopSet
	nativeWindowInnerWidth
	nativeWindowInnerHeight
	nativeWindowDevicePixelRatio
	nativeWindowScrollX
	nativeWindowScrollY
	nativeDOMRectConstructor
	nativeDOMRectToJSON
	nativeDOMInterfaceConstructor
	nativeDocumentImportNode
	nativeNodeRemove
	nativeTemplateContent
	nativeElementHiddenGet
	nativeElementHiddenSet
	nativeModuleDynamicImport
	nativeModuleAsyncRunSelf
	nativeModuleAsyncSettled
	nativeModuleAsyncRejected
	nativeModuleDynamicImportFulfilled
	nativeModuleDynamicImportRejected
	nativeDocumentGetElementsByTagName
	nativeModuleImportMetaResolve
	nativeDocumentCreateRange
	nativeDocumentGetSelection
	nativeRangeStartContainer
	nativeRangeStartOffset
	nativeRangeEndContainer
	nativeRangeEndOffset
	nativeRangeCollapsed
	nativeRangeCommonAncestor
	nativeRangeSetStart
	nativeRangeSetEnd
	nativeRangeSelectNode
	nativeRangeSelectNodeContents
	nativeRangeCollapse
	nativeRangeCloneRange
	nativeRangeCloneContents
	nativeRangeExtractContents
	nativeRangeDeleteContents
	nativeRangeInsertNode
	nativeRangeDetach
	nativeSelectionAnchorNode
	nativeSelectionAnchorOffset
	nativeSelectionFocusNode
	nativeSelectionFocusOffset
	nativeSelectionIsCollapsed
	nativeSelectionRangeCount
	nativeSelectionType
	nativeSelectionGetRangeAt
	nativeSelectionAddRange
	nativeSelectionRemoveAllRanges
	nativeSelectionCollapse
	nativeSelectionCollapseToStart
	nativeSelectionCollapseToEnd
	nativeSelectionSelectAllChildren
	nativeSelectionDeleteFromDocument
	nativeSelectionToString
	nativeNodeFirstElementChild
	nativeNodeLastElementChild
	nativeNodePreviousElementSibling
	nativeNodeNextElementSibling
	nativeElementScrollIntoView
	nativeScriptSourceGet
	nativeScriptSourceSet
	nativeScriptAsyncGet
	nativeScriptAsyncSet
	nativeElementAttachShadow
	nativeElementShadowRoot
	nativeShadowRootHost
	nativeShadowRootMode
	nativeShadowRootDelegatesFocus
	nativeWindowParent
	nativeWindowTop
	nativeWindowPostMessage
	nativeIFrameContentWindow
	nativeGlobalWindowAddEventListener
	nativeGlobalWindowRemoveEventListener
	nativeGlobalWindowDispatchEvent
	nativeGlobalWindowPostMessage
	nativeGlobalEval
	nativeGlobalAtob
	nativeGlobalBtoa
	nativeDocumentVisibilityState
	nativeDocumentHidden
	nativeElementAttributes
	nativeAttributesItem
	nativeAttributesGetNamedItem
	nativeDocumentReferrer
	nativeDocumentScripts
	nativeDocumentCurrentScript
	nativeDocumentStyleSheets
	nativeDocumentTitleGet
	nativeDocumentTitleSet
	nativeDocumentAdoptNode
	nativeClassListReplace
	nativeClassListKeys
	nativeClassListValues
	nativeClassListEntries
	nativeClassListForEach
	nativeNodeListItem
	nativeVisualViewportZero
	nativeVisualViewportScale
	nativeElementContentEditableGet
	nativeElementContentEditableSet
	nativeElementIsContentEditableGet
	nativeSelectionSetBaseAndExtent
)

const (
	hostClassWindow memory.HostClass = iota + 1
	hostClassNode
	hostClassClassList
	hostClassDataset
	hostClassStyle
	hostClassComputedStyle
	hostClassMutationObserver
	hostClassFormElements
	hostClassSelectOptions
	hostClassChildrenCollection
	hostClassLocation
	hostClassResizeObserver
	hostClassIntersectionObserver
	hostClassCanvas2D
)

const (
	bindingWindowPrototype                 = "\x00gossamer.window.prototype"
	bindingDocumentPrototype               = "\x00gossamer.document.prototype"
	bindingNodePrototype                   = "\x00gossamer.node.prototype"
	bindingElementPrototype                = "\x00gossamer.element.prototype"
	bindingHTMLElementPrototype            = "\x00gossamer.html-element.prototype"
	bindingHTMLFormElementPrototype        = "\x00gossamer.html-form-element.prototype"
	bindingHTMLInputElementPrototype       = "\x00gossamer.html-input-element.prototype"
	bindingHTMLTextAreaElementPrototype    = "\x00gossamer.html-text-area-element.prototype"
	bindingHTMLSelectElementPrototype      = "\x00gossamer.html-select-element.prototype"
	bindingHTMLOptionElementPrototype      = "\x00gossamer.html-option-element.prototype"
	bindingHTMLButtonElementPrototype      = "\x00gossamer.html-button-element.prototype"
	bindingHTMLDivElementPrototype         = "\x00gossamer.html-div-element.prototype"
	bindingHTMLBRElementPrototype          = "\x00gossamer.html-br-element.prototype"
	bindingHTMLIFrameElementPrototype      = "\x00gossamer.html-iframe-element.prototype"
	bindingHTMLHeadElementPrototype        = "\x00gossamer.html-head-element.prototype"
	bindingHTMLScriptElementPrototype      = "\x00gossamer.html-script-element.prototype"
	bindingHTMLStyleElementPrototype       = "\x00gossamer.html-style-element.prototype"
	bindingHTMLLinkElementPrototype        = "\x00gossamer.html-link-element.prototype"
	bindingHTMLAnchorElementPrototype      = "\x00gossamer.html-anchor-element.prototype"
	bindingHTMLDialogElementPrototype      = "\x00gossamer.html-dialog-element.prototype"
	bindingHTMLMediaElementPrototype       = "\x00gossamer.html-media-element.prototype"
	bindingHTMLImageElementPrototype       = "\x00gossamer.html-image-element.prototype"
	bindingHTMLCanvasElementPrototype      = "\x00gossamer.html-canvas-element.prototype"
	bindingCanvasRenderingContext2DProto   = "\x00gossamer.canvas-rendering-context-2d.prototype"
	bindingCanvasRenderingContext2DCtor    = "\x00gossamer.canvas-rendering-context-2d.constructor"
	bindingImageDataPrototype              = "\x00gossamer.image-data.prototype"
	bindingImageDataConstructor            = "\x00gossamer.image-data.constructor"
	bindingHTMLCollectionPrototype         = "\x00gossamer.html-collection.prototype"
	bindingNodeListPrototype               = "\x00gossamer.node-list.prototype"
	bindingInputEventPrototype             = "\x00gossamer.input-event.prototype"
	bindingCompositionEventPrototype       = "\x00gossamer.composition-event.prototype"
	bindingKeyboardEventPrototype          = "\x00gossamer.keyboard-event.prototype"
	bindingTemplatePrototype               = "\x00gossamer.template.prototype"
	bindingTextPrototype                   = "\x00gossamer.text.prototype"
	bindingFragmentPrototype               = "\x00gossamer.fragment.prototype"
	bindingShadowRootPrototype             = "\x00gossamer.shadow-root.prototype"
	bindingEventPrototype                  = "\x00gossamer.event.prototype"
	bindingClassListPrototype              = "\x00gossamer.class-list.prototype"
	bindingDatasetPrototype                = "\x00gossamer.dataset.prototype"
	bindingStylePrototype                  = "\x00gossamer.style.prototype"
	bindingComputedStylePrototype          = "\x00gossamer.computed-style.prototype"
	bindingDOMRectPrototype                = "\x00gossamer.dom-rect.prototype"
	bindingMutationObserverPrototype       = "\x00gossamer.mutation-observer.prototype"
	bindingMutationObserverConstructor     = "\x00gossamer.mutation-observer.constructor"
	bindingResizeObserverPrototype         = "\x00gossamer.resize-observer.prototype"
	bindingResizeObserverConstructor       = "\x00gossamer.resize-observer.constructor"
	bindingIntersectionObserverPrototype   = "\x00gossamer.intersection-observer.prototype"
	bindingIntersectionObserverConstructor = "\x00gossamer.intersection-observer.constructor"
	bindingPerformanceObserverPrototype    = "\x00gossamer.performance-observer.prototype"
	bindingPerformanceObserverConstructor  = "\x00gossamer.performance-observer.constructor"
	bindingTreeWalkerPrototype             = "\x00gossamer.tree-walker.prototype"
	bindingTreeWalkerConstructor           = "\x00gossamer.tree-walker.constructor"
	bindingNodeIteratorPrototype           = "\x00gossamer.node-iterator.prototype"
	bindingNodeIteratorConstructor         = "\x00gossamer.node-iterator.constructor"
	bindingNodeFilter                      = "\x00gossamer.node-filter"
	bindingDOMException                    = "DOMException"
	bindingWrapperCache                    = "\x00gossamer.wrapper.cache"
	bindingCallbackCache                   = "\x00gossamer.callback.cache"
	bindingFacadeCache                     = "\x00gossamer.facade.cache"
	bindingCollectionCache                 = "\x00gossamer.collection.cache"
	bindingObserverCache                   = "\x00gossamer.observer.cache"
	bindingModuleCache                     = "\x00gossamer.module.cache"
	bindingWindow                          = "window"
	bindingSelf                            = "self"
	bindingDocument                        = "document"
	bindingPerformance                     = "performance"
	bindingHistory                         = "history"
	bindingLocation                        = "location"
	bindingMutationObserver                = "MutationObserver"
	bindingResizeObserver                  = "ResizeObserver"
	bindingIntersectionObserver            = "IntersectionObserver"
	bindingPerformanceObserver             = "PerformanceObserver"
	bindingRangePrototype                  = "\x00gossamer.range.prototype"
	bindingSelectionPrototype              = "\x00gossamer.selection.prototype"
	bindingSelection                       = "\x00gossamer.selection"
	bindingHeadersPrototype                = "\x00gossamer.headers.prototype"
	bindingHeadersConstructor              = "\x00gossamer.headers.constructor"
	bindingRequestPrototype                = "\x00gossamer.request.prototype"
	bindingRequestConstructor              = "\x00gossamer.request.constructor"
	bindingResponsePrototype               = "\x00gossamer.response.prototype"
	bindingResponseConstructor             = "\x00gossamer.response.constructor"
	bindingStoragePrototype                = "\x00gossamer.storage.prototype"
	bindingStorageConstructor              = "\x00gossamer.storage.constructor"
	bindingLocalStorage                    = "\x00gossamer.local-storage"
	bindingSessionStorage                  = "\x00gossamer.session-storage"
	bindingWebSocketPrototype              = "\x00gossamer.websocket.prototype"
	bindingWebSocketConstructor            = "\x00gossamer.websocket.constructor"
	bindingWebSocketCache                  = "\x00gossamer.websocket.cache"
	bindingAbortControllerPrototype        = "\x00gossamer.abort-controller.prototype"
	bindingAbortControllerConstructor      = "\x00gossamer.abort-controller.constructor"
	bindingAbortSignalPrototype            = "\x00gossamer.abort-signal.prototype"
	bindingAbortSignalConstructor          = "\x00gossamer.abort-signal.constructor"
	hostRecordProperty                     = "\x00gossamer.host.record"
	hostFacadeOwnerProperty                = "\x00gossamer.host.facade-owner"
)

type browserBindings struct {
	windowPrototype                 memory.Ref
	documentPrototype               memory.Ref
	nodePrototype                   memory.Ref
	elementPrototype                memory.Ref
	htmlElementPrototype            memory.Ref
	htmlFormElementPrototype        memory.Ref
	htmlInputElementPrototype       memory.Ref
	htmlTextAreaElementPrototype    memory.Ref
	htmlSelectElementPrototype      memory.Ref
	htmlOptionElementPrototype      memory.Ref
	htmlButtonElementPrototype      memory.Ref
	htmlDivElementPrototype         memory.Ref
	htmlBRElementPrototype          memory.Ref
	htmlIFrameElementPrototype      memory.Ref
	htmlHeadElementPrototype        memory.Ref
	htmlScriptElementPrototype      memory.Ref
	htmlStyleElementPrototype       memory.Ref
	htmlLinkElementPrototype        memory.Ref
	htmlAnchorElementPrototype      memory.Ref
	htmlDialogElementPrototype      memory.Ref
	htmlMediaElementPrototype       memory.Ref
	htmlImageElementPrototype       memory.Ref
	htmlCanvasElementPrototype      memory.Ref
	canvas2DPrototype               memory.Ref
	canvas2DConstructor             memory.Ref
	imageDataPrototype              memory.Ref
	imageDataConstructor            memory.Ref
	htmlCollectionPrototype         memory.Ref
	nodeListPrototype               memory.Ref
	inputEventPrototype             memory.Ref
	compositionEventPrototype       memory.Ref
	keyboardEventPrototype          memory.Ref
	templatePrototype               memory.Ref
	textPrototype                   memory.Ref
	fragmentPrototype               memory.Ref
	shadowRootPrototype             memory.Ref
	eventPrototype                  memory.Ref
	classListPrototype              memory.Ref
	datasetPrototype                memory.Ref
	stylePrototype                  memory.Ref
	computedStylePrototype          memory.Ref
	domRectPrototype                memory.Ref
	mutationObserverPrototype       memory.Ref
	mutationObserverConstructor     memory.Ref
	resizeObserverPrototype         memory.Ref
	resizeObserverConstructor       memory.Ref
	intersectionObserverPrototype   memory.Ref
	intersectionObserverConstructor memory.Ref
	performanceObserverPrototype    memory.Ref
	performanceObserverConstructor  memory.Ref
	treeWalkerPrototype             memory.Ref
	treeWalkerConstructor           memory.Ref
	nodeIteratorPrototype           memory.Ref
	nodeIteratorConstructor         memory.Ref
	nodeFilter                      memory.Ref
	domExceptionPrototype           memory.Ref
	domExceptionConstructor         memory.Ref
	urlSearchParamsPrototype        memory.Ref
	urlSearchParamsConstructor      memory.Ref
	formDataPrototype               memory.Ref
	formDataConstructor             memory.Ref
	urlPrototype                    memory.Ref
	urlConstructor                  memory.Ref
	textEncoderPrototype            memory.Ref
	textEncoderConstructor          memory.Ref
	textDecoderPrototype            memory.Ref
	textDecoderConstructor          memory.Ref
	uint8ArrayPrototype             memory.Ref
	uint8ArrayConstructor           memory.Ref
	arrayBufferPrototype            memory.Ref
	arrayBufferConstructor          memory.Ref
	dataViewPrototype               memory.Ref
	dataViewConstructor             memory.Ref
	headersPrototype                memory.Ref
	headersConstructor              memory.Ref
	requestPrototype                memory.Ref
	requestConstructor              memory.Ref
	responsePrototype               memory.Ref
	responseConstructor             memory.Ref
	storagePrototype                memory.Ref
	storageConstructor              memory.Ref
	localStorage                    memory.Ref
	sessionStorage                  memory.Ref
	webSocketPrototype              memory.Ref
	webSocketConstructor            memory.Ref
	webSocketCache                  memory.Ref
	abortControllerPrototype        memory.Ref
	abortControllerConstructor      memory.Ref
	abortSignalPrototype            memory.Ref
	abortSignalConstructor          memory.Ref
	rangePrototype                  memory.Ref
	selectionPrototype              memory.Ref
	selection                       memory.Ref
	wrapperCache                    memory.Ref
	callbackCache                   memory.Ref
	facadeCache                     memory.Ref
	collectionCache                 memory.Ref
	observerCache                   memory.Ref
	moduleCache                     memory.Ref
	window                          memory.Ref
	document                        memory.Ref
	performance                     memory.Ref
	history                         memory.Ref
	location                        memory.Ref
	visualViewport                  memory.Ref
}

type nativeRegistration struct {
	id       uint64
	callback browserruntime.NativeFunction
}

func (realm *Realm) installBrowserNatives() error {
	registrations := []nativeRegistration{
		{nativeDocumentGetElementByID, realm.documentGetElementByID},
		{nativeDocumentGetElementsByTagName, realm.documentGetElementsByTagName},
		{nativeDocumentCreateElement, realm.documentCreateElement},
		{nativeDocumentCreateTextNode, realm.documentCreateTextNode},
		{nativeDocumentElement, realm.documentRelation(browser.RelationDocumentElement)},
		{nativeDocumentHead, realm.documentRelation(browser.RelationDocumentHead)},
		{nativeDocumentBody, realm.documentRelation(browser.RelationDocumentBody)},
		{nativeNodeType, realm.nodeType},
		{nativeNodeName, realm.nodeName},
		{nativeNodeParent, realm.nodeRelation(browser.RelationParentNode)},
		{nativeNodeFirstChild, realm.nodeRelation(browser.RelationFirstChild)},
		{nativeNodeLastChild, realm.nodeRelation(browser.RelationLastChild)},
		{nativeNodePreviousSibling, realm.nodeRelation(browser.RelationPreviousSibling)},
		{nativeNodeNextSibling, realm.nodeRelation(browser.RelationNextSibling)},
		{nativeNodeTextContentGet, realm.nodeTextContentGet},
		{nativeNodeTextContentSet, realm.nodeTextContentSet},
		{nativeNodeChildNodes, realm.nodeChildren(false)},
		{nativeNodeAppendChild, realm.nodeAppendChild},
		{nativeNodeInsertBefore, realm.nodeInsertBefore},
		{nativeNodeRemoveChild, realm.nodeRemoveChild},
		{nativeNodeContains, realm.nodeContains},
		{nativeNodeCloneNode, realm.nodeCloneNode},
		{nativeElementLocalName, realm.elementLocalName},
		{nativeElementChildren, realm.nodeChildren(true)},
		{nativeElementGetAttribute, realm.elementGetAttribute},
		{nativeElementSetAttribute, realm.elementSetAttribute},
		{nativeElementRemoveAttribute, realm.elementRemoveAttribute},
		{nativeElementHasAttribute, realm.elementHasAttribute},
		{nativeElementToggleAttribute, realm.elementToggleAttribute},
		{nativeElementIDGet, realm.elementIDGet},
		{nativeElementIDSet, realm.elementIDSet},
		{nativeElementQuerySelector, realm.elementQuerySelector(false)},
		{nativeElementQuerySelectorAll, realm.elementQuerySelector(true)},
		{nativeElementMatches, realm.elementMatches},
		{nativeElementClosest, realm.elementClosest},
		{nativeElementAttachShadow, realm.elementAttachShadow},
		{nativeElementShadowRoot, realm.elementShadowRoot},
		{nativeShadowRootHost, realm.shadowRootHost},
		{nativeShadowRootMode, realm.shadowRootMode},
		{nativeShadowRootDelegatesFocus, realm.shadowRootDelegatesFocus},
		{nativeWindowParent, realm.windowParent},
		{nativeWindowTop, realm.windowTop},
		{nativeWindowPostMessage, realm.windowPostMessage},
		{nativeIFrameContentWindow, realm.iframeContentWindow},
		{nativeGlobalWindowAddEventListener, realm.globalWindowMethod(realm.eventTargetAdd)},
		{nativeGlobalWindowRemoveEventListener, realm.globalWindowMethod(realm.eventTargetRemove)},
		{nativeGlobalWindowDispatchEvent, realm.globalWindowMethod(realm.eventTargetDispatch)},
		{nativeGlobalWindowPostMessage, realm.globalWindowMethod(realm.windowPostMessage)},
		{nativeGlobalEval, realm.globalEval},
		{nativeGlobalAtob, realm.globalAtob},
		{nativeGlobalBtoa, realm.globalBtoa},
		{nativeGlobalStructuredClone, realm.globalStructuredClone},
		{nativeDocumentCreateElementNS, realm.documentCreateElementNS},
		{nativeDocumentCreateDocumentFragment, realm.documentCreateDocumentFragment},
		{nativeDocumentDefaultView, realm.documentDefaultView},
		{nativeDocumentBaseURI, realm.documentBaseURI},
		{nativeDocumentReadyState, realm.documentReadyState},
		{nativeDocumentVisibilityState, realm.documentVisibilityState},
		{nativeDocumentHidden, realm.documentHidden},
		{nativeElementAttributes, realm.elementAttributes},
		{nativeAttributesItem, realm.attributesItem},
		{nativeAttributesGetNamedItem, realm.attributesGetNamedItem},
		{nativeDocumentReferrer, realm.documentReferrer},
		{nativeDocumentScripts, realm.documentScripts},
		{nativeDocumentCurrentScript, realm.documentCurrentScript},
		{nativeDocumentStyleSheets, realm.documentStyleSheets},
		{nativeDocumentTitleGet, realm.documentTitleGet},
		{nativeDocumentTitleSet, realm.documentTitleSet},
		{nativeNodeParentElement, realm.nodeRelation(browser.RelationParentElement)},
		{nativeNodeOwnerDocument, realm.nodeOwnerDocument},
		{nativeNodeNamespaceURI, realm.nodeNamespaceURI},
		{nativeNodePrefix, realm.nodePrefix},
		{nativeNodeIsConnected, realm.nodeIsConnected},
		{nativeNodeValueGet, realm.nodeValueGet},
		{nativeNodeValueSet, realm.nodeValueSet},
		{nativeNodeReplaceChild, realm.nodeReplaceChild},
		{nativeNodeNormalize, realm.nodeNormalize},
		{nativeTextSplitText, realm.textSplitText},
		{nativeElementGetAttributeNames, realm.elementGetAttributeNames},
		{nativeElementClassNameGet, realm.elementClassNameGet},
		{nativeElementClassNameSet, realm.elementClassNameSet},
		{nativeElementClassList, realm.elementClassList},
		{nativeElementDataset, realm.elementDataset},
		{nativeElementInnerHTMLGet, realm.elementInnerHTMLGet},
		{nativeElementInnerHTMLSet, realm.elementInnerHTMLSet},
		{nativeElementInsertAdjacentHTML, realm.elementInsertAdjacentHTML},
		{nativeElementStyle, realm.elementStyle},
		{nativeClassListValue, realm.classListValue},
		{nativeClassListLength, realm.classListLength},
		{nativeClassListAdd, realm.classListAdd},
		{nativeClassListRemove, realm.classListRemove},
		{nativeClassListContains, realm.classListContains},
		{nativeClassListToggle, realm.classListToggle},
		{nativeClassListReplace, realm.classListReplace},
		{nativeClassListKeys, realm.classListIteratorMethod("keys")},
		{nativeClassListValues, realm.classListIteratorMethod("values")},
		{nativeClassListEntries, realm.classListIteratorMethod("entries")},
		{nativeClassListForEach, realm.classListIteratorMethod("forEach")},
		{nativeClassListItem, realm.classListItem},
		{nativeClassListToString, realm.classListToString},
		{nativeNodeListItem, realm.nodeListItem},
		{nativeStyleCSSTextGet, realm.styleCSSTextGet},
		{nativeStyleCSSTextSet, realm.styleCSSTextSet},
		{nativeStyleLength, realm.styleLength},
		{nativeStyleGetPropertyValue, realm.styleGetPropertyValue},
		{nativeStyleGetPropertyPriority, realm.styleGetPropertyPriority},
		{nativeStyleSetProperty, realm.styleSetProperty},
		{nativeStyleRemoveProperty, realm.styleRemoveProperty},
		{nativeStyleItem, realm.styleItem},
		{nativeElementFormValueGet, realm.elementFormValueGet},
		{nativeElementFormValueSet, realm.elementFormValueSet},
		{nativeElementFormCheckedGet, realm.elementFormCheckedGet},
		{nativeElementFormCheckedSet, realm.elementFormCheckedSet},
		{nativeElementFormSelectedGet, realm.elementFormSelectedGet},
		{nativeElementFormSelectedSet, realm.elementFormSelectedSet},
		{nativeElementFormSelectedIndexGet, realm.elementFormSelectedIndexGet},
		{nativeElementFormSelectedIndexSet, realm.elementFormSelectedIndexSet},
		{nativeElementSelectionStartGet, realm.elementSelectionStartGet},
		{nativeElementSelectionStartSet, realm.elementSelectionStartSet},
		{nativeElementSelectionEndGet, realm.elementSelectionEndGet},
		{nativeElementSelectionEndSet, realm.elementSelectionEndSet},
		{nativeElementSelectionDirectionGet, realm.elementSelectionDirectionGet},
		{nativeElementSelectionDirectionSet, realm.elementSelectionDirectionSet},
		{nativeElementHiddenGet, realm.elementBoolAttrGet("hidden")},
		{nativeElementHiddenSet, realm.elementBoolAttrSet("hidden")},
		{nativeElementSetSelectionRange, realm.elementSetSelectionRange},
		{nativeElementSelect, realm.elementSelect},
		{nativeElementFocus, realm.elementFocus},
		{nativeElementBlur, realm.elementBlur},
		{nativeDocumentActiveElement, realm.documentActiveElement},
		{nativeDocumentScrollingElement, realm.documentScrollingElement},
		{nativeGlobalGetComputedStyle, realm.globalGetComputedStyle},
		{nativeComputedStyleCSSText, realm.computedStyleCSSText},
		{nativeComputedStyleLength, realm.computedStyleLength},
		{nativeComputedStyleGetPropertyValue, realm.computedStyleGetPropertyValue},
		{nativeComputedStyleGetPropertyPriority, realm.computedStyleGetPropertyPriority},
		{nativeComputedStyleItem, realm.computedStyleItem},
		{nativeElementGetBoundingClientRect, realm.elementGetBoundingClientRect},
		{nativeElementGetClientRects, realm.elementGetClientRects},
		{nativeElementClientWidth, realm.elementGeometryValue("clientWidth")},
		{nativeElementClientHeight, realm.elementGeometryValue("clientHeight")},
		{nativeElementOffsetWidth, realm.elementGeometryValue("offsetWidth")},
		{nativeElementOffsetHeight, realm.elementGeometryValue("offsetHeight")},
		{nativeElementScrollWidth, realm.elementGeometryValue("scrollWidth")},
		{nativeElementScrollHeight, realm.elementGeometryValue("scrollHeight")},
		{nativeElementScrollLeftGet, realm.elementGeometryValue("scrollLeft")},
		{nativeElementScrollLeftSet, realm.elementScrollSet(false)},
		{nativeElementScrollTopGet, realm.elementGeometryValue("scrollTop")},
		{nativeElementScrollTopSet, realm.elementScrollSet(true)},
		{nativeElementScrollIntoView, realm.elementScrollIntoView},
		{nativeScriptSourceGet, realm.elementURLAttrGet("src")},
		{nativeScriptSourceSet, realm.elementStringAttrSet("src")},
		{nativeScriptAsyncGet, realm.elementBoolAttrGet("async")},
		{nativeScriptAsyncSet, realm.elementBoolAttrSet("async")},
		{nativeElementClick, realm.elementClick},
		{nativeElementScrollTo, realm.elementScrollTo},
		{nativeWindowScrollTo, realm.windowScroll(false)},
		{nativeWindowScrollBy, realm.windowScroll(true)},
		{nativeHTMLDialogShow, realm.htmlDialogShow},
		{nativeHTMLDialogShowModal, realm.htmlDialogShow},
		{nativeHTMLDialogClose, realm.htmlDialogClose},
		{nativeHTMLDialogReturnValueGet, realm.htmlDialogReturnValueGet},
		{nativeHTMLDialogReturnValueSet, realm.htmlDialogReturnValueSet},
		{nativeElementInertGet, realm.elementBoolAttrGet("inert")},
		{nativeElementInertSet, realm.elementBoolAttrSet("inert")},
		{nativeElementTitleGet, realm.elementStringAttrGet("title")},
		{nativeElementTitleSet, realm.elementStringAttrSet("title")},
		{nativeElementDisabledGet, realm.elementBoolAttrGet("disabled")},
		{nativeElementDisabledSet, realm.elementBoolAttrSet("disabled")},
		{nativeElementTypeGet, realm.elementTypeGet},
		{nativeElementTypeSet, realm.elementStringAttrSet("type")},
		{nativeElementNameGet, realm.elementStringAttrGet("name")},
		{nativeElementNameSet, realm.elementStringAttrSet("name")},
		{nativeElementHrefGet, realm.elementURLAttrGet("href")},
		{nativeElementHrefSet, realm.elementStringAttrSet("href")},
		{nativeElementRelGet, realm.elementStringAttrGet("rel")},
		{nativeElementRelSet, realm.elementStringAttrSet("rel")},
		{nativeElementAsGet, realm.elementStringAttrGet("as")},
		{nativeElementAsSet, realm.elementStringAttrSet("as")},
		{nativeElementMediaGet, realm.elementStringAttrGet("media")},
		{nativeElementMediaSet, realm.elementStringAttrSet("media")},
		{nativeElementCrossOriginGet, realm.elementNullableAttrGet("crossorigin")},
		{nativeElementCrossOriginSet, realm.elementNullableAttrSet("crossorigin")},
		{nativeElementAltGet, realm.elementStringAttrGet("alt")},
		{nativeElementAltSet, realm.elementStringAttrSet("alt")},
		{nativeElementTargetGet, realm.elementStringAttrGet("target")},
		{nativeElementTargetSet, realm.elementStringAttrSet("target")},
		{nativeElementDownloadGet, realm.elementStringAttrGet("download")},
		{nativeElementDownloadSet, realm.elementStringAttrSet("download")},
		{nativeElementDeferGet, realm.elementBoolAttrGet("defer")},
		{nativeElementDeferSet, realm.elementBoolAttrSet("defer")},
		{nativeElementNoModuleGet, realm.elementBoolAttrGet("nomodule")},
		{nativeElementNoModuleSet, realm.elementBoolAttrSet("nomodule")},
		{nativeElementOpenGet, realm.elementBoolAttrGet("open")},
		{nativeElementOpenSet, realm.elementBoolAttrSet("open")},
		{nativeElementActionGet, realm.elementURLAttrGet("action")},
		{nativeElementActionSet, realm.elementStringAttrSet("action")},
		{nativeElementMethodGet, realm.elementStringAttrGet("method")},
		{nativeElementMethodSet, realm.elementStringAttrSet("method")},
		{nativeWindowInnerWidth, realm.windowGeometryValue("innerWidth")},
		{nativeWindowInnerHeight, realm.windowGeometryValue("innerHeight")},
		{nativeWindowDevicePixelRatio, realm.windowGeometryValue("devicePixelRatio")},
		{nativeWindowScrollX, realm.windowGeometryValue("scrollX")},
		{nativeWindowScrollY, realm.windowGeometryValue("scrollY")},
		{nativeVisualViewportZero, realm.visualViewportConstant(0)},
		{nativeVisualViewportScale, realm.visualViewportConstant(1)},
		{nativeDOMRectConstructor, realm.domRectConstructor},
		{nativeDOMRectToJSON, realm.domRectToJSON},
		{nativeDOMInterfaceConstructor, realm.domInterfaceConstructor},
		{nativeDocumentImportNode, realm.documentImportNode},
		{nativeDocumentAdoptNode, realm.documentAdoptNode},
		{nativeNodeRemove, realm.nodeRemove},
		{nativeTemplateContent, realm.templateContent},
		{nativeGlobalSetTimeout, realm.globalSetTimeout},
		{nativeGlobalClearTimeout, realm.globalClearTimeout},
		{nativeGlobalSetInterval, realm.globalSetInterval},
		{nativeGlobalClearInterval, realm.globalClearInterval},
		{nativeGlobalRequestAnimationFrame, realm.globalRequestAnimationFrame},
		{nativeGlobalCancelAnimationFrame, realm.globalCancelAnimationFrame},
		{nativePerformanceNow, realm.performanceNow},
		{nativePerformanceGetEntries, realm.performanceGetEntries},
		{nativePerformanceGetEntriesByType, realm.performanceGetEntriesByType},
		{nativePerformanceGetEntriesByName, realm.performanceGetEntriesByName},
		{nativePerformanceObserverConstructor, realm.performanceObserverConstructor},
		{nativePerformanceObserverObserve, realm.performanceObserverObserve},
		{nativePerformanceObserverDisconnect, realm.performanceObserverDisconnect},
		{nativePerformanceObserverTakeRecords, realm.performanceObserverTakeRecords},
		{nativeDocumentCreateTreeWalker, realm.documentCreateTreeWalker},
		{nativeTreeWalkerRoot, realm.treeWalkerRoot},
		{nativeTreeWalkerWhatToShow, realm.treeWalkerWhatToShow},
		{nativeTreeWalkerFilter, realm.treeWalkerFilter},
		{nativeTreeWalkerCurrentNodeGet, realm.treeWalkerCurrentNodeGet},
		{nativeTreeWalkerCurrentNodeSet, realm.treeWalkerCurrentNodeSet},
		{nativeTreeWalkerParentNode, realm.treeWalkerParentNode},
		{nativeTreeWalkerFirstChild, realm.treeWalkerFirstChild},
		{nativeTreeWalkerLastChild, realm.treeWalkerLastChild},
		{nativeTreeWalkerPreviousSibling, realm.treeWalkerPreviousSibling},
		{nativeTreeWalkerNextSibling, realm.treeWalkerNextSibling},
		{nativeTreeWalkerPreviousNode, realm.treeWalkerPreviousNode},
		{nativeTreeWalkerNextNode, realm.treeWalkerNextNode},
		{nativeDocumentCreateNodeIterator, realm.documentCreateNodeIterator},
		{nativeNodeIteratorRoot, realm.nodeIteratorRoot},
		{nativeNodeIteratorWhatToShow, realm.nodeIteratorWhatToShow},
		{nativeNodeIteratorFilter, realm.nodeIteratorFilter},
		{nativeNodeIteratorReferenceNode, realm.nodeIteratorReferenceNode},
		{nativeNodeIteratorPointerBeforeReferenceNode, realm.nodeIteratorPointerBeforeReferenceNode},
		{nativeNodeIteratorNextNode, realm.nodeIteratorNextNode},
		{nativeNodeIteratorDetach, realm.nodeIteratorDetach},
		{nativeMutationObserverConstructor, realm.mutationObserverConstructor},
		{nativeMutationObserverObserve, realm.mutationObserverObserve},
		{nativeMutationObserverDisconnect, realm.mutationObserverDisconnect},
		{nativeMutationObserverTakeRecords, realm.mutationObserverTakeRecords},
		{nativeResizeObserverConstructor, realm.resizeObserverConstructor},
		{nativeResizeObserverObserve, realm.resizeObserverObserve},
		{nativeResizeObserverUnobserve, realm.resizeObserverUnobserve},
		{nativeResizeObserverDisconnect, realm.resizeObserverDisconnect},
		{nativeResizeObserverTakeRecords, realm.resizeObserverTakeRecords},
		{nativeIntersectionObserverConstructor, realm.intersectionObserverConstructor},
		{nativeIntersectionObserverObserve, realm.intersectionObserverObserve},
		{nativeIntersectionObserverUnobserve, realm.intersectionObserverUnobserve},
		{nativeIntersectionObserverDisconnect, realm.intersectionObserverDisconnect},
		{nativeIntersectionObserverTakeRecords, realm.intersectionObserverTakeRecords},
		{nativeEventTargetAdd, realm.eventTargetAdd},
		{nativeEventTargetRemove, realm.eventTargetRemove},
		{nativeEventTargetDispatch, realm.eventTargetDispatch},
		{nativeEventConstructor, realm.eventConstructor},
		{nativeCustomEventConstructor, realm.customEventConstructor},
		{nativeKeyboardEventConstructor, realm.keyboardEventConstructor},
		{nativeInputEventConstructor, realm.inputEventConstructor},
		{nativeCompositionEventConstructor, realm.compositionEventConstructor},
		{nativeKeyboardEventGetModifierState, realm.keyboardEventGetModifierState},
		{nativeEventPreventDefault, realm.eventPreventDefault},
		{nativeEventStopPropagation, realm.eventStopPropagation},
		{nativeEventStopImmediatePropagation, realm.eventStopImmediatePropagation},
		{nativeEventComposedPath, realm.eventComposedPath},
		{nativeModuleDynamicImport, realm.moduleDynamicImport},
		{nativeModuleAsyncRunSelf, realm.moduleAsyncRunSelf},
		{nativeModuleAsyncSettled, realm.moduleAsyncSettled},
		{nativeModuleAsyncRejected, realm.moduleAsyncRejected},
		{nativeModuleDynamicImportFulfilled, realm.moduleDynamicImportFulfilled},
		{nativeModuleDynamicImportRejected, realm.moduleDynamicImportRejected},
		{nativeModuleImportMetaResolve, realm.moduleImportMetaResolve},
		{nativeDocumentCreateRange, realm.documentCreateRange},
		{nativeDocumentGetSelection, realm.documentGetSelection},
		{nativeRangeStartContainer, realm.rangeStartContainer},
		{nativeRangeStartOffset, realm.rangeStartOffset},
		{nativeRangeEndContainer, realm.rangeEndContainer},
		{nativeRangeEndOffset, realm.rangeEndOffset},
		{nativeRangeCollapsed, realm.rangeCollapsed},
		{nativeRangeCommonAncestor, realm.rangeCommonAncestor},
		{nativeRangeSetStart, realm.rangeSetStart},
		{nativeRangeSetEnd, realm.rangeSetEnd},
		{nativeRangeSelectNode, realm.rangeSelectNode},
		{nativeRangeSelectNodeContents, realm.rangeSelectNodeContents},
		{nativeRangeCollapse, realm.rangeCollapse},
		{nativeRangeCloneRange, realm.rangeCloneRange},
		{nativeRangeCloneContents, realm.rangeCloneContents},
		{nativeRangeExtractContents, realm.rangeExtractContents},
		{nativeRangeDeleteContents, realm.rangeDeleteContents},
		{nativeRangeInsertNode, realm.rangeInsertNode},
		{nativeRangeDetach, realm.rangeDetach},
		{nativeSelectionAnchorNode, realm.selectionAnchorNode},
		{nativeSelectionAnchorOffset, realm.selectionAnchorOffset},
		{nativeSelectionFocusNode, realm.selectionFocusNode},
		{nativeSelectionFocusOffset, realm.selectionFocusOffset},
		{nativeSelectionIsCollapsed, realm.selectionIsCollapsed},
		{nativeSelectionRangeCount, realm.selectionRangeCount},
		{nativeSelectionType, realm.selectionType},
		{nativeSelectionGetRangeAt, realm.selectionGetRangeAt},
		{nativeSelectionAddRange, realm.selectionAddRange},
		{nativeSelectionRemoveAllRanges, realm.selectionRemoveAllRanges},
		{nativeSelectionCollapse, realm.selectionCollapse},
		{nativeSelectionCollapseToStart, realm.selectionCollapseToStart},
		{nativeSelectionCollapseToEnd, realm.selectionCollapseToEnd},
		{nativeSelectionSelectAllChildren, realm.selectionSelectAllChildren},
		{nativeSelectionDeleteFromDocument, realm.selectionDeleteFromDocument},
		{nativeSelectionToString, realm.selectionToString},
		{nativeSelectionSetBaseAndExtent, realm.selectionSetBaseAndExtent},
		{nativeElementContentEditableGet, realm.elementContentEditableGet},
		{nativeElementContentEditableSet, realm.elementContentEditableSet},
		{nativeElementIsContentEditableGet, realm.elementIsContentEditableGet},
		{nativeNodeFirstElementChild, realm.nodeRelation(browser.RelationFirstElementChild)},
		{nativeNodeLastElementChild, realm.nodeRelation(browser.RelationLastElementChild)},
		{nativeNodePreviousElementSibling, realm.nodeRelation(browser.RelationPreviousElementSibling)},
		{nativeNodeNextElementSibling, realm.nodeRelation(browser.RelationNextElementSibling)},
		{nativeDOMExceptionConstructor, realm.domExceptionConstructor},
		{nativeDOMExceptionToString, realm.domExceptionToString},
		{nativeURLSearchParamsConstructor, realm.urlSearchParamsConstructor},
		{nativeURLSearchParamsAppend, realm.urlSearchParamsAppend},
		{nativeURLSearchParamsDelete, realm.urlSearchParamsDelete},
		{nativeURLSearchParamsGet, realm.urlSearchParamsGet},
		{nativeURLSearchParamsGetAll, realm.urlSearchParamsGetAll},
		{nativeURLSearchParamsHas, realm.urlSearchParamsHas},
		{nativeURLSearchParamsSet, realm.urlSearchParamsSet},
		{nativeURLSearchParamsSort, realm.urlSearchParamsSort},
		{nativeURLSearchParamsToString, realm.urlSearchParamsToString},
		{nativeURLSearchParamsKeys, realm.urlSearchParamsKeys},
		{nativeURLSearchParamsValues, realm.urlSearchParamsValues},
		{nativeURLSearchParamsEntries, realm.urlSearchParamsEntries},
		{nativeURLSearchParamsForEach, realm.urlSearchParamsForEach},
		{nativeURLSearchParamsSize, realm.urlSearchParamsSize},
		{nativeURLConstructor, realm.urlConstructor},
		{nativeURLCanParse, realm.urlCanParse},
		{nativeURLToString, realm.urlToString},
		{nativeURLToJSON, realm.urlToJSON},
		{nativeURLHrefGet, realm.urlHrefGet},
		{nativeURLHrefSet, realm.urlHrefSet},
		{nativeURLOrigin, realm.urlOrigin},
		{nativeURLProtocolGet, realm.urlProtocolGet},
		{nativeURLProtocolSet, realm.urlProtocolSet},
		{nativeURLUsernameGet, realm.urlUsernameGet},
		{nativeURLUsernameSet, realm.urlUsernameSet},
		{nativeURLPasswordGet, realm.urlPasswordGet},
		{nativeURLPasswordSet, realm.urlPasswordSet},
		{nativeURLHostGet, realm.urlHostGet},
		{nativeURLHostSet, realm.urlHostSet},
		{nativeURLHostnameGet, realm.urlHostnameGet},
		{nativeURLHostnameSet, realm.urlHostnameSet},
		{nativeURLPortGet, realm.urlPortGet},
		{nativeURLPortSet, realm.urlPortSet},
		{nativeURLPathnameGet, realm.urlPathnameGet},
		{nativeURLPathnameSet, realm.urlPathnameSet},
		{nativeURLSearchGet, realm.urlSearchGet},
		{nativeURLSearchSet, realm.urlSearchSet},
		{nativeURLSearchParams, realm.urlSearchParams},
		{nativeURLHashGet, realm.urlHashGet},
		{nativeURLHashSet, realm.urlHashSet},
		{nativeTextEncoderConstructor, realm.textEncoderConstructor},
		{nativeTextEncoderEncode, realm.textEncoderEncode},
		{nativeTextEncoderEncodeInto, realm.textEncoderEncodeInto},
		{nativeTextEncoderEncoding, realm.textEncoderEncoding},
		{nativeTextDecoderConstructor, realm.textDecoderConstructor},
		{nativeTextDecoderDecode, realm.textDecoderDecode},
		{nativeTextDecoderEncoding, realm.textDecoderEncoding},
		{nativeTextDecoderFatal, realm.textDecoderFatal},
		{nativeTextDecoderIgnoreBOM, realm.textDecoderIgnoreBOM},
		{nativeUint8ArraySet, realm.uint8ArraySet},
		{nativeUint8ArraySlice, realm.uint8ArraySlice},
		{nativeUint8ArraySubarray, realm.uint8ArraySubarray},
		{nativeUint8ArrayFill, realm.uint8ArrayFill},
		{nativeTypedArrayReverse, realm.typedArrayReverse},
		{nativeTypedArrayAt, realm.typedArrayAt},
		{nativeTypedArrayIndexOf, realm.typedArrayIndexOf},
		{nativeTypedArrayLastIndexOf, realm.typedArrayLastIndexOf},
		{nativeTypedArrayIncludes, realm.typedArrayIncludes},
		{nativeTypedArrayJoin, realm.typedArrayJoin},
		{nativeTypedArrayCopyWithin, realm.typedArrayCopyWithin},
		{nativeTypedArrayForEach, realm.typedArrayForEach},
		{nativeTypedArrayMap, realm.typedArrayMap},
		{nativeTypedArrayFilter, realm.typedArrayFilter},
		{nativeTypedArrayEvery, realm.typedArrayEvery},
		{nativeTypedArraySome, realm.typedArraySome},
		{nativeTypedArrayFind, realm.typedArrayFind},
		{nativeTypedArrayFindIndex, realm.typedArrayFindIndex},
		{nativeTypedArrayReduce, realm.typedArrayReduce},
		{nativeTypedArrayReduceRight, realm.typedArrayReduceRight},
		{nativeTypedArraySort, realm.typedArraySort},
		{nativeArrayBufferConstructor, realm.arrayBufferConstructor},
		{nativeArrayBufferIsView, realm.arrayBufferIsView},
		{nativeArrayBufferSlice, realm.arrayBufferSlice},
		{nativeDataViewConstructor, realm.dataViewConstructor},
		{nativeDataViewBufferGet, realm.dataViewBufferGet},
		{nativeDataViewByteOffsetGet, realm.dataViewByteOffsetGet},
		{nativeDataViewByteLengthGet, realm.dataViewByteLengthGet},
		{nativeDataViewGetInt8, realm.dataViewGet(1, dataViewDecodeInt8)},
		{nativeDataViewGetUint8, realm.dataViewGet(1, dataViewDecodeUint8)},
		{nativeDataViewGetInt16, realm.dataViewGet(2, dataViewDecodeInt16)},
		{nativeDataViewGetUint16, realm.dataViewGet(2, dataViewDecodeUint16)},
		{nativeDataViewGetInt32, realm.dataViewGet(4, dataViewDecodeInt32)},
		{nativeDataViewGetUint32, realm.dataViewGet(4, dataViewDecodeUint32)},
		{nativeDataViewGetFloat32, realm.dataViewGet(4, dataViewDecodeFloat32)},
		{nativeDataViewGetFloat64, realm.dataViewGet(8, dataViewDecodeFloat64)},
		{nativeDataViewSetInt8, realm.dataViewSet(1, dataViewEncodeInt8)},
		{nativeDataViewSetUint8, realm.dataViewSet(1, dataViewEncodeUint8)},
		{nativeDataViewSetInt16, realm.dataViewSet(2, dataViewEncodeInt16)},
		{nativeDataViewSetUint16, realm.dataViewSet(2, dataViewEncodeUint16)},
		{nativeDataViewSetInt32, realm.dataViewSet(4, dataViewEncodeInt32)},
		{nativeDataViewSetUint32, realm.dataViewSet(4, dataViewEncodeUint32)},
		{nativeDataViewSetFloat32, realm.dataViewSet(4, dataViewEncodeFloat32)},
		{nativeDataViewSetFloat64, realm.dataViewSet(8, dataViewEncodeFloat64)},
		{nativeMatchMedia, realm.matchMedia},
		{nativeMediaQueryNoop, realm.mediaQueryNoop},
		{nativeMediaQueryDispatch, realm.mediaQueryDispatch},
		{nativeImageConstructor, realm.imageConstructor},
		{nativeImageCompleteGet, realm.imageCompleteGet},
		{nativeImageNaturalWidthGet, realm.imageNaturalWidthGet},
		{nativeImageNaturalHeightGet, realm.imageNaturalHeightGet},
		{nativeImageWidthGet, realm.imageDimensionGet(false)},
		{nativeImageWidthSet, realm.imageDimensionSet("width")},
		{nativeImageHeightGet, realm.imageDimensionGet(true)},
		{nativeImageHeightSet, realm.imageDimensionSet("height")},
		{nativeImageCurrentSrcGet, realm.imageCurrentSrcGet},
		{nativeHistoryPushState, realm.historyPushState},
		{nativeHistoryReplaceState, realm.historyReplaceState},
		{nativeHistoryGo, realm.historyGo},
		{nativeHistoryBack, realm.historyBack},
		{nativeHistoryForward, realm.historyForward},
		{nativeHistoryLengthGet, realm.historyLengthGet},
		{nativeHistoryStateGet, realm.historyStateGet},
		{nativeHistoryScrollRestorationGet, realm.historyScrollRestorationGet},
		{nativeHistoryScrollRestorationSet, realm.historyScrollRestorationSet},
		{nativeLocationAssign, realm.locationAssign},
		{nativeLocationReplace, realm.locationReplace},
		{nativeLocationReload, realm.locationReload},
		{nativeLocationToString, realm.locationToString},
		{nativeGlobalFetch, realm.globalFetch},
		{nativeCryptoRandomUUID, realm.cryptoRandomUUID},
		{nativeCryptoGetRandomValues, realm.cryptoGetRandomValues},
		{nativeAbortControllerConstructor, realm.abortControllerConstructor},
		{nativeAbortControllerAbort, realm.abortControllerAbort},
		{nativeAbortSignalConstructor, realm.abortSignalConstructor},
		{nativeAbortSignalAbort, realm.abortSignalAbort},
		{nativeAbortSignalAny, realm.abortSignalAny},
		{nativeAbortSignalThrowIfAborted, realm.abortSignalThrowIfAborted},
		{nativeAbortSignalAddEventListener, realm.abortSignalAddEventListener},
		{nativeAbortSignalRemoveEventListener, realm.abortSignalRemoveEventListener},
		{nativeHeadersConstructor, realm.headersConstructor},
		{nativeHeadersAppend, realm.headersAppend},
		{nativeHeadersDelete, realm.headersDelete},
		{nativeHeadersGet, realm.headersGet},
		{nativeHeadersHas, realm.headersHas},
		{nativeHeadersSet, realm.headersSet},
		{nativeHeadersForEach, realm.headersForEach},
		{nativeRequestConstructor, realm.requestConstructor},
		{nativeResponseConstructor, realm.responseConstructor},
		{nativeResponseText, realm.responseText},
		{nativeResponseJSON, realm.responseJSON},
		{nativeResponseArrayBuffer, realm.responseArrayBuffer},
		{nativeResponseClone, realm.responseClone},
		{nativeStorageGetItem, realm.storageGetItem},
		{nativeStorageSetItem, realm.storageSetItem},
		{nativeStorageRemoveItem, realm.storageRemoveItem},
		{nativeStorageClear, realm.storageClear},
		{nativeStorageKey, realm.storageKey},
		{nativeStorageLength, realm.storageLength},
		{nativeDocumentCookieGet, realm.documentCookieGet},
		{nativeDocumentCookieSet, realm.documentCookieSet},
		{nativeWebSocketConstructor, realm.webSocketConstructor},
		{nativeWebSocketSend, realm.webSocketSend},
		{nativeWebSocketClose, realm.webSocketClose},
		{nativeWebSocketAddEventListener, realm.webSocketAddEventListener},
		{nativeWebSocketRemoveEventListener, realm.webSocketRemoveEventListener},
		{nativeNodeAppend, realm.nodeConvenienceMutation(dom.MutationAppend)},
		{nativeNodePrepend, realm.nodeConvenienceMutation(dom.MutationPrepend)},
		{nativeNodeBefore, realm.nodeConvenienceMutation(dom.MutationBefore)},
		{nativeNodeAfter, realm.nodeConvenienceMutation(dom.MutationAfter)},
		{nativeNodeReplaceWith, realm.nodeConvenienceMutation(dom.MutationReplaceWith)},
		{nativeNodeReplaceChildren, realm.nodeConvenienceMutation(dom.MutationReplaceChildren)},
		{nativeElementFormOwner, realm.elementFormOwner},
		{nativeElementFormElements, realm.elementFormCollection(dom.FormElementCollection)},
		{nativeElementSelectOptions, realm.elementFormCollection(dom.SelectOptionCollection)},
		{nativeHTMLCollectionItem, realm.htmlCollectionItem},
		{nativeHTMLCollectionNamedItem, realm.htmlCollectionNamedItem},
		{nativeHTMLFormElementReset, realm.htmlFormReset},
		{nativeHTMLFormElementCheckValidity, realm.htmlFormCheckValidity},
		{nativeHTMLFormElementReportValidity, realm.htmlFormCheckValidity},
		{nativeHTMLFormElementSubmit, realm.htmlFormSubmit},
		{nativeHTMLFormElementRequestSubmit, realm.htmlFormRequestSubmit},
		{nativeFormDataConstructor, realm.formDataConstructor},
		{nativeFormDataAppend, realm.formDataAppend},
		{nativeFormDataDelete, realm.formDataDelete},
		{nativeFormDataGet, realm.formDataGet},
		{nativeFormDataGetAll, realm.formDataGetAll},
		{nativeFormDataHas, realm.formDataHas},
		{nativeFormDataSet, realm.formDataSet},
		{nativeFormDataKeys, realm.formDataKeys},
		{nativeFormDataValues, realm.formDataValues},
		{nativeFormDataEntries, realm.formDataEntries},
		{nativeFormDataForEach, realm.formDataForEach},
		{nativeElementDefaultCheckedGet, realm.elementReflectedBoolean("checked", false)},
		{nativeElementDefaultCheckedSet, realm.elementReflectedBoolean("checked", true)},
		{nativeElementDefaultSelectedGet, realm.elementReflectedBoolean("selected", false)},
		{nativeElementDefaultSelectedSet, realm.elementReflectedBoolean("selected", true)},
		{nativeElementFormIndeterminateGet, realm.elementFormIndeterminateGet},
		{nativeElementFormIndeterminateSet, realm.elementFormIndeterminateSet},
	}
	for index, name := range consoleMethodNames {
		registrations = append(registrations, nativeRegistration{
			id:       nativeConsoleMethod + uint64(index),
			callback: realm.consoleMethod(name),
		})
	}
	for _, spec := range typedArraySpecs {
		registrations = append(registrations,
			nativeRegistration{id: spec.nativeCtor, callback: realm.typedArrayConstructorFor(spec)},
			nativeRegistration{id: spec.nativeFrom, callback: realm.typedArrayFromFor(spec)},
		)
	}
	registrations = append(registrations, realm.canvasNativeRegistrations()...)
	registrations = append(registrations, realm.mediaNativeRegistrations()...)
	for _, registration := range registrations {
		if err := realm.interpreter.RegisterNative(registration.id, registration.callback); err != nil {
			return err
		}
	}
	return realm.interpreter.RegisterPropertyInterceptor(browserruntime.PropertyInterceptor{
		Get: realm.facadePropertyGet, Set: realm.facadePropertySet, Delete: realm.facadePropertyDelete, OwnKeys: realm.facadeOwnKeys,
	})
}

func (realm *Realm) prepareBrowserBindingsLocked(context *browserruntime.TaskContext) error {
	window, found, err := globalRef(context, realm.active.Global, bindingWindow)
	if err != nil {
		return err
	}
	if found {
		bindings := &browserBindings{window: window}
		for _, item := range []struct {
			name        string
			destination *memory.Ref
		}{
			{bindingDocument, &bindings.document},
			{bindingPerformance, &bindings.performance},
			{bindingHistory, &bindings.history},
			{bindingLocation, &bindings.location},
			{"visualViewport", &bindings.visualViewport},
			{bindingWindowPrototype, &bindings.windowPrototype},
			{bindingDocumentPrototype, &bindings.documentPrototype},
			{bindingNodePrototype, &bindings.nodePrototype},
			{bindingElementPrototype, &bindings.elementPrototype},
			{bindingHTMLElementPrototype, &bindings.htmlElementPrototype},
			{bindingHTMLFormElementPrototype, &bindings.htmlFormElementPrototype},
			{bindingHTMLInputElementPrototype, &bindings.htmlInputElementPrototype},
			{bindingHTMLTextAreaElementPrototype, &bindings.htmlTextAreaElementPrototype},
			{bindingHTMLSelectElementPrototype, &bindings.htmlSelectElementPrototype},
			{bindingHTMLOptionElementPrototype, &bindings.htmlOptionElementPrototype},
			{bindingHTMLButtonElementPrototype, &bindings.htmlButtonElementPrototype},
			{bindingHTMLDivElementPrototype, &bindings.htmlDivElementPrototype},
			{bindingHTMLBRElementPrototype, &bindings.htmlBRElementPrototype},
			{bindingHTMLIFrameElementPrototype, &bindings.htmlIFrameElementPrototype},
			{bindingHTMLHeadElementPrototype, &bindings.htmlHeadElementPrototype},
			{bindingHTMLScriptElementPrototype, &bindings.htmlScriptElementPrototype},
			{bindingHTMLStyleElementPrototype, &bindings.htmlStyleElementPrototype},
			{bindingHTMLLinkElementPrototype, &bindings.htmlLinkElementPrototype},
			{bindingHTMLAnchorElementPrototype, &bindings.htmlAnchorElementPrototype},
			{bindingHTMLDialogElementPrototype, &bindings.htmlDialogElementPrototype},
			{bindingHTMLMediaElementPrototype, &bindings.htmlMediaElementPrototype},
			{bindingHTMLImageElementPrototype, &bindings.htmlImageElementPrototype},
			{bindingHTMLCanvasElementPrototype, &bindings.htmlCanvasElementPrototype},
			{bindingCanvasRenderingContext2DProto, &bindings.canvas2DPrototype},
			{bindingCanvasRenderingContext2DCtor, &bindings.canvas2DConstructor},
			{bindingImageDataPrototype, &bindings.imageDataPrototype},
			{bindingImageDataConstructor, &bindings.imageDataConstructor},
			{bindingHTMLCollectionPrototype, &bindings.htmlCollectionPrototype},
			{bindingNodeListPrototype, &bindings.nodeListPrototype},
			{bindingInputEventPrototype, &bindings.inputEventPrototype},
			{bindingCompositionEventPrototype, &bindings.compositionEventPrototype},
			{bindingKeyboardEventPrototype, &bindings.keyboardEventPrototype},
			{bindingTemplatePrototype, &bindings.templatePrototype},
			{bindingTextPrototype, &bindings.textPrototype},
			{bindingFragmentPrototype, &bindings.fragmentPrototype},
			{bindingShadowRootPrototype, &bindings.shadowRootPrototype},
			{bindingEventPrototype, &bindings.eventPrototype},
			{bindingClassListPrototype, &bindings.classListPrototype},
			{bindingDatasetPrototype, &bindings.datasetPrototype},
			{bindingStylePrototype, &bindings.stylePrototype},
			{bindingComputedStylePrototype, &bindings.computedStylePrototype},
			{bindingDOMRectPrototype, &bindings.domRectPrototype},
			{bindingMutationObserverPrototype, &bindings.mutationObserverPrototype},
			{bindingMutationObserverConstructor, &bindings.mutationObserverConstructor},
			{bindingResizeObserverPrototype, &bindings.resizeObserverPrototype},
			{bindingResizeObserverConstructor, &bindings.resizeObserverConstructor},
			{bindingIntersectionObserverPrototype, &bindings.intersectionObserverPrototype},
			{bindingIntersectionObserverConstructor, &bindings.intersectionObserverConstructor},
			{bindingPerformanceObserverPrototype, &bindings.performanceObserverPrototype},
			{bindingPerformanceObserverConstructor, &bindings.performanceObserverConstructor},
			{bindingTreeWalkerPrototype, &bindings.treeWalkerPrototype},
			{bindingTreeWalkerConstructor, &bindings.treeWalkerConstructor},
			{bindingNodeIteratorPrototype, &bindings.nodeIteratorPrototype},
			{bindingNodeIteratorConstructor, &bindings.nodeIteratorConstructor},
			{bindingNodeFilter, &bindings.nodeFilter},
			{bindingDOMExceptionPrototype, &bindings.domExceptionPrototype},
			{bindingDOMExceptionConstructor, &bindings.domExceptionConstructor},
			{bindingURLSearchParamsPrototype, &bindings.urlSearchParamsPrototype},
			{bindingURLSearchParamsConstructor, &bindings.urlSearchParamsConstructor},
			{bindingFormDataPrototype, &bindings.formDataPrototype},
			{bindingFormDataConstructor, &bindings.formDataConstructor},
			{bindingURLPrototype, &bindings.urlPrototype},
			{bindingURLConstructor, &bindings.urlConstructor},
			{bindingTextEncoderPrototype, &bindings.textEncoderPrototype},
			{bindingTextEncoderConstructor, &bindings.textEncoderConstructor},
			{bindingTextDecoderPrototype, &bindings.textDecoderPrototype},
			{bindingTextDecoderConstructor, &bindings.textDecoderConstructor},
			{bindingUint8ArrayPrototype, &bindings.uint8ArrayPrototype},
			{bindingUint8ArrayConstructor, &bindings.uint8ArrayConstructor},
			{bindingArrayBufferPrototype, &bindings.arrayBufferPrototype},
			{bindingArrayBufferConstructor, &bindings.arrayBufferConstructor},
			{bindingDataViewPrototype, &bindings.dataViewPrototype},
			{bindingDataViewConstructor, &bindings.dataViewConstructor},
			{bindingHeadersPrototype, &bindings.headersPrototype},
			{bindingHeadersConstructor, &bindings.headersConstructor},
			{bindingRequestPrototype, &bindings.requestPrototype},
			{bindingRequestConstructor, &bindings.requestConstructor},
			{bindingResponsePrototype, &bindings.responsePrototype},
			{bindingResponseConstructor, &bindings.responseConstructor},
			{bindingStoragePrototype, &bindings.storagePrototype},
			{bindingStorageConstructor, &bindings.storageConstructor},
			{bindingLocalStorage, &bindings.localStorage},
			{bindingSessionStorage, &bindings.sessionStorage},
			{bindingWebSocketPrototype, &bindings.webSocketPrototype},
			{bindingWebSocketConstructor, &bindings.webSocketConstructor},
			{bindingWebSocketCache, &bindings.webSocketCache},
			{bindingAbortControllerPrototype, &bindings.abortControllerPrototype},
			{bindingAbortControllerConstructor, &bindings.abortControllerConstructor},
			{bindingAbortSignalPrototype, &bindings.abortSignalPrototype},
			{bindingAbortSignalConstructor, &bindings.abortSignalConstructor},
			{bindingRangePrototype, &bindings.rangePrototype},
			{bindingSelectionPrototype, &bindings.selectionPrototype},
			{bindingSelection, &bindings.selection},
			{bindingWrapperCache, &bindings.wrapperCache},
			{bindingCallbackCache, &bindings.callbackCache},
			{bindingFacadeCache, &bindings.facadeCache},
			{bindingCollectionCache, &bindings.collectionCache},
			{bindingObserverCache, &bindings.observerCache},
			{bindingModuleCache, &bindings.moduleCache},
		} {
			ref, exists, lookupErr := globalRef(context, realm.active.Global, item.name)
			if lookupErr != nil {
				return lookupErr
			}
			if !exists {
				return fmt.Errorf("nativeengine: missing retained browser binding %q", item.name)
			}
			*item.destination = ref
		}
		realm.bindings = bindings
		return nil
	}
	return realm.installBrowserBindingsLocked(context)
}

func (realm *Realm) installBrowserBindingsLocked(context *browserruntime.TaskContext) error {
	documentHost, ok := realm.host.(browser.DOMDocumentHost)
	if !ok {
		return fmt.Errorf("nativeengine: browser host does not expose document metadata")
	}
	metadata, err := documentHost.DocumentMetadata()
	if err != nil {
		return err
	}
	bindings := &browserBindings{}
	for _, destination := range []*memory.Ref{
		&bindings.windowPrototype,
		&bindings.computedStylePrototype,
	} {
		*destination, err = context.NewHeapObject()
		if err != nil {
			return err
		}
	}
	domRectName, err := newString(context, "DOMRect")
	if err != nil {
		return err
	}
	domRectConstructor, err := context.NewNativeConstructor(domRectName, memory.RefValue(realm.active.Global), 4, nativeDOMRectConstructor)
	if err != nil {
		return err
	}
	bindings.domRectPrototype, err = constructorPrototype(context, domRectConstructor, "DOMRect")
	if err != nil {
		return err
	}
	historyConstructor, err := realm.newDOMInterfaceConstructor(context, "History", realm.active.ObjectPrototype)
	if err != nil {
		return err
	}
	historyPrototype, err := constructorPrototype(context, historyConstructor, "History")
	if err != nil {
		return err
	}
	locationConstructor, err := realm.newDOMInterfaceConstructor(context, "Location", realm.active.ObjectPrototype)
	if err != nil {
		return err
	}
	locationPrototype, err := constructorPrototype(context, locationConstructor, "Location")
	if err != nil {
		return err
	}
	domInterfaces, err := realm.newDOMInterfaces(context, bindings)
	if err != nil {
		return err
	}
	eventConstructor, eventPrototype, err := realm.newEventConstructor(context, "Event", nativeEventConstructor, memory.Ref{})
	if err != nil {
		return err
	}
	bindings.eventPrototype = eventPrototype
	customEventConstructor, _, err := realm.newEventConstructor(context, "CustomEvent", nativeCustomEventConstructor, eventPrototype)
	if err != nil {
		return err
	}
	keyboardEventConstructor, keyboardEventPrototype, err := realm.newEventConstructor(context, "KeyboardEvent", nativeKeyboardEventConstructor, eventPrototype)
	if err != nil {
		return err
	}
	bindings.keyboardEventPrototype = keyboardEventPrototype
	getModifierState, err := realm.newNativeFunction(context, "getModifierState", 1, nativeKeyboardEventGetModifierState)
	if err != nil {
		return err
	}
	if err := defineData(context, keyboardEventPrototype, "getModifierState", memory.RefValue(getModifierState), true, false, true); err != nil {
		return err
	}
	inputEventConstructor, inputEventPrototype, err := realm.newEventConstructor(context, "InputEvent", nativeInputEventConstructor, eventPrototype)
	if err != nil {
		return err
	}
	bindings.inputEventPrototype = inputEventPrototype
	compositionEventConstructor, compositionEventPrototype, err := realm.newEventConstructor(context, "CompositionEvent", nativeCompositionEventConstructor, eventPrototype)
	if err != nil {
		return err
	}
	bindings.compositionEventPrototype = compositionEventPrototype
	bindings.wrapperCache, err = context.NewMap()
	if err != nil {
		return err
	}
	bindings.callbackCache, err = context.NewMap()
	if err != nil {
		return err
	}
	bindings.facadeCache, err = context.NewMap()
	if err != nil {
		return err
	}
	bindings.collectionCache, err = context.NewMap()
	if err != nil {
		return err
	}
	bindings.observerCache, err = context.NewMap()
	if err != nil {
		return err
	}
	bindings.moduleCache, err = context.NewMap()
	if err != nil {
		return err
	}
	bindings.mutationObserverConstructor, bindings.mutationObserverPrototype, err = realm.newMutationObserverConstructor(context)
	if err != nil {
		return err
	}
	bindings.resizeObserverConstructor, bindings.resizeObserverPrototype, err = realm.newResizeObserverConstructor(context)
	if err != nil {
		return err
	}
	bindings.intersectionObserverConstructor, bindings.intersectionObserverPrototype, err = realm.newIntersectionObserverConstructor(context)
	if err != nil {
		return err
	}
	bindings.performanceObserverConstructor, bindings.performanceObserverPrototype, err = realm.newPerformanceObserverConstructor(context)
	if err != nil {
		return err
	}
	bindings.treeWalkerConstructor, err = realm.newDOMInterfaceConstructor(context, "TreeWalker", realm.active.ObjectPrototype)
	if err != nil {
		return err
	}
	bindings.treeWalkerPrototype, err = constructorPrototype(context, bindings.treeWalkerConstructor, "TreeWalker")
	if err != nil {
		return err
	}
	bindings.nodeIteratorConstructor, err = realm.newDOMInterfaceConstructor(context, "NodeIterator", realm.active.ObjectPrototype)
	if err != nil {
		return err
	}
	bindings.nodeIteratorPrototype, err = constructorPrototype(context, bindings.nodeIteratorConstructor, "NodeIterator")
	if err != nil {
		return err
	}
	bindings.nodeFilter, err = newNodeFilter(context)
	if err != nil {
		return err
	}
	bindings.domExceptionConstructor, bindings.domExceptionPrototype, err = realm.newDOMExceptionConstructor(context)
	if err != nil {
		return err
	}
	bindings.urlSearchParamsConstructor, bindings.urlSearchParamsPrototype, err = realm.newURLSearchParamsConstructor(context)
	if err != nil {
		return err
	}
	bindings.formDataConstructor, bindings.formDataPrototype, err = realm.newFormDataConstructor(context)
	if err != nil {
		return err
	}
	bindings.urlConstructor, bindings.urlPrototype, err = realm.newURLConstructor(context)
	if err != nil {
		return err
	}
	bindings.textEncoderConstructor, bindings.textEncoderPrototype,
		bindings.textDecoderConstructor, bindings.textDecoderPrototype, err = realm.newTextCodecConstructors(context)
	if err != nil {
		return err
	}
	typedArrayConstructors, uint8Constructor, uint8Prototype, err := realm.installTypedArrayConstructors(context)
	if err != nil {
		return err
	}
	bindings.uint8ArrayConstructor = uint8Constructor
	bindings.uint8ArrayPrototype = uint8Prototype
	bindings.arrayBufferConstructor, bindings.arrayBufferPrototype, err = realm.newArrayBufferConstructor(context)
	if err != nil {
		return err
	}
	bindings.dataViewConstructor, bindings.dataViewPrototype, err = realm.newDataViewConstructor(context)
	if err != nil {
		return err
	}
	bindings.headersConstructor, bindings.headersPrototype,
		bindings.requestConstructor, bindings.requestPrototype,
		bindings.responseConstructor, bindings.responsePrototype, err = realm.newFetchConstructors(context)
	if err != nil {
		return err
	}
	bindings.storageConstructor, bindings.storagePrototype, bindings.localStorage, bindings.sessionStorage, err = realm.newStorageBindings(context)
	if err != nil {
		return err
	}
	bindings.webSocketConstructor, bindings.webSocketPrototype, err = realm.newWebSocketConstructor(context)
	if err != nil {
		return err
	}
	bindings.webSocketCache, err = context.NewMap()
	if err != nil {
		return err
	}
	bindings.abortControllerConstructor, bindings.abortControllerPrototype,
		bindings.abortSignalConstructor, bindings.abortSignalPrototype, err = realm.newAbortConstructors(context)
	if err != nil {
		return err
	}
	rangeConstructor, err := realm.newDOMInterfaceConstructor(context, "Range", realm.active.ObjectPrototype)
	if err != nil {
		return err
	}
	bindings.rangePrototype, err = constructorPrototype(context, rangeConstructor, "Range")
	if err != nil {
		return err
	}
	selectionConstructor, err := realm.newDOMInterfaceConstructor(context, "Selection", realm.active.ObjectPrototype)
	if err != nil {
		return err
	}
	bindings.selectionPrototype, err = constructorPrototype(context, selectionConstructor, "Selection")
	if err != nil {
		return err
	}
	bindings.canvas2DConstructor, err = realm.newDOMInterfaceConstructor(context, "CanvasRenderingContext2D", realm.active.ObjectPrototype)
	if err != nil {
		return err
	}
	bindings.canvas2DPrototype, err = constructorPrototype(context, bindings.canvas2DConstructor, "CanvasRenderingContext2D")
	if err != nil {
		return err
	}
	bindings.imageDataConstructor, bindings.imageDataPrototype, err = realm.newImageDataConstructor(context)
	if err != nil {
		return err
	}
	realm.bindings = bindings
	if err := realm.installDOMPrototypeProperties(context); err != nil {
		return err
	}
	if err := realm.installStorageDocumentCookie(context); err != nil {
		return err
	}

	bindings.document, err = realm.wrapNodeLocked(context, metadata.Root)
	if err != nil {
		return err
	}
	bindings.window, err = realm.newHostWrapperLocked(
		context,
		memory.HostObject{Class: hostClassWindow, Scope: uint64(metadata.Root.Document), Identity: 1},
		bindings.windowPrototype,
	)
	if err != nil {
		return err
	}
	if err := installECMAScriptWindowAliases(context, realm.active.Global, bindings.window); err != nil {
		return err
	}
	bindings.location, err = realm.newLocation(context, metadata.Root.Document, locationPrototype)
	if err != nil {
		return err
	}
	if err := defineData(context, bindings.document, bindingLocation, memory.RefValue(bindings.location), false, true, true); err != nil {
		return err
	}
	bindings.selection, err = realm.newSelectionLocked(context)
	if err != nil {
		return err
	}
	setTimeout, err := realm.newNativeFunction(context, "setTimeout", 2, nativeGlobalSetTimeout)
	if err != nil {
		return err
	}
	clearTimeout, err := realm.newNativeFunction(context, "clearTimeout", 1, nativeGlobalClearTimeout)
	if err != nil {
		return err
	}
	setInterval, err := realm.newNativeFunction(context, "setInterval", 2, nativeGlobalSetInterval)
	if err != nil {
		return err
	}
	clearInterval, err := realm.newNativeFunction(context, "clearInterval", 1, nativeGlobalClearInterval)
	if err != nil {
		return err
	}
	requestAnimationFrame, err := realm.newNativeFunction(context, "requestAnimationFrame", 1, nativeGlobalRequestAnimationFrame)
	if err != nil {
		return err
	}
	cancelAnimationFrame, err := realm.newNativeFunction(context, "cancelAnimationFrame", 1, nativeGlobalCancelAnimationFrame)
	if err != nil {
		return err
	}
	performanceNow, err := realm.newNativeFunction(context, "now", 0, nativePerformanceNow)
	if err != nil {
		return err
	}
	bindings.performance, err = context.NewHeapObject()
	if err != nil {
		return err
	}
	if err := defineData(context, bindings.performance, "now", memory.RefValue(performanceNow), true, false, true); err != nil {
		return err
	}
	for _, method := range []struct {
		name  string
		arity uint32
		id    uint64
	}{
		{"getEntries", 0, nativePerformanceGetEntries},
		{"getEntriesByType", 1, nativePerformanceGetEntriesByType},
		{"getEntriesByName", 1, nativePerformanceGetEntriesByName},
	} {
		function, err := realm.newNativeFunction(context, method.name, method.arity, method.id)
		if err != nil {
			return err
		}
		if err := defineData(context, bindings.performance, method.name, memory.RefValue(function), true, false, true); err != nil {
			return err
		}
	}
	getComputedStyle, err := realm.newNativeFunction(context, "getComputedStyle", 1, nativeGlobalGetComputedStyle)
	if err != nil {
		return err
	}
	getSelection, err := realm.newNativeFunction(context, "getSelection", 0, nativeDocumentGetSelection)
	if err != nil {
		return err
	}
	addEventListener, err := realm.newNativeFunction(context, "addEventListener", 2, nativeGlobalWindowAddEventListener)
	if err != nil {
		return err
	}
	removeEventListener, err := realm.newNativeFunction(context, "removeEventListener", 2, nativeGlobalWindowRemoveEventListener)
	if err != nil {
		return err
	}
	dispatchEvent, err := realm.newNativeFunction(context, "dispatchEvent", 1, nativeGlobalWindowDispatchEvent)
	if err != nil {
		return err
	}
	postMessage, err := realm.newNativeFunction(context, "postMessage", 1, nativeGlobalWindowPostMessage)
	if err != nil {
		return err
	}
	eval, err := realm.newNativeFunction(context, "eval", 1, nativeGlobalEval)
	if err != nil {
		return err
	}
	atob, err := realm.newNativeFunction(context, "atob", 1, nativeGlobalAtob)
	if err != nil {
		return err
	}
	btoa, err := realm.newNativeFunction(context, "btoa", 1, nativeGlobalBtoa)
	if err != nil {
		return err
	}
	structuredClone, err := realm.newNativeFunction(context, "structuredClone", 1, nativeGlobalStructuredClone)
	if err != nil {
		return err
	}
	console, err := realm.newConsole(context)
	if err != nil {
		return err
	}
	cryptoObject, err := realm.newCrypto(context)
	if err != nil {
		return err
	}
	imageConstructor, err := realm.newImageConstructor(context)
	if err != nil {
		return err
	}
	audioConstructor, err := realm.newAudioConstructor(context)
	if err != nil {
		return err
	}
	navigator, err := realm.newNavigator(context)
	if err != nil {
		return err
	}
	visualViewport, err := realm.newVisualViewport(context)
	if err != nil {
		return err
	}
	bindings.visualViewport = visualViewport
	bindings.history, err = realm.newHistory(context, historyPrototype)
	if err != nil {
		return err
	}
	matchMedia, err := realm.newNativeFunction(context, "matchMedia", 1, nativeMatchMedia)
	if err != nil {
		return err
	}
	scrollToFn, err := realm.newNativeFunction(context, "scrollTo", 2, nativeWindowScrollTo)
	if err != nil {
		return err
	}
	scrollByFn, err := realm.newNativeFunction(context, "scrollBy", 2, nativeWindowScrollBy)
	if err != nil {
		return err
	}
	fetch, err := realm.newNativeFunction(context, "fetch", 1, nativeGlobalFetch)
	if err != nil {
		return err
	}
	windowProperties := []struct {
		name  string
		value memory.Value
	}{
		{"window", memory.RefValue(bindings.window)},
		{"self", memory.RefValue(bindings.window)},
		{"globalThis", memory.RefValue(bindings.window)},
		{"addEventListener", memory.RefValue(addEventListener)},
		{"removeEventListener", memory.RefValue(removeEventListener)},
		{"dispatchEvent", memory.RefValue(dispatchEvent)},
		{"postMessage", memory.RefValue(postMessage)},
		{"eval", memory.RefValue(eval)},
		{"atob", memory.RefValue(atob)},
		{"btoa", memory.RefValue(btoa)},
		{"structuredClone", memory.RefValue(structuredClone)},
		{"onmessage", memory.NullValue()},
		{"document", memory.RefValue(bindings.document)},
		{"queueMicrotask", memory.RefValue(realm.active.QueueMicrotask)},
		{"setTimeout", memory.RefValue(setTimeout)},
		{"clearTimeout", memory.RefValue(clearTimeout)},
		{"setInterval", memory.RefValue(setInterval)},
		{"clearInterval", memory.RefValue(clearInterval)},
		{"requestAnimationFrame", memory.RefValue(requestAnimationFrame)},
		{"cancelAnimationFrame", memory.RefValue(cancelAnimationFrame)},
		{"performance", memory.RefValue(bindings.performance)},
		{bindingHistory, memory.RefValue(bindings.history)},
		{bindingLocation, memory.RefValue(bindings.location)},
		{"navigator", memory.RefValue(navigator)},
		{"visualViewport", memory.RefValue(visualViewport)},
		{"matchMedia", memory.RefValue(matchMedia)},
		{"scroll", memory.RefValue(scrollToFn)},
		{"scrollTo", memory.RefValue(scrollToFn)},
		{"scrollBy", memory.RefValue(scrollByFn)},
		{"Image", memory.RefValue(imageConstructor)},
		{"Audio", memory.RefValue(audioConstructor)},
		{"fetch", memory.RefValue(fetch)},
		{"console", memory.RefValue(console)},
		{"crypto", memory.RefValue(cryptoObject)},
		{"Headers", memory.RefValue(bindings.headersConstructor)},
		{"Request", memory.RefValue(bindings.requestConstructor)},
		{"Response", memory.RefValue(bindings.responseConstructor)},
		{"Storage", memory.RefValue(bindings.storageConstructor)},
		{"localStorage", memory.RefValue(bindings.localStorage)},
		{"sessionStorage", memory.RefValue(bindings.sessionStorage)},
		{"WebSocket", memory.RefValue(bindings.webSocketConstructor)},
		{"AbortController", memory.RefValue(bindings.abortControllerConstructor)},
		{"AbortSignal", memory.RefValue(bindings.abortSignalConstructor)},
		{"MutationObserver", memory.RefValue(bindings.mutationObserverConstructor)},
		{"ResizeObserver", memory.RefValue(bindings.resizeObserverConstructor)},
		{"IntersectionObserver", memory.RefValue(bindings.intersectionObserverConstructor)},
		{"PerformanceObserver", memory.RefValue(bindings.performanceObserverConstructor)},
		{"TreeWalker", memory.RefValue(bindings.treeWalkerConstructor)},
		{"NodeIterator", memory.RefValue(bindings.nodeIteratorConstructor)},
		{"NodeFilter", memory.RefValue(bindings.nodeFilter)},
		{bindingDOMException, memory.RefValue(bindings.domExceptionConstructor)},
		{"URLSearchParams", memory.RefValue(bindings.urlSearchParamsConstructor)},
		{"FormData", memory.RefValue(bindings.formDataConstructor)},
		{"URL", memory.RefValue(bindings.urlConstructor)},
		{"TextEncoder", memory.RefValue(bindings.textEncoderConstructor)},
		{"TextDecoder", memory.RefValue(bindings.textDecoderConstructor)},
		{"ArrayBuffer", memory.RefValue(bindings.arrayBufferConstructor)},
		{"DataView", memory.RefValue(bindings.dataViewConstructor)},
		{"Event", memory.RefValue(eventConstructor)},
		{"CustomEvent", memory.RefValue(customEventConstructor)},
		{"KeyboardEvent", memory.RefValue(keyboardEventConstructor)},
		{"InputEvent", memory.RefValue(inputEventConstructor)},
		{"CompositionEvent", memory.RefValue(compositionEventConstructor)},
		{"getComputedStyle", memory.RefValue(getComputedStyle)},
		{"getSelection", memory.RefValue(getSelection)},
		{"Range", memory.RefValue(rangeConstructor)},
		{"Selection", memory.RefValue(selectionConstructor)},
		{"DOMRect", memory.RefValue(domRectConstructor)},
		{"History", memory.RefValue(historyConstructor)},
		{"Location", memory.RefValue(locationConstructor)},
		{"CanvasRenderingContext2D", memory.RefValue(bindings.canvas2DConstructor)},
		{"ImageData", memory.RefValue(bindings.imageDataConstructor)},
	}
	for _, spec := range typedArraySpecs {
		windowProperties = append(windowProperties, struct {
			name  string
			value memory.Value
		}{spec.name, memory.RefValue(typedArrayConstructors[spec.name])})
	}
	for _, domInterface := range domInterfaces {
		windowProperties = append(windowProperties, struct {
			name  string
			value memory.Value
		}{domInterface.name, memory.RefValue(domInterface.constructor)})
	}
	for _, property := range windowProperties {
		if err := defineData(context, bindings.window, property.name, property.value, true, false, true); err != nil {
			return err
		}
	}
	globalBindings := []struct {
		name    string
		value   memory.Ref
		mutable bool
	}{
		{bindingWindowPrototype, bindings.windowPrototype, false},
		{bindingDocumentPrototype, bindings.documentPrototype, false},
		{bindingNodePrototype, bindings.nodePrototype, false},
		{bindingElementPrototype, bindings.elementPrototype, false},
		{bindingHTMLElementPrototype, bindings.htmlElementPrototype, false},
		{bindingHTMLFormElementPrototype, bindings.htmlFormElementPrototype, false},
		{bindingHTMLInputElementPrototype, bindings.htmlInputElementPrototype, false},
		{bindingHTMLTextAreaElementPrototype, bindings.htmlTextAreaElementPrototype, false},
		{bindingHTMLSelectElementPrototype, bindings.htmlSelectElementPrototype, false},
		{bindingHTMLOptionElementPrototype, bindings.htmlOptionElementPrototype, false},
		{bindingHTMLButtonElementPrototype, bindings.htmlButtonElementPrototype, false},
		{bindingHTMLDivElementPrototype, bindings.htmlDivElementPrototype, false},
		{bindingHTMLBRElementPrototype, bindings.htmlBRElementPrototype, false},
		{bindingHTMLIFrameElementPrototype, bindings.htmlIFrameElementPrototype, false},
		{bindingHTMLHeadElementPrototype, bindings.htmlHeadElementPrototype, false},
		{bindingHTMLScriptElementPrototype, bindings.htmlScriptElementPrototype, false},
		{bindingHTMLStyleElementPrototype, bindings.htmlStyleElementPrototype, false},
		{bindingHTMLLinkElementPrototype, bindings.htmlLinkElementPrototype, false},
		{bindingHTMLAnchorElementPrototype, bindings.htmlAnchorElementPrototype, false},
		{bindingHTMLDialogElementPrototype, bindings.htmlDialogElementPrototype, false},
		{bindingHTMLMediaElementPrototype, bindings.htmlMediaElementPrototype, false},
		{bindingHTMLImageElementPrototype, bindings.htmlImageElementPrototype, false},
		{bindingHTMLCanvasElementPrototype, bindings.htmlCanvasElementPrototype, false},
		{bindingCanvasRenderingContext2DProto, bindings.canvas2DPrototype, false},
		{bindingCanvasRenderingContext2DCtor, bindings.canvas2DConstructor, false},
		{bindingImageDataPrototype, bindings.imageDataPrototype, false},
		{bindingImageDataConstructor, bindings.imageDataConstructor, false},
		{bindingHTMLCollectionPrototype, bindings.htmlCollectionPrototype, false},
		{bindingNodeListPrototype, bindings.nodeListPrototype, false},
		{bindingInputEventPrototype, bindings.inputEventPrototype, false},
		{bindingCompositionEventPrototype, bindings.compositionEventPrototype, false},
		{bindingKeyboardEventPrototype, bindings.keyboardEventPrototype, false},
		{bindingTemplatePrototype, bindings.templatePrototype, false},
		{bindingTextPrototype, bindings.textPrototype, false},
		{bindingFragmentPrototype, bindings.fragmentPrototype, false},
		{bindingShadowRootPrototype, bindings.shadowRootPrototype, false},
		{bindingEventPrototype, bindings.eventPrototype, false},
		{bindingClassListPrototype, bindings.classListPrototype, false},
		{bindingDatasetPrototype, bindings.datasetPrototype, false},
		{bindingStylePrototype, bindings.stylePrototype, false},
		{bindingComputedStylePrototype, bindings.computedStylePrototype, false},
		{bindingDOMRectPrototype, bindings.domRectPrototype, false},
		{bindingMutationObserverPrototype, bindings.mutationObserverPrototype, false},
		{bindingMutationObserverConstructor, bindings.mutationObserverConstructor, false},
		{bindingResizeObserverPrototype, bindings.resizeObserverPrototype, false},
		{bindingResizeObserverConstructor, bindings.resizeObserverConstructor, false},
		{bindingIntersectionObserverPrototype, bindings.intersectionObserverPrototype, false},
		{bindingIntersectionObserverConstructor, bindings.intersectionObserverConstructor, false},
		{bindingPerformanceObserverPrototype, bindings.performanceObserverPrototype, false},
		{bindingPerformanceObserverConstructor, bindings.performanceObserverConstructor, false},
		{bindingTreeWalkerPrototype, bindings.treeWalkerPrototype, false},
		{bindingTreeWalkerConstructor, bindings.treeWalkerConstructor, false},
		{bindingNodeIteratorPrototype, bindings.nodeIteratorPrototype, false},
		{bindingNodeIteratorConstructor, bindings.nodeIteratorConstructor, false},
		{bindingNodeFilter, bindings.nodeFilter, false},
		{bindingDOMExceptionPrototype, bindings.domExceptionPrototype, false},
		{bindingDOMExceptionConstructor, bindings.domExceptionConstructor, false},
		{bindingURLSearchParamsPrototype, bindings.urlSearchParamsPrototype, false},
		{bindingURLSearchParamsConstructor, bindings.urlSearchParamsConstructor, false},
		{bindingFormDataPrototype, bindings.formDataPrototype, false},
		{bindingFormDataConstructor, bindings.formDataConstructor, false},
		{bindingURLPrototype, bindings.urlPrototype, false},
		{bindingURLConstructor, bindings.urlConstructor, false},
		{bindingTextEncoderPrototype, bindings.textEncoderPrototype, false},
		{bindingTextEncoderConstructor, bindings.textEncoderConstructor, false},
		{bindingTextDecoderPrototype, bindings.textDecoderPrototype, false},
		{bindingTextDecoderConstructor, bindings.textDecoderConstructor, false},
		{bindingUint8ArrayPrototype, bindings.uint8ArrayPrototype, false},
		{bindingUint8ArrayConstructor, bindings.uint8ArrayConstructor, false},
		{bindingArrayBufferPrototype, bindings.arrayBufferPrototype, false},
		{bindingArrayBufferConstructor, bindings.arrayBufferConstructor, false},
		{bindingDataViewPrototype, bindings.dataViewPrototype, false},
		{bindingDataViewConstructor, bindings.dataViewConstructor, false},
		{bindingHeadersPrototype, bindings.headersPrototype, false},
		{bindingHeadersConstructor, bindings.headersConstructor, false},
		{bindingRequestPrototype, bindings.requestPrototype, false},
		{bindingRequestConstructor, bindings.requestConstructor, false},
		{bindingResponsePrototype, bindings.responsePrototype, false},
		{bindingResponseConstructor, bindings.responseConstructor, false},
		{bindingStoragePrototype, bindings.storagePrototype, false},
		{bindingStorageConstructor, bindings.storageConstructor, false},
		{bindingLocalStorage, bindings.localStorage, false},
		{bindingSessionStorage, bindings.sessionStorage, false},
		{bindingWebSocketPrototype, bindings.webSocketPrototype, false},
		{bindingWebSocketConstructor, bindings.webSocketConstructor, false},
		{bindingWebSocketCache, bindings.webSocketCache, false},
		{bindingAbortControllerPrototype, bindings.abortControllerPrototype, false},
		{bindingAbortControllerConstructor, bindings.abortControllerConstructor, false},
		{bindingAbortSignalPrototype, bindings.abortSignalPrototype, false},
		{bindingAbortSignalConstructor, bindings.abortSignalConstructor, false},
		{bindingRangePrototype, bindings.rangePrototype, false},
		{bindingSelectionPrototype, bindings.selectionPrototype, false},
		{bindingSelection, bindings.selection, false},
		{bindingWrapperCache, bindings.wrapperCache, false},
		{bindingCallbackCache, bindings.callbackCache, false},
		{bindingFacadeCache, bindings.facadeCache, false},
		{bindingCollectionCache, bindings.collectionCache, false},
		{bindingObserverCache, bindings.observerCache, false},
		{bindingModuleCache, bindings.moduleCache, false},
		{bindingWindow, bindings.window, false},
		{bindingSelf, bindings.window, false},
		{"globalThis", bindings.window, false},
		{bindingDocument, bindings.document, false},
		{bindingPerformance, bindings.performance, false},
		{bindingHistory, bindings.history, false},
		{bindingLocation, bindings.location, false},
		{"navigator", navigator, false},
		{"visualViewport", visualViewport, false},
		{"matchMedia", matchMedia, true},
		{"scroll", scrollToFn, true},
		{"scrollTo", scrollToFn, true},
		{"scrollBy", scrollByFn, true},
		{"Image", imageConstructor, true},
		{"Audio", audioConstructor, true},
		{"fetch", fetch, true},
		{"console", console, false},
		{"crypto", cryptoObject, false},
		{bindingMutationObserver, bindings.mutationObserverConstructor, false},
		{bindingResizeObserver, bindings.resizeObserverConstructor, false},
		{bindingIntersectionObserver, bindings.intersectionObserverConstructor, true},
		{bindingPerformanceObserver, bindings.performanceObserverConstructor, true},
		{"TreeWalker", bindings.treeWalkerConstructor, true},
		{"NodeIterator", bindings.nodeIteratorConstructor, true},
		{"NodeFilter", bindings.nodeFilter, false},
		{bindingDOMException, bindings.domExceptionConstructor, true},
		{"URLSearchParams", bindings.urlSearchParamsConstructor, true},
		{"FormData", bindings.formDataConstructor, true},
		{"URL", bindings.urlConstructor, true},
		{"TextEncoder", bindings.textEncoderConstructor, true},
		{"TextDecoder", bindings.textDecoderConstructor, true},
		{"CanvasRenderingContext2D", bindings.canvas2DConstructor, true},
		{"ImageData", bindings.imageDataConstructor, true},
		{"ArrayBuffer", bindings.arrayBufferConstructor, true},
		{"DataView", bindings.dataViewConstructor, true},
		{"Headers", bindings.headersConstructor, true},
		{"Request", bindings.requestConstructor, true},
		{"Response", bindings.responseConstructor, true},
		{"Storage", bindings.storageConstructor, true},
		{"localStorage", bindings.localStorage, false},
		{"sessionStorage", bindings.sessionStorage, false},
		{"WebSocket", bindings.webSocketConstructor, true},
		{"AbortController", bindings.abortControllerConstructor, true},
		{"AbortSignal", bindings.abortSignalConstructor, true},
		{"Event", eventConstructor, true},
		{"CustomEvent", customEventConstructor, true},
		{"KeyboardEvent", keyboardEventConstructor, true},
		{"InputEvent", inputEventConstructor, true},
		{"CompositionEvent", compositionEventConstructor, true},
		{"setTimeout", setTimeout, true},
		{"clearTimeout", clearTimeout, true},
		{"setInterval", setInterval, true},
		{"clearInterval", clearInterval, true},
		{"requestAnimationFrame", requestAnimationFrame, true},
		{"cancelAnimationFrame", cancelAnimationFrame, true},
		{"getComputedStyle", getComputedStyle, true},
		{"getSelection", getSelection, true},
		{"eval", eval, true},
		{"atob", atob, true},
		{"btoa", btoa, true},
		{"Range", rangeConstructor, true},
		{"Selection", selectionConstructor, true},
		{"DOMRect", domRectConstructor, true},
		{"History", historyConstructor, true},
		{"Location", locationConstructor, true},
	}
	for _, spec := range typedArraySpecs {
		globalBindings = append(globalBindings, struct {
			name    string
			value   memory.Ref
			mutable bool
		}{spec.name, typedArrayConstructors[spec.name], true})
	}
	for _, domInterface := range domInterfaces {
		globalBindings = append(globalBindings, struct {
			name    string
			value   memory.Ref
			mutable bool
		}{domInterface.name, domInterface.constructor, true})
	}
	for _, binding := range globalBindings {
		if err := declareGlobal(context, realm.active.Global, binding.name, memory.RefValue(binding.value), binding.mutable); err != nil {
			return err
		}
	}
	return nil
}

func (realm *Realm) installDOMPrototypeProperties(context *browserruntime.TaskContext) error {
	methods := []struct {
		target memory.Ref
		name   string
		arity  uint32
		id     uint64
	}{
		{realm.bindings.documentPrototype, "getElementById", 1, nativeDocumentGetElementByID},
		{realm.bindings.documentPrototype, "getElementsByTagName", 1, nativeDocumentGetElementsByTagName},
		{realm.bindings.documentPrototype, "createElement", 1, nativeDocumentCreateElement},
		{realm.bindings.documentPrototype, "createTextNode", 1, nativeDocumentCreateTextNode},
		{realm.bindings.documentPrototype, "createElementNS", 2, nativeDocumentCreateElementNS},
		{realm.bindings.documentPrototype, "createDocumentFragment", 0, nativeDocumentCreateDocumentFragment},
		{realm.bindings.documentPrototype, "importNode", 2, nativeDocumentImportNode},
		{realm.bindings.documentPrototype, "adoptNode", 1, nativeDocumentAdoptNode},
		{realm.bindings.documentPrototype, "querySelector", 1, nativeElementQuerySelector},
		{realm.bindings.documentPrototype, "querySelectorAll", 1, nativeElementQuerySelectorAll},
		{realm.bindings.fragmentPrototype, "querySelector", 1, nativeElementQuerySelector},
		{realm.bindings.fragmentPrototype, "querySelectorAll", 1, nativeElementQuerySelectorAll},
		{realm.bindings.documentPrototype, "createRange", 0, nativeDocumentCreateRange},
		{realm.bindings.documentPrototype, "createTreeWalker", 1, nativeDocumentCreateTreeWalker},
		{realm.bindings.documentPrototype, "createNodeIterator", 1, nativeDocumentCreateNodeIterator},
		{realm.bindings.documentPrototype, "getSelection", 0, nativeDocumentGetSelection},
		{realm.bindings.nodePrototype, "appendChild", 1, nativeNodeAppendChild},
		{realm.bindings.nodePrototype, "insertBefore", 2, nativeNodeInsertBefore},
		{realm.bindings.nodePrototype, "removeChild", 1, nativeNodeRemoveChild},
		{realm.bindings.nodePrototype, "contains", 1, nativeNodeContains},
		{realm.bindings.nodePrototype, "cloneNode", 1, nativeNodeCloneNode},
		{realm.bindings.nodePrototype, "replaceChild", 2, nativeNodeReplaceChild},
		{realm.bindings.nodePrototype, "normalize", 0, nativeNodeNormalize},
		{realm.bindings.nodePrototype, "remove", 0, nativeNodeRemove},
		{realm.bindings.elementPrototype, "append", 0, nativeNodeAppend},
		{realm.bindings.documentPrototype, "append", 0, nativeNodeAppend},
		{realm.bindings.fragmentPrototype, "append", 0, nativeNodeAppend},
		{realm.bindings.elementPrototype, "prepend", 0, nativeNodePrepend},
		{realm.bindings.documentPrototype, "prepend", 0, nativeNodePrepend},
		{realm.bindings.fragmentPrototype, "prepend", 0, nativeNodePrepend},
		{realm.bindings.elementPrototype, "replaceChildren", 0, nativeNodeReplaceChildren},
		{realm.bindings.documentPrototype, "replaceChildren", 0, nativeNodeReplaceChildren},
		{realm.bindings.fragmentPrototype, "replaceChildren", 0, nativeNodeReplaceChildren},
		{realm.bindings.elementPrototype, "before", 0, nativeNodeBefore},
		{realm.bindings.textPrototype, "before", 0, nativeNodeBefore},
		{realm.bindings.elementPrototype, "after", 0, nativeNodeAfter},
		{realm.bindings.textPrototype, "after", 0, nativeNodeAfter},
		{realm.bindings.elementPrototype, "replaceWith", 0, nativeNodeReplaceWith},
		{realm.bindings.textPrototype, "replaceWith", 0, nativeNodeReplaceWith},
		{realm.bindings.textPrototype, "splitText", 1, nativeTextSplitText},
		{realm.bindings.elementPrototype, "getAttribute", 1, nativeElementGetAttribute},
		{realm.bindings.elementPrototype, "setAttribute", 2, nativeElementSetAttribute},
		{realm.bindings.elementPrototype, "removeAttribute", 1, nativeElementRemoveAttribute},
		{realm.bindings.elementPrototype, "hasAttribute", 1, nativeElementHasAttribute},
		{realm.bindings.elementPrototype, "toggleAttribute", 1, nativeElementToggleAttribute},
		{realm.bindings.elementPrototype, "querySelector", 1, nativeElementQuerySelector},
		{realm.bindings.elementPrototype, "querySelectorAll", 1, nativeElementQuerySelectorAll},
		{realm.bindings.elementPrototype, "matches", 1, nativeElementMatches},
		{realm.bindings.elementPrototype, "closest", 1, nativeElementClosest},
		{realm.bindings.elementPrototype, "attachShadow", 1, nativeElementAttachShadow},
		{realm.bindings.elementPrototype, "getAttributeNames", 0, nativeElementGetAttributeNames},
		{realm.bindings.elementPrototype, "insertAdjacentHTML", 2, nativeElementInsertAdjacentHTML},
		{realm.bindings.htmlElementPrototype, "focus", 0, nativeElementFocus},
		{realm.bindings.htmlElementPrototype, "blur", 0, nativeElementBlur},
		{realm.bindings.htmlElementPrototype, "click", 0, nativeElementClick},
		{realm.bindings.htmlDialogElementPrototype, "show", 0, nativeHTMLDialogShow},
		{realm.bindings.htmlDialogElementPrototype, "showModal", 0, nativeHTMLDialogShowModal},
		{realm.bindings.htmlDialogElementPrototype, "close", 0, nativeHTMLDialogClose},
		{realm.bindings.elementPrototype, "scroll", 2, nativeElementScrollTo},
		{realm.bindings.elementPrototype, "scrollTo", 2, nativeElementScrollTo},
		{realm.bindings.windowPrototype, "scroll", 2, nativeWindowScrollTo},
		{realm.bindings.windowPrototype, "scrollTo", 2, nativeWindowScrollTo},
		{realm.bindings.windowPrototype, "scrollBy", 2, nativeWindowScrollBy},
		{realm.bindings.htmlInputElementPrototype, "setSelectionRange", 2, nativeElementSetSelectionRange},
		{realm.bindings.htmlInputElementPrototype, "select", 0, nativeElementSelect},
		{realm.bindings.htmlTextAreaElementPrototype, "setSelectionRange", 2, nativeElementSetSelectionRange},
		{realm.bindings.htmlTextAreaElementPrototype, "select", 0, nativeElementSelect},
		{realm.bindings.htmlFormElementPrototype, "reset", 0, nativeHTMLFormElementReset},
		{realm.bindings.htmlFormElementPrototype, "checkValidity", 0, nativeHTMLFormElementCheckValidity},
		{realm.bindings.htmlFormElementPrototype, "reportValidity", 0, nativeHTMLFormElementReportValidity},
		{realm.bindings.htmlFormElementPrototype, "submit", 0, nativeHTMLFormElementSubmit},
		{realm.bindings.htmlFormElementPrototype, "requestSubmit", 0, nativeHTMLFormElementRequestSubmit},
		{realm.bindings.htmlInputElementPrototype, "checkValidity", 0, nativeHTMLFormElementCheckValidity},
		{realm.bindings.htmlInputElementPrototype, "reportValidity", 0, nativeHTMLFormElementReportValidity},
		{realm.bindings.htmlTextAreaElementPrototype, "checkValidity", 0, nativeHTMLFormElementCheckValidity},
		{realm.bindings.htmlTextAreaElementPrototype, "reportValidity", 0, nativeHTMLFormElementReportValidity},
		{realm.bindings.htmlSelectElementPrototype, "checkValidity", 0, nativeHTMLFormElementCheckValidity},
		{realm.bindings.htmlSelectElementPrototype, "reportValidity", 0, nativeHTMLFormElementReportValidity},
		{realm.bindings.htmlButtonElementPrototype, "checkValidity", 0, nativeHTMLFormElementCheckValidity},
		{realm.bindings.htmlButtonElementPrototype, "reportValidity", 0, nativeHTMLFormElementReportValidity},
		{realm.bindings.htmlCollectionPrototype, "item", 1, nativeHTMLCollectionItem},
		{realm.bindings.htmlCollectionPrototype, "namedItem", 1, nativeHTMLCollectionNamedItem},
		{realm.bindings.nodeListPrototype, "item", 1, nativeNodeListItem},
		{realm.bindings.elementPrototype, "getBoundingClientRect", 0, nativeElementGetBoundingClientRect},
		{realm.bindings.elementPrototype, "getClientRects", 0, nativeElementGetClientRects},
		{realm.bindings.elementPrototype, "scrollIntoView", 0, nativeElementScrollIntoView},
		{realm.bindings.classListPrototype, "add", 1, nativeClassListAdd},
		{realm.bindings.classListPrototype, "remove", 1, nativeClassListRemove},
		{realm.bindings.classListPrototype, "contains", 1, nativeClassListContains},
		{realm.bindings.classListPrototype, "toggle", 1, nativeClassListToggle},
		{realm.bindings.classListPrototype, "replace", 2, nativeClassListReplace},
		{realm.bindings.classListPrototype, "item", 1, nativeClassListItem},
		{realm.bindings.classListPrototype, "toString", 0, nativeClassListToString},
		{realm.bindings.stylePrototype, "getPropertyValue", 1, nativeStyleGetPropertyValue},
		{realm.bindings.stylePrototype, "getPropertyPriority", 1, nativeStyleGetPropertyPriority},
		{realm.bindings.stylePrototype, "setProperty", 2, nativeStyleSetProperty},
		{realm.bindings.stylePrototype, "removeProperty", 1, nativeStyleRemoveProperty},
		{realm.bindings.stylePrototype, "item", 1, nativeStyleItem},
		{realm.bindings.computedStylePrototype, "getPropertyValue", 1, nativeComputedStyleGetPropertyValue},
		{realm.bindings.computedStylePrototype, "getPropertyPriority", 1, nativeComputedStyleGetPropertyPriority},
		{realm.bindings.computedStylePrototype, "item", 1, nativeComputedStyleItem},
		{realm.bindings.domRectPrototype, "toJSON", 0, nativeDOMRectToJSON},
		{realm.bindings.mutationObserverPrototype, "observe", 2, nativeMutationObserverObserve},
		{realm.bindings.mutationObserverPrototype, "disconnect", 0, nativeMutationObserverDisconnect},
		{realm.bindings.mutationObserverPrototype, "takeRecords", 0, nativeMutationObserverTakeRecords},
		{realm.bindings.resizeObserverPrototype, "observe", 1, nativeResizeObserverObserve},
		{realm.bindings.resizeObserverPrototype, "unobserve", 1, nativeResizeObserverUnobserve},
		{realm.bindings.resizeObserverPrototype, "disconnect", 0, nativeResizeObserverDisconnect},
		{realm.bindings.resizeObserverPrototype, "takeRecords", 0, nativeResizeObserverTakeRecords},
		{realm.bindings.intersectionObserverPrototype, "observe", 1, nativeIntersectionObserverObserve},
		{realm.bindings.intersectionObserverPrototype, "unobserve", 1, nativeIntersectionObserverUnobserve},
		{realm.bindings.intersectionObserverPrototype, "disconnect", 0, nativeIntersectionObserverDisconnect},
		{realm.bindings.intersectionObserverPrototype, "takeRecords", 0, nativeIntersectionObserverTakeRecords},
		{realm.bindings.performanceObserverPrototype, "observe", 1, nativePerformanceObserverObserve},
		{realm.bindings.performanceObserverPrototype, "disconnect", 0, nativePerformanceObserverDisconnect},
		{realm.bindings.performanceObserverPrototype, "takeRecords", 0, nativePerformanceObserverTakeRecords},
		{realm.bindings.treeWalkerPrototype, "parentNode", 0, nativeTreeWalkerParentNode},
		{realm.bindings.treeWalkerPrototype, "firstChild", 0, nativeTreeWalkerFirstChild},
		{realm.bindings.treeWalkerPrototype, "lastChild", 0, nativeTreeWalkerLastChild},
		{realm.bindings.treeWalkerPrototype, "previousSibling", 0, nativeTreeWalkerPreviousSibling},
		{realm.bindings.treeWalkerPrototype, "nextSibling", 0, nativeTreeWalkerNextSibling},
		{realm.bindings.treeWalkerPrototype, "previousNode", 0, nativeTreeWalkerPreviousNode},
		{realm.bindings.treeWalkerPrototype, "nextNode", 0, nativeTreeWalkerNextNode},
		{realm.bindings.nodeIteratorPrototype, "nextNode", 0, nativeNodeIteratorNextNode},
		{realm.bindings.nodeIteratorPrototype, "detach", 0, nativeNodeIteratorDetach},
		{realm.bindings.nodePrototype, "addEventListener", 2, nativeEventTargetAdd},
		{realm.bindings.nodePrototype, "removeEventListener", 2, nativeEventTargetRemove},
		{realm.bindings.nodePrototype, "dispatchEvent", 1, nativeEventTargetDispatch},
		{realm.bindings.windowPrototype, "addEventListener", 2, nativeEventTargetAdd},
		{realm.bindings.windowPrototype, "removeEventListener", 2, nativeEventTargetRemove},
		{realm.bindings.windowPrototype, "dispatchEvent", 1, nativeEventTargetDispatch},
		{realm.bindings.windowPrototype, "postMessage", 1, nativeWindowPostMessage},
		{realm.bindings.eventPrototype, "preventDefault", 0, nativeEventPreventDefault},
		{realm.bindings.eventPrototype, "stopPropagation", 0, nativeEventStopPropagation},
		{realm.bindings.eventPrototype, "stopImmediatePropagation", 0, nativeEventStopImmediatePropagation},
		{realm.bindings.eventPrototype, "composedPath", 0, nativeEventComposedPath},
		{realm.bindings.windowPrototype, "getSelection", 0, nativeDocumentGetSelection},
		{realm.bindings.rangePrototype, "setStart", 2, nativeRangeSetStart},
		{realm.bindings.rangePrototype, "setEnd", 2, nativeRangeSetEnd},
		{realm.bindings.rangePrototype, "selectNode", 1, nativeRangeSelectNode},
		{realm.bindings.rangePrototype, "selectNodeContents", 1, nativeRangeSelectNodeContents},
		{realm.bindings.rangePrototype, "collapse", 1, nativeRangeCollapse},
		{realm.bindings.rangePrototype, "cloneRange", 0, nativeRangeCloneRange},
		{realm.bindings.rangePrototype, "cloneContents", 0, nativeRangeCloneContents},
		{realm.bindings.rangePrototype, "extractContents", 0, nativeRangeExtractContents},
		{realm.bindings.rangePrototype, "deleteContents", 0, nativeRangeDeleteContents},
		{realm.bindings.rangePrototype, "insertNode", 1, nativeRangeInsertNode},
		{realm.bindings.rangePrototype, "detach", 0, nativeRangeDetach},
		{realm.bindings.selectionPrototype, "getRangeAt", 1, nativeSelectionGetRangeAt},
		{realm.bindings.selectionPrototype, "addRange", 1, nativeSelectionAddRange},
		{realm.bindings.selectionPrototype, "removeAllRanges", 0, nativeSelectionRemoveAllRanges},
		{realm.bindings.selectionPrototype, "empty", 0, nativeSelectionRemoveAllRanges},
		{realm.bindings.selectionPrototype, "collapse", 2, nativeSelectionCollapse},
		{realm.bindings.selectionPrototype, "setPosition", 2, nativeSelectionCollapse},
		{realm.bindings.selectionPrototype, "collapseToStart", 0, nativeSelectionCollapseToStart},
		{realm.bindings.selectionPrototype, "collapseToEnd", 0, nativeSelectionCollapseToEnd},
		{realm.bindings.selectionPrototype, "selectAllChildren", 1, nativeSelectionSelectAllChildren},
		{realm.bindings.selectionPrototype, "setBaseAndExtent", 4, nativeSelectionSetBaseAndExtent},
		{realm.bindings.selectionPrototype, "deleteFromDocument", 0, nativeSelectionDeleteFromDocument},
		{realm.bindings.selectionPrototype, "toString", 0, nativeSelectionToString},
	}
	for _, method := range methods {
		name, err := newString(context, method.name)
		if err != nil {
			return err
		}
		function, err := context.NewNativeFunction(
			name, memory.RefValue(realm.active.Global), method.arity, method.id,
		)
		if err != nil {
			return err
		}
		if err := defineData(context, method.target, method.name, memory.RefValue(function), true, false, true); err != nil {
			return err
		}
	}
	if err := realm.installHTMLCollectionIteration(context); err != nil {
		return err
	}
	accessors := []struct {
		target memory.Ref
		name   string
		getter uint64
		setter uint64
	}{
		{realm.bindings.documentPrototype, "documentElement", nativeDocumentElement, 0},
		{realm.bindings.documentPrototype, "head", nativeDocumentHead, 0},
		{realm.bindings.documentPrototype, "body", nativeDocumentBody, 0},
		{realm.bindings.documentPrototype, "defaultView", nativeDocumentDefaultView, 0},
		{realm.bindings.documentPrototype, "baseURI", nativeDocumentBaseURI, 0},
		{realm.bindings.documentPrototype, "readyState", nativeDocumentReadyState, 0},
		{realm.bindings.documentPrototype, "visibilityState", nativeDocumentVisibilityState, 0},
		{realm.bindings.documentPrototype, "hidden", nativeDocumentHidden, 0},
		{realm.bindings.documentPrototype, "referrer", nativeDocumentReferrer, 0},
		{realm.bindings.documentPrototype, "scripts", nativeDocumentScripts, 0},
		{realm.bindings.documentPrototype, "currentScript", nativeDocumentCurrentScript, 0},
		{realm.bindings.documentPrototype, "styleSheets", nativeDocumentStyleSheets, 0},
		{realm.bindings.documentPrototype, "title", nativeDocumentTitleGet, nativeDocumentTitleSet},
		{realm.bindings.documentPrototype, "activeElement", nativeDocumentActiveElement, 0},
		{realm.bindings.documentPrototype, "scrollingElement", nativeDocumentScrollingElement, 0},
		{realm.bindings.nodePrototype, "nodeType", nativeNodeType, 0},
		{realm.bindings.nodePrototype, "nodeName", nativeNodeName, 0},
		{realm.bindings.nodePrototype, "parentNode", nativeNodeParent, 0},
		{realm.bindings.nodePrototype, "parentElement", nativeNodeParentElement, 0},
		{realm.bindings.nodePrototype, "ownerDocument", nativeNodeOwnerDocument, 0},
		{realm.bindings.nodePrototype, "namespaceURI", nativeNodeNamespaceURI, 0},
		{realm.bindings.nodePrototype, "prefix", nativeNodePrefix, 0},
		{realm.bindings.nodePrototype, "isConnected", nativeNodeIsConnected, 0},
		{realm.bindings.nodePrototype, "nodeValue", nativeNodeValueGet, nativeNodeValueSet},
		{realm.bindings.nodePrototype, "firstChild", nativeNodeFirstChild, 0},
		{realm.bindings.nodePrototype, "lastChild", nativeNodeLastChild, 0},
		{realm.bindings.nodePrototype, "previousSibling", nativeNodePreviousSibling, 0},
		{realm.bindings.nodePrototype, "nextSibling", nativeNodeNextSibling, 0},
		{realm.bindings.nodePrototype, "textContent", nativeNodeTextContentGet, nativeNodeTextContentSet},
		{realm.bindings.nodePrototype, "childNodes", nativeNodeChildNodes, 0},
		{realm.bindings.documentPrototype, "children", nativeElementChildren, 0},
		{realm.bindings.fragmentPrototype, "children", nativeElementChildren, 0},
		{realm.bindings.templatePrototype, "content", nativeTemplateContent, 0},
		{realm.bindings.textPrototype, "data", nativeNodeValueGet, nativeNodeValueSet},
		{realm.bindings.elementPrototype, "localName", nativeElementLocalName, 0},
		{realm.bindings.elementPrototype, "tagName", nativeNodeName, 0},
		{realm.bindings.elementPrototype, "attributes", nativeElementAttributes, 0},
		{realm.bindings.treeWalkerPrototype, "root", nativeTreeWalkerRoot, 0},
		{realm.bindings.treeWalkerPrototype, "whatToShow", nativeTreeWalkerWhatToShow, 0},
		{realm.bindings.treeWalkerPrototype, "filter", nativeTreeWalkerFilter, 0},
		{realm.bindings.treeWalkerPrototype, "currentNode", nativeTreeWalkerCurrentNodeGet, nativeTreeWalkerCurrentNodeSet},
		{realm.bindings.nodeIteratorPrototype, "root", nativeNodeIteratorRoot, 0},
		{realm.bindings.nodeIteratorPrototype, "whatToShow", nativeNodeIteratorWhatToShow, 0},
		{realm.bindings.nodeIteratorPrototype, "filter", nativeNodeIteratorFilter, 0},
		{realm.bindings.nodeIteratorPrototype, "referenceNode", nativeNodeIteratorReferenceNode, 0},
		{realm.bindings.nodeIteratorPrototype, "pointerBeforeReferenceNode", nativeNodeIteratorPointerBeforeReferenceNode, 0},
		{realm.bindings.elementPrototype, "shadowRoot", nativeElementShadowRoot, 0},
		{realm.bindings.shadowRootPrototype, "host", nativeShadowRootHost, 0},
		{realm.bindings.shadowRootPrototype, "mode", nativeShadowRootMode, 0},
		{realm.bindings.shadowRootPrototype, "delegatesFocus", nativeShadowRootDelegatesFocus, 0},
		{realm.bindings.elementPrototype, "children", nativeElementChildren, 0},
		{realm.bindings.elementPrototype, "firstElementChild", nativeNodeFirstElementChild, 0},
		{realm.bindings.elementPrototype, "lastElementChild", nativeNodeLastElementChild, 0},
		{realm.bindings.elementPrototype, "previousElementSibling", nativeNodePreviousElementSibling, 0},
		{realm.bindings.elementPrototype, "nextElementSibling", nativeNodeNextElementSibling, 0},
		{realm.bindings.documentPrototype, "firstElementChild", nativeNodeFirstElementChild, 0},
		{realm.bindings.documentPrototype, "lastElementChild", nativeNodeLastElementChild, 0},
		{realm.bindings.fragmentPrototype, "firstElementChild", nativeNodeFirstElementChild, 0},
		{realm.bindings.fragmentPrototype, "lastElementChild", nativeNodeLastElementChild, 0},
		{realm.bindings.elementPrototype, "id", nativeElementIDGet, nativeElementIDSet},
		{realm.bindings.elementPrototype, "className", nativeElementClassNameGet, nativeElementClassNameSet},
		{realm.bindings.elementPrototype, "classList", nativeElementClassList, 0},
		{realm.bindings.elementPrototype, "dataset", nativeElementDataset, 0},
		{realm.bindings.elementPrototype, "innerHTML", nativeElementInnerHTMLGet, nativeElementInnerHTMLSet},
		{realm.bindings.elementPrototype, "style", nativeElementStyle, 0},
		{realm.bindings.htmlElementPrototype, "hidden", nativeElementHiddenGet, nativeElementHiddenSet},
		{realm.bindings.htmlElementPrototype, "inert", nativeElementInertGet, nativeElementInertSet},
		{realm.bindings.htmlElementPrototype, "title", nativeElementTitleGet, nativeElementTitleSet},
		{realm.bindings.htmlElementPrototype, "contentEditable", nativeElementContentEditableGet, nativeElementContentEditableSet},
		{realm.bindings.htmlElementPrototype, "isContentEditable", nativeElementIsContentEditableGet, 0},
		{realm.bindings.htmlScriptElementPrototype, "src", nativeScriptSourceGet, nativeScriptSourceSet},
		{realm.bindings.htmlScriptElementPrototype, "async", nativeScriptAsyncGet, nativeScriptAsyncSet},
		{realm.bindings.htmlScriptElementPrototype, "type", nativeElementTypeGet, nativeElementTypeSet},
		{realm.bindings.htmlScriptElementPrototype, "crossOrigin", nativeElementCrossOriginGet, nativeElementCrossOriginSet},
		{realm.bindings.htmlScriptElementPrototype, "defer", nativeElementDeferGet, nativeElementDeferSet},
		{realm.bindings.htmlScriptElementPrototype, "noModule", nativeElementNoModuleGet, nativeElementNoModuleSet},
		{realm.bindings.htmlStyleElementPrototype, "type", nativeElementTypeGet, nativeElementTypeSet},
		{realm.bindings.htmlStyleElementPrototype, "media", nativeElementMediaGet, nativeElementMediaSet},
		{realm.bindings.htmlStyleElementPrototype, "disabled", nativeElementDisabledGet, nativeElementDisabledSet},
		{realm.bindings.htmlLinkElementPrototype, "rel", nativeElementRelGet, nativeElementRelSet},
		{realm.bindings.htmlLinkElementPrototype, "href", nativeElementHrefGet, nativeElementHrefSet},
		{realm.bindings.htmlLinkElementPrototype, "as", nativeElementAsGet, nativeElementAsSet},
		{realm.bindings.htmlLinkElementPrototype, "type", nativeElementTypeGet, nativeElementTypeSet},
		{realm.bindings.htmlLinkElementPrototype, "media", nativeElementMediaGet, nativeElementMediaSet},
		{realm.bindings.htmlLinkElementPrototype, "crossOrigin", nativeElementCrossOriginGet, nativeElementCrossOriginSet},
		{realm.bindings.htmlLinkElementPrototype, "disabled", nativeElementDisabledGet, nativeElementDisabledSet},
		{realm.bindings.htmlAnchorElementPrototype, "href", nativeElementHrefGet, nativeElementHrefSet},
		{realm.bindings.htmlAnchorElementPrototype, "target", nativeElementTargetGet, nativeElementTargetSet},
		{realm.bindings.htmlAnchorElementPrototype, "rel", nativeElementRelGet, nativeElementRelSet},
		{realm.bindings.htmlAnchorElementPrototype, "download", nativeElementDownloadGet, nativeElementDownloadSet},
		{realm.bindings.htmlAnchorElementPrototype, "type", nativeElementTypeGet, nativeElementTypeSet},
		{realm.bindings.htmlImageElementPrototype, "src", nativeScriptSourceGet, nativeScriptSourceSet},
		{realm.bindings.htmlImageElementPrototype, "alt", nativeElementAltGet, nativeElementAltSet},
		{realm.bindings.htmlImageElementPrototype, "crossOrigin", nativeElementCrossOriginGet, nativeElementCrossOriginSet},
		{realm.bindings.htmlImageElementPrototype, "complete", nativeImageCompleteGet, 0},
		{realm.bindings.htmlImageElementPrototype, "naturalWidth", nativeImageNaturalWidthGet, 0},
		{realm.bindings.htmlImageElementPrototype, "naturalHeight", nativeImageNaturalHeightGet, 0},
		{realm.bindings.htmlImageElementPrototype, "width", nativeImageWidthGet, nativeImageWidthSet},
		{realm.bindings.htmlImageElementPrototype, "height", nativeImageHeightGet, nativeImageHeightSet},
		{realm.bindings.htmlImageElementPrototype, "currentSrc", nativeImageCurrentSrcGet, 0},
		{realm.bindings.htmlDialogElementPrototype, "open", nativeElementOpenGet, nativeElementOpenSet},
		{realm.bindings.htmlDialogElementPrototype, "returnValue", nativeHTMLDialogReturnValueGet, nativeHTMLDialogReturnValueSet},
		{realm.bindings.htmlFormElementPrototype, "name", nativeElementNameGet, nativeElementNameSet},
		{realm.bindings.htmlFormElementPrototype, "action", nativeElementActionGet, nativeElementActionSet},
		{realm.bindings.htmlFormElementPrototype, "method", nativeElementMethodGet, nativeElementMethodSet},
		{realm.bindings.htmlInputElementPrototype, "disabled", nativeElementDisabledGet, nativeElementDisabledSet},
		{realm.bindings.htmlInputElementPrototype, "type", nativeElementTypeGet, nativeElementTypeSet},
		{realm.bindings.htmlInputElementPrototype, "name", nativeElementNameGet, nativeElementNameSet},
		{realm.bindings.htmlTextAreaElementPrototype, "disabled", nativeElementDisabledGet, nativeElementDisabledSet},
		{realm.bindings.htmlTextAreaElementPrototype, "name", nativeElementNameGet, nativeElementNameSet},
		{realm.bindings.htmlSelectElementPrototype, "disabled", nativeElementDisabledGet, nativeElementDisabledSet},
		{realm.bindings.htmlSelectElementPrototype, "name", nativeElementNameGet, nativeElementNameSet},
		{realm.bindings.htmlOptionElementPrototype, "disabled", nativeElementDisabledGet, nativeElementDisabledSet},
		{realm.bindings.htmlButtonElementPrototype, "disabled", nativeElementDisabledGet, nativeElementDisabledSet},
		{realm.bindings.htmlButtonElementPrototype, "type", nativeElementTypeGet, nativeElementTypeSet},
		{realm.bindings.htmlButtonElementPrototype, "name", nativeElementNameGet, nativeElementNameSet},
		{realm.bindings.htmlInputElementPrototype, "value", nativeElementFormValueGet, nativeElementFormValueSet},
		{realm.bindings.htmlTextAreaElementPrototype, "value", nativeElementFormValueGet, nativeElementFormValueSet},
		{realm.bindings.htmlSelectElementPrototype, "value", nativeElementFormValueGet, nativeElementFormValueSet},
		{realm.bindings.htmlOptionElementPrototype, "value", nativeElementFormValueGet, nativeElementFormValueSet},
		{realm.bindings.htmlButtonElementPrototype, "value", nativeElementFormValueGet, nativeElementFormValueSet},
		{realm.bindings.htmlInputElementPrototype, "checked", nativeElementFormCheckedGet, nativeElementFormCheckedSet},
		{realm.bindings.htmlInputElementPrototype, "indeterminate", nativeElementFormIndeterminateGet, nativeElementFormIndeterminateSet},
		{realm.bindings.htmlInputElementPrototype, "defaultChecked", nativeElementDefaultCheckedGet, nativeElementDefaultCheckedSet},
		{realm.bindings.htmlOptionElementPrototype, "selected", nativeElementFormSelectedGet, nativeElementFormSelectedSet},
		{realm.bindings.htmlOptionElementPrototype, "defaultSelected", nativeElementDefaultSelectedGet, nativeElementDefaultSelectedSet},
		{realm.bindings.htmlSelectElementPrototype, "selectedIndex", nativeElementFormSelectedIndexGet, nativeElementFormSelectedIndexSet},
		{realm.bindings.htmlFormElementPrototype, "elements", nativeElementFormElements, 0},
		{realm.bindings.htmlSelectElementPrototype, "options", nativeElementSelectOptions, 0},
		{realm.bindings.htmlInputElementPrototype, "form", nativeElementFormOwner, 0},
		{realm.bindings.htmlTextAreaElementPrototype, "form", nativeElementFormOwner, 0},
		{realm.bindings.htmlSelectElementPrototype, "form", nativeElementFormOwner, 0},
		{realm.bindings.htmlButtonElementPrototype, "form", nativeElementFormOwner, 0},
		{realm.bindings.htmlInputElementPrototype, "selectionStart", nativeElementSelectionStartGet, nativeElementSelectionStartSet},
		{realm.bindings.htmlInputElementPrototype, "selectionEnd", nativeElementSelectionEndGet, nativeElementSelectionEndSet},
		{realm.bindings.htmlInputElementPrototype, "selectionDirection", nativeElementSelectionDirectionGet, nativeElementSelectionDirectionSet},
		{realm.bindings.htmlTextAreaElementPrototype, "selectionStart", nativeElementSelectionStartGet, nativeElementSelectionStartSet},
		{realm.bindings.htmlTextAreaElementPrototype, "selectionEnd", nativeElementSelectionEndGet, nativeElementSelectionEndSet},
		{realm.bindings.htmlTextAreaElementPrototype, "selectionDirection", nativeElementSelectionDirectionGet, nativeElementSelectionDirectionSet},
		{realm.bindings.elementPrototype, "clientWidth", nativeElementClientWidth, 0},
		{realm.bindings.elementPrototype, "clientHeight", nativeElementClientHeight, 0},
		{realm.bindings.elementPrototype, "offsetWidth", nativeElementOffsetWidth, 0},
		{realm.bindings.elementPrototype, "offsetHeight", nativeElementOffsetHeight, 0},
		{realm.bindings.elementPrototype, "scrollWidth", nativeElementScrollWidth, 0},
		{realm.bindings.elementPrototype, "scrollHeight", nativeElementScrollHeight, 0},
		{realm.bindings.elementPrototype, "scrollLeft", nativeElementScrollLeftGet, nativeElementScrollLeftSet},
		{realm.bindings.elementPrototype, "scrollTop", nativeElementScrollTopGet, nativeElementScrollTopSet},
		{realm.bindings.classListPrototype, "value", nativeClassListValue, nativeElementClassNameSet},
		{realm.bindings.classListPrototype, "length", nativeClassListLength, 0},
		{realm.bindings.stylePrototype, "cssText", nativeStyleCSSTextGet, nativeStyleCSSTextSet},
		{realm.bindings.stylePrototype, "length", nativeStyleLength, 0},
		{realm.bindings.computedStylePrototype, "cssText", nativeComputedStyleCSSText, 0},
		{realm.bindings.computedStylePrototype, "length", nativeComputedStyleLength, 0},
		{realm.bindings.windowPrototype, "innerWidth", nativeWindowInnerWidth, 0},
		{realm.bindings.windowPrototype, "innerHeight", nativeWindowInnerHeight, 0},
		{realm.bindings.windowPrototype, "devicePixelRatio", nativeWindowDevicePixelRatio, 0},
		{realm.bindings.windowPrototype, "scrollX", nativeWindowScrollX, 0},
		{realm.bindings.windowPrototype, "scrollY", nativeWindowScrollY, 0},
		{realm.bindings.windowPrototype, "pageXOffset", nativeWindowScrollX, 0},
		{realm.bindings.windowPrototype, "pageYOffset", nativeWindowScrollY, 0},
		{realm.bindings.windowPrototype, "parent", nativeWindowParent, 0},
		{realm.bindings.windowPrototype, "top", nativeWindowTop, 0},
		{realm.bindings.htmlIFrameElementPrototype, "contentWindow", nativeIFrameContentWindow, 0},
		{realm.bindings.rangePrototype, "startContainer", nativeRangeStartContainer, 0},
		{realm.bindings.rangePrototype, "startOffset", nativeRangeStartOffset, 0},
		{realm.bindings.rangePrototype, "endContainer", nativeRangeEndContainer, 0},
		{realm.bindings.rangePrototype, "endOffset", nativeRangeEndOffset, 0},
		{realm.bindings.rangePrototype, "collapsed", nativeRangeCollapsed, 0},
		{realm.bindings.rangePrototype, "commonAncestorContainer", nativeRangeCommonAncestor, 0},
		{realm.bindings.selectionPrototype, "anchorNode", nativeSelectionAnchorNode, 0},
		{realm.bindings.selectionPrototype, "anchorOffset", nativeSelectionAnchorOffset, 0},
		{realm.bindings.selectionPrototype, "focusNode", nativeSelectionFocusNode, 0},
		{realm.bindings.selectionPrototype, "focusOffset", nativeSelectionFocusOffset, 0},
		{realm.bindings.selectionPrototype, "isCollapsed", nativeSelectionIsCollapsed, 0},
		{realm.bindings.selectionPrototype, "rangeCount", nativeSelectionRangeCount, 0},
		{realm.bindings.selectionPrototype, "type", nativeSelectionType, 0},
	}
	for _, accessor := range accessors {
		getter, err := realm.newAccessorFunction(context, "get "+accessor.name, accessor.getter, 0)
		if err != nil {
			return err
		}
		setter := memory.UndefinedValue()
		if accessor.setter != 0 {
			ref, setterErr := realm.newAccessorFunction(context, "set "+accessor.name, accessor.setter, 1)
			if setterErr != nil {
				return setterErr
			}
			setter = memory.RefValue(ref)
		}
		if err := defineAccessor(context, accessor.target, accessor.name, memory.RefValue(getter), setter); err != nil {
			return err
		}
	}
	for _, handler := range []string{
		"oninput", "onchange", "onclick", "onsubmit", "onkeydown", "onkeyup",
		"onfocus", "onblur", "onbeforeinput", "oncompositionstart",
		"oncompositionupdate", "oncompositionend", "onscroll", "onresize",
		"onload", "onerror", "oninvalid",
	} {
		for _, target := range []memory.Ref{realm.bindings.documentPrototype, realm.bindings.htmlElementPrototype} {
			if err := defineData(context, target, handler, memory.NullValue(), true, true, true); err != nil {
				return err
			}
		}
	}
	if err := realm.installCanvasPrototypeProperties(context); err != nil {
		return err
	}
	return realm.installMediaPrototypeProperties(context)
}

func (realm *Realm) installHTMLCollectionIteration(context *browserruntime.TaskContext) error {
	var values memory.Value
	for _, name := range []string{"keys", "values", "entries", "forEach"} {
		nameRef, err := context.NewString(name)
		if err != nil {
			return err
		}
		method, found, err := context.GetOwnProperty(realm.active.ArrayPrototype, nameRef)
		if err != nil {
			return err
		}
		if !found {
			return fmt.Errorf("nativeengine: Array.prototype.%s is unavailable", name)
		}
		for _, target := range []memory.Ref{
			realm.bindings.htmlCollectionPrototype,
			realm.bindings.nodeListPrototype,
		} {
			if name == "forEach" && target == realm.bindings.htmlCollectionPrototype {
				continue
			}
			if err := defineData(context, target, name, method, true, false, true); err != nil {
				return err
			}
		}
		if name == "values" {
			values = method
		}
	}
	for _, target := range []memory.Ref{
		realm.bindings.htmlCollectionPrototype,
		realm.bindings.nodeListPrototype,
	} {
		if err := context.DefineProperty(
			target,
			realm.active.SymbolIterator,
			memory.DataProperty(values, true, false, true),
		); err != nil {
			return err
		}
	}
	var classListValues memory.Ref
	for _, spec := range []struct {
		name  string
		arity uint32
		id    uint64
	}{
		{"keys", 0, nativeClassListKeys},
		{"values", 0, nativeClassListValues},
		{"entries", 0, nativeClassListEntries},
		{"forEach", 1, nativeClassListForEach},
	} {
		fn, err := realm.newNativeFunction(context, spec.name, spec.arity, spec.id)
		if err != nil {
			return err
		}
		if err := defineData(context, realm.bindings.classListPrototype, spec.name, memory.RefValue(fn), true, false, true); err != nil {
			return err
		}
		if spec.name == "values" {
			classListValues = fn
		}
	}
	return context.DefineProperty(
		realm.bindings.classListPrototype,
		realm.active.SymbolIterator,
		memory.DataProperty(memory.RefValue(classListValues), true, false, true),
	)
}

func (realm *Realm) newAccessorFunction(context *browserruntime.TaskContext, name string, id uint64, arity uint32) (memory.Ref, error) {
	return realm.newNativeFunction(context, name, arity, id)
}

func (realm *Realm) newNativeFunction(context *browserruntime.TaskContext, name string, arity uint32, id uint64) (memory.Ref, error) {
	nameValue, err := newString(context, name)
	if err != nil {
		return memory.Ref{}, err
	}
	return context.NewNativeFunction(nameValue, memory.RefValue(realm.active.Global), arity, id)
}

func (realm *Realm) newDOMInterfaceConstructor(context *browserruntime.TaskContext, name string, parentPrototype memory.Ref) (memory.Ref, error) {
	nameValue, err := newString(context, name)
	if err != nil {
		return memory.Ref{}, err
	}
	constructor, err := context.NewNativeConstructor(nameValue, memory.RefValue(realm.active.Global), 0, nativeDOMInterfaceConstructor)
	if err != nil {
		return memory.Ref{}, err
	}
	prototypeName, err := context.NewString("prototype")
	if err != nil {
		return memory.Ref{}, err
	}
	prototype, found, err := context.GetOwnProperty(constructor, prototypeName)
	if err != nil || !found || !prototype.IsRef() {
		return memory.Ref{}, fmt.Errorf("nativeengine: %s constructor lost its prototype", name)
	}
	if err := context.SetPrototype(prototype.Ref(), memory.RefValue(parentPrototype)); err != nil {
		return memory.Ref{}, err
	}
	return constructor, nil
}

func (realm *Realm) domInterfaceConstructor(_ *browserruntime.TaskContext, _ memory.Value, _ []memory.Value) (memory.Value, error) {
	return memory.Value{}, fmt.Errorf("%w: illegal DOM constructor", browserruntime.ErrOperandType)
}

func (realm *Realm) newHostWrapperLocked(context *browserruntime.TaskContext, record memory.HostObject, prototype memory.Ref) (memory.Ref, error) {
	wrapper, err := context.NewHeapObject()
	if err != nil {
		return memory.Ref{}, err
	}
	if err := context.SetPrototype(wrapper, memory.RefValue(prototype)); err != nil {
		return memory.Ref{}, err
	}
	hostRecord, err := context.NewHostObject(record)
	if err != nil {
		return memory.Ref{}, err
	}
	if err := defineData(context, wrapper, hostRecordProperty, memory.RefValue(hostRecord), false, false, false); err != nil {
		return memory.Ref{}, err
	}
	return wrapper, nil
}

func (realm *Realm) wrapNodeLocked(context *browserruntime.TaskContext, handle browser.NodeHandle) (memory.Ref, error) {
	if realm.bindings == nil || realm.bindings.wrapperCache == (memory.Ref{}) {
		return memory.Ref{}, fmt.Errorf("nativeengine: wrapper cache is unavailable")
	}
	key, err := newString(context, nodeCacheKey(handle))
	if err != nil {
		return memory.Ref{}, err
	}
	if cached, found, err := context.MapGet(realm.bindings.wrapperCache, key); err != nil {
		return memory.Ref{}, err
	} else if found && cached.IsRef() {
		return cached.Ref(), nil
	}
	elementHost, ok := realm.host.(browser.DOMElementHost)
	if !ok {
		return memory.Ref{}, fmt.Errorf("nativeengine: browser host does not expose node metadata")
	}
	metadata, err := elementHost.NodeMetadata(handle)
	if err != nil {
		return memory.Ref{}, err
	}
	prototype, err := realm.bindings.prototypeForNode(metadata)
	if err != nil {
		return memory.Ref{}, err
	}
	wrapper, err := realm.newHostWrapperLocked(context, memory.HostObject{
		Class: hostClassNode, Scope: uint64(handle.Document), Identity: uint64(handle.Node),
	}, prototype)
	if err != nil {
		return memory.Ref{}, err
	}
	if lifetime, ok := realm.host.(browser.NodeWrapperLifetimeHost); ok {
		if err := lifetime.RetainNodeWrapper(handle); err != nil {
			return memory.Ref{}, err
		}
	}
	if err := context.MapSet(realm.bindings.wrapperCache, key, memory.RefValue(wrapper)); err != nil {
		if lifetime, ok := realm.host.(browser.NodeWrapperLifetimeHost); ok {
			_ = lifetime.ReleaseNodeWrappers([]browser.NodeHandle{handle})
		}
		return memory.Ref{}, err
	}
	return wrapper, nil
}

func (realm *Realm) unwrapNode(context *browserruntime.TaskContext, value memory.Value) (browser.NodeHandle, error) {
	if !value.IsRef() {
		return browser.NodeHandle{}, fmt.Errorf("%w: DOM receiver is not an object", browserruntime.ErrOperandType)
	}
	name, err := context.NewString(hostRecordProperty)
	if err != nil {
		return browser.NodeHandle{}, err
	}
	recordValue, found, err := context.GetOwnProperty(value.Ref(), name)
	if err != nil || !found || !recordValue.IsRef() {
		return browser.NodeHandle{}, fmt.Errorf("%w: value is not a DOM wrapper", browserruntime.ErrOperandType)
	}
	record, err := context.DerefHostObject(recordValue.Ref())
	if err != nil {
		return browser.NodeHandle{}, err
	}
	if record.Class != hostClassNode {
		return browser.NodeHandle{}, fmt.Errorf("%w: value is not a Node wrapper", browserruntime.ErrOperandType)
	}
	return browser.NodeHandle{Document: browser.DocumentGeneration(record.Scope), Node: dom.NodeID(record.Identity)}, nil
}

func (realm *Realm) documentGetElementByID(context *browserruntime.TaskContext, _ memory.Value, arguments []memory.Value) (memory.Value, error) {
	id, err := stringArgument(context, arguments, 0)
	if err != nil {
		return memory.Value{}, err
	}
	handle, found, err := realm.host.GetElementByID(id)
	if err != nil || !found {
		return memory.NullValue(), err
	}
	return realm.wrappedNodeValue(context, handle)
}

func (realm *Realm) documentCreateElement(context *browserruntime.TaskContext, _ memory.Value, arguments []memory.Value) (memory.Value, error) {
	name, err := stringArgument(context, arguments, 0)
	if err != nil {
		return memory.Value{}, err
	}
	handle, err := realm.host.CreateElement(name)
	if err != nil {
		return memory.Value{}, realm.throwDOMException(context, err)
	}
	return realm.wrappedNodeValue(context, handle)
}

func (realm *Realm) documentCreateTextNode(context *browserruntime.TaskContext, _ memory.Value, arguments []memory.Value) (memory.Value, error) {
	data, err := stringArgument(context, arguments, 0)
	if err != nil {
		return memory.Value{}, err
	}
	handle, err := realm.host.CreateTextNode(data)
	if err != nil {
		return memory.Value{}, err
	}
	return realm.wrappedNodeValue(context, handle)
}

func (realm *Realm) documentCreateElementNS(context *browserruntime.TaskContext, _ memory.Value, arguments []memory.Value) (memory.Value, error) {
	namespace, err := namespaceArgument(context, arguments, 0)
	if err != nil {
		return memory.Value{}, err
	}
	name, err := stringArgument(context, arguments, 1)
	if err != nil {
		return memory.Value{}, err
	}
	host, ok := realm.host.(browser.DOMDocumentHost)
	if !ok {
		return memory.Value{}, fmt.Errorf("nativeengine: browser host does not expose namespace-aware construction")
	}
	handle, err := host.CreateElementNS(namespace, name)
	if err != nil {
		return memory.Value{}, realm.throwDOMException(context, err)
	}
	return realm.wrappedNodeValue(context, handle)
}

func (realm *Realm) documentCreateDocumentFragment(context *browserruntime.TaskContext, _ memory.Value, _ []memory.Value) (memory.Value, error) {
	host, ok := realm.host.(browser.DOMDocumentHost)
	if !ok {
		return memory.Value{}, fmt.Errorf("nativeengine: browser host does not expose document fragments")
	}
	handle, err := host.CreateDocumentFragment()
	if err != nil {
		return memory.Value{}, err
	}
	return realm.wrappedNodeValue(context, handle)
}

func (realm *Realm) documentImportNode(context *browserruntime.TaskContext, _ memory.Value, arguments []memory.Value) (memory.Value, error) {
	handle, err := realm.unwrapNode(context, argument(arguments, 0))
	if err != nil {
		return memory.Value{}, err
	}
	host, ok := realm.host.(browser.DOMElementHost)
	if !ok {
		return memory.Value{}, fmt.Errorf("nativeengine: browser host does not expose node importing")
	}
	clone, err := host.CloneNode(handle, truthy(argument(arguments, 1)))
	if err != nil {
		return memory.Value{}, err
	}
	return realm.wrappedNodeValue(context, clone)
}

func (realm *Realm) documentAdoptNode(context *browserruntime.TaskContext, _ memory.Value, arguments []memory.Value) (memory.Value, error) {
	handle, err := realm.unwrapNode(context, argument(arguments, 0))
	if err != nil {
		return memory.Value{}, err
	}
	host, ok := realm.host.(browser.DOMElementHost)
	if !ok {
		return memory.Value{}, fmt.Errorf("nativeengine: browser host does not expose node adoption")
	}
	oldParent := realm.parentHandle(handle)
	adopted, err := host.AdoptNode(handle)
	if err != nil {
		return memory.Value{}, realm.throwDOMException(context, err)
	}
	if err := realm.refreshCollections(context, oldParent); err != nil {
		return memory.Value{}, err
	}
	return realm.wrappedNodeValue(context, adopted)
}

func (realm *Realm) nodeListItem(context *browserruntime.TaskContext, this memory.Value, arguments []memory.Value) (memory.Value, error) {
	if !this.IsRef() {
		return memory.Value{}, fmt.Errorf("%w: invalid NodeList receiver", browserruntime.ErrOperandType)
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

func (realm *Realm) documentDefaultView(context *browserruntime.TaskContext, this memory.Value, _ []memory.Value) (memory.Value, error) {
	if _, err := realm.unwrapNode(context, this); err != nil {
		return memory.Value{}, err
	}
	return memory.RefValue(realm.bindings.window), nil
}

func (realm *Realm) documentBaseURI(context *browserruntime.TaskContext, this memory.Value, _ []memory.Value) (memory.Value, error) {
	if _, err := realm.unwrapNode(context, this); err != nil {
		return memory.Value{}, err
	}
	metadata, err := realm.documentMetadata()
	if err != nil {
		return memory.Value{}, err
	}
	return newString(context, metadata.BaseURI)
}

func (realm *Realm) documentReadyState(context *browserruntime.TaskContext, this memory.Value, _ []memory.Value) (memory.Value, error) {
	if _, err := realm.unwrapNode(context, this); err != nil {
		return memory.Value{}, err
	}
	host, ok := realm.host.(browser.DocumentLifecycleHost)
	if !ok {
		return memory.Value{}, fmt.Errorf("nativeengine: browser host does not expose document lifecycle state")
	}
	state, err := host.DocumentReadyState()
	if err != nil {
		return memory.Value{}, err
	}
	return newString(context, state)
}

func (realm *Realm) documentVisibilityState(context *browserruntime.TaskContext, this memory.Value, _ []memory.Value) (memory.Value, error) {
	if _, err := realm.unwrapNode(context, this); err != nil {
		return memory.Value{}, err
	}
	// Pages do not yet have a backgrounding lifecycle, so every live document
	// is visible. This is an explicit state, not a fabricated visibility event.
	return newString(context, "visible")
}

func (realm *Realm) documentHidden(context *browserruntime.TaskContext, this memory.Value, _ []memory.Value) (memory.Value, error) {
	if _, err := realm.unwrapNode(context, this); err != nil {
		return memory.Value{}, err
	}
	return memory.BoolValue(false), nil
}

func (realm *Realm) documentReferrer(context *browserruntime.TaskContext, this memory.Value, _ []memory.Value) (memory.Value, error) {
	if _, err := realm.unwrapNode(context, this); err != nil {
		return memory.Value{}, err
	}
	// Navigation currently carries no referrer metadata across the host seam.
	return newString(context, "")
}

func (realm *Realm) documentScripts(context *browserruntime.TaskContext, this memory.Value, _ []memory.Value) (memory.Value, error) {
	root, err := realm.unwrapNode(context, this)
	if err != nil {
		return memory.Value{}, err
	}
	host, ok := realm.host.(browser.DOMElementHost)
	if !ok {
		return memory.Value{}, fmt.Errorf("nativeengine: browser host does not expose script collection traversal")
	}
	handles, err := host.QuerySelector(root, "script", true)
	if err != nil {
		return memory.Value{}, err
	}
	return realm.nodeArray(context, handles)
}

func (realm *Realm) documentCurrentScript(context *browserruntime.TaskContext, this memory.Value, _ []memory.Value) (memory.Value, error) {
	if _, err := realm.unwrapNode(context, this); err != nil {
		return memory.Value{}, err
	}
	// Script-element execution identity is not yet part of the Host contract.
	// Null is the standards-defined value whenever no classic script is active.
	return memory.NullValue(), nil
}

func (realm *Realm) documentStyleSheets(context *browserruntime.TaskContext, this memory.Value, _ []memory.Value) (memory.Value, error) {
	root, err := realm.unwrapNode(context, this)
	if err != nil {
		return memory.Value{}, err
	}
	host, ok := realm.host.(browser.DOMElementHost)
	if !ok {
		return memory.Value{}, fmt.Errorf("nativeengine: browser host does not expose stylesheet traversal")
	}
	styles, err := host.QuerySelector(root, "style", true)
	if err != nil {
		return memory.Value{}, err
	}
	links, err := host.QuerySelector(root, "link", true)
	if err != nil {
		return memory.Value{}, err
	}
	for _, link := range links {
		rel, found, err := realm.host.GetAttribute(link, "rel")
		if err != nil {
			return memory.Value{}, err
		}
		if found && containsASCIIToken(rel, "stylesheet") {
			styles = append(styles, link)
		}
	}
	result, err := context.NewArray(uint32(len(styles)))
	if err != nil {
		return memory.Value{}, err
	}
	for index, owner := range styles {
		metadata, err := host.NodeMetadata(owner)
		if err != nil {
			return memory.Value{}, err
		}
		ownerValue, err := realm.wrappedNodeValue(context, owner)
		if err != nil {
			return memory.Value{}, err
		}
		sheet, err := context.NewHeapObject()
		if err != nil {
			return memory.Value{}, err
		}
		rules, err := context.NewArray(0)
		if err != nil {
			return memory.Value{}, err
		}
		media, err := context.NewHeapObject()
		if err != nil {
			return memory.Value{}, err
		}
		mediaText, _, err := realm.host.GetAttribute(owner, "media")
		if err != nil {
			return memory.Value{}, err
		}
		mediaValue, err := newString(context, mediaText)
		if err != nil {
			return memory.Value{}, err
		}
		if err := defineData(context, media, "mediaText", mediaValue, true, true, true); err != nil {
			return memory.Value{}, err
		}
		if err := defineData(context, media, "length", memory.NumberValue(0), false, false, true); err != nil {
			return memory.Value{}, err
		}
		href := memory.NullValue()
		if metadata.LocalName == "link" {
			value, found, err := realm.host.GetAttribute(owner, "href")
			if err != nil {
				return memory.Value{}, err
			}
			if found {
				href, err = newString(context, value)
				if err != nil {
					return memory.Value{}, err
				}
			}
		}
		title, _, err := realm.host.GetAttribute(owner, "title")
		if err != nil {
			return memory.Value{}, err
		}
		titleValue, err := newString(context, title)
		if err != nil {
			return memory.Value{}, err
		}
		typeValue, err := newString(context, "text/css")
		if err != nil {
			return memory.Value{}, err
		}
		for _, property := range []struct {
			name  string
			value memory.Value
		}{
			{"ownerNode", ownerValue}, {"href", href}, {"title", titleValue}, {"type", typeValue},
			{"disabled", memory.BoolValue(false)}, {"media", memory.RefValue(media)}, {"cssRules", memory.RefValue(rules)},
		} {
			if err := defineData(context, sheet, property.name, property.value, property.name == "disabled", true, true); err != nil {
				return memory.Value{}, err
			}
		}
		if err := context.SetArrayElement(result, uint32(index), memory.RefValue(sheet)); err != nil {
			return memory.Value{}, err
		}
	}
	return memory.RefValue(result), nil
}

func (realm *Realm) documentTitleGet(context *browserruntime.TaskContext, this memory.Value, _ []memory.Value) (memory.Value, error) {
	if _, err := realm.unwrapNode(context, this); err != nil {
		return memory.Value{}, err
	}
	host, ok := realm.host.(browser.DocumentPresentationHost)
	if !ok {
		return memory.Value{}, fmt.Errorf("nativeengine: browser host does not expose document title")
	}
	title, err := host.DocumentTitle()
	if err != nil {
		return memory.Value{}, err
	}
	return newString(context, title)
}

func (realm *Realm) documentTitleSet(context *browserruntime.TaskContext, this memory.Value, arguments []memory.Value) (memory.Value, error) {
	if _, err := realm.unwrapNode(context, this); err != nil {
		return memory.Value{}, err
	}
	title, err := stringArgument(context, arguments, 0)
	if err != nil {
		return memory.Value{}, err
	}
	host, ok := realm.host.(browser.DocumentPresentationHost)
	if !ok {
		return memory.Value{}, fmt.Errorf("nativeengine: browser host does not expose document title")
	}
	if err := host.SetDocumentTitle(title); err != nil {
		return memory.Value{}, err
	}
	return memory.UndefinedValue(), nil
}

func containsASCIIToken(value, token string) bool {
	for _, candidate := range strings.Fields(value) {
		if strings.EqualFold(candidate, token) {
			return true
		}
	}
	return false
}

func (realm *Realm) documentMetadata() (browser.DocumentMetadata, error) {
	host, ok := realm.host.(browser.DOMDocumentHost)
	if !ok {
		return browser.DocumentMetadata{}, fmt.Errorf("nativeengine: browser host does not expose document metadata")
	}
	return host.DocumentMetadata()
}

func (realm *Realm) documentRelation(relation browser.NodeRelation) browserruntime.NativeFunction {
	return func(context *browserruntime.TaskContext, this memory.Value, _ []memory.Value) (memory.Value, error) {
		return realm.relatedNodeValue(context, this, relation)
	}
}

func (realm *Realm) nodeRelation(relation browser.NodeRelation) browserruntime.NativeFunction {
	return func(context *browserruntime.TaskContext, this memory.Value, _ []memory.Value) (memory.Value, error) {
		return realm.relatedNodeValue(context, this, relation)
	}
}

func (realm *Realm) relatedNodeValue(context *browserruntime.TaskContext, receiver memory.Value, relation browser.NodeRelation) (memory.Value, error) {
	handle, err := realm.unwrapNode(context, receiver)
	if err != nil {
		return memory.Value{}, err
	}
	host, ok := realm.host.(browser.DOMElementHost)
	if !ok {
		return memory.Value{}, fmt.Errorf("nativeengine: browser host does not expose node traversal")
	}
	related, found, err := host.RelatedNode(handle, relation)
	if err != nil || !found {
		return memory.NullValue(), err
	}
	return realm.wrappedNodeValue(context, related)
}

func (realm *Realm) nodeType(context *browserruntime.TaskContext, this memory.Value, _ []memory.Value) (memory.Value, error) {
	metadata, err := realm.nodeMetadata(context, this)
	return memory.NumberValue(float64(metadata.Type)), err
}

func (realm *Realm) nodeName(context *browserruntime.TaskContext, this memory.Value, _ []memory.Value) (memory.Value, error) {
	metadata, err := realm.nodeMetadata(context, this)
	if err != nil {
		return memory.Value{}, err
	}
	return newString(context, metadata.NodeName)
}

func (realm *Realm) nodeOwnerDocument(context *browserruntime.TaskContext, this memory.Value, _ []memory.Value) (memory.Value, error) {
	handle, err := realm.unwrapNode(context, this)
	if err != nil {
		return memory.Value{}, err
	}
	metadata, err := realm.documentMetadata()
	if err != nil {
		return memory.Value{}, err
	}
	if handle == metadata.Root {
		return memory.NullValue(), nil
	}
	return memory.RefValue(realm.bindings.document), nil
}

func (realm *Realm) nodeNamespaceURI(context *browserruntime.TaskContext, this memory.Value, _ []memory.Value) (memory.Value, error) {
	metadata, err := realm.nodeMetadata(context, this)
	if err != nil {
		return memory.Value{}, err
	}
	if metadata.NamespaceURI == "" {
		return memory.NullValue(), nil
	}
	return newString(context, metadata.NamespaceURI)
}

func (realm *Realm) nodePrefix(context *browserruntime.TaskContext, this memory.Value, _ []memory.Value) (memory.Value, error) {
	metadata, err := realm.nodeMetadata(context, this)
	if err != nil {
		return memory.Value{}, err
	}
	if metadata.Prefix == "" {
		return memory.NullValue(), nil
	}
	return newString(context, metadata.Prefix)
}

func (realm *Realm) nodeIsConnected(context *browserruntime.TaskContext, this memory.Value, _ []memory.Value) (memory.Value, error) {
	metadata, err := realm.nodeMetadata(context, this)
	return memory.BoolValue(metadata.Connected), err
}

func (realm *Realm) nodeValueGet(context *browserruntime.TaskContext, this memory.Value, _ []memory.Value) (memory.Value, error) {
	handle, err := realm.unwrapNode(context, this)
	if err != nil {
		return memory.Value{}, err
	}
	host, ok := realm.host.(browser.DOMElementHost)
	if !ok {
		return memory.Value{}, fmt.Errorf("nativeengine: browser host does not expose node values")
	}
	value, present, err := host.NodeValue(handle)
	if err != nil || !present {
		return memory.NullValue(), err
	}
	return newString(context, value)
}

func (realm *Realm) nodeValueSet(context *browserruntime.TaskContext, this memory.Value, arguments []memory.Value) (memory.Value, error) {
	handle, err := realm.unwrapNode(context, this)
	if err != nil {
		return memory.Value{}, err
	}
	value, err := stringArgument(context, arguments, 0)
	if err != nil {
		return memory.Value{}, err
	}
	host, ok := realm.host.(browser.DOMElementHost)
	if !ok {
		return memory.Value{}, fmt.Errorf("nativeengine: browser host does not expose node values")
	}
	return memory.UndefinedValue(), host.SetNodeValue(handle, value)
}

func (realm *Realm) elementLocalName(context *browserruntime.TaskContext, this memory.Value, _ []memory.Value) (memory.Value, error) {
	metadata, err := realm.nodeMetadata(context, this)
	if err != nil {
		return memory.Value{}, err
	}
	return newString(context, metadata.LocalName)
}

func (realm *Realm) nodeMetadata(context *browserruntime.TaskContext, receiver memory.Value) (browser.NodeMetadata, error) {
	handle, err := realm.unwrapNode(context, receiver)
	if err != nil {
		return browser.NodeMetadata{}, err
	}
	host, ok := realm.host.(browser.DOMElementHost)
	if !ok {
		return browser.NodeMetadata{}, fmt.Errorf("nativeengine: browser host does not expose node metadata")
	}
	return host.NodeMetadata(handle)
}

func (realm *Realm) nodeTextContentGet(context *browserruntime.TaskContext, this memory.Value, _ []memory.Value) (memory.Value, error) {
	handle, err := realm.unwrapNode(context, this)
	if err != nil {
		return memory.Value{}, err
	}
	text, err := realm.host.TextContent(handle)
	if err != nil {
		return memory.Value{}, err
	}
	return newString(context, text)
}

func (realm *Realm) nodeTextContentSet(context *browserruntime.TaskContext, this memory.Value, arguments []memory.Value) (memory.Value, error) {
	handle, err := realm.unwrapNode(context, this)
	if err != nil {
		return memory.Value{}, err
	}
	text, err := stringArgument(context, arguments, 0)
	if err != nil {
		return memory.Value{}, err
	}
	if err := realm.host.SetTextContent(handle, text); err != nil {
		return memory.Value{}, err
	}
	return memory.UndefinedValue(), realm.refreshCollections(context, handle)
}

func (realm *Realm) nodeChildren(elementsOnly bool) browserruntime.NativeFunction {
	return func(context *browserruntime.TaskContext, this memory.Value, _ []memory.Value) (memory.Value, error) {
		handle, err := realm.unwrapNode(context, this)
		if err != nil {
			return memory.Value{}, err
		}
		return realm.liveNodeArray(context, this, handle, elementsOnly)
	}
}

func (realm *Realm) nodeAppendChild(context *browserruntime.TaskContext, this memory.Value, arguments []memory.Value) (memory.Value, error) {
	parent, err := realm.unwrapNode(context, this)
	if err != nil {
		return memory.Value{}, err
	}
	childValue := argument(arguments, 0)
	child, err := realm.unwrapNode(context, childValue)
	if err != nil {
		return memory.Value{}, err
	}
	oldParent := realm.parentHandle(child)
	if err := realm.host.AppendChild(parent, child); err != nil {
		return memory.Value{}, realm.throwDOMException(context, err)
	}
	return childValue, realm.refreshCollections(context, parent, oldParent, child)
}

func (realm *Realm) nodeInsertBefore(context *browserruntime.TaskContext, this memory.Value, arguments []memory.Value) (memory.Value, error) {
	parent, err := realm.unwrapNode(context, this)
	if err != nil {
		return memory.Value{}, err
	}
	childValue := argument(arguments, 0)
	child, err := realm.unwrapNode(context, childValue)
	if err != nil {
		return memory.Value{}, err
	}
	reference := browser.NodeHandle{}
	if value := argument(arguments, 1); value.Kind() != memory.ValueNull && value.Kind() != memory.ValueUndefined {
		reference, err = realm.unwrapNode(context, value)
		if err != nil {
			return memory.Value{}, err
		}
	}
	oldParent := realm.parentHandle(child)
	if err := realm.host.InsertBefore(parent, child, reference); err != nil {
		return memory.Value{}, realm.throwDOMException(context, err)
	}
	return childValue, realm.refreshCollections(context, parent, oldParent, child)
}

func (realm *Realm) nodeRemoveChild(context *browserruntime.TaskContext, this memory.Value, arguments []memory.Value) (memory.Value, error) {
	parent, err := realm.unwrapNode(context, this)
	if err != nil {
		return memory.Value{}, err
	}
	childValue := argument(arguments, 0)
	child, err := realm.unwrapNode(context, childValue)
	if err != nil {
		return memory.Value{}, err
	}
	if err := realm.host.RemoveChild(parent, child); err != nil {
		return memory.Value{}, realm.throwDOMException(context, err)
	}
	return childValue, realm.refreshCollections(context, parent)
}

func (realm *Realm) nodeRemove(context *browserruntime.TaskContext, this memory.Value, _ []memory.Value) (memory.Value, error) {
	handle, err := realm.unwrapNode(context, this)
	if err != nil {
		return memory.Value{}, err
	}
	host, ok := realm.host.(browser.DOMElementHost)
	if !ok {
		return memory.Value{}, fmt.Errorf("nativeengine: browser host does not expose node removal")
	}
	parent, found, err := host.RelatedNode(handle, browser.RelationParentNode)
	if err != nil || !found {
		return memory.UndefinedValue(), err
	}
	if err := realm.host.RemoveChild(parent, handle); err != nil {
		return memory.Value{}, realm.throwDOMException(context, err)
	}
	return memory.UndefinedValue(), realm.refreshCollections(context, parent)
}

func (realm *Realm) nodeContains(context *browserruntime.TaskContext, this memory.Value, arguments []memory.Value) (memory.Value, error) {
	handle, err := realm.unwrapNode(context, this)
	if err != nil {
		return memory.Value{}, err
	}
	other, err := realm.unwrapNode(context, argument(arguments, 0))
	if err != nil {
		return memory.Value{}, err
	}
	host, ok := realm.host.(browser.DOMElementHost)
	if !ok {
		return memory.Value{}, fmt.Errorf("nativeengine: browser host does not expose containment")
	}
	contains, err := host.Contains(handle, other)
	return memory.BoolValue(contains), err
}

func (realm *Realm) nodeCloneNode(context *browserruntime.TaskContext, this memory.Value, arguments []memory.Value) (memory.Value, error) {
	handle, err := realm.unwrapNode(context, this)
	if err != nil {
		return memory.Value{}, err
	}
	host, ok := realm.host.(browser.DOMElementHost)
	if !ok {
		return memory.Value{}, fmt.Errorf("nativeengine: browser host does not expose cloning")
	}
	clone, err := host.CloneNode(handle, truthy(argument(arguments, 0)))
	if err != nil {
		return memory.Value{}, err
	}
	return realm.wrappedNodeValue(context, clone)
}

func (realm *Realm) templateContent(context *browserruntime.TaskContext, this memory.Value, _ []memory.Value) (memory.Value, error) {
	handle, err := realm.unwrapNode(context, this)
	if err != nil {
		return memory.Value{}, err
	}
	host, ok := realm.host.(browser.DOMElementHost)
	if !ok {
		return memory.Value{}, fmt.Errorf("nativeengine: browser host does not expose template contents")
	}
	content, err := host.TemplateContent(handle)
	if err != nil {
		return memory.Value{}, err
	}
	return realm.wrappedNodeValue(context, content)
}

func (realm *Realm) elementAttachShadow(context *browserruntime.TaskContext, this memory.Value, arguments []memory.Value) (memory.Value, error) {
	handle, err := realm.unwrapNode(context, this)
	if err != nil {
		return memory.Value{}, err
	}
	options := argument(arguments, 0)
	if !options.IsRef() {
		return memory.Value{}, fmt.Errorf("%w: attachShadow options must be an object", browserruntime.ErrOperandType)
	}
	modeValue, found, err := ownProperty(context, options.Ref(), "mode")
	if err != nil {
		return memory.Value{}, err
	}
	if !found {
		return memory.Value{}, fmt.Errorf("%w: attachShadow mode is required", browserruntime.ErrOperandType)
	}
	mode, err := valueString(context, modeValue)
	if err != nil {
		return memory.Value{}, err
	}
	if mode != string(dom.ShadowRootOpen) && mode != string(dom.ShadowRootClosed) {
		return memory.Value{}, fmt.Errorf("%w: %q is not a valid ShadowRootMode", browserruntime.ErrOperandType, mode)
	}
	delegatesFocus := false
	if focusValue, focusFound, focusErr := ownProperty(context, options.Ref(), "delegatesFocus"); focusErr != nil {
		return memory.Value{}, focusErr
	} else if focusFound {
		delegatesFocus = truthy(focusValue)
	}
	host, ok := realm.host.(browser.DOMElementHost)
	if !ok {
		return memory.Value{}, fmt.Errorf("nativeengine: browser host does not expose shadow roots")
	}
	root, err := host.AttachShadow(handle, browser.ShadowRootOptions{Mode: mode, DelegatesFocus: delegatesFocus})
	if err != nil {
		return memory.Value{}, realm.throwDOMException(context, err)
	}
	return realm.wrappedNodeValue(context, root)
}

func (realm *Realm) elementShadowRoot(context *browserruntime.TaskContext, this memory.Value, _ []memory.Value) (memory.Value, error) {
	handle, err := realm.unwrapNode(context, this)
	if err != nil {
		return memory.Value{}, err
	}
	host, ok := realm.host.(browser.DOMElementHost)
	if !ok {
		return memory.Value{}, fmt.Errorf("nativeengine: browser host does not expose shadow roots")
	}
	root, found, err := host.ElementShadowRoot(handle)
	if err != nil || !found {
		return memory.NullValue(), err
	}
	return realm.wrappedNodeValue(context, root)
}

func (realm *Realm) shadowRootHost(context *browserruntime.TaskContext, this memory.Value, _ []memory.Value) (memory.Value, error) {
	root, err := realm.unwrapNode(context, this)
	if err != nil {
		return memory.Value{}, err
	}
	host, ok := realm.host.(browser.DOMElementHost)
	if !ok {
		return memory.Value{}, fmt.Errorf("nativeengine: browser host does not expose shadow roots")
	}
	shadowHost, err := host.ShadowHost(root)
	if err != nil {
		return memory.Value{}, err
	}
	return realm.wrappedNodeValue(context, shadowHost)
}

func (realm *Realm) shadowRootMode(context *browserruntime.TaskContext, this memory.Value, _ []memory.Value) (memory.Value, error) {
	metadata, err := realm.nodeMetadata(context, this)
	if err != nil {
		return memory.Value{}, err
	}
	if !metadata.ShadowRoot {
		return memory.Value{}, fmt.Errorf("%w: receiver is not a ShadowRoot", browserruntime.ErrOperandType)
	}
	return newString(context, metadata.ShadowMode)
}

func (realm *Realm) shadowRootDelegatesFocus(context *browserruntime.TaskContext, this memory.Value, _ []memory.Value) (memory.Value, error) {
	metadata, err := realm.nodeMetadata(context, this)
	if err != nil {
		return memory.Value{}, err
	}
	if !metadata.ShadowRoot {
		return memory.Value{}, fmt.Errorf("%w: receiver is not a ShadowRoot", browserruntime.ErrOperandType)
	}
	return memory.BoolValue(metadata.DelegatesFocus), nil
}

func (realm *Realm) nodeReplaceChild(context *browserruntime.TaskContext, this memory.Value, arguments []memory.Value) (memory.Value, error) {
	parent, err := realm.unwrapNode(context, this)
	if err != nil {
		return memory.Value{}, err
	}
	child, err := realm.unwrapNode(context, argument(arguments, 0))
	if err != nil {
		return memory.Value{}, err
	}
	replacedValue := argument(arguments, 1)
	replaced, err := realm.unwrapNode(context, replacedValue)
	if err != nil {
		return memory.Value{}, err
	}
	host, ok := realm.host.(browser.DOMElementHost)
	if !ok {
		return memory.Value{}, fmt.Errorf("nativeengine: browser host does not expose child replacement")
	}
	oldParent := realm.parentHandle(child)
	if err := host.ReplaceChild(parent, child, replaced); err != nil {
		return memory.Value{}, realm.throwDOMException(context, err)
	}
	return replacedValue, realm.refreshCollections(context, parent, oldParent, child)
}

func (realm *Realm) nodeNormalize(context *browserruntime.TaskContext, this memory.Value, _ []memory.Value) (memory.Value, error) {
	handle, err := realm.unwrapNode(context, this)
	if err != nil {
		return memory.Value{}, err
	}
	host, ok := realm.host.(browser.DOMElementHost)
	if !ok {
		return memory.Value{}, fmt.Errorf("nativeengine: browser host does not expose node normalization")
	}
	if err := host.Normalize(handle); err != nil {
		return memory.Value{}, err
	}
	return memory.UndefinedValue(), realm.refreshCollections(context, handle)
}

func (realm *Realm) textSplitText(context *browserruntime.TaskContext, this memory.Value, arguments []memory.Value) (memory.Value, error) {
	handle, err := realm.unwrapNode(context, this)
	if err != nil {
		return memory.Value{}, err
	}
	offset, err := integerArgument(arguments, 0)
	if err != nil {
		return memory.Value{}, err
	}
	host, ok := realm.host.(browser.DOMElementHost)
	if !ok {
		return memory.Value{}, fmt.Errorf("nativeengine: browser host does not expose text splitting")
	}
	result, err := host.SplitText(handle, offset)
	if err != nil {
		return memory.Value{}, err
	}
	parent := realm.parentHandle(handle)
	if err := realm.refreshCollections(context, parent); err != nil {
		return memory.Value{}, err
	}
	return realm.wrappedNodeValue(context, result)
}

func (realm *Realm) parentHandle(handle browser.NodeHandle) browser.NodeHandle {
	host, ok := realm.host.(browser.DOMElementHost)
	if !ok {
		return browser.NodeHandle{}
	}
	parent, found, err := host.RelatedNode(handle, browser.RelationParentNode)
	if err != nil || !found {
		return browser.NodeHandle{}
	}
	return parent
}

func (realm *Realm) elementGetAttribute(context *browserruntime.TaskContext, this memory.Value, arguments []memory.Value) (memory.Value, error) {
	handle, name, err := realm.attributeOperands(context, this, arguments)
	if err != nil {
		return memory.Value{}, err
	}
	value, found, err := realm.host.GetAttribute(handle, name)
	if err != nil || !found {
		return memory.NullValue(), err
	}
	return newString(context, value)
}

func (realm *Realm) elementAttributes(context *browserruntime.TaskContext, this memory.Value, _ []memory.Value) (memory.Value, error) {
	handle, err := realm.unwrapNode(context, this)
	if err != nil {
		return memory.Value{}, err
	}
	host, ok := realm.host.(browser.DOMElementHost)
	if !ok {
		return memory.Value{}, fmt.Errorf("nativeengine: browser host does not expose attributes")
	}
	names, err := host.AttributeNames(handle)
	if err != nil {
		return memory.Value{}, err
	}
	attributes, err := context.NewArray(uint32(len(names)))
	if err != nil {
		return memory.Value{}, err
	}
	item, err := realm.newNativeFunction(context, "item", 1, nativeAttributesItem)
	if err != nil {
		return memory.Value{}, err
	}
	getNamedItem, err := realm.newNativeFunction(context, "getNamedItem", 1, nativeAttributesGetNamedItem)
	if err != nil {
		return memory.Value{}, err
	}
	if err := defineData(context, attributes, "item", memory.RefValue(item), true, false, true); err != nil {
		return memory.Value{}, err
	}
	if err := defineData(context, attributes, "getNamedItem", memory.RefValue(getNamedItem), true, false, true); err != nil {
		return memory.Value{}, err
	}
	for index, name := range names {
		value, _, err := realm.host.GetAttribute(handle, name)
		if err != nil {
			return memory.Value{}, err
		}
		nameValue, err := newString(context, name)
		if err != nil {
			return memory.Value{}, err
		}
		attributeValue, err := newString(context, value)
		if err != nil {
			return memory.Value{}, err
		}
		attribute, err := context.NewHeapObject()
		if err != nil {
			return memory.Value{}, err
		}
		for _, property := range []struct {
			name  string
			value memory.Value
		}{
			{"name", nameValue}, {"localName", nameValue}, {"nodeName", nameValue},
			{"value", attributeValue}, {"nodeValue", attributeValue}, {"specified", memory.BoolValue(true)},
			{"namespaceURI", memory.NullValue()}, {"prefix", memory.NullValue()}, {"ownerElement", this},
		} {
			if err := defineData(context, attribute, property.name, property.value, false, true, true); err != nil {
				return memory.Value{}, err
			}
		}
		if err := context.SetArrayElement(attributes, uint32(index), memory.RefValue(attribute)); err != nil {
			return memory.Value{}, err
		}
	}
	return memory.RefValue(attributes), nil
}

func (realm *Realm) attributesItem(context *browserruntime.TaskContext, this memory.Value, arguments []memory.Value) (memory.Value, error) {
	if !this.IsRef() {
		return memory.Value{}, fmt.Errorf("%w: invalid NamedNodeMap receiver", browserruntime.ErrOperandType)
	}
	kind, err := context.HeapKind(this.Ref())
	if err != nil {
		return memory.Value{}, err
	}
	if kind != memory.HeapArray {
		return memory.Value{}, fmt.Errorf("%w: invalid NamedNodeMap receiver", browserruntime.ErrOperandType)
	}
	index, err := integerArgument(arguments, 0)
	if err != nil || index < 0 {
		return memory.NullValue(), nil
	}
	value, found, err := context.ArrayElement(this.Ref(), uint32(index))
	if err != nil || !found {
		return memory.NullValue(), err
	}
	return value, nil
}

func (realm *Realm) attributesGetNamedItem(context *browserruntime.TaskContext, this memory.Value, arguments []memory.Value) (memory.Value, error) {
	name, err := stringArgument(context, arguments, 0)
	if err != nil {
		return memory.Value{}, err
	}
	if !this.IsRef() {
		return memory.Value{}, fmt.Errorf("%w: invalid NamedNodeMap receiver", browserruntime.ErrOperandType)
	}
	array, err := context.DerefArray(this.Ref())
	if err != nil {
		return memory.Value{}, fmt.Errorf("%w: invalid NamedNodeMap receiver", browserruntime.ErrOperandType)
	}
	nameRef, err := context.NewString("name")
	if err != nil {
		return memory.Value{}, err
	}
	for index := uint32(0); index < array.Length; index++ {
		attribute, found, err := context.ArrayElement(this.Ref(), index)
		if err != nil {
			return memory.Value{}, err
		}
		if !found || !attribute.IsRef() {
			continue
		}
		candidate, found, err := context.GetOwnProperty(attribute.Ref(), nameRef)
		if err != nil {
			return memory.Value{}, err
		}
		if found && candidate.IsRef() {
			candidateName, nameErr := context.DerefString(candidate.Ref())
			if nameErr == nil && candidateName == name {
				return attribute, nil
			}
		}
	}
	return memory.NullValue(), nil
}

func (realm *Realm) elementSetAttribute(context *browserruntime.TaskContext, this memory.Value, arguments []memory.Value) (memory.Value, error) {
	handle, name, err := realm.attributeOperands(context, this, arguments)
	if err != nil {
		return memory.Value{}, err
	}
	value, err := stringArgument(context, arguments, 1)
	if err != nil {
		return memory.Value{}, err
	}
	if err := realm.host.SetAttribute(handle, name, value); err != nil {
		return memory.Value{}, err
	}
	return memory.UndefinedValue(), realm.refreshFormCollections(context)
}

func (realm *Realm) elementRemoveAttribute(context *browserruntime.TaskContext, this memory.Value, arguments []memory.Value) (memory.Value, error) {
	handle, name, err := realm.attributeOperands(context, this, arguments)
	if err != nil {
		return memory.Value{}, err
	}
	if err := realm.host.RemoveAttribute(handle, name); err != nil {
		return memory.Value{}, err
	}
	return memory.UndefinedValue(), realm.refreshFormCollections(context)
}

func (realm *Realm) elementHasAttribute(context *browserruntime.TaskContext, this memory.Value, arguments []memory.Value) (memory.Value, error) {
	handle, name, err := realm.attributeOperands(context, this, arguments)
	if err != nil {
		return memory.Value{}, err
	}
	host, ok := realm.host.(browser.DOMElementHost)
	if !ok {
		_, found, lookupErr := realm.host.GetAttribute(handle, name)
		return memory.BoolValue(found), lookupErr
	}
	found, err := host.HasAttribute(handle, name)
	return memory.BoolValue(found), err
}

func (realm *Realm) elementToggleAttribute(context *browserruntime.TaskContext, this memory.Value, arguments []memory.Value) (memory.Value, error) {
	handle, name, err := realm.attributeOperands(context, this, arguments)
	if err != nil {
		return memory.Value{}, err
	}
	var found bool
	if host, ok := realm.host.(browser.DOMElementHost); ok {
		found, err = host.HasAttribute(handle, name)
	} else {
		_, found, err = realm.host.GetAttribute(handle, name)
	}
	if err != nil {
		return memory.Value{}, err
	}
	shouldHave := !found
	if len(arguments) > 1 && arguments[1].Kind() != memory.ValueUndefined {
		shouldHave = truthy(arguments[1])
	}
	if shouldHave {
		if !found {
			if err := realm.host.SetAttribute(handle, name, ""); err != nil {
				return memory.Value{}, err
			}
			if err := realm.refreshFormCollections(context); err != nil {
				return memory.Value{}, err
			}
		}
		return memory.BoolValue(true), nil
	}
	if found {
		if err := realm.host.RemoveAttribute(handle, name); err != nil {
			return memory.Value{}, err
		}
		if err := realm.refreshFormCollections(context); err != nil {
			return memory.Value{}, err
		}
	}
	return memory.BoolValue(false), nil
}

func (realm *Realm) elementIDGet(context *browserruntime.TaskContext, this memory.Value, _ []memory.Value) (memory.Value, error) {
	handle, err := realm.unwrapNode(context, this)
	if err != nil {
		return memory.Value{}, err
	}
	value, _, err := realm.host.GetAttribute(handle, "id")
	if err != nil {
		return memory.Value{}, err
	}
	return newString(context, value)
}

func (realm *Realm) elementIDSet(context *browserruntime.TaskContext, this memory.Value, arguments []memory.Value) (memory.Value, error) {
	handle, err := realm.unwrapNode(context, this)
	if err != nil {
		return memory.Value{}, err
	}
	value, err := stringArgument(context, arguments, 0)
	if err != nil {
		return memory.Value{}, err
	}
	if err := realm.host.SetAttribute(handle, "id", value); err != nil {
		return memory.Value{}, err
	}
	return memory.UndefinedValue(), realm.refreshFormCollections(context)
}

func (realm *Realm) elementQuerySelector(all bool) browserruntime.NativeFunction {
	return func(context *browserruntime.TaskContext, this memory.Value, arguments []memory.Value) (memory.Value, error) {
		handle, err := realm.unwrapNode(context, this)
		if err != nil {
			return memory.Value{}, err
		}
		selector, err := stringArgument(context, arguments, 0)
		if err != nil {
			return memory.Value{}, err
		}
		host, ok := realm.host.(browser.DOMElementHost)
		if !ok {
			return memory.Value{}, fmt.Errorf("nativeengine: browser host does not expose selectors")
		}
		handles, err := host.QuerySelector(handle, selector, all)
		if err != nil {
			return memory.Value{}, realm.throwDOMException(context, err)
		}
		if all {
			return realm.nodeArray(context, handles)
		}
		if len(handles) == 0 {
			return memory.NullValue(), nil
		}
		return realm.wrappedNodeValue(context, handles[0])
	}
}

func (realm *Realm) documentGetElementsByTagName(context *browserruntime.TaskContext, this memory.Value, arguments []memory.Value) (memory.Value, error) {
	handle, err := realm.unwrapNode(context, this)
	if err != nil {
		return memory.Value{}, err
	}
	tag, err := stringArgument(context, arguments, 0)
	if err != nil {
		return memory.Value{}, err
	}
	host, ok := realm.host.(browser.DOMElementHost)
	if !ok {
		return memory.Value{}, fmt.Errorf("nativeengine: browser host does not expose selectors")
	}
	handles, err := host.QuerySelector(handle, tag, true)
	if err != nil {
		return memory.Value{}, err
	}
	return realm.nodeArray(context, handles)
}

func (realm *Realm) elementMatches(context *browserruntime.TaskContext, this memory.Value, arguments []memory.Value) (memory.Value, error) {
	handle, err := realm.unwrapNode(context, this)
	if err != nil {
		return memory.Value{}, err
	}
	selector, err := stringArgument(context, arguments, 0)
	if err != nil {
		return memory.Value{}, err
	}
	host, ok := realm.host.(browser.DOMElementHost)
	if !ok {
		return memory.Value{}, fmt.Errorf("nativeengine: browser host does not expose selectors")
	}
	matches, err := host.MatchesSelector(handle, selector)
	return memory.BoolValue(matches), err
}

func (realm *Realm) elementClosest(context *browserruntime.TaskContext, this memory.Value, arguments []memory.Value) (memory.Value, error) {
	handle, err := realm.unwrapNode(context, this)
	if err != nil {
		return memory.Value{}, err
	}
	selector, err := stringArgument(context, arguments, 0)
	if err != nil {
		return memory.Value{}, err
	}
	host, ok := realm.host.(browser.DOMElementHost)
	if !ok {
		return memory.Value{}, fmt.Errorf("nativeengine: browser host does not expose selectors")
	}
	closest, found, err := host.ClosestSelector(handle, selector)
	if err != nil || !found {
		return memory.NullValue(), err
	}
	return realm.wrappedNodeValue(context, closest)
}

func (realm *Realm) attributeOperands(context *browserruntime.TaskContext, receiver memory.Value, arguments []memory.Value) (browser.NodeHandle, string, error) {
	handle, err := realm.unwrapNode(context, receiver)
	if err != nil {
		return browser.NodeHandle{}, "", err
	}
	name, err := stringArgument(context, arguments, 0)
	return handle, name, err
}

func (realm *Realm) nodeArray(context *browserruntime.TaskContext, handles []browser.NodeHandle) (memory.Value, error) {
	array, err := context.NewArray(uint32(len(handles)))
	if err != nil {
		return memory.Value{}, err
	}
	if realm.bindings != nil && realm.bindings.nodeListPrototype != (memory.Ref{}) {
		if err := context.SetPrototype(array, memory.RefValue(realm.bindings.nodeListPrototype)); err != nil {
			return memory.Value{}, err
		}
	}
	for index, handle := range handles {
		value, err := realm.wrappedNodeValue(context, handle)
		if err != nil {
			return memory.Value{}, err
		}
		if err := context.SetArrayElement(array, uint32(index), value); err != nil {
			return memory.Value{}, err
		}
	}
	return memory.RefValue(array), nil
}

func (realm *Realm) wrappedNodeValue(context *browserruntime.TaskContext, handle browser.NodeHandle) (memory.Value, error) {
	wrapper, err := realm.wrapNodeLocked(context, handle)
	return memory.RefValue(wrapper), err
}

func globalRef(context *browserruntime.TaskContext, global memory.Ref, name string) (memory.Ref, bool, error) {
	nameRef, err := context.NewString(name)
	if err != nil {
		return memory.Ref{}, false, err
	}
	value, found, err := context.ResolveBinding(global, nameRef)
	if err != nil || !found {
		return memory.Ref{}, found, err
	}
	if !value.IsRef() {
		return memory.Ref{}, false, fmt.Errorf("nativeengine: browser binding %q is not a Ref", name)
	}
	return value.Ref(), true, nil
}

func declareGlobal(context *browserruntime.TaskContext, global memory.Ref, name string, value memory.Value, mutable bool) error {
	nameRef, err := context.NewString(name)
	if err != nil {
		return err
	}
	if err := context.DeclareBinding(global, nameRef, mutable); err != nil {
		return err
	}
	return context.InitializeBinding(global, nameRef, value)
}

// installECMAScriptWindowAliases gives Window the language globals that were
// created before the browser host object existed. Strand deliberately keeps
// lexical environments and JavaScript objects as different physical payloads,
// so this initial projection makes globalThis.Object, globalThis.Math, and the
// rest observe the same identities as their bare global bindings.
func installECMAScriptWindowAliases(context *browserruntime.TaskContext, global, window memory.Ref) error {
	environment, err := context.DerefContext(global)
	if err != nil {
		return err
	}
	for _, binding := range environment.Bindings {
		if !binding.Initialized || binding.Indirect {
			continue
		}
		descriptor := memory.DataProperty(binding.Value, binding.Mutable, false, binding.Mutable)
		if err := context.DefineProperty(window, binding.Name, descriptor); err != nil {
			return err
		}
	}
	return nil
}

func defineData(context *browserruntime.TaskContext, object memory.Ref, name string, value memory.Value, writable, enumerable, configurable bool) error {
	nameRef, err := context.NewString(name)
	if err != nil {
		return err
	}
	return context.DefineProperty(object, nameRef, memory.DataProperty(value, writable, enumerable, configurable))
}

func defineAccessor(context *browserruntime.TaskContext, object memory.Ref, name string, getter, setter memory.Value) error {
	nameRef, err := context.NewString(name)
	if err != nil {
		return err
	}
	return context.DefineProperty(object, nameRef, memory.AccessorProperty(getter, setter, false, true))
}

func newString(context *browserruntime.TaskContext, text string) (memory.Value, error) {
	ref, err := context.NewString(text)
	return memory.RefValue(ref), err
}

func stringArgument(context *browserruntime.TaskContext, arguments []memory.Value, index int) (string, error) {
	return valueString(context, argument(arguments, index))
}

func namespaceArgument(context *browserruntime.TaskContext, arguments []memory.Value, index int) (string, error) {
	value := argument(arguments, index)
	if value.Kind() == memory.ValueNull || value.Kind() == memory.ValueUndefined {
		return "", nil
	}
	return valueString(context, value)
}

func integerArgument(arguments []memory.Value, index int) (int, error) {
	value := argument(arguments, index)
	if value.Kind() != memory.ValueNumber || math.IsNaN(value.Number()) || math.IsInf(value.Number(), 0) {
		return 0, fmt.Errorf("%w: argument is not a finite integer", browserruntime.ErrOperandType)
	}
	number := math.Trunc(value.Number())
	if number > float64(math.MaxInt) || number < float64(math.MinInt) {
		return 0, fmt.Errorf("%w: integer argument is out of range", browserruntime.ErrOperandType)
	}
	return int(number), nil
}

func valueString(context *browserruntime.TaskContext, value memory.Value) (string, error) {
	switch value.Kind() {
	case memory.ValueUndefined:
		return "undefined", nil
	case memory.ValueNull:
		return "null", nil
	case memory.ValueBool:
		return strconv.FormatBool(value.Bool()), nil
	case memory.ValueNumber:
		return strconv.FormatFloat(value.Number(), 'g', -1, 64), nil
	case memory.ValueReference:
		if kind, err := context.HeapKind(value.Ref()); err != nil {
			return "", err
		} else if kind == memory.HeapString {
			return context.DerefString(value.Ref())
		}
	}
	return "", fmt.Errorf("%w: value cannot be converted to a DOMString", browserruntime.ErrOperandType)
}

func argument(arguments []memory.Value, index int) memory.Value {
	if index < 0 || index >= len(arguments) {
		return memory.UndefinedValue()
	}
	return arguments[index]
}

func truthy(value memory.Value) bool {
	switch value.Kind() {
	case memory.ValueUndefined, memory.ValueNull:
		return false
	case memory.ValueBool:
		return value.Bool()
	case memory.ValueNumber:
		return value.Number() != 0
	default:
		return true
	}
}

func nodeCacheKey(handle browser.NodeHandle) string {
	return fmt.Sprintf("%d:%d", handle.Document, handle.Node)
}
