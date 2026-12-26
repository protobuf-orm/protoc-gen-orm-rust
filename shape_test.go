package main

import (
	"fmt"
	"strings"
	"testing"

	d "google.golang.org/protobuf/types/descriptorpb"
)

// handwritten is a contract for the entity a.Row, with the parts a test is about
// left to it. Unlike contract, it is not what the service generator would write.
type handwritten struct {
	// more is added to the file: messages, enums and imports.
	more string
	// oneofs and keys are the declarations and the fields of RowRef, next to its
	// key oneof and to the key id.
	oneofs, keys string
	// request is the body of RowGetRequest, and input the name of it.
	request, input string
	// method is added to the method Get.
	method string
}

func (h handwritten) file(t *testing.T) *d.FileDescriptorProto {
	t.Helper()
	if h.request == "" {
		h.request = refField
	}
	if h.input == "" {
		h.input = ".a.RowGetRequest"
	}
	return file(t, fmt.Sprintf(`
		name: "a.proto" package: "a" syntax: "editions" edition: EDITION_2023
		message_type { name: "Row" options { [orm.message] {} } }
		message_type { name: "RowRef" oneof_decl { name: "key" }
			field { name: "id" number: 1 type: TYPE_INT32 oneof_index: 0 }
			%s
		}
		message_type { name: "RowSelect" field { name: "all" number: 1 type: TYPE_BOOL } }
		message_type { name: "RowGetRequest" %s }
		service { name: "RowService" method { name: "Get" input_type: "%s" output_type: ".a.Row" %s } }
		%s
	`, h.oneofs+h.keys, h.request, h.input, h.method, h.more))
}

const (
	refField    = `field { name: "ref" number: 1 type: TYPE_MESSAGE type_name: ".a.RowRef" } `
	selectField = `field { name: "select" number: 2 type: TYPE_MESSAGE type_name: ".a.RowSelect" } `
)

func mapField(name string, number int, entry, value string) string {
	return fmt.Sprintf(`
		field { name: "%[1]s" number: %[2]d label: LABEL_REPEATED type: TYPE_MESSAGE type_name: ".a.RowGetRequest.%[3]s" }
		nested_type { name: "%[3]s" options { map_entry: true }
			field { name: "key" number: 1 label: LABEL_OPTIONAL type: TYPE_STRING }
			field { name: "value" number: 2 label: LABEL_OPTIONAL type: TYPE_MESSAGE type_name: "%[4]s" }
		} `, name, number, entry, value)
}

