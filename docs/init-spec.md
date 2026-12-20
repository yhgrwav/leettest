# Spec: `leettest init`

A guided start: a few questions, each with a default, then a commented `leettest.yaml`,
validated, and a choice to run it. The core, the hot path and `leettest -c file.yaml` are not
touched.

## Assertions

1. `leettest init` asks, in order: address, TLS, method, goal, limits (a search: p99 limit, errors
   limit, from, to, factor; a fixed load: rps, duration, p99 limit, errors limit). Enter takes the
   default shown in `[brackets]`; every question has one.
2. `?` answers with one sentence about the field and asks again; `q` ends init (a text field takes
   `Esc`/Ctrl+C instead, as `q` is a valid character there). A quit writes no file, exit code 0.
3. A list takes a typed number or `↑`/`↓` then Enter. A bad answer is refused with a reason and
   asked again; nothing is guessed.
4. Methods come from gRPC reflection (`descriptor.ReflectionResolver.ListMethods`: unary methods,
   sorted, the reflection service left out). If the connection or reflection fails, init says why
   in one line and asks for the name by hand. A list has the entry "type a name by hand".
5. The file is built from the answers, every line has a comment, and it is checked with
   `config.Parse` before it is written; init has no validator of its own beyond the per-field
   hints above. A config that does not parse is not written; the error is shown.
6. An existing file is never overwritten: init stops and says so (`-o path` picks another).
7. At the end: `Run it now` runs `leettest -c <file>` (the live screen is the existing one);
   `Just show me the command` prints `leettest -c <file>`.
8. After a run started this way, a breaking-point search is opened by one sentence a developer can
   be sent: "Your service held X rps and stopped coping at Y rps." (also: held all steps, broke at
   the first step). It is built from the JSON report's `held_rps`, `broke_rps` and `outcome`; no
   report number changes, the text and JSON reports are printed as before, after the sentence.
   Outcomes without a verdict (invalid, stopped, run limit) print no sentence.
9. Without a terminal (stdin or stderr not a TTY) init reads one answer per line from stdin and
   prints plain text: scripts and tests use this form. EOF is a quit.
10. The sentence says "measured from the client side"; init never claims a cause on the target.

## Not done on purpose

- No mid-field arrow nudging of numbers; numbers are typed.
- No "what to tell the developers" paragraph, no `s` save key: the report is unchanged.
- de/zh-CN pages of the new guide come before a tag, not in this PR.
