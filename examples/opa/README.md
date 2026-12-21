# Open Policy Agent (OPA)

A `SecurityConfig` can be used to configure the capability of setting up a fine-grained authorization server with Open Policy Agent (OPA) and policies written in OPA policy language [rego](https://www.openpolicyagent.org/docs/policy-language).
This allows you to define and maintain a custom authorization scheme independently of your application code, and leverage the powerful policy evaluation capabilities of OPA to make authorization decisions for your applications.

## Configuring OPA with `SecurityConfig`
The OPA capability is configured with `SecurityConfig` through the `opa` field, where you can specify the URL to one or more
OPA bundles used for authorization and the port that the OPA server should listen on. 

To verify the provenance of an OPA bundle, configure spec.opa.bundleUrls[*].verification. This assumes the bundle was built 
and signed using GitHub Actions with keyless Cosign signing, and that the signature is stored as an OCI 1.1 referrer. 
When configured, the verification checks that the bundle was built in the expected GitHub repository, by the expected workflow, 
and from the expected Git reference.

> [!TIP]
> An OPA bundle is a collection of OPA policies and data that are compiled together into a single `tar.gz` file.
> The bundle can then be loaded into an OPA server, which will evaluate the policies and data in the bundle to make authorization decisions.
> You can read more about OPA bundles in the [OPA documentation](https://www.openpolicyagent.org/docs/management-bundles).

The following `SecurityConfig` configures the OPA capability for a Skiperator application called `app`.
It specifies the URL to an OPA bundle containing policies and data for authorization.

```yaml
apiVersion: accesserator.kartverket.no/v1alpha
kind: SecurityConfig
metadata:
  name: security-config
  namespace: opa-example
spec:
  opa:
    enabled: true
    bundleUrls:
      - name: test-bundle
        url: ghcr.io/kartverket/accesserator/opa-bundle:opa-pre-request-evaluation
        verification:
          source:
            repository: kartverket/accesserator
            workflow: .github/workflows/build-and-push-opa-bundle.yml
            ref: refs/pull/133/merge
    requestPolicy:
      enabled: true
      failureMode: DENY
      endpoint: /v1/data/request/authz/allow
  applicationRef: app
```

> [!TIP]
> When referencing bundles from a container registry, the name field is required and must be unique for each bundle.
> The name is used by accesserator to identify the bundle and configure the OPA server accordingly.
> This way, you can update the bundle by simply pushing a new version to the container registry and
> updating the `SecurityConfig` with the new URL, without having to change your application code or redeploy your application.

## Perform authorization checks with `opa`
The above `SecurityConfig` will configure the OPA capability for the Skiperator application `app`, but to actually perform authorization checks with OPA, you need to make calls to the OPA server API from your application code.
The OPA server API can be made available to your application as a sidecar container in the same pod by configuring the pod annotation `accesserator.kartverket.no/services: "opa"`.
This will make accesserator inject the OPA server as a sidecar container in the application pod and configure it according to the `SecurityConfig` referencing the application.

```yaml
apiVersion: skiperator.kartverket.no/v1alpha1
kind: Application
metadata:
  name: app
spec:
  image: image
  port: 8080
  podSettings:
    annotations:
      accesserator.kartverket.no/services: "opa"
```

The result is a pod where the main app container can call the API of the `opa` sidecar to perform authorization checks based on the policies and data in the OPA bundle specified in the `SecurityConfig`.

### Example
[manifests.yaml](manifests.yaml) contains a complete example with a Skiperator application and a `SecurityConfig`. The
Chainsaw test [opa_api_call_and_hot_reload](../../test/chainsaw/securityconfig/opa_api_call_and_hot_reload/chainsaw-test.yaml)
shows how the application performs authorization checks by calling the API of the `opa` sidecar, using the OPA bundle
built from [.opa/authz](../../.opa/authz/authz.rego). That policy allows access (i.e. returns `{"result":true}`) if
`input.password` is `accesserator`.

## Evaluating requests with `spec.opa.requestPolicy`
With `spec.opa.requestPolicy` enabled, OPA evaluates a policy before a request reaches the application, and denies or
forwards the request. The policy used in the example above can be viewed in
[.opa/request/authz/authz.rego](../../.opa/request/authz/authz.rego). It denies access to `/api/admin` and enriches
the request with the header `x-touched-by-opa: true`. The Chainsaw test
[opa_pre_request_policy](../../test/chainsaw/securityconfig/opa_pre_request_policy/chainsaw-test.yaml) shows it in
action.
