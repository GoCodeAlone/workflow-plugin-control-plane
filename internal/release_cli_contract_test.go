package internal

import (
	"os"
	"strings"
	"testing"
)

// This is a fixed reviewed workflow source contract, not a general YAML parser.
// Deliberate workflow changes must update these exact independently pinned blocks.
func TestReleaseWorkflowUsesVerifiedWorkflowCLI(t *testing.T) {
	body, err := os.ReadFile("../.github/workflows/release.yml")
	if err != nil {
		t.Fatal(err)
	}
	source := string(body)
	const releaseTagGate = `    env:
      RELEASE_TAG: ${{ github.ref_name }}
    steps:
      - name: Require stable release tag
        shell: bash
        run: |
          set -euo pipefail
          [[ "$GITHUB_REF" == "refs/tags/$RELEASE_TAG" ]]
          [[ "$RELEASE_TAG" =~ ^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$ ]]
`
	const setup = `      - uses: GoCodeAlone/setup-wfctl@2e0915cc52dc050bd004dd2116ee151f5c243de7 # v1.3.0
        with:
          version: v0.98.0
          install-dir: ${{ runner.temp }}/wfctl-bin
          expected-sha256: b0cd172e5e4d1fbdbd7f246e97d558f40d25f25ea5dbf119ee6806af67d49119
          use-cache: 'false'
          skip-update: true
`
	const publishContract = `      - name: Validate plugin contract for publish
        env:
          WFCTL_NO_UPDATE_CHECK: '1'
        shell: bash
        run: |
          set -euo pipefail
          bin="$RUNNER_TEMP/wfctl-bin/wfctl"
          [[ -f "$bin" && ! -L "$bin" && -x "$bin" ]] || exit 1
          printf '%s  %s\n' 'b0cd172e5e4d1fbdbd7f246e97d558f40d25f25ea5dbf119ee6806af67d49119' "$bin" | sha256sum --check --strict
          "$bin" plugin validate-contract --require-contract-kind message --for-publish --tag "$RELEASE_TAG" .
`
	const publishRelease = `      - name: Publish GitHub release
        if: ${{ success() }}
        env:
          GITHUB_TOKEN: ${{ secrets.GITHUB_TOKEN }}
        run: gh release edit "$RELEASE_TAG" --draft=false --repo "$GITHUB_REPOSITORY"
`
	if strings.Count(source, releaseTagGate) != 1 || strings.Count(source, publishRelease) != 1 ||
		strings.Count(source, "${{ github.ref_name }}") != 1 ||
		strings.Contains(source, "${{ github.repository }}") ||
		strings.Count(source, "gh release edit") != 1 ||
		strings.Count(source, setup) != 1 || strings.Count(source, publishContract) != 1 ||
		strings.Count(source, "GoCodeAlone/setup-wfctl@") != 1 ||
		strings.Count(source, "plugin validate-contract") != 1 ||
		!strings.Contains(source, setup+publishContract) {
		t.Fatal("release CLI must use the exact independently reviewed v0.98.0 installer, digest, tag guard, and publish contract")
	}
}
