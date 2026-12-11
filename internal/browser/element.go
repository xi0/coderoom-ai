package browser

import (
	"strings"
)

type SelectOption struct {
	Value string
	Text  string
}

const (
	InputTypeText     = "text"
	InputTypePassword = "password"
	InputTypeCheckbox = "checkbox"
)

func element(elementType string, classes []string, children []*Object) *Object {
	e := Document().value.Call("createElement", elementType)

	if len(classes) > 0 {
		e.Call("setAttribute", "class", strings.Join(classes, " "))
	}

	for _, c := range children {
		e.Call("appendChild", c.value)
	}

	return &Object{
		value: e,
	}
}

func Div(classes []string, children ...*Object) *Object {
	return element("div", classes, children)
}

func Span(classes []string, children ...*Object) *Object {
	return element("span", classes, children)
}

func Br() *Object {
	return element("br", nil, nil)
}

func H2(children ...*Object) *Object {
	return element("h2", nil, children)
}

func H3(children ...*Object) *Object {
	return element("h3", nil, children)
}

func H4(children ...*Object) *Object {
	return element("h4", nil, children)
}

func P(children ...*Object) *Object {
	return element("p", nil, children)
}

func Strong(children ...*Object) *Object {
	return element("strong", nil, children)
}

func Em(children ...*Object) *Object {
	return element("em", nil, children)
}

func UL(children ...*Object) *Object {
	return element("ul", nil, children)
}

func Pre(classes []string, children ...*Object) *Object {
	return element("pre", classes, children)
}

func Dialog(classes []string, children ...*Object) *Object {
	return element("dialog", classes, children)
}

func LI(children ...*Object) *Object {
	return element("li", nil, children)
}

func Input(classes []string, inputType, value string) *Object {
	o := element("input", classes, nil)
	o.value.Call("setAttribute", "type", inputType)
	o.value.Call("setAttribute", "value", value)
	return o
}

// Textarea creates a <textarea> element with the given initial value.
func Textarea(classes []string, value string) *Object {
	o := element("textarea", classes, nil)
	o.TextContent(value)
	return o
}

// Checkbox creates an <input type="checkbox"> with an optional value
// attribute; pass an empty value when the checkbox does not need one.
func Checkbox(classes []string, value string, checked bool) *Object {
	o := Input(classes, InputTypeCheckbox, value)
	o.SetChecked(checked)
	return o
}

func Label(classes []string, children ...*Object) *Object {
	return element("label", nil, children)
}

func Button(classes []string, children ...*Object) *Object {
	o := element("button", classes, children)
	o.value.Call("setAttribute", "type", "button")
	return o
}

func Select(classes []string, options []SelectOption) *Object {
	var children []*Object
	for _, o := range options {
		children = append(children, Option(o.Value, o.Text, false))
	}

	o := element("select", classes, children)
	return o
}

func Option(value, text string, selected bool) *Object {
	o := element("option",
		nil,
		[]*Object{
			Text(text),
		},
	)
	o.value.Call("setAttribute", "value", value)
	o.value.Set("selected", selected)

	return o
}

func Text(data string) *Object {
	e := Document().value.Call("createTextNode", data)

	return &Object{
		value: e,
	}
}

func HTML(html string) *Object {
	r := Document().value.Call("createRange")
	e := r.Call("createContextualFragment", html)

	return &Object{
		value: e,
	}
}
