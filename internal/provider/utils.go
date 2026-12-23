// Copyright 2023 Ubie, inc.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      https://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package provider

import (
	"context"
	"embed"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

//go:embed docs/**/*.md
var embeddedDocs embed.FS

const (
	integrationTestModeEnvVar  = "TF_ACC"
	lightdashApiKeyEnvVar      = "LIGHTDASH_API_KEY" // #nosec G101
	lightdashProjectUuidEnvVar = "LIGHTDASH_PROJECT" // #nosec G101
	lightdashUrlEnvVar         = "LIGHTDASH_URL"
)

func isIntegrationTestMode() bool {
	// If the environment variable is set to 1, then we are in test mode
	test_mode := os.Getenv(integrationTestModeEnvVar)
	return test_mode == "1"
}

func getLightdashApiKey() (*string, error) {
	// If the environment variable is set to 1, then we are in test mode
	api_key := strings.TrimSpace(os.Getenv(lightdashApiKeyEnvVar))
	if api_key == "" {
		return nil, fmt.Errorf("LIGHTDASH_API_KEY environment variable is not set")
	}
	return &api_key, nil
}

func getLightdashProjectUuid() (*string, error) {
	// If the environment variable is set to 1, then we are in test mode
	projectUuid := strings.TrimSpace(os.Getenv(lightdashProjectUuidEnvVar))
	if projectUuid == "" {
		return nil, fmt.Errorf("LIGHTDASH_PROJECT environment variable is not set")
	}
	return &projectUuid, nil
}

func getLightdashUrl() (*string, error) {
	// If the environment variable is set to 1, then we are in test mode
	url := strings.TrimSpace(os.Getenv(lightdashUrlEnvVar))
	if url == "" {
		return nil, fmt.Errorf("LIGHTDASH_URL environment variable is not set")
	}
	return &url, nil
}

func extractStrings(input, pattern string) ([]string, error) {
	// Compile the regular expression
	regex, err := regexp.Compile(pattern)
	if err != nil {
		return nil, err
	}

	// Find the matches in the input string
	matches := regex.FindStringSubmatch(input)
	if len(matches) == 0 {
		return nil, fmt.Errorf("no matches found for the given pattern")
	}

	// Extract the captured groups
	groups := matches[1:]

	return groups, nil
}

// Get the path to the acc_tests directory relative to the current file.
func getPathToAccTests() (string, error) {
	_, filename, _, ok := runtime.Caller(0)
	if !ok {
		return "", fmt.Errorf("failed to get current file path")
	}

	// Get the directory of the current file (utils.go)
	currentDir := path.Dir(filename)

	// Navigate up two directories (internal/provider -> internal -> .) and then down into acc_tests
	accTestsPath := path.Join(currentDir, "acc_tests")

	// Check if the directory exists
	if _, err := os.Stat(accTestsPath); os.IsNotExist(err) {
		return "", fmt.Errorf("acc_tests directory does not exist at %s", accTestsPath)
	}
	return accTestsPath, nil
}

// Get the path to an acc_test resource
func getPathToAccTestResource(elements []string) (string, error) {
	pathToAccTests, err := getPathToAccTests()
	if err != nil {
		return "", err
	}

	// Combine the base path with the elements from the slice
	// Use path.Join to construct the path safely
	allElements := append([]string{pathToAccTests}, elements...)
	accTestResourcePath := path.Join(allElements...)

	// Add a security check: ensure the constructed path is within the acc_tests directory
	// Use filepath.Clean to normalize paths before comparison
	cleanedAccTestsPath := path.Clean(pathToAccTests)
	cleanedResourcePath := path.Clean(accTestResourcePath)

	// Check if the cleaned resource path is a sub-path of the cleaned acc_tests path
	// This prevents path traversal attacks using '..'
	if !strings.HasPrefix(cleanedResourcePath, cleanedAccTestsPath) {
		return "", fmt.Errorf("attempted to access file outside acc_tests directory: %s", accTestResourcePath)
	}

	// Also check that the constructed path actually exists
	if _, err := os.Stat(accTestResourcePath); os.IsNotExist(err) {
		return "", fmt.Errorf("acc_tests resource does not exist at %s", accTestResourcePath)
	}
	return accTestResourcePath, nil
}

func ReadAccTestResource(elements []string) (string, error) {
	path, err := getPathToAccTestResource(elements)
	if err != nil {
		return "", err
	}
	resource, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return "", err
	}
	return string(resource), nil
}

