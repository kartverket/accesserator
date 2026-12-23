# Contributing guides
## Getting started

Accesserator uses [mise](https://mise.jdx.dev/) to install Go (at the version in `go.mod`) and the other tools, and to
run the development tasks. Install mise by following the [getting started guide](https://mise.jdx.dev/getting-started.html),
or run `./scripts/install-mise.sh`, which offers to install it for you. Then trust the project's `mise.toml` and set up
the local Kubernetes cluster (with [kind](https://kind.sigs.k8s.io/)):
```bash
mise trust
mise run setup
```
mise installs the tools the first time a task runs. List the tasks with `mise tasks`, and always run them with
`mise run <task>`: `generate`, `fmt`, `install` and `uninstall` are also built-in mise commands. If you
[activate mise](https://mise.jdx.dev/getting-started.html#activate-mise) in your shell, the tools are also available
directly, including useful extras like `kubectx`, `k9s` and `cloud-provider-kind`.

The local Kubernetes cluster will have the following components installed and configured:
- Istio as service mesh
- Cert-manager to manage TLS certificates for webhook communication
- Skiperator to manage the lifecycle of the workloads deployed in the cluster
- Tokendings to act as an internal token exchange server
- Jwker to manage OAuth2 client registrations for applications that use tokendings
- Mock-OAuth2-Server to mock an external identity provider for testing purposes
- [kro](https://kro.run) with a mock controller, which gives `MaskinportenClient` and `AzureAdApplication` resources a
  secret with dummy credentials, since digdirator and azurerator need real identity providers. See
  [config/local/mock-controller](config/local/mock-controller/kustomization.yaml).

If you use GoLand or IntelliJ, `mise install` (and any task that installs tools) also points the IDE at the
mise-installed Go SDK, see [scripts/setup-ide.sh](scripts/setup-ide.sh).

## Run accesserator locally

### Run on your host machine

In order for accesserator to work properly with OPA, you need to login with docker to be able to fetch OPA bundles from ghcr.io. 
This can be done by running the following command in the terminal:
```bash
docker login ghcr.io
```

To run accesserator with the local cluster, you can press `Run` on the run configuration called `Accesserator` (if you
have the project open in a JetBrains IDE), or run the following command in the terminal:
```bash
mise run dev:run
```
Both prepare the cluster for it with `mise run dev:prepare`, which requires the `kind-accesserator` context to be your
current context. The configuration is read from [config/manager/base/.env](config/manager/base/.env) by
[scripts/local-env.sh](scripts/local-env.sh).

### Run in the local cluster

In order for accesserator to work properly with OPA, it needs credentials to fetch OPA bundles from ghcr.io. Create a
secret with them in the cluster with:
```bash
mise run ghcr-secret:create
```
It uses `GITHUB_ACTOR` and `GITHUB_TOKEN` if set, else the login of the [GitHub CLI](https://cli.github.com/) (`gh`),
else it asks for a username and a personal access token. The token needs the `read:packages` scope (for `gh`, add it
with `gh auth refresh -s read:packages`).

To run accesserator in the local cluster, build and deploy a local image of accesserator to the cluster with:
```bash
mise run deploy
```
Remove it again with `mise run undeploy`.

You can then verify that everything is working correctly by applying the example `SecurityConfig` + Skiperator `Application` from the [examples](examples) folder.

```bash
kubectl apply -f examples/example.yaml
```

## Running tests

> [!IMPORTANT]  
> Some of the Chainsaw tests fetches OCI artifacts from GHCR. In order for this to succeed when running accesserator on your host machine, you need to login with docker to be able to fetch OPA bundles from ghcr.io.
> This can be done with `docker login ghcr.io`. In order for this to succeed when running accesserator in the local cluster, you need to create a secret with `mise run ghcr-secret:create`.

> [!IMPORTANT]  
> The chainsaw test `opa_bundle_verification_private_package` fetches a private GitHub package from GHCR. In order for this test to work you need access to pull this package from GHCR. 
> For it to work in GitHub Actions, the private GitHub package needs to specify kartverket/accesserator as repository which can access the package in GitHub Actions. This is done under "Manage Actions access" in "Package settings" for the private package in GitHub.
> The default GitHub token used in github actions (`${{ secrets.GITHUB_TOKEN }}`) also needs to have access to read packages. This can be done under "Actions" -> "General" -> "Workflow permissions" in the repository settings for the private package in GitHub.

We use [envtest](https://book.kubebuilder.io/reference/envtest) and [Ginko](https://onsi.github.io/ginkgo/) for our unit and integration tests, as well as [chainsaw](https://kyverno.github.io/chainsaw/0.2.3/) for end-to-end testing.

To run the Ginko tests locally, run the following command in the terminal:
```bash
mise run test
```

The end-to-end tests run against accesserator either on your host or deployed to the local cluster. Run all
end-to-end tests, one at a time, with
```bash
mise run chainsaw:test-all
```
or run a single test with
```bash
mise run chainsaw:test-single test/chainsaw/securityconfig/<TEST FOLDER>
```

## Git conventions

### Commit strategy

- Separate features, bug fixes, and refactorings into different commits.
- Each commit should represent one logical change that compiles and passes tests on its own.
- Do not mix refactoring or unrelated changes with feature changes in the same commit.
- Keep changes and their corresponding tests in the same commit.

### Commit messages

- Limit the subject line to 50 characters.
- Capitalize the subject line.
- Use the imperative mood in the subject line.
- Do not end the subject line with a period.
- Separate the subject from the body with a blank line.
- Wrap the body at 72 characters.
- Use the body to explain what and why, not how.

Example:
```
Add secretRef support for Entra ID config

Previously, Entra ID credentials could only be configured via an
inline AzureAdApplication or by referencing an existing one. This
adds a third path: sourcing credentials directly from existing
Kubernetes secrets, mirroring the existing Maskinporten secretRef
behaviour.
```

## Managing dependencies and patching vulnerabilities

### Managing Istio version
Since we depend on the istio.io/api and istio.io/client-go packages, the Istio version installed on the cluster — for
both local development and CI/CD integration tests — is driven by the versions pinned in go.mod. The version of Istio
should match the version running in your production Kubernetes cluster.

### Managing the versions of the local cluster
The versions of Kubernetes, cert-manager, Gateway API and kro are defined in `[vars]` in `mise.toml`, and are used when
running locally and when testing in CI/CD. Versions should match the versions running in your production Kubernetes
cluster. cert-manager and Gateway API must match the versions in Skiperator's `go.mod`.

Skiperator and the prometheus-operator and liberator CRDs it needs are installed from their upstream URLs, listed in
[config/local/skiperator](config/local/skiperator), [config/local/mock-controller](config/local/mock-controller) and
[config/jwker/cluster-resources](config/jwker/cluster-resources/kustomization.yaml).

The Istio and liberator versions follow `istio.io/client-go` and `github.com/nais/liberator` in `go.mod`, so the
local cluster and the CRDs in [hack/crd](hack/crd/schemagen.go) that the envtest tests use match the Go types
accesserator is built against. `mise run generate` (also run by `mise run build` and `mise run test`) sets the
liberator commit in the URLs in `config/local` and `config/jwker` and regenerates the CRDs in `hack/crd/bases`. CI fails if they are not
committed, so run it after bumping these modules, e.g. in Dependabot PRs.

The Skiperator version in the URLs in [config/local/skiperator](config/local/skiperator) is the single source of
truth for Skiperator, which the envtest CRDs follow. Update it, and regenerate the envtest CRDs, with
```bash
mise run skiperator:update [version] [--sync-pins]
```
Without arguments it updates to the latest Skiperator release. Pass a version (without the `v` prefix) to choose it
yourself. The task also takes the prometheus-operator version from Skiperator's `go.mod`. It fails if the cert-manager or Gateway API version in
`mise.toml` differs from Skiperator's, unless `--sync-pins` is given, which updates them in `mise.toml`. Set
`GITHUB_TOKEN` to avoid GitHub API rate limits.

### Managing helper tools
Versions for helper tools like Chainsaw, kubectl, kind and golangci-lint are defined in `[tools]` in `mise.toml`. Go,
istioctl and setup-envtest follow `go.mod`. Versions should be updated either regularly, or as is required when updating
other dependencies.

`mise.lock` pins the downloads of the tools for Linux and macOS. CI fails if it is not up to date, so update it after
changing a version in `mise.toml`, or bumping the go directive, `istio.io/client-go` or
`sigs.k8s.io/controller-runtime` in `go.mod`:
```bash
mise lock --platform linux-x64,linux-arm64,macos-x64,macos-arm64
```

The version of mise itself is pinned as `min_version` in `mise.toml` and `version` of `jdx/mise-action` in the
workflows. Update them together.

### Updating Go version
#### Updating Go version
1. Find a desired stable Go version [on the go.dev website](https://go.dev/dl/#stable)
2. Investigate changes between current and desired version, for instance through [the go release history page](https://go.dev/doc/devel/release),
   or by googling "Go <old_version> to <new_version> migration guide"
3. Update Go version in `go.mod`
4. Perform dependency updates for direct dependencies with `go get -u ./...`
5. Revert any changes made to `github.com/nais/liberator`. Liberator must be updated separately.
6. Run `go mod tidy`
7. Update `mise.lock` (see [Managing helper tools](#managing-helper-tools))

#### Updating Golang base image version
1. Find a Golang docker image [on Docker Hub](https://hub.docker.com/_/golang/tags) corresponding to the Go version you
   updated to previously. As of August 2026, this is called "1.26.6-alpine3.24".
2. Copy the "index digest" (top left), and paste into all relevant dockerfiles:
   3. Dockerfile
   4. Dockerfile.goreleaser

#### Verify linting and tests
1. Run `mise run lint`. This ensures both that the linting is correct, and that the version of `golangci-lint` supports
   the new Go version. If the version of `golangci-lint` does not support the new version of Go, update `golangci-lint`
   in `mise.toml`. If there are linting errors after updating the linter version, solve these either by running
   `mise run lint:fix` or resolving manually
2. Follow guides above to run tests (with `mise run test`) and e2e-tests (with `mise run chainsaw:test-all`), and
   ensure all tests pass
