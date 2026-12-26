# protoc-gen-orm-rust

Generate Rust lookup helpers for [protobuf-orm](https://github.com/protobuf-orm/protobuf-orm) entities from the service contracts produced by [protoc-gen-orm-service](https://github.com/protobuf-orm/protoc-gen-orm-service). The plugin runs on the build host. Its output uses Buffa messages and Connect Rust services on native and browser WASM targets.

For a tenant-scoped unique index, the generated API takes the index fields in declaration order:

```rust
let request = UserRef::by_alias("sam".into(), TenantRef::by_id(2)).pick();
let router = register_user_service(connectrpc::Router::new(), directory);
```

## Generate

Install the executable with `go install github.com/protobuf-orm/protoc-gen-orm-rust@main`. Generate the ORM service protos first, then pass the entity and service files through Buffa, Connect Rust and this plugin. The [example Buf configuration](example/buf.gen.yaml) shows the plugin order and package layout. Import the Buffa modules under `crate::proto` and the Connect modules under `crate::services`. Include each emitted `*.orm.rs` in the same Rust crate as the messages.

The helpers refer to messages and services by the names Buffa 0.8.1 and Connect Rust 0.8.2 give them, for any name a schema can use: the reference of `V2Row` lives in `v2row_ref`, and `HTTPRouteService` is the trait `HttpRouteService`.

For each ORM entity with a generated Get service, the plugin emits constructors for its key oneof, `pick`, optional `with_select`, and a router registration function. This first implementation handles scalar keys and composite keys containing scalars or top-level message references. Enum, nested message, repeated and delimited (group) keys report a generation error. So does a contract written by hand that the helpers cannot be written for, such as one whose `ref` is repeated or whose reference already serves another service; the error says which part to change. Database schema, CRUD implementations, and Payday policy are separate layers.

For a storage generator, run the plugin a second time with `opt: [storage_model]` and `strategy: all`. Its `model.json` records resolved key types, field presence, defaults, immutability, relation targets and what a delete does to an edge's row (`on_delete`, where the schema says it), version and erase markers, and ordered compound indexes, without the disabled ones. The graph is shared with the upstream ORM service generator. The versioned output is deterministic across input orders. [Directory model](testdata/directory/model.json)

## Test

`go test ./...` tests descriptor handling. The [directory example](example/README.md) exercises generated code with Diesel SQLite. The same Rust router serves a native Connect endpoint and a WASM Worker reached with the published TypeScript dRPC transport.
