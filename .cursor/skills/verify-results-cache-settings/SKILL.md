---
name: verify-results-cache-settings
description: Verifies one apply of lightdash_results_cache_settings when the instance forces the cache switch, using a TLA+ model and a code conformance check. Use when changing applyResultsCache, resultsCacheSettingsUpdate, or applyResultsCacheSettings in internal/provider/resource_lightdash_results_cache_settings.go, the CacheEnabled json tag in internal/lightdash/models/results_cache_settings.go, or when asked whether a results-cache apply can drop the duration or plan the same switch change forever.
---

# Verify the results cache apply

## What is verified

Property: when the instance forces the cache switch, an apply still stores the duration from the plan, and Terraform goes on showing the switch from the plan.

Harm: the Lightdash API returns 403 and does not write the duration if the PATCH includes a `cacheEnabled` that differs from the forced value. If Terraform then copies that forced value into state, every later refresh plans the same switch change.

The acceptance test asserts `cache_enabled_set_by_instance` is false, so it never runs this case.

The model covers one apply whose plan values are already known, as three steps:

- Get: `applyResultsCache` calls `GetResultsCacheSettings` and learns `cacheEnabledSetByInstance`.
- Patch: `resultsCacheSettingsUpdate` sends the duration and includes `cacheEnabled` only when the instance does not force the switch. `UpdateResultsCacheSettings` sends that body. A body that includes a disagreeing `cacheEnabled` while the instance forces the switch is rejected, and the duration stays as it was.
- Store: `applyResultsCacheSettings` keeps the configured `cache_enabled` when the instance forces the switch and that value is known. Otherwise it stores the API value.

Model: `dev/formal/results-cache/ResultsCacheApply.tla`. Tool: TLA+ with TLC. The check explores every combination of who owns the switch, whether the plan agrees with the API, and whether the duration is the instance default or one you set. A plain test would only cover the combinations someone wrote down. No verifier in this repo runs on the Go source, so the model is checked against the code by the conformance patterns in `check.sh`.

## Coverage record

| Model piece                           | Code it describes                                                                                                                                                                                                            |
| ------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Get                                   | `applyResultsCache` in `internal/provider/resource_lightdash_results_cache_settings.go`, the `GetResultsCacheSettings` call                                                                                                  |
| Patch, `OmitWhenInstanceOwns = TRUE`  | `resultsCacheSettingsUpdate` sets `CacheEnabled` only inside `if !setByInstance`, and `ResultsCacheSettingsUpdate.CacheEnabled` has `json:"cacheEnabled,omitempty"` in `internal/lightdash/models/results_cache_settings.go` |
| Patch, `OmitWhenInstanceOwns = FALSE` | A regression that always sends `cacheEnabled`. Used only as a self-test.                                                                                                                                                     |
| Store, `KeepConfigured = TRUE`        | `applyResultsCacheSettings` assigns `state.CacheEnabled = configuredEnabled` when `CacheEnabledSetByInstance` is true and the configured value is known                                                                      |
| Store, `KeepConfigured = FALSE`       | A regression that always copies `settings.CacheEnabled`. Used only as a self-test.                                                                                                                                           |
| Rejected PATCH                        | The Lightdash API rule used by the model: a disagreeing `cacheEnabled` while the instance forces the switch returns 403 and does not write the TTL. This is not a Go branch.                                                 |

Sync commit: `2d968f0`. The verification describes `applyResultsCache`, `resultsCacheSettingsUpdate`, `applyResultsCacheSettings`, and the `cacheEnabled,omitempty` tag at this commit.

When the covered code changes after this commit, the verification may no longer describe it. Run the check below first.

## Run

```bash
dev/formal/results-cache/check.sh
```

Needs Java 11 or later and `rg`. The script downloads `tla2tools.jar` 1.7.4 into `~/.cache` and checks its SHA-256. To use a local copy, set `TLA2TOOLS=/path/to/tla2tools.jar`.