// Create a provider config string
func getProviderConfig() (string, error) {
	// Get the Lightdash URL
	lightdashUrl, err := getLightdashUrl()
	if err != nil {
		return "", err
	}
	// Get the Lightdash API key
	lightdashApiKey, err := getLightdashApiKey()
	if err != nil {
		return "", err
	}
	lightdashProjectUuid, err := getLightdashProjectUuid()
	if err != nil {
		return "", err
	}

	// Create the provider config string
	providerConfig := fmt.Sprintf(`
provider "lightdash" {
	host  = "%s"
	token = "%s"
}

data "lightdash_project" "test" {
	project_uuid = "%s"
}
`, *lightdashUrl, *lightdashApiKey, *lightdashProjectUuid)
	return providerConfig, nil
}

// Subtract list2 from list1
func subtractStringList(list1, list2 []string) []string {
	// Create a frequency map of the second list
	list2Map := make(map[string]int)
	for _, item := range list2 {
		list2Map[item]++
	}

	result := []string{}
	// Iterate through the first list and add items if their count in list2Map is zero or less
	for _, item := range list1 {
		if list2Map[item] > 0 {
			list2Map[item]--
		} else {
			result = append(result, item)
		}
	}

	// Sort the result
	sort.Strings(result)

	return result
}

// readMarkdownDescription reads the content of a markdown file from the embedded filesystem.
// The filename parameter should be in the format "internal/provider/docs/..." or "docs/..."
func readMarkdownDescription(ctx context.Context, filename string) (string, error) {
	// Extract the path relative to the 'internal/provider/' prefix
	relativePathInProvider := strings.TrimPrefix(filename, "internal/provider/")

	// If the path doesn't start with "docs/", the TrimPrefix didn't do anything,
	// meaning the input didn't have the "internal/provider/" prefix.
	// In that case, use the filename as-is (for backward compatibility).
	if !strings.HasPrefix(relativePathInProvider, "docs/") && strings.HasPrefix(filename, "docs/") {
		relativePathInProvider = filename
	}

	tflog.Debug(ctx, fmt.Sprintf("Attempting to read embedded markdown file: %s (original filename: %s)", relativePathInProvider, filename))

	// Read from the embedded filesystem
	content, err := embeddedDocs.ReadFile(relativePathInProvider)
	if err != nil {
		// Log the error with the path that failed
		tflog.Error(ctx, fmt.Sprintf("Error reading embedded markdown file %s: %s", relativePathInProvider, err.Error()))
		return "", fmt.Errorf("failed to read markdown file %s (tried embedded path: %s): %w", filename, relativePathInProvider, err)
	}

	return string(content), nil
}

func stringSetToStringSlice(ctx context.Context, set types.Set) ([]string, diag.Diagnostics) {
	var values []types.String
	diags := set.ElementsAs(ctx, &values, false)
	if diags.HasError() {
		return nil, diags
	}

	result := make([]string, len(values))
	for i, value := range values {
		result[i] = value.ValueString()
	}
	return result, diags
}

func stringSliceToStringSet(ctx context.Context, values []string) (types.Set, diag.Diagnostics) {
	elems := make([]attr.Value, len(values))
	for i, value := range values {
		elems[i] = types.StringValue(value)
	}
	return types.SetValueFrom(ctx, types.StringType, elems)
}

func stringSliceToStringList(ctx context.Context, values []string) (types.List, diag.Diagnostics) {
	elems := make([]attr.Value, len(values))
	for i, value := range values {
		elems[i] = types.StringValue(value)
	}
	return types.ListValueFrom(ctx, types.StringType, elems)
}

// knownStrings returns the values of a set whose elements are all known.
func knownStrings(set types.Set) ([]string, bool) {
	if set.IsNull() || set.IsUnknown() {
		return nil, false
	}
	values := make([]string, 0, len(set.Elements()))
	for _, element := range set.Elements() {
		value, ok := element.(types.String)
		if !ok || value.IsUnknown() || value.IsNull() {
			return nil, false
		}
		values = append(values, value.ValueString())
	}
	return values, true
}

// isKnownEmptySet reports whether set is a known set with no elements.
func isKnownEmptySet(set types.Set) bool {
	return !set.IsNull() && !set.IsUnknown() && len(set.Elements()) == 0
}

// hasNullElement reports whether a known set contains a null element.
func hasNullElement(set types.Set) bool {
	if set.IsNull() || set.IsUnknown() {
		return false
	}
	for _, element := range set.Elements() {
		if element.IsNull() {
			return true
		}
	}
	return false
}

// findDuplicateStrings returns values that appear more than once, in first-seen order.
func findDuplicateStrings(values []string) []string {
	seen := make(map[string]int, len(values))
	duplicates := make([]string, 0)
	for _, value := range values {
		seen[value]++
		if seen[value] == 2 {
			duplicates = append(duplicates, value)
		}
	}
	return duplicates
}

// uniqueStrings returns values with duplicates removed, in first-seen order.
func uniqueStrings(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	unique := make([]string, 0, len(values))
	for _, value := range values {
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		unique = append(unique, value)
	}
	return unique
}
