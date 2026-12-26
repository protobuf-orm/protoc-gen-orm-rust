package main

import (
	"sort"
	"strings"
	"unicode"

	r "google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
)

// The names below are not this plugin's to choose. They were chosen by the
// generators whose output the helpers sit on, so each function is a port of the
// one that chose the name, at the version the example pins:
//
//   - buffa-codegen 0.8.1, for messages, their modules, fields and variants;
//   - connectrpc-codegen as tagged v0.8.2 in connect-rust, for service traits.
//
// A general case converter agrees with them on plain names only. strcase takes
// V2Row to v2_row and Buffa takes it to v2row. The accessors (by_*, register_*) are
// this plugin's own names and stay with strcase.

// snakeCase is buffa-codegen 0.8.1 oneof::to_snake_case. A digit is neither
// upper nor lower, so no word starts at a capital that follows one.
func snakeCase(s string) string {
	var out strings.Builder
	cs := []rune(s)
	for i, c := range cs {
		if unicode.IsUpper(c) && i > 0 {
			prev := cs[i-1]
			nextIsLower := i+1 < len(cs) && unicode.IsLower(cs[i+1])
			if unicode.IsLower(prev) || (unicode.IsUpper(prev) && nextIsLower) {
				out.WriteByte('_')
			}
		}
		out.WriteRune(unicode.ToLower(c))
	}
	return out.String()
}

// variantIdent is buffa-codegen 0.8.1 oneof::oneof_variant_ident: to_pascal_case,
// which splits at underscores only and leaves the rest of each part as written,
// then make_field_ident, which matters for a member named self.
func variantIdent(s string) string {
	var out strings.Builder
	for _, part := range strings.Split(s, "_") {
		if part != "" {
			out.WriteString(strings.ToUpper(part[:1]) + part[1:])
		}
	}
	return rustIdent(out.String())
}

// traitName is heck 0.5.0 to_upper_camel_case, which connectrpc-codegen v0.8.2
// codegen::generate_service applies to a service name. That function also gives
// a trait that would be named Self a suffix; a service here is always named
// <Entity>Service, so that cannot arise.
func traitName(s string) string {
	const (
		boundary = iota
		lower
		upper
	)
	var out strings.Builder
	word := func(cs []rune) {
		out.WriteRune(unicode.ToUpper(cs[0]))
		out.WriteString(strings.ToLower(string(cs[1:])))
	}
	for _, part := range strings.FieldsFunc(s, func(c rune) bool { return !unicode.IsLetter(c) && !unicode.IsDigit(c) }) {
		cs := []rune(part)
		start, mode := 0, boundary
		for i := 0; i+1 < len(cs); i++ {
			c, next := cs[i], cs[i+1]
			// A digit keeps the case of what precedes it.
			nextMode := mode
			if unicode.IsLower(c) {
				nextMode = lower
			} else if unicode.IsUpper(c) {
				nextMode = upper
			}
			if nextMode == lower && unicode.IsUpper(next) {
				word(cs[start : i+1])
				start, mode = i+1, boundary
			} else if mode == upper && unicode.IsUpper(c) && unicode.IsLower(next) {
				word(cs[start:i])
				start, mode = i, boundary
			} else {
				mode = nextMode
			}
		}
		word(cs[start:])
	}
	return out.String()
}

// messageModules names the module that holds what is nested in each top-level
// message, a reference's Key enum among it.
type messageModules map[r.FullName]string

// newMessageModules is buffa-codegen 0.8.1 context::deconflict_package_modules,
// over the files its caller with_extern_resolution collects: a module is the
// message's name in snake case, and gives way with a trailing underscore to a
// sub-package of the same name.
func newMessageModules(files *protoregistry.Files) messageModules {
	messages := map[r.FullName][]r.Name{}
	packages := map[r.FullName]bool{}
	files.RangeFiles(func(f r.FileDescriptor) bool {
		packages[f.Package()] = true
		for i := 0; i < f.Messages().Len(); i++ {
			messages[f.Package()] = append(messages[f.Package()], f.Messages().Get(i).Name())
		}
		return true
	})
	out := messageModules{}
	for pkg, names := range messages {
		children := map[string]bool{}
		for p := range packages {
			rest := string(p)
			if pkg != "" {
				var ok bool
				if rest, ok = strings.CutPrefix(rest, string(pkg)+"."); !ok {
					continue
				}
			}
			if child, _, _ := strings.Cut(rest, "."); child != "" {
				children[child] = true
			}
		}
		taken := map[string]bool{"__buffa": true}
		for child := range children {
			taken[child] = true
		}
		for _, name := range names {
			taken[snakeCase(string(name))] = true
		}
		// Sorted by module name, so that the suffixes do not depend on the
		// order of declaration.
		sort.Slice(names, func(i, j int) bool { return snakeCase(string(names[i])) < snakeCase(string(names[j])) })
		for _, name := range names {
			mod := snakeCase(string(name))
			if children[mod] {
				for mod += "_"; taken[mod]; {
					mod += "_"
				}
				taken[mod] = true
			}
			out[pkg.Append(name)] = mod
		}
	}
	return out
}
