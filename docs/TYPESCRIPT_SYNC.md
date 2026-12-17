# TypeScript upstream synchronization

The fork `dfc-coder/TypeScript` has two distinct branches:

- `main`: an exact, fast-forward-only mirror of Microsoft TypeScript.
- `dou-integration`: Microsoft's compiler plus the Dou bridge.

The workflow in Dou runs daily at 06:17 UTC, or manually. It checks that the mirror has not
diverged, fast-forwards it, and creates a deterministic integration candidate from the
current integration and upstream SHAs. Conflicts or unexpected history stop the run;
there is no force push. A read-only manual run (default) only validates an existing candidate.

A separate runner checks the exact candidate against an immutable revision of
`research/embed-native-typescript-frontend`, using the Go version requested by the candidate.
It receives no fork write token. Only a passing build, frontend tests, baseline, tagged tests,
vet, and race run permits a draft PR into `dou-integration`. Neither that branch nor Dou's
compiler pin is automatically advanced. Review the PR and update Dou's pin separately.
Merge the integration PR with a merge commit (not squash/rebase, which would lose upstream
ancestry). Old candidates remain available for inspection.

## Activate

1. Merge the automation workflow into Dou's default branch.
2. Create a fine-grained GitHub personal access token scoped only to `dfc-coder/TypeScript`:
   Contents: read and write; Pull requests: read and write; Metadata: read.
   If GitHub rejects updates involving upstream workflow files, grant Actions workflow
   editing permission (Workflows: read and write) to this fork only.
3. Save the token as the repository Actions secret `TYPESCRIPT_SYNC_TOKEN` in Dou, never
   in a commit or plaintext log. Rotate it before expiry.
4. In Actions, open TypeScript upstream sync and run with apply enabled on main.
   Check the job results before reviewing the draft PR.

The regular CI and package workflows use Node 24-based GitHub Actions versions; Node 22
remains the intentional reference runtime for JavaScript differential tests.
