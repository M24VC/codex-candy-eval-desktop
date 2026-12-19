# Dubias fingerprint data

The scoring code and embedded data are pinned to
[Ikaleio/dubias at 9db0f219](https://github.com/Ikaleio/dubias/tree/9db0f219503bbad738f98d26624992486e47108a)
under the MIT license. The license is embedded in the application and the Magpie plugin.

- `shared_detector.bin` and `enrollment-suite.json` come from upstream `data/`.
- `models.json` contains the metadata used by the detector. Generate it from the same
  commit as the binary, preserving the model order and response counts:

  ```sh
  jq '{built_at, models: [.models[] | {id, display_name, family, family_name, response_count}]}' \
    data/unified_bank.json > models.json
  ```

This build is the transition-aware shortlist ranker (`rerank_version` 2), built
`2026-12-18T17:45:14.810Z`. The detector SHA-256 is
`fcb574e118f6ed1a5d60594284125d9fa9c69ff1dc286b7b94fd7bf162646fd2`.

The desktop app and Magpie plugin also check the official update sources:

1. `https://lm.ikale.io/data/`
2. `https://cdn.jsdmirror.com/npm/lmfpd-data@latest/`

They verify the bundle schema, detector SHA-256, model metadata and calibration
before activating a downloaded bank. The embedded copy remains the offline fallback.

Generate `../testdata/analyze.json` from the same checkout. Keep the fields used
by the applications, which omit the default `scored` decision and the display name
when there is no prediction.

```sh
jq '[.cases[] | select(.name == "scored-claude-haiku-4.5" or .name == "partial-two" or
    .name == "truncated" or .name == "partial-issue-40" or .name == "not-model-sorted")
  | {name, outputs, expected: (.expected
    | {decision, prediction, prediction_name, family_prediction_name, probability,
       used_outputs, sequence, results, diagnostics}
    | if .decision == "scored" then del(.decision)
      elif .decision == "not_model" then del(.prediction_name) else . end
    | del(.diagnostics[].raw_out_of_range_count))}]' \
  sdk/conformance/analyze.json > analyze.json
```