// What the helpers cannot be written for is refused with an error that says which
// part of the contract is at fault.
func TestContractShapeIsRefused(t *testing.T) {
	composite := `field { name: "look" number: 2 type: TYPE_MESSAGE type_name: ".a.RowRefByLook" oneof_index: 0 }`
	for name, test := range map[string]struct {
		contract handwritten
		want     string
	}{
		"repeated ref": {
			handwritten{request: strings.Replace(refField, "type:", "label: LABEL_REPEATED type:", 1)},
			"ref a.RowGetRequest.ref is repeated: a Get request has a single one",
		},
		"map ref": {
			handwritten{request: mapField("ref", 1, "RefEntry", ".a.RowRef")},
			"ref a.RowGetRequest.ref is a map: a Get request has a single one",
		},
		"ref in a oneof": {
			handwritten{request: `oneof_decl { name: "by" } ` + strings.Replace(refField, "type:", "oneof_index: 0 type:", 1)},
			"ref a.RowGetRequest.ref is in the oneof by: declare it outside",
		},
		"repeated select": {
			handwritten{request: refField + strings.Replace(selectField, "type:", "label: LABEL_REPEATED type:", 1)},
			"select a.RowGetRequest.select is repeated: a Get request has a single one",
		},
		"map select": {
			handwritten{request: refField + mapField("select", 2, "SelectEntry", ".a.RowSelect")},
			"select a.RowGetRequest.select is a map: a Get request has a single one",
		},
		"select in a oneof": {
			handwritten{request: refField + `oneof_decl { name: "what" } ` + strings.Replace(selectField, "type:", "oneof_index: 0 type:", 1)},
			"select a.RowGetRequest.select is in the oneof what: declare it outside",
		},
		"nested request": {
			handwritten{input: ".a.Outer.Request", more: `message_type { name: "Outer" nested_type { name: "Request" ` + refField + `} }`},
			"nested request type a.Outer.Request is unsupported: declare it at the top of its file",
		},
		"nested ref": {
			handwritten{
				request: strings.Replace(refField, ".a.RowRef", ".a.Outer.Ref", 1),
				more:    `message_type { name: "Outer" nested_type { name: "Ref" oneof_decl { name: "key" } field { name: "id" number: 1 type: TYPE_INT32 oneof_index: 0 } } }`,
			},
			"nested ref type a.Outer.Ref is unsupported: declare it at the top of its file",
		},
		"nested select": {
			handwritten{
				request: refField + strings.Replace(selectField, ".a.RowSelect", ".a.Outer.Select", 1),
				more:    `message_type { name: "Outer" nested_type { name: "Select" } }`,
			},
			"nested select type a.Outer.Select is unsupported: declare it at the top of its file",
		},
		"oneof in a composite": {
			handwritten{keys: composite, more: `message_type { name: "RowRefByLook" oneof_decl { name: "which" }
				field { name: "a" number: 1 type: TYPE_INT32 oneof_index: 0 }
				field { name: "b" number: 2 type: TYPE_INT32 oneof_index: 0 } }`},
			"composite key a.RowRefByLook has the oneof which: a composite key is given all of its fields, so declare a outside",
		},
		"one accessor for two keys": {
			handwritten{keys: `
				field { name: "FooBar" number: 2 type: TYPE_INT32 oneof_index: 0 }
				field { name: "foo_bar" number: 3 type: TYPE_INT32 oneof_index: 0 json_name: "other" }`},
			"keys FooBar and foo_bar of a.RowRef would both be by_foo_bar: rename one of them",
		},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := helpers(test.contract.file(t))
			if want := "a.RowService: " + test.want; err == nil || err.Error() != want {
				t.Errorf("err=%v\nwant %s\n%s", err, want, got)
			}
		})
	}
}

// The helpers are methods of the reference, so one reference serves one service,
// in whichever file the other is.
func TestReferenceOfTwoServicesIsRefused(t *testing.T) {
	other := file(t, `
		name: "b.proto" package: "b" syntax: "proto3" dependency: "a.proto"
		message_type { name: "RowGetRequest" `+refField+`}
		service { name: "RowService" method { name: "Get" input_type: ".b.RowGetRequest" output_type: ".a.Row" } }
	`)
	got, err := helpers(handwritten{}.file(t), other)
	want := "b.RowService: reference a.RowRef is already the one of a.RowService, and its helpers would be defined twice: give each service its own"
	if err == nil || err.Error() != want {
		t.Errorf("err=%v\nwant %s\n%s", err, want, got)
	}
}

// Two services can differ to protoc and be registered by functions of one name.
func TestRegistrationOfTwoServicesIsRefused(t *testing.T) {
	f := contract(t, "HTTPRoute", "alias", "alias")
	g := contract(t, "HttpRoute", "alias", "alias")
	f.MessageType = append(f.MessageType, g.MessageType...)
	f.Service = append(f.Service, g.Service...)
	got, err := helpers(f)
	want := "a.HttpRouteService: it and a.HTTPRouteService would both be registered by register_http_route_service: rename one of them"
	if err == nil || err.Error() != want {
		t.Errorf("err=%v\nwant %s\n%s", err, want, got)
	}
}

// A key is taken apart into the fields of its message only if the message is the
// composite key of this very reference. Any other is taken as it is.
func TestCompositeKeyBelongsToItsReference(t *testing.T) {
	const key = `field { name: "product" number: 2 type: TYPE_MESSAGE type_name: "%s" oneof_index: 0 }`

	f := handwritten{keys: fmt.Sprintf(key, ".b.RowRefByproduct"), more: `dependency: "b.proto"`}.file(t)
	g := file(t, `name: "b.proto" package: "b" syntax: "proto3" message_type { name: "RowRefByproduct" field { name: "grams" number: 1 type: TYPE_INT32 } }`)
	got, err := helpers(g, f)
	if want := "pub fn by_product(value: crate::proto::b::RowRefByproduct) -> Self"; err != nil || !strings.Contains(got, want) {
		t.Errorf("message of another file: missing %q (err=%v):\n%s", want, err, got)
	}

	expect(t, handwritten{
		keys: fmt.Sprintf(key, ".a.RowRefByproductRef"),
		more: `message_type { name: "RowRefByproductRef" oneof_decl { name: "key" } field { name: "id" number: 1 type: TYPE_INT32 oneof_index: 0 } }`,
	}.file(t), "pub fn by_product(value: crate::proto::a::RowRefByproductRef) -> Self")
}

