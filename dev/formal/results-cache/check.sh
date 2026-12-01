#!/usr/bin/env bash
# Checks the TLA+ model of one lightdash_results_cache_settings apply (ResultsCacheApply.tla).
#
# 1. Conformance: applyResultsCache still reads, omits cacheEnabled when the instance
#    forces the switch, then keeps that configured switch in state (exit 2 on drift).
# 2. TLC on correct.cfg must pass.
# 3. TLC on send-enabled.cfg must violate ApplySucceeds. A model that cannot see the 403
#    is exit 2.
# 4. TLC on copy-forced.cfg must violate NoPerpetualDiff. A model that cannot see the
#    copied switch is exit 2.
#
# Exit codes: 0 = the model holds for the code, 2 = drift or a TLC run that did not
# behave as expected. Exit 1 is unused: the current code has no open finding.
# Needs Java 11 or later and rg. TLA2TOOLS=/path/to/tla2tools.jar skips the download.
set -euo pipefail

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO="$(cd "${HERE}/../../.." && pwd)"
TLC_VERSION="1.7.4"
TLC_SHA256="936a262061c914694dfd669a543be24573c45d5aa0ff20a8b96b23d01e050e88"
RESOURCE="${REPO}/internal/provider/resource_lightdash_results_cache_settings.go"
MODELS="${REPO}/internal/lightdash/models/results_cache_settings.go"

# Set by run_tlc: "pass" when TLC finds no error, "violated" when an invariant breaks.
RESULT=""

drift() {
	echo "DRIFT: $*" >&2
	exit 2
}

ensure_jar() {
	if [[ -n ${TLA2TOOLS:-} ]]; then
		JAR="${TLA2TOOLS}"
		return
	fi
	JAR="${XDG_CACHE_HOME:-${HOME}/.cache}/tla2tools-${TLC_VERSION}.jar"
	if [[ ! -f ${JAR} ]]; then
		mkdir -p "$(dirname "${JAR}")"
		curl -fsSL -o "${JAR}" "https://github.com/tlaplus/tlaplus/releases/download/v${TLC_VERSION}/tla2tools.jar"
	fi
	if ! echo "${TLC_SHA256}  ${JAR}" | shasum -a 256 -c - >/dev/null 2>&1; then
		rm -f "${JAR}"
		drift "tla2tools.jar checksum mismatch, removed the download"
	fi
}

# Prints a top-level func from its first line up to the closing brace at column 0.
# head must match the start of the func line exactly.
func_body() {
	awk -v head="$1" '
		index($0, head) == 1 { inside = 1 }
		inside { print }
		inside && /^}/ { exit }
	' "$2"
}

# Prints the line number of the first match of a fixed string within a captured body.
# Prints nothing and succeeds when there is no match, so the caller can report drift.
line_of() {
	{ rg -n -F -m 1 -- "$1" <<<"$2" || true; } | cut -d: -f1
}

