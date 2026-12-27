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
      GOTOOLCHAIN: local
    steps:
      - name: Require stable release tag
        shell: bash
        run: |
          set -euo pipefail
          test "$GITHUB_REPOSITORY" = GoCodeAlone/workflow-plugin-control-plane
          test "$GITHUB_EVENT_NAME" = push
          test "$GITHUB_RUN_ATTEMPT" = 1
          [[ "$GITHUB_SHA" =~ ^[0-9a-f]{40}$ ]]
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
	const receiptUpload = `      - name: Upload exact draft custody receipt
        uses: actions/upload-artifact@043fb46d1a93c77aae656e7c1c64a875d1fc6a0a # v7.0.1
        with:
          name: cp-draft-receipt-${{ github.run_id }}-${{ github.run_attempt }}
          path: ${{ runner.temp }}/cp-draft-receipt-${{ github.run_id }}-${{ github.run_attempt }}/
          if-no-files-found: error
          retention-days: 3
`
	if strings.Count(source, releaseTagGate) != 1 || strings.Count(source, receiptUpload) != 1 ||
		strings.Count(source, "${{ github.ref_name }}") != 1 ||
		strings.Contains(source, "${{ github.repository }}") ||
		strings.Contains(source, "gh release edit") || strings.Contains(source, "--method PATCH") ||
		strings.Count(source, setup) != 1 || strings.Count(source, publishContract) != 1 ||
		strings.Count(source, "GoCodeAlone/setup-wfctl@") != 1 ||
		strings.Count(source, "plugin validate-contract") != 2 ||
		!strings.Contains(source, setup+publishContract) {
		t.Fatal("release CLI must use the exact independently reviewed v0.98.0 installer, digest, tag guard, and publish contract")
	}
}

// Production compiler is patched without moving the historical module floor.
func TestReleaseCompilerQualificationLanes(t *testing.T) {
	for _, path := range []string{"release.yml", "release-candidate.yml", "ci.yml"} {
		t.Run(path, func(t *testing.T) {
			body, err := os.ReadFile("../.github/workflows/" + path)
			if err != nil {
				t.Fatal(err)
			}
			source := string(body)
			if strings.Count(source, "go-version: '1.27.5'") != 1 || strings.Count(source, `test "$(go env GOVERSION)" = go1.27.5`) != 1 || strings.Count(source, "GOTOOLCHAIN: local") != 1 ||
				!strings.Contains(source, "actions/setup-go@924ae3a1cded613372ab5595356fb5720e22ba16") {
				t.Fatal("expected exact patched compiler lane")
			}
			if path == "ci.yml" {
				if !strings.Contains(source, "  test:\n") || !strings.Contains(source, "  test-patched:\n") || strings.Count(source, "go-version-file: go.mod") != 3 {
					t.Fatal("historic compatibility lanes changed")
				}
			} else if !strings.Contains(source, "goreleaser/goreleaser-action@a4f02ab5355a589de60d917a659ce617ed19b3de") || strings.Count(source, "version: 'v2.20.7'") != 1 {
				t.Fatal("expected exact previously qualified GoReleaser")
			}
		})
	}
}
