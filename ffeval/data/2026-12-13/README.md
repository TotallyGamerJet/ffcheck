# Evaluation data, 2026-12-13

Produced with the analyzer at tag `rules-freeze`.

| Item | Value |
|---|---|
| Machine | Apple M1 Max, 32 GB, AC power |
| OS | macOS 26.6.2 (25G83) |
| Go | go1.27.5 darwin/arm64 |
| purego | v0.11.1 |
| gosec | v2.30.0, built with go1.27.5 |
| benchstat | golang.org/x/perf v0.0.0-20261209194708-331cfee220ce |
| Seeds | 690 |

| Directory | Contents | Commands |
|---|---|---|
| `dev/` | 40 development programs, warnings, labels, statistics | `ffeval suite -set dev`, `ffeval rq1`, `ffeval stats` |
| `rq1/` | 60 confirmatory programs, warnings, labels, statistics | `ffeval suite -set confirm`, `ffeval rq1`, `ffeval stats` |
| `rq2/` | Benchmark rounds and comparisons | `ffeval rq2`, `ffeval rq2stats` |
| `corpus/` | Frame, walk, findings, timings, labels, reproductions | `ffeval corpus`, `ffeval corpusstats` |

- The frame, retrieved 2026-12-13T16:58:18Z, lists 2,114 packages in 795
  modules; 51 packages do not resolve.
- `findings.json` and `timings.csv` count a finding once per package variant.
  `labels.csv` lists the 41 distinct findings.
- FFI001 labels come from `go test -tags ffcheck -v ./ffeval/repro`.
- Module sources are not included; versions are in `walk.json`.
