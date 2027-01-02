# Import a ghz configuration

[← Back to docs](../README.md)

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
worker counts, async, streaming, metadata, data files/stdin, binary or multi-message data, templates,
`skipTLS` and unrelated ghz options, including output settings. Unsupported options are named,
not discarded; unknown options are refused without printing their values. Input is bounded to 1 MiB
and JSON nesting to 64. Malformed or unsupported inputs return exit code 1 and no YAML.

The command does **not** promise the same request count, timings or results as ghz. Scheduling,
concurrency and duration-stop semantics differ: ghz defaults to closing at the duration boundary,
and LeetTest may wait for in-flight calls. An explicit `duration-stop=wait` is supported; other
explicit duration-stop modes are refused.