Exit codes:

- `0`: the model holds for the code. This is the expected result.
- `2`: drift or TLC failure. Either the code no longer matches the model, or a model config did not behave as expected. Read the `DRIFT:` line.

The three TLC configs and what each must show:

| Config             | Expected result | Meaning                                                                                                                                                        |
| ------------------ | --------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `correct.cfg`      | PASS            | The code's apply. If it fails, the model or an invariant is broken.                                                                                            |
| `send-enabled.cfg` | VIOLATED        | A PATCH that sends `cacheEnabled` under an instance lock is rejected and the duration is not written. If it passes, `ApplySucceeds` cannot see that rejection. |
| `copy-forced.cfg`  | VIOLATED        | Storing the API switch makes the shown switch differ from the plan. If it passes, `NoPerpetualDiff` cannot see that copy.                                      |

## Read a result

Read every TLC counterexample with the pstack `/statechart` skill. It turns each violated invariant's shortest path into plain steps, so you can tell a real apply failure from a modeling error.

For `send-enabled.cfg`, `ApplySucceeds` fails on this path:

1. The instance forces caching off. The plan turns caching on and leaves the duration at the instance default.
2. Get learns that the instance owns the switch.
3. Patch sends `cacheEnabled`. The API rejects the body and leaves the duration unchanged.

For `copy-forced.cfg`, `NoPerpetualDiff` fails on this path:

1. The instance forces caching off. The plan turns caching on and leaves the duration at the instance default.
2. Get learns that the instance owns the switch.
3. Patch omits `cacheEnabled` and writes the duration. The API switch stays off.
4. Store copies that API switch into Terraform state, so state shows caching off while the plan says on.

Decide before you act:

- If the path matches the code, it is a real finding. Report it. Do not weaken `correct.cfg`, `ApplySucceeds`, or `NoPerpetualDiff` to make it pass.
- If the path does not match the code, the model is wrong. Fix the model, then rerun the check.
- `send-enabled.cfg` and `copy-forced.cfg` are expected to fail. A failure there is the self-test, not a finding in the current code.

## Update the verification

Change the verification only when the change to the code is intended, or when the model is wrong.

1. Read the diff of the covered files since `2d968f0`.
2. Update `ResultsCacheApply.tla`, the configs, `check.sh` (the `rg` patterns and the function names), and the coverage table above.
3. Run `dev/formal/results-cache/check.sh`. Expect exit `0`: `correct.cfg` PASS, and both self-test configs VIOLATED.
4. Do the scratch-break check below.
5. Move the sync commit to the new commit only after you confirm that the model still describes the code there. Do not move it because the check is green.

## Scratch-break check

After any change to the check, confirm that it still catches the break it guards against:

1. In `resultsCacheSettingsUpdate` in `internal/provider/resource_lightdash_results_cache_settings.go`, delete the `if !setByInstance` guard so `update.CacheEnabled = &value` always runs.
2. Run `dev/formal/results-cache/check.sh`. Expect exit `2` with `DRIFT: resultsCacheSettingsUpdate no longer omits cacheEnabled when the instance forces the switch`.
3. Restore the file with `git checkout -- internal/provider/resource_lightdash_results_cache_settings.go`.
4. Run the check again. Expect exit `0`.

## Not covered

- Delete. It sends only a null duration and treats a missing project as already gone.
- Import, and the Read that runs while `cache_enabled` is still unknown. The keep rule applies only when the configured switch is known, which an apply's plan is.
- The data source. `applyResultsCacheSettingsDataSource` always copies the API switch. It must not call `applyResultsCacheSettings`.
- Numeric duration bounds, fractional seconds, and a duration that the API rejects for a reason other than the forced switch.
- Two applies at once, and an instance flag that changes between Get and Patch.
- Whether a live Lightdash returns 403 for that body. The model takes that API rule as given.