// These are not what the service generator writes either, and work.
func TestContractThatWorksIsAccepted(t *testing.T) {
	const pick = "pub fn pick(self) -> crate::proto::a::RowGetRequest"
	expect(t, handwritten{method: "client_streaming: true server_streaming: true"}.file(t), pick)
	expect(t, handwritten{request: refField + `field { name: "select" number: 2 type: TYPE_BOOL label: LABEL_REPEATED }`}.file(t), pick)

	// proto3 puts an optional field in a oneof of its own.
	f := contract(t, "Row", "alias", "alias")
	for _, m := range f.MessageType[2:] {
		m.OneofDecl = []*d.OneofDescriptorProto{{Name: new("_f")}}
		m.Field[0].Proto3Optional = new(true)
		m.Field[0].OneofIndex = new(int32(0))
	}
	expect(t, f, pick, "pub fn by_look(alias: String) -> Self")
}

// The kinds of key the README says are not handled, each as a key of its own and,
// where it can be one, as a field of a composite key.
func TestUnsupportedKeyIsRefused(t *testing.T) {
	const (
		color  = `enum_type { name: "Color" value { name: "COLOR_UNSPECIFIED" number: 0 } } `
		pos    = `message_type { name: "Pos" } `
		nested = `message_type { name: "Outer" nested_type { name: "Pos" } } `
		look   = `field { name: "look" number: 2 type: TYPE_MESSAGE type_name: ".a.RowRefByLook" oneof_index: 0 }`
	)
	composite := func(field string) string { return `message_type { name: "RowRefByLook" ` + field + `} ` }
	for name, test := range map[string]struct {
		contract handwritten
		want     string
	}{
		"enum": {
			handwritten{more: color, keys: `field { name: "color" number: 2 type: TYPE_ENUM type_name: ".a.Color" oneof_index: 0 }`},
			"unsupported key a.RowRef.color (enum)",
		},
		"enum in a composite": {
			handwritten{keys: look, more: color + composite(`field { name: "color" number: 1 type: TYPE_ENUM type_name: ".a.Color" }`)},
			"unsupported key a.RowRefByLook.color (enum)",
		},
		"nested message": {
			handwritten{more: nested, keys: `field { name: "pos" number: 2 type: TYPE_MESSAGE type_name: ".a.Outer.Pos" oneof_index: 0 }`},
			"nested key type a.Outer.Pos is unsupported: declare it at the top of its file",
		},
		"nested message in a composite": {
			handwritten{keys: look, more: nested + composite(`field { name: "pos" number: 1 type: TYPE_MESSAGE type_name: ".a.Outer.Pos" }`)},
			"nested key type a.Outer.Pos is unsupported: declare it at the top of its file",
		},
		// A oneof has no repeated field, so only a composite can.
		"repeated in a composite": {
			handwritten{keys: look, more: composite(`field { name: "tags" number: 1 label: LABEL_REPEATED type: TYPE_STRING }`)},
			"collection key a.RowRefByLook.tags is unsupported",
		},
		"delimited message": {
			handwritten{more: pos, keys: `field { name: "pos" number: 2 type: TYPE_MESSAGE type_name: ".a.Pos" oneof_index: 0 options { features { message_encoding: DELIMITED } } }`},
			"unsupported key a.RowRef.pos (group)",
		},
		"delimited message in a composite": {
			handwritten{keys: look, more: pos + composite(`field { name: "pos" number: 1 type: TYPE_MESSAGE type_name: ".a.Pos" options { features { message_encoding: DELIMITED } } }`)},
			"unsupported key a.RowRefByLook.pos (group)",
		},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := helpers(test.contract.file(t))
			if want := "a.RowService: " + test.want; err == nil || err.Error() != want {
				t.Errorf("err=%v\nwant %s\n%s", err, want, got)
			}
		})
	}
}
