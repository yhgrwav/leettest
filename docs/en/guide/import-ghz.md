# Import a ghz configuration

[← Back to docs](../README.md)

> Translated from [docs/ru/guide/import-ghz.md](../../ru/guide/import-ghz.md) at 1d04ec54ffe3, 2027-01-02. If they differ, the Russian one is right.

Prepare a regular fixed-rate unary LeetTest configuration from existing ghz arguments without
running anything. An example to copy:

```sh
leettest import-ghz -- ghz --call wallet.v1.WalletService/GetBalance --rps 10 --duration 10s --insecure localhost:50051
```

The proposed YAML appears on stdout; diagnostics go to stderr. The initial `ghz` word is optional.
For a local JSON file instead, save the existing ghz settings as `ghz.json` in the current directory:

```sh
leettest import-ghz --config ghz.json
```

Review the target, method, data and settings before saving or running the generated configuration.
No executable is called, no target contacted, no referenced file opened and nothing written to disk by
the converter. Relative proto, protoset, import and TLS paths are made absolute from the current
working directory. TLS verification stays on by default; `--insecure` means plaintext.

The converter supports one method, constant positive integer RPS and a positive duration, a finite
timeout (default 20s), TLS file paths, `cname` or plaintext `authority`, and one static JSON object
as request data. It refuses TOML, count and maximum-duration plans, nonconstant schedules, explicit
worker counts, async, streaming options, metadata, data files/stdin, binary or multi-message data, templates,
`skipTLS` and unrelated ghz options, including output settings. Unsupported options are named,
not discarded; unknown options are refused without printing their values. Input is bounded to 1 MiB
and JSON nesting to 64. Malformed or unsupported inputs return exit code 1 and no YAML.

The command does **not** promise the same request count, timings or results as ghz. Scheduling,
concurrency and duration-stop semantics differ: ghz defaults to closing at the duration boundary,
and LeetTest may wait for in-flight calls. An explicit `duration-stop=wait` is supported; other
explicit duration-stop modes are refused.

### Import limits and review

Use a JSON file on local storage. Direct URL, UNC and device paths are refused, as are symbolic
links or reparse points in the selected file path and known Windows remote drives. The converter
does not certify whether the filesystem underlying a local path is physically local (for example
a mounted filesystem). File import is available on Linux, macOS and Windows; use arguments
on other platforms. Schema files are not inspected, so check that the method is unary yourself.
Only explicit streaming options can be recognized and refused.

Surrounding spaces in proto, protoset and TLS path values are removed as ghz does; spaces within
a file name are kept. Ambiguous surrounding spaces in individual import paths are refused.
Besides the 1 MiB and depth-64 input limits, a JSON document may have at most 4096 structural
nodes (keys and values), an import list at most 4096 entries, cumulative expanded import paths
and the encoded plan each at most 4 MiB. The converter preserves the numeric values in the source
or refuses them; ghz itself may round large integers (notably those above 2^53).
Give the real file path without symbolic links, surrounding whitespace or parent (`..`) components.
