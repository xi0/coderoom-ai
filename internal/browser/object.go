package browser

import (
	"strings"
	"syscall/js"
)

type Object struct {
	value js.Value
}

func Global() *Object {
	return &Object{
		value: js.Global(),
	}
}

func Document() *Object {
	return &Object{
		value: Global().value.Get("document"),
	}
}

func DocumentElement() *Object {
	return &Object{
		value: Global().value.Get("document").Get("documentElement"),
	}
}

func (o *Object) Body() *Object {
	return &Object{
		value: o.value.Get("body"),
	}
}

const (
	EventChange  = "change"
	EventClick   = "click"
	EventInput   = "input"
	EventKeyDown = "keydown"

	// Drag and drop event names, used to reorder lists such as the predefined
	// prompts in the global settings dialog.
	EventDragStart = "dragstart"
	EventDragOver  = "dragover"
	EventDrop      = "drop"
	EventDragEnd   = "dragend"
)

func Alert(text string) {
	Global().value.Call("alert", text)
}

func Confirm(text string) bool {
	return Global().value.Call("confirm", text).Bool()
}

func (o *Object) AddEventHandler(event string, h func(*Object, *Object) any) {
	o.value.Call("addEventListener", event, js.FuncOf(
		func(this js.Value, args []js.Value) any {
			return h(&Object{value: this}, &Object{value: args[0]})
		},
	))
}

func (o *Object) AddChangeHandler(h func(*Object, *Object) any) {
	o.AddEventHandler(EventChange, h)
}

func (o *Object) AddClickHandler(h func(*Object, *Object) any) {
	o.AddEventHandler(EventClick, h)
}

func (o *Object) AddInputHandler(h func(*Object, *Object) any) {
	o.AddEventHandler(EventInput, h)
}

func (o *Object) AddKeyDownHandler(h func(*Object, *Object) any) {
	o.AddEventHandler(EventKeyDown, h)
}

func (o *Object) AddDragStartHandler(h func(*Object, *Object) any) {
	o.AddEventHandler(EventDragStart, h)
}

func (o *Object) AddDragOverHandler(h func(*Object, *Object) any) {
	o.AddEventHandler(EventDragOver, h)
}

func (o *Object) AddDropHandler(h func(*Object, *Object) any) {
	o.AddEventHandler(EventDrop, h)
}

func (o *Object) AddDragEndHandler(h func(*Object, *Object) any) {
	o.AddEventHandler(EventDragEnd, h)
}

// ClientY returns the vertical pointer position of a mouse or drag event in
// viewport coordinates, e.g. the position used to hit-test a drop target.
func (o *Object) ClientY() int {
	clientY := o.value.Get("clientY")
	if clientY.Type() == js.TypeNumber {
		return clientY.Int()
	}

	return 0
}

// Rect holds the viewport coordinates of an element, as returned by
// getBoundingClientRect. Only the fields needed for drop target hit-testing are
// exposed.
type Rect struct {
	Top    int
	Bottom int
	Height int
	Left   int
	Right  int
	Width  int
}

func (o *Object) BoundingClientRect() Rect {
	rect := o.value.Call("getBoundingClientRect")

	return Rect{
		Top:    rect.Get("top").Int(),
		Bottom: rect.Get("bottom").Int(),
		Height: rect.Get("height").Int(),
		Left:   rect.Get("left").Int(),
		Right:  rect.Get("right").Int(),
		Width:  rect.Get("width").Int(),
	}
}

// DataTransfer returns the dataTransfer object of a drag or drop event. It
// returns nil when the event does not carry one, so callers can guard against
// synthetic or unexpected events.
func (o *Object) DataTransfer() *DataTransfer {
	dataTransfer := o.value.Get("dataTransfer")
	if dataTransfer.IsNull() || dataTransfer.IsUndefined() {
		return nil
	}

	return &DataTransfer{
		value: dataTransfer,
	}
}

