# Published accuracy figure and sample alerts

`TestPublishArtifacts` (`publish_test.go`) writes two files for the website
and the docs. `.github/workflows/accuracy.yml` runs it on each stable
release (and by manual dispatch with a tag) and attaches both files to that
release. Nothing is written by hand.

```sh
KWATCH_PUBLISH_DIR=_output KWATCH_VERSION=v0.0.0 \
  go test ./internal/scenarios -run TestPublishArtifacts -count=1
```

`KWATCH_COMMIT` and `KWATCH_GENERATED_AT` fill the other metadata fields;
nothing here reads the clock.

## Fixed URLs

- https://github.com/abahmed/kwatch/releases/latest/download/accuracy.json
- https://github.com/abahmed/kwatch/releases/latest/download/sample-alerts.json

## accuracy.json

`version`, `commit`, `generatedAt`, then for the labelled set `scenarios`,
`cases`, `correct`, `accuracyPercent` (one decimal),
`wrongHighConfidence`, `categories`, `statedCauseRate` and `method`;
`heldOut` repeats the same figures for the held-out set.
`statedCauseRate` (`cases`, `stated`, `wrong`, `percent`) was added later,
so older files lack it.

Method. The figure is the harness's own "Correct root cause (labelled)":
each scenario is a recorded cluster story whose label names the root cause
(`expect.json`), written before its first replay. A case is one expected
root (some scenarios have several). It is correct when the first incident
people hear about ends rooted at the expected entity, or states no cause
when the label expects `unknown` (`scorecard.ScoreCases`, the same code the
gates use). `accuracyPercent` is `correct / cases`; `statedCauseRate`
is how often a message names a specific cause (`stated / cases`, one
decimal) and how many of those are `wrong`, since a correct case may also
be a fallback to the failing entity or a right "no cause".
`categories` groups cases by the kind of the expected root (`deployment`,
`node`, `unknown`...).
The held-out set is scored separately and never used to tune the engine.

## sample-alerts.json

The first alert of the `oom-limit-too-low` scenario, rendered by the real
composer (`edition` stays `pro` for its readers). The entry has the plain `text`
and its `fields` (marker, status, short, note, confidence, steps).
