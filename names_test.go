package main

import (
	"fmt"
	"strings"
	"testing"

	"google.golang.org/protobuf/encoding/prototext"
	"google.golang.org/protobuf/proto"
	d "google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/pluginpb"
)

// file reads a FileDescriptorProto from its text form.
func file(t *testing.T, text string) *d.FileDescriptorProto {
	t.Helper()
	f := new(d.FileDescriptorProto)
	if err := prototext.Unmarshal([]byte(text), f); err != nil {
		t.Fatal(err)
	}
	return f
}

// helpers runs the plugin over files, all of them to be generated, and returns
// everything it wrote.
func helpers(files ...*d.FileDescriptorProto) (string, error) {
	req := &pluginpb.CodeGeneratorRequest{ProtoFile: files}
	for _, f := range files {
		req.FileToGenerate = append(req.FileToGenerate, f.GetName())
	}
	resp := new(pluginpb.CodeGeneratorResponse)
	if err := generate(req, resp); err != nil {
		return "", err
	}
	var out strings.Builder
	for _, f := range resp.File {
		out.WriteString(f.GetContent())
	}
	return out.String(), nil
}

// contract is what protoc-gen-orm-service writes for an entity with an int32 key
// id, a unique string field member, and a unique index look over the string part.
func contract(t *testing.T, entity, member, part string) *d.FileDescriptorProto {
	t.Helper()
	return file(t, fmt.Sprintf(`
		name: "a.proto" package: "a" syntax: "proto3"
		message_type { name: "%[1]s" options { [orm.message] {} } }
		message_type { name: "%[1]sRef" oneof_decl { name: "key" }
			field { name: "id" number: 1 type: TYPE_INT32 oneof_index: 0 }
			field { name: "%[2]s" number: 2 type: TYPE_STRING oneof_index: 0 }
			field { name: "look" number: 3 type: TYPE_MESSAGE type_name: ".a.%[1]sRefByLook" oneof_index: 0 }
		}
		message_type { name: "%[1]sRefByLook" field { name: "%[3]s" number: 1 type: TYPE_STRING } }
		message_type { name: "%[1]sGetRequest" field { name: "ref" number: 1 type: TYPE_MESSAGE type_name: ".a.%[1]sRef" } }
		service { name: "%[1]sService" method { name: "Get" input_type: ".a.%[1]sGetRequest" output_type: ".a.%[1]s" } }
	`, entity, member, part))
}

// The names on the right were read from what Buffa 0.8.1 and connect-rust 0.8.2
// generate for the schema on the left, and compiled against it.
func TestNamesAreThoseOfTheGeneratorsBelow(t *testing.T) {
	entity := func(name, module, trait string) func(*testing.T) {
		return func(t *testing.T) {
			expect(t, contract(t, name, "alias", "alias"),
				"crate::proto::a::"+module+"::Key::Id(value)",
				"<T: crate::services::a::"+trait+">",
				"    crate::services::a::"+trait+"Ext::register(service, router)")
		}
	}
	member := func(name, accessor, variant string) func(*testing.T) {
		return func(t *testing.T) {
			expect(t, contract(t, "Row", name, "alias"),
				"pub fn "+accessor+"(value: String) -> Self {\n        Self { key: Some(crate::proto::a::row_ref::Key::"+variant+"(value))")
		}
	}
	part := func(name, field string) func(*testing.T) {
		return func(t *testing.T) {
			expect(t, contract(t, "Row", "alias", name),
				"pub fn by_look("+field+": String) -> Self",
				" "+field+": "+field+".into(),")
		}
	}
	for name, test := range map[string]func(*testing.T){
		"entity Row":          entity("Row", "row_ref", "RowService"),
		"entity V2Row":        entity("V2Row", "v2row_ref", "V2RowService"),
		"entity Sha256Sum":    entity("Sha256Sum", "sha256sum_ref", "Sha256SumService"),
		"entity OAuth2Client": entity("OAuth2Client", "o_auth2client_ref", "OAuth2ClientService"),
		"entity IPv4Addr":     entity("IPv4Addr", "i_pv4addr_ref", "IPv4AddrService"),
		"entity HTTPRoute":    entity("HTTPRoute", "http_route_ref", "HttpRouteService"),

		"member userID":     member("userID", "by_user_id", "UserID"),
		"member HTTPUrl":    member("HTTPUrl", "by_http_url", "HTTPUrl"),
		"member self":       member("self", "by_self", "Self_"),
		"member externalId": member("externalId", "by_external_id", "ExternalId"),
		"member sha256_sum": member("sha256_sum", "by_sha256_sum", "Sha256Sum"),
		"member user_2fa":   member("user_2fa", "by_user_2fa", "User2fa"),
		"member line2":      member("line2", "by_line2", "Line2"),
		"member x_1":        member("x_1", "by_x_1", "X1"),
		"member type":       member("type", "by_type", "Type"),
		"member match":      member("match", "by_match", "Match"),
		"member crate":      member("crate", "by_crate", "Crate"),
		"member super":      member("super", "by_super", "Super"),

		"part tenantId":  part("tenantId", "tenantId"),
		"part ipv4_addr": part("ipv4_addr", "ipv4_addr"),
		"part self":      part("self", "self_"),
		"part mod":       part("mod", "r#mod"),
		"part gen":       part("gen", "r#gen"),
	} {
		t.Run(name, test)
	}
}

