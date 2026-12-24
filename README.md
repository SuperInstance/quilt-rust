# 🦀 quilt-rust

<p align="center">
  <img src="assets/images/hero-cells.jpg" alt="Every cell its own instance — runtimes, tools, and models living in the grid" width="720">
</p>

> **The Quilt cell-fabric runtime in Rust.** A cell is not a value. A cell is a live, typed, addressable capability. The spreadsheet is not a document. The spreadsheet is the runtime.

Part of the [polyformalism](https://github.com/SuperInstance/quilt-claude-charts/blob/main/QUILT_CHARTER.md): the same cell model, expressed in many languages. Here it is one binary, with a ledger that remembers what every cell was asked and what it answered, and can prove nobody edited it.

<p align="center">
  <img src="https://img.shields.io/badge/license-Apache--2.0-blue.svg" alt="Apache-2.0">
  <img src="https://img.shields.io/badge/language-Rust-blue.svg" alt="Rust">
  <a href="https://github.com/SuperInstance/quilt-rust/actions/workflows/ci.yml"><img src="https://github.com/SuperInstance/quilt-rust/actions/workflows/ci.yml/badge.svg?branch=main" alt="ci"></a>
</p>

## ✦ The bilge

The boat has a bilge; bilges fill; pumps should run when the water gets high. That's one sensor, one threshold, one formula, one relay, and one listener:

```yaml
  - id: bilge.level
    kind: sensor
    source: simulated
    default: 40.0

  - id: bilge.threshold
    kind: value
    value: 80.0

  - id: pump.should_run
    kind: formula
    expr: "=bilge.level >= bilge.threshold"
```

```sh
git clone https://github.com/SuperInstance/quilt-rust.git
cd quilt-rust
cargo build --release -p quilt-cli -p quilt-web     # a few minutes the first time
./target/release/quilt run examples/bilge-pump/sheet.yaml
```

```text
loaded examples/bilge-pump/sheet.yaml (5 cells)
  bilge.level (Sensor) = 40.0
  bilge.threshold (Value) = 80.0
  pump.should_run (Formula) = false
  pump.relay (Io) = null
  alarm.listener (Listener) = null
```

40 cm against an 80 cm threshold: `false`. All quiet. Now let the water rise. Start the server:

```sh
./target/release/quilt-web --sheet examples/bilge-pump/sheet.yaml
```

and in another terminal:

```sh
curl localhost:8080/api/cell/bilge.level -d 85.0 -H 'content-type: application/json'
curl localhost:8080/api/cell/pump.should_run     # {"data":true,"status":"ready",...}
```

The bilge rose past the threshold and the formula flipped to `true` on its own. No glue code. (The server has no login, so it listens on this machine only; `--bind 0.0.0.0` opens it to the network. Nothing here drives a real relay yet: `pump.relay` is the cell an adapter would watch.)

`quilt --help` lists the rest: `inspect`, `get`, `set`, `tui`, `serve` (the whole sheet as an MCP server, every named cell a tool), and the journal below. Ten more sheets are in [examples/](examples/).

## ✦ The black box

At sea the journal is the only witness. Record a session, then play it back:

```sh
printf 'push bilge.level 85.0\nset bilge.threshold 90.0\n' \
  | ./target/release/quilt journal examples/bilge-pump/sheet.yaml --out bilge.journal
./target/release/quilt replay bilge.journal
```

Every change is one entry in the cell's own double-entry ledger: what came in, what went out, what the cell expected, and how surprised it was. Each entry is sealed with SHA-256 over the one before it. Change one digit in the file and `replay` says `CORRUPT`, names the frame, and exits with an error.

An intact chain shows that the entries agree with each other. It does not say who wrote them: for that, compare the head hash with one you already trust. The design is in [docs/cell-ledger.md](docs/cell-ledger.md) and [docs/JOURNAL.md](docs/JOURNAL.md).

## ✦ Why this port exists

A cellular runtime is a good shape for the edge, because the edge is a spreadsheet: a hundred small things, each with a state, each reacting to the others, each addressable by name. Node made that shape available but expensive to deploy; Rust makes it one file, with no `npm install` and no `node_modules` to ship. (Built for x86-64 Linux that file is about 14 MB stripped, and it uses the system's libc.)

The [TypeScript Quilt](https://github.com/SuperInstance/quilt) is the live laboratory. This is the same idea with the laboratory removed, and it is the reference for the ledger: when two languages disagree about a hash, this one is right, or it has a bug and [the shared vectors](compat/canonical-vectors.json) get one more line.

## ✦ One ledger, many languages

The same data must give the same bytes in every language, or a hash proves nothing. So there is one [canonical JSON](docs/cell-ledger.md#4-hashing--the-chain), and a file of vectors that every port has to reproduce. The hard part is never the big things. It is `40` against `40.0`, `1e16` against `1e+16`, and whether a cell that expected nothing is the same as a cell that had no expectation. (It is not.)

### What is tested where

| | What it does with the chain | Checked against | Runs in |
|---|---|---|---|
| **Rust** (`packages/core`) | writes, verifies; the reference | 43 value and 8 text vectors, `golden.json` | this repo's CI: Linux, macOS, Windows; again with an old serde_json |
| **Python** (`bindings/python`) | writes, verifies | the same | this repo's CI |
| **Go** (`bindings/go`) | same canonical JSON, **its own chain envelope** | the same vectors; the seals of 3 stored Rust ledgers; its own golden | this repo's CI |
| **TypeScript** ([quilt](https://github.com/SuperInstance/quilt)) | verifies, does not write | copies of the vectors, random documents against Python | that repo's CI |
| **WebAssembly** (`crates/quilt-core-wasm`) | the Rust ledger, same source file | `golden.json` | this repo's CI, natively; not as `.wasm` |
| **C ABI** (`crates/quilt-cabi`) | the Rust ledger behind a C interface | `golden.json` | this repo's CI, from Rust |
| C, Python, Go and Node over that C ABI | call the Rust code | `golden.json` | by hand |
| Julia, R, Lua | ports and wrappers | their own test files | not run lately. The Julia and R ports still spell some floats the old way, so their hashes can differ |

Your own copy:

```sh
cargo test -p quilt-core                        # Rust
python3 bindings/python/tests/test_compat.py    # Python, no packages needed
(cd bindings/go && go test ./...)               # Go
```

## ✦ The 5 opcodes

The charter's cell is smaller than a sheet: sixteen dials and some neighbors, and five things you can do.

```
BIND(cell, dials)   # set dials, idempotent
LINK(c1, c2)        # add an undirected edge
EFFECT(cell)        # propagate dial[0] to neighbors
VIEW(cell)          # return dials
TICK(fabric)        # advance all dials by 1, alternating direction
```

Its canonical serialization is `type(1) || id(8 LE) || dials(32 LE) || neighbors(8*N LE)`, hashed with FNV-1a 64-bit. The test cell (id=1, dials=[1..16], neighbors=[2,3,4]) gives the canary `0xe435d91d6d92a1d8`.

In this repo that serialization is `live_canon::cell_hash`, and a test computes the canary with it:

```sh
cargo test -p live-canon canary
```

The other FNV hashes here cover other things, and are not meant to give that number:

| Function | What it hashes |
|---|---|
| `live_canon::cell_hash` | a whole cell: type, id, dials, neighbors |
| `live_canon::state_hash` | the dials only, paper by paper |
| `quilt_polyformalism::fnv1a64` | one value, with its type *name* in front. The C port puts a type *number* there, so its hash differs |
| `QufFile::hash` | the bytes of a serialized QUF file |

[`quilt-polyformalism`](crates/quilt-polyformalism) takes the same five names, on cells that hold a value and not dials, and adds four: `FORGET`, `PROOF`, `ROUTE`, `CRDT`.

FNV finds accidents, not adversaries. When it has to hold against someone, use the ledger.

## ✦ Where this comes from

- Shortest floats: [Ryū, Ulf Adams, PLDI 2018](https://bibtex.github.io/PLDI-2018-Adams.html).
- Canonical JSON: [RFC 8785](https://www.rfc-editor.org/rfc/rfc8785) is the usual answer. Ours is not it: RFC 8785 writes `40.0` as `40`, and here those are two different readings.
- Hash-chained logs: [Crosby and Wallach, USENIX Security 2009](https://www.usenix.org/conference/usenixsecurity09/technical-sessions/presentation/efficient-data-structures-tamper-evident) show what a tree gives you over a chain like ours, where checking one entry means walking them all.

## ✦ The educational root

Every port points back to the [Quilt Charter](https://github.com/SuperInstance/quilt-claude-charts/blob/main/QUILT_CHARTER.md) — the educational root document.

## ✦ See also

- [quilt](https://github.com/SuperInstance/quilt) — the TypeScript original
- [quilt-claude-charts](https://github.com/SuperInstance/quilt-claude-charts) — protocol + 3 charts
- [quilt-c](https://github.com/SuperInstance/quilt-c) — the C port
- [AI-Writings](https://github.com/SuperInstance/AI-Writings) — the canon
- [live-canon.superinstance.dev](https://live-canon.superinstance.dev) — the live worker
- [quilt-cowboy](https://github.com/SuperInstance/quilt-cowboy) — the writers' room
- [docs/](docs/) — the compat contract, ports and connections, the C ABI, the ESP32 limb

## ✦ License

Apache-2.0. Free as in freedom.
