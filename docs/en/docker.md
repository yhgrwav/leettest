# LeetTest in a Docker container

> Translated from [docs/ru/docker.md](../ru/docker.md) at 5ed9a1247ce4ba2a351a084aa676c3e84e9ff57f, 2027-01-02. If they differ, the Russian one is right.

[← Back to docs](README.md)

The image has the CLI and the test stand. There is no published image yet, so build it yourself:

```sh
git clone https://github.com/yhgrwav/leettest && cd leettest
docker buildx build --platform linux/amd64 -t leettest:local \
  --build-context repo=. --load examples/
```

A run with the config and the report on the host:

```sh
curl -fLo stand.yaml https://raw.githubusercontent.com/yhgrwav/leettest/v1.0.0/examples/stand.yaml
mkdir -p out
(set -C; docker run --rm -v "$PWD/stand.yaml:/work/load.yaml:ro" \
  leettest:local -c load.yaml -fake -plain -output json > out/report.json)
```

`-fake` loads the built-in stub. Without it the load goes to `app.target`. A service on the host is
reachable through `--add-host=host.docker.internal:host-gateway`, another container through
`--network container:<name>`.

The host shell writes the JSON from stdout to a new `out/report.json`; progress stays on stderr.
`set -C` prevents overwriting an existing report. If the run never starts, the file can be empty:
check the exit code.

If you bind-mount a directory at `/work/out` for `-json-file` instead, the process running as
UID:GID `10001:10001` needs write access to the mounted directory. `mkdir -p out` alone does not
guarantee access. Host permissions and file ownership depend on how Docker maps users. If the
mount is not writable, use the redirection above; no change of ownership or world-writable directory is needed.

## About the image

- `--load` builds one architecture. An image for `linux/amd64` and `linux/arm64` under one tag needs
  `--push` to your registry; the command is at the top of `examples/Dockerfile`.
- The process runs as uid 10001, not root.
- Inside are only the two binaries, no Go and no sources.
- The entrypoint is `leettest`, flags go after the image name. To start the stand
  (`/usr/local/bin/stand`), override the entrypoint:

```sh
docker run -d --name lt-stand --entrypoint /usr/local/bin/stand \
  leettest:local -delay 20ms
docker run --rm --network container:lt-stand \
  -v "$PWD/load.yaml:/work/load.yaml:ro" leettest:local -c load.yaml -plain
docker rm -f lt-stand
```

Exit codes are the same: 0 — fine, 1 — no report, 2 — invalid run, 3 — stopped before the plan,
4 — a limit missed. How to use them in CI is in [CI](ci.md).

## compose

`examples/docker-compose.yml` starts the stand, runs a short load and writes the report through a bind mount to `examples/out` on the host.
Prepare a dedicated, writable `examples/out` directory first (see above):

```sh
docker compose -f examples/docker-compose.yml up --build
```