func expect(t *testing.T, f *d.FileDescriptorProto, wants ...string) {
	t.Helper()
	got, err := helpers(f)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range wants {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q:\n%s", want, got)
		}
	}
}

// Only an argument whose name rustc would warn about says so.
func TestCamelCaseArgumentIsAllowed(t *testing.T) {
	expect(t, contract(t, "Row", "alias", "tenantId"), "    #[allow(non_snake_case)]\n    pub fn by_look(")
	got, err := helpers(contract(t, "Row", "userID", "tenant_id"))
	if err != nil || strings.Contains(got, "non_snake_case") {
		t.Errorf("err=%v:\n%s", err, got)
	}
}

// A reference can be named for a keyword only by hand, and its module is then
// escaped as Buffa escapes it.
func TestReferenceNamedForKeyword(t *testing.T) {
	f := contract(t, "Row", "alias", "alias")
	f.MessageType[1].Name = proto.String("Type")
	f.MessageType[3].Field[0].TypeName = proto.String(".a.Type")
	expect(t, f, "crate::proto::a::r#type::Key::Id(value)")
}

// Buffa moves the module of a message out of the way of a sub-package, and only
// of one directly below the message's own package.
func TestModuleGivesWayToSubPackage(t *testing.T) {
	for pkg, module := range map[string]string{
		"a.row_ref":   "row_ref_",
		"a.row_ref.b": "row_ref_",
		"a.b.row_ref": "row_ref",
		"ab.row_ref":  "row_ref",
	} {
		sub := file(t, `name: "sub.proto" package: "`+pkg+`" syntax: "proto3"`)
		got, err := helpers(contract(t, "Row", "alias", "alias"), sub)
		if err != nil {
			t.Fatal(err)
		}
		if want := "crate::proto::a::" + module + "::Key::Id"; !strings.Contains(got, want) {
			t.Errorf("%s: missing %q:\n%s", pkg, want, got)
		}
	}

	// The slot with an underscore may itself be taken, by another message.
	f := contract(t, "Row", "alias", "alias")
	f.MessageType = append(f.MessageType, &d.DescriptorProto{Name: proto.String("RowRef_")})
	got, err := helpers(f, file(t, `name: "sub.proto" package: "a.row_ref" syntax: "proto3"`))
	if want := "crate::proto::a::row_ref__::Key::Id"; err != nil || !strings.Contains(got, want) {
		t.Errorf("missing %q (err=%v):\n%s", want, err, got)
	}
}

// The word boundaries that buffa-codegen and heck pin in their own tests.
func TestPortedNames(t *testing.T) {
	for _, test := range []struct {
		name string
		fn   func(string) string
		want map[string]string
	}{
		{"snakeCase", snakeCase, map[string]string{
			"": "", "FooBar": "foo_bar", "XMLHttpRequest": "xml_http_request", "HTTPResponse": "http_response",
			"IOError": "io_error", "XML": "xml", "TestAllTypesProto3": "test_all_types_proto3",
		}},
		{"variantIdent", variantIdent, map[string]string{
			"foo_bar": "FooBar", "_foo_bar": "FooBar", "foo__bar": "FooBar", "a___b": "AB", "self": "Self_",
		}},
		{"traitName", traitName, map[string]string{
			"CamelCase": "CamelCase", "XMLHttpRequest": "XmlHttpRequest", "FIELD_NAME11": "FieldName11",
			"99BOTTLES": "99bottles", "abc123def456": "Abc123def456", "abc123DEF456": "Abc123Def456",
			"abc123Def456": "Abc123Def456", "ABC123def456": "Abc123def456", "ABC123DEF456": "Abc123def456",
		}},
	} {
		for in, want := range test.want {
			if got := test.fn(in); got != want {
				t.Errorf("%s(%q) = %q, want %q", test.name, in, got, want)
			}
		}
	}
}
