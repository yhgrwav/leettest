# LeetTest in a Docker container

> Translated from [docs/ru/docker.md](../ru/docker.md) at 71c4a44,
> 2026-12-15. If they differ, the Russian one is right.

[← Back to docs](README.md)

The image carries the CLI and the reference stand. It is built from this
repository's checkout; no published image exists yet, so build it once:

```sh
git clone https://github.com/yhgrwav/leettest && cd leettest
docker buildx build --platform linux/amd64 -t leettest:local \
  --build-context repo=. --load examples/
```

Run a load test with the config from the host and the report back on the host:

```sh
curl -fLo stand.yaml https://raw.githubusercontent.com/yhgrwav/leettest/v0.9.0/examples/stand.yaml
mkdir -p out
docker run --rm -v "$PWD/stand.yaml:/work/load.yaml:ro" -v "$PWD/out:/work/out" \
  leettest:local -c load.yaml -fake -plain -json-file out/report.json
```

`-fake` loads the built-in fake target, so nothing else runs; drop it to hit the
service in `app.target`. The container speaks to a service on the host through
`--add-host=host.docker.internal:host-gateway`, or joins another container's
network with `--network container:<name>`.

You will see the plain report on stdout and progress lines on stderr;
`out/report.json` holds the JSON report owned by your user, not by root.

## What the build gives

- The image is built from a repository checkout; no image is published. `--load` puts one
  architecture into the local Docker; `linux/amd64` and `linux/arm64` under one tag need
  `--push` to your registry (the command is at the top of `examples/Dockerfile`).
- No root: the process runs as uid 10001, and `/work/out` stays writable for a
  mounted host directory.
- Only two binaries: the final layer has no Go toolchain, no sources.
- The entrypoint is `leettest`; every flag goes after the image name. The stand
  is at `/usr/local/bin/stand` — override the entrypoint to start it:

```sh
docker run -d --name lt-stand --entrypoint /usr/local/bin/stand \
  leettest:local -delay 20ms
docker run --rm --network container:lt-stand \
  -v "$PWD/load.yaml:/work/load.yaml:ro" leettest:local -c load.yaml -plain
docker rm -f lt-stand
```

Exit codes are the same contract as any run: 0 ok, 1 no report (the run did not
happen or the report was not written), 2 invalid run, 3 stopped before the plan,
4 a pass limit missed. In CI that code is the verdict — see
[CI](ci.md).

## compose

`examples/docker-compose.yml` starts the reference stand and runs a short load
test against it, writing the report into `./out`:

```sh
docker compose -f examples/docker-compose.yml up --build
```