check_conformance() {
	local apply get_line update_line store_line
	apply="$(func_body 'func (r *resultsCacheSettingsResource) applyResultsCache(' "${RESOURCE}")"
	[[ -n ${apply} ]] || drift "applyResultsCache not found in resource_lightdash_results_cache_settings.go"

	get_line="$(line_of 'GetResultsCacheSettings(ctx)' "${apply}")"
	update_line="$(line_of 'UpdateResultsCacheSettings(ctx, resultsCacheSettingsUpdate(' "${apply}")"
	store_line="$(line_of 'applyResultsCacheSettings(plan, settings)' "${apply}")"
	[[ -n ${get_line} ]] || drift "applyResultsCache no longer reads the current settings before it writes"
	[[ -n ${update_line} ]] || drift "applyResultsCache no longer writes with resultsCacheSettingsUpdate"
	[[ -n ${store_line} ]] || drift "applyResultsCache no longer stores the response with applyResultsCacheSettings"
	if ((get_line >= update_line || update_line >= store_line)); then
		drift "applyResultsCache no longer reads, writes, then stores in that order"
	fi
	rg -q -F 'current.CacheEnabledSetByInstance' <<<"${apply}" ||
		drift "applyResultsCache no longer passes cacheEnabledSetByInstance into the update"

	local update if_line assign_line
	update="$(func_body 'func resultsCacheSettingsUpdate(' "${RESOURCE}")"
	[[ -n ${update} ]] || drift "resultsCacheSettingsUpdate not found"
	if_line="$(line_of 'if !setByInstance {' "${update}")"
	assign_line="$(line_of 'update.CacheEnabled = &value' "${update}")"
	[[ -n ${if_line} && -n ${assign_line} && if_line -lt assign_line ]] ||
		drift "resultsCacheSettingsUpdate no longer omits cacheEnabled when the instance forces the switch"
	rg -q -F 'CacheTtlSeconds: ttl' <<<"${update}" ||
		drift "resultsCacheSettingsUpdate no longer always sends the duration"

	local store keep_line copy_line
	store="$(func_body 'func applyResultsCacheSettings(' "${RESOURCE}")"
	[[ -n ${store} ]] || drift "applyResultsCacheSettings not found"
	keep_line="$(line_of 'state.CacheEnabled = configuredEnabled' "${store}")"
	copy_line="$(line_of 'state.CacheEnabled = types.BoolValue(settings.CacheEnabled)' "${store}")"
	[[ -n ${keep_line} && -n ${copy_line} && keep_line -lt copy_line ]] ||
		drift "applyResultsCacheSettings no longer keeps the configured switch when the instance forces it"
	rg -q -F 'settings.CacheEnabledSetByInstance && !configuredEnabled.IsNull() && !configuredEnabled.IsUnknown()' <<<"${store}" ||
		drift "applyResultsCacheSettings no longer keeps the configured switch only when it is known and the instance forces it"

	rg -q -F 'json:"cacheEnabled,omitempty"' "${MODELS}" ||
		drift "CacheEnabled no longer has omitempty, so a nil switch is not left out of the PATCH body"
}

# Runs TLC on one config and sets RESULT. Prints the counterexample on a violation.
# Exits 2 when TLC stops for another reason.
run_tlc() {
	local cfg="$1" meta out
	meta="$(mktemp -d)"
	out="${meta}/tlc.out"
	RESULT=""
	# TLC exits non-zero on a violation, so its status is not checked here. The output decides.
	java -XX:+UseParallelGC -cp "${JAR}" tlc2.TLC -workers 1 -metadir "${meta}" \
		-config "${HERE}/${cfg}" "${HERE}/ResultsCacheApply.tla" >"${out}" 2>&1 || true
	if grep -q "No error has been found" "${out}"; then
		RESULT="pass"
		echo "PASS ${cfg}"
		return 0
	fi
	if grep -q "is violated" "${out}"; then
		RESULT="violated"
		grep -E 'is violated|^State [0-9]+|^/\\|^Error: The behavior' "${out}" | head -40
		echo "VIOLATED ${cfg} (TLC output: ${out})"
		return 0
	fi
	cat "${out}" >&2
	drift "TLC did not finish for ${cfg}"
}

ensure_jar
check_conformance
echo "conformance: apply reads, omits a forced switch, then keeps the configured switch"

run_tlc correct.cfg
if [[ ${RESULT} != "pass" ]]; then
	drift "correct.cfg fails: an apply that matches the code breaks a cache invariant"
fi

run_tlc send-enabled.cfg
if [[ ${RESULT} != "violated" ]]; then
	drift "send-enabled.cfg passes: the invariant cannot see a PATCH that sends a forced switch"
fi
echo "self-test: sending cacheEnabled under an instance lock is caught"

run_tlc copy-forced.cfg
if [[ ${RESULT} != "violated" ]]; then
	drift "copy-forced.cfg passes: the invariant cannot see a state that copies the forced switch"
fi
echo "self-test: copying the forced switch into Terraform state is caught"