// DataTransfer is the payload carried by a drag and drop operation. Only the
// methods needed for reordering are wrapped.
type DataTransfer struct {
	value js.Value
}

// SetData stores payload data for the given format. Firefox refuses to start a
// drag unless some data is set, so a drag operation must always call this.
func (d *DataTransfer) SetData(format, data string) {
	d.value.Call("setData", format, data)
}

// SetEffectAllowed sets the operations the drag source permits, e.g. "move".
func (d *DataTransfer) SetEffectAllowed(effect string) {
	d.value.Set("effectAllowed", effect)
}

// SetDropEffect sets the operation the current drop target accepts, e.g.
// "move". It is shown to the user as the cursor feedback during the drag.
func (d *DataTransfer) SetDropEffect(effect string) {
	d.value.Set("dropEffect", effect)
}

// Key returns the value of the key property of a keyboard event, e.g. "Enter".
func (o *Object) Key() string {
	key := o.value.Get("key")
	if key.Type() == js.TypeString {
		return key.String()
	}

	return ""
}

func (o *Object) ShiftKey() bool {
	return o.value.Get("shiftKey").Bool()
}

func (o *Object) CtrlKey() bool {
	return o.value.Get("ctrlKey").Bool()
}

func (o *Object) AltKey() bool {
	return o.value.Get("altKey").Bool()
}

func (o *Object) MetaKey() bool {
	return o.value.Get("metaKey").Bool()
}

func (o *Object) PreventDefault() {
	o.value.Call("preventDefault")
}

func (o *Object) StopPropagation() {
	o.value.Call("stopPropagation")
}

func (o *Object) GetTextContent() string {
	return o.value.Get("textContent").String()
}

func (o *Object) TextContent(text string) {
	o.value.Set("textContent", text)
}

func (o *Object) GetValue() string {
	return o.value.Get("value").String()
}

func (o *Object) SetValue(value string) {
	o.value.Set("value", value)
}

func (o *Object) GetElementByID(id string) *Object {
	return &Object{
		value: o.value.Call("getElementById", id),
	}
}

func (o *Object) GetElementsByClassName(class string) []*Object {
	elements := o.value.Call("getElementsByClassName", class)

	length := elements.Length()
	var result []*Object

	for i := 0; i < length; i++ {
		result = append(
			result,
			&Object{
				value: elements.Index(i),
			},
		)
	}

	return result
}

func (o *Object) GetElementsByTagName(tag string) []*Object {
	elements := o.value.Call("getElementsByTagName", tag)

	length := elements.Length()
	var result []*Object

	for i := 0; i < length; i++ {
		result = append(
			result,
			&Object{
				value: elements.Index(i),
			},
		)
	}

	return result
}

func (o *Object) Parent() *Object {
	parent := o.value.Get("parentElement")
	if parent.IsNull() {
		return nil
	}

	return &Object{
		value: parent,
	}
}

// NextSibling returns the next element sibling, or nil when there is none.
func (o *Object) NextSibling() *Object {
	sibling := o.value.Get("nextElementSibling")
	if sibling.IsNull() {
		return nil
	}

	return &Object{
		value: sibling,
	}
}

// Equal reports whether o and other wrap the same DOM node. Wrappers are
// created on demand, so pointer comparison is not enough to identify nodes.
func (o *Object) Equal(other *Object) bool {
	if o == nil || other == nil {
		return false
	}

	return o.value.Equal(other.value)
}

func (o *Object) ClosestByClassName(className string) *Object {
	result := o

	for !result.ContainsClass(className) {
		value := result.value.Get("parentElement")
		if value.IsNull() {
			return nil
		}
		result = &Object{
			value: value,
		}
	}

	return result
}

func (o *Object) ClosestByTagName(tag string) *Object {
	tag = strings.ToUpper(tag)
	result := o

	for result.value.Get("tagName").String() != tag {
		value := result.value.Get("parentElement")
		if value.IsNull() {
			return nil
		}
		result = &Object{
			value: value,
		}
	}

	return result
}

