---- MODULE ResultsCacheApply ----
(*
One apply of lightdash_results_cache_settings when the plan values are known.

applyResultsCache (internal/provider/resource_lightdash_results_cache_settings.go):
  Get:   service.GetResultsCacheSettings. Learns whether the instance forces the switch.
  Patch: resultsCacheSettingsUpdate, then service.UpdateResultsCacheSettings.
         The TTL is always sent. cacheEnabled is sent only when the instance does not
         force the switch. The Lightdash API returns 403 and does not write the TTL
         when the body includes a cacheEnabled that differs from the current value
         and the instance forces the switch.
  Store: applyResultsCacheSettings. When the instance forces the switch, Terraform
         keeps the configured cache_enabled. Otherwise it stores the API value.

OmitWhenInstanceOwns = FALSE models a regression that always sends cacheEnabled.
KeepConfigured = FALSE models a regression that copies the forced API switch into state.
*)

CONSTANTS
  OmitWhenInstanceOwns, \* TRUE: resultsCacheSettingsUpdate leaves cacheEnabled nil when the instance owns it
  KeepConfigured        \* TRUE: applyResultsCacheSettings keeps the configured switch when the instance owns it

ASSUME OmitWhenInstanceOwns \in BOOLEAN
ASSUME KeepConfigured \in BOOLEAN

VARIABLES
  instanceOwns,        \* cacheEnabledSetByInstance from the API
  apiEnabled,          \* cacheEnabled stored by Lightdash
  configuredEnabled,   \* cache_enabled in the Terraform plan
  apiTtl,              \* "default" or "custom"
  configuredTtl,       \* the plan duration, "default" or "custom"
  shownEnabled,        \* cache_enabled Terraform would store
  shownTtl,            \* cache_ttl_seconds Terraform would store
  pc,                  \* "idle" -> "read" -> "patched" -> "done", or "rejected"
  snapshotOwns,        \* instanceOwns learned by Get
  snapshotEnabled      \* apiEnabled learned by Get

vars == <<instanceOwns, apiEnabled, configuredEnabled, apiTtl, configuredTtl, shownEnabled, shownTtl, pc, snapshotOwns, snapshotEnabled>>

Durations == {"default", "custom"}

TypeOK ==
  /\ instanceOwns \in BOOLEAN
  /\ apiEnabled \in BOOLEAN
  /\ configuredEnabled \in BOOLEAN
  /\ apiTtl \in Durations
  /\ configuredTtl \in Durations
  /\ shownEnabled \in BOOLEAN
  /\ shownTtl \in Durations
  /\ pc \in {"idle", "read", "patched", "done", "rejected"}
  /\ snapshotOwns \in BOOLEAN
  /\ snapshotEnabled \in BOOLEAN

Init ==
  /\ instanceOwns \in BOOLEAN
  /\ apiEnabled \in BOOLEAN
  /\ configuredEnabled \in BOOLEAN
  /\ apiTtl \in Durations
  /\ configuredTtl \in Durations
  /\ shownEnabled = configuredEnabled
  /\ shownTtl = apiTtl
  /\ pc = "idle"
  /\ snapshotOwns = FALSE
  /\ snapshotEnabled = apiEnabled

\* The body includes cacheEnabled. False when the code omits it because the instance owns the switch.
SendEnabled == ~(OmitWhenInstanceOwns /\ snapshotOwns)

\* The API rejects the PATCH and leaves the TTL unchanged.
RejectsPatch == snapshotOwns /\ SendEnabled /\ configuredEnabled /= apiEnabled

Get ==
  /\ pc = "idle"
  /\ snapshotOwns' = instanceOwns
  /\ snapshotEnabled' = apiEnabled
  /\ pc' = "read"
  /\ UNCHANGED <<instanceOwns, apiEnabled, configuredEnabled, apiTtl, configuredTtl, shownEnabled, shownTtl>>

Patch ==
  /\ pc = "read"
  /\ \/ /\ RejectsPatch
        /\ pc' = "rejected"
        /\ UNCHANGED <<instanceOwns, apiEnabled, configuredEnabled, apiTtl, configuredTtl, shownEnabled, shownTtl, snapshotOwns, snapshotEnabled>>
     \/ /\ ~RejectsPatch
        /\ apiTtl' = configuredTtl
        /\ apiEnabled' = IF SendEnabled THEN configuredEnabled ELSE apiEnabled
        /\ pc' = "patched"
        /\ UNCHANGED <<instanceOwns, configuredEnabled, configuredTtl, shownEnabled, shownTtl, snapshotOwns, snapshotEnabled>>

Store ==
  /\ pc = "patched"
  /\ shownEnabled' = IF snapshotOwns /\ KeepConfigured THEN configuredEnabled ELSE apiEnabled
  /\ shownTtl' = apiTtl
  /\ pc' = "done"
  /\ UNCHANGED <<instanceOwns, apiEnabled, configuredEnabled, apiTtl, configuredTtl, snapshotOwns, snapshotEnabled>>

Finished == pc \in {"done", "rejected"} /\ UNCHANGED vars

Next == Get \/ Patch \/ Store \/ Finished

Spec == Init /\ [][Next]_vars

\* A forced switch that the plan disagrees with must not end in a 403 that drops the duration.
ApplySucceeds == pc /= "rejected"

\* After a successful apply, Lightdash stores the duration from the plan.
DurationWritten == pc \in {"patched", "done"} => apiTtl = configuredTtl

\* After a successful apply, Terraform still shows the switch from the plan.
NoPerpetualDiff == pc = "done" => shownEnabled = configuredEnabled /\ shownTtl = configuredTtl

\* When the instance does not force the switch, the API stores the switch from the plan.
SwitchWhenYouControl ==
  pc = "done" /\ ~snapshotOwns => apiEnabled = configuredEnabled /\ shownEnabled = configuredEnabled

\* When the instance forces the switch, the API switch is unchanged by the apply.
ForcedSwitchUnchanged ==
  pc = "done" /\ snapshotOwns => apiEnabled = snapshotEnabled

====
