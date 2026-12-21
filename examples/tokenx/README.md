# Token Exchange

A `SecurityConfig` can be used to configure the capability of performing token exchange. 
Token exchange is where an application can exchange an access token issued for one audience, with an access token that is destined for another audience, while preserving the user context. 
This is useful in scenarios where you have multiple applications that need to call each other on behalf of the end user, and you want to avoid the end user having to obtain and manage multiple access tokens for different applications. 
It is also useful in scenarios where you want to limit the scope of the access token that is used to call a downstream application, by exchanging it for a token that has a more limited scope.

## Configuring token exchange with `SecurityConfig`
The following `SecurityConfig` configures the token exchange capability for a Skiperator application called `app`.

```yaml
apiVersion: accesserator.kartverket.no/v1alpha
kind: SecurityConfig
metadata:
  name: security-config-app
spec:
  tokenx:
    enabled: true
    accessPolicy:
      inheritInboundRules: true
  applicationRef: app
```

## Exchange tokens with `texas`
You can use `texas` to perform the token exchange. The following manifest snippet shows how to configure a Skiperator application to have the `texas` sidecar injected. 
The sidecar will be configured given the `SecurityConfig` referencing the application.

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
      accesserator.kartverket.no/services: "texas"
```

The result is a pod where the main app container can call the API of the `texas` sidecar to perform token exchange.

### Example
[manifests.yaml](manifests.yaml) contains a complete example with two Skiperator applications, where `app` uses the
`texas` sidecar to exchange tokens for accessing `another-app` on behalf of the end user. The Chainsaw test
[texas_tokenx](../../test/chainsaw/securityconfig/texas_tokenx/chainsaw-test.yaml) shows how the application exchanges
a token with the `texas` sidecar.
