package svg

import (
	"encoding/xml"
	"testing"
)

// attributesWritten are the attributes of an element written with these names and values.
func attributesWritten(pairs map[string]string) attributes {
	var all attributes
	for name, value := range pairs {
		all.set(name, value)
	}
	return all
}

// A style's properties win over attributes of the same name, wherever the style is written,
// as CSS says; what the reader does not know is not kept, and an empty attribute is still given.
func TestAStyleWinsOverAttributesAndUnknownNamesAreNotKept(test *testing.T) {
	element := xml.StartElement{Attr: []xml.Attr{
		{Name: xml.Name{Local: "style"}, Value: " fill : #f00 ;"},
		{Name: xml.Name{Local: "fill"}, Value: "#00f"},
		{Name: xml.Name{Local: "rx"}, Value: ""},
		{Name: xml.Name{Local: "class"}, Value: "big"},
	}}
	all := attributesOf(element)
	if fill := all.get("fill"); fill != "#f00" {
		test.Errorf("the fill is %q, want the style's #f00", fill)
	}
	if !all.has("rx") || all.has("ry") {
		test.Errorf("given rx %v and ry %v; want true and false", all.has("rx"), all.has("ry"))
	}
	if all.has("class") || all.get("class") != "" {
		test.Error("an attribute the reader does not know was kept")
	}
}
