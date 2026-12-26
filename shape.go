package main

import (
	"fmt"
	"strings"

	"github.com/ettle/strcase"
	r "google.golang.org/protobuf/reflect/protoreflect"
)

// A contract written by protoc-gen-orm-service has the shape the helpers are
// written for. One written by hand need not, and the plugin would emit Rust that
// does not compile, whose error points at generated code and not at the contract.
// shapes refuses such a contract by what is wrong with it.
//
// It refuses only what cannot compile. A Get that streams, for one, is not what
// the generator writes, but the helpers build a request and leave the call to the
// client, so they work for it.
type shapes struct {
	// refs are the services seen so far by their reference.
	refs map[r.FullName]r.ServiceDescriptor
	// registrations are those by the file and the name of the function that
	// registers them.
	registrations map[string]r.ServiceDescriptor
}

func newShapes() *shapes {
	return &shapes{refs: map[r.FullName]r.ServiceDescriptor{}, registrations: map[string]r.ServiceDescriptor{}}
}

func (s *shapes) check(svc r.ServiceDescriptor, get r.MethodDescriptor) error {
	field := get.Input().Fields().ByName("ref")
	if field == nil || field.Message() == nil {
		return fmt.Errorf("Get request requires a ref message")
	}
	if err := checkSingular(field); err != nil {
		return err
	}
	if sel := get.Input().Fields().ByName("select"); sel != nil && sel.Message() != nil {
		if err := checkSingular(sel); err != nil {
			return err
		}
	}

	ref := field.Message()
	key := ref.Oneofs().ByName("key")
	if key == nil {
		return fmt.Errorf("%s requires a key oneof", ref.FullName())
	}
	// The constructors are methods of the reference, so a second service with
	// the same one defines every one of them again.
	if other, ok := s.refs[ref.FullName()]; ok {
		return fmt.Errorf("reference %s is already the one of %s, and its helpers would be defined twice: give each service its own", ref.FullName(), other.FullName())
	}
	s.refs[ref.FullName()] = svc

	accessors := map[string]r.FieldDescriptor{}
	for i := 0; i < key.Fields().Len(); i++ {
		f := key.Fields().Get(i)
		name := accessor(f)
		if other, ok := accessors[name]; ok {
			return fmt.Errorf("keys %s and %s of %s would both be %s: rename one of them", other.Name(), f.Name(), ref.FullName(), name)
		}
		accessors[name] = f
		if m := f.Message(); m != nil && isComposite(ref, m) {
			if err := checkComposite(m); err != nil {
				return err
			}
		}
	}

	at := svc.ParentFile().Path() + ":" + registration(svc)
	if other, ok := s.registrations[at]; ok {
		return fmt.Errorf("it and %s would both be registered by %s: rename one of them", other.FullName(), registration(svc))
	}
	s.registrations[at] = svc
	return nil
}

// checkSingular refuses a field of the request that does not hold exactly one
// message, which is what the helpers put into it.
func checkSingular(f r.FieldDescriptor) error {
	switch {
	case f.IsMap():
		return fmt.Errorf("%s %s is a map: a Get request has a single one", f.Name(), f.FullName())
	case f.IsList():
		return fmt.Errorf("%s %s is repeated: a Get request has a single one", f.Name(), f.FullName())
	case inOneof(f):
		return fmt.Errorf("%s %s is in the oneof %s: declare it outside", f.Name(), f.FullName(), f.ContainingOneof().Name())
	}
	return nil
}

// checkComposite refuses a composite key whose fields are not all there to be set
// at once.
func checkComposite(m r.MessageDescriptor) error {
	for i := 0; i < m.Fields().Len(); i++ {
		if f := m.Fields().Get(i); inOneof(f) {
			return fmt.Errorf("composite key %s has the oneof %s: a composite key is given all of its fields, so declare %s outside", m.FullName(), f.ContainingOneof().Name(), f.Name())
		}
	}
	return nil
}

// inOneof reports whether f is in a oneof of the schema. The one that proto3 puts
// around an optional field is not.
func inOneof(f r.FieldDescriptor) bool {
	o := f.ContainingOneof()
	return o != nil && !o.IsSynthetic()
}

// isComposite reports whether m is the message of a composite key of ref, whose
// constructor takes the fields of m in place of m. The service generator names it
// <Ref>By<Index> and declares it next to the reference. Neither says so alone: a
// message of another file can have such a name, and so can the reference of
// another entity (RowRefByproductRef, of RowRefByproduct), which is told apart by
// its own key.
func isComposite(ref, m r.MessageDescriptor) bool {
	return strings.HasPrefix(string(m.Name()), string(ref.Name())+"By") &&
		// A file has one package, so this is the same package too.
		m.ParentFile().Path() == ref.ParentFile().Path() &&
		m.Oneofs().ByName("key") == nil
}

// accessor names the constructor of a reference from its key f.
func accessor(f r.FieldDescriptor) string { return "by_" + strcase.ToSnake(string(f.Name())) }

// registration names the function that registers svc with a router.
func registration(svc r.ServiceDescriptor) string {
	return "register_" + strcase.ToSnake(string(svc.Name()))
}