// TagName returns the element's tag name in upper case, e.g. "TEXTAREA".
func (o *Object) TagName() string {
	return o.value.Get("tagName").String()
}

func (o *Object) GetAttribute(attr string) string {
	value := o.value.Call("getAttribute", attr)
	if value.Type() == js.TypeString {
		return value.String()
	}

	return ""
}

func (o *Object) SetAttribute(attr, value string) {
	o.value.Call("setAttribute", attr, value)
}

func (o *Object) RemoveAttribute(attr string) {
	o.value.Call("removeAttribute", attr)
}

func (o *Object) Disabled(disabled bool) {
	o.value.Set("disabled", disabled)
}

func (o *Object) GetChecked() bool {
	return o.value.Get("checked").Bool()
}

func (o *Object) SetChecked(checked bool) {
	o.value.Set("checked", checked)
}

func (o *Object) RemoveChildren() {
	o.value.Call("replaceChildren")
}

func (o *Object) Append(children ...*Object) {
	for _, c := range children {
		o.value.Call("appendChild", c.value)
	}
}

func (o *Object) InsertBefore(newObject, referenceObject *Object) {
	o.value.Call("insertBefore", newObject.value, referenceObject.value)
}

func (o *Object) HasClass(className string) bool {
	result := o.value.Get("classList").Call("contains", className)

	if result.Type() == js.TypeBoolean {
		return result.Bool()
	}

	return false
}

func (o *Object) AddClass(className string) {
	o.value.Get("classList").Call("add", className)
}

func (o *Object) RemoveClass(className string) {
	o.value.Get("classList").Call("remove", className)
}

func (o *Object) ToggleClass(className string) {
	o.value.Get("classList").Call("toggle", className)
}

func (o *Object) ContainsClass(className string) bool {
	result := o.value.Get("classList").Call("contains", className)
	if result.Type() == js.TypeBoolean {
		return result.Bool()
	}

	return false
}

func (o *Object) ScrollHeight() int {
	scrollHeight := o.value.Get("scrollHeight")
	if scrollHeight.Type() == js.TypeNumber {
		return scrollHeight.Int()
	}

	return 0
}

func (o *Object) Blur() {
	o.value.Call("blur")
}

func (o *Object) Focus() {
	o.value.Call("focus")
}

func (o *Object) ScrollIntoView() {
	o.value.Call("scrollIntoView")
}

func (o *Object) Style() *Style {
	return &Style{
		value: o.value.Get("style"),
	}
}

func (o *Object) ShowModal() {
	o.value.Call("showModal")
}

func (o *Object) Close() {
	o.value.Call("close")
}

type Style struct {
	value js.Value
}

func (s *Style) Width(value string) {
	s.value.Set("width", value)
}

func (s *Style) Height(value string) {
	s.value.Set("height", value)
}

// SetProperty sets a CSS property (including custom properties such as
// "--my-var") using the style object's setProperty method.
func (s *Style) SetProperty(property, value string) {
	s.value.Call("setProperty", property, value)
}

func (o *Object) Location() *Location {
	l := o.value.Get("location")

	return &Location{
		Protocol: l.Get("protocol").String(),
		Host:     l.Get("host").String(),
		Hostname: l.Get("hostname").String(),
		Port:     l.Get("port").String(),
		Pathname: l.Get("pathname").String(),
		value:    l,
	}
}

type Location struct {
	Protocol string
	Host     string
	Hostname string
	Port     string
	Pathname string
	value    js.Value
}

func (l *Location) Reload() {
	l.value.Call("reload")
}

func (o *Object) Remove() {
	o.value.Call("remove")
}

func Prompt(text, defaultValue string) string {
	result := Global().value.Call("prompt", text, defaultValue)
	if result.Type() == js.TypeString {
		return result.String()
	}
	return ""
}
