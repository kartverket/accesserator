# Maskinporten

A `SecurityConfig` can be used to configure the capability of obtaining access tokens from Maskinporten, 
acting as an [API consumer](https://docs.digdir.no/docs/Maskinporten/maskinporten_guide_apikonsument). 

## Configuring Maskinporten with `SecurityConfig`
The maskinporten capability is configured with `SecurityConfig` in one of three ways; specifying the Maskinporten configuration directly in the `SecurityConfig` manifest, 
referencing an existing `MaskinportenClient` resource or referencing a Kubernetes Secret containing the necessary Maskinporten integration secrets.

### 1. Specifying the Maskinporten configuration directly in the `SecurityConfig` manifest
The following `SecurityConfig` configures the Maskinporten capability for a Skiperator application called `app` by specifying the necessary configuration directly in the manifest. 
```yaml
apiVersion: accesserator.kartverket.no/v1alpha
kind: SecurityConfig
metadata:
  name: security-config-app
spec:
  maskinporten:
    enabled: true
    client:
      clientName: app
      scopes:
        consumes:
          - name: demo311834282:write
          - name: demo311834282:read
  applicationRef: app
```

### 2. Referencing an existing `MaskinportenClient` resource
If you have already created a `MaskinportenClient` resource with the necessary configuration and want to reuse it, you can reference it in the `SecurityConfig` manifest as shown below. 
```yaml
apiVersion: accesserator.kartverket.no/v1alpha
kind: SecurityConfig
metadata:
  name: security-config-app
spec:
  maskinporten:
    enabled: true
    clientRef:
      name: existing-maskinporten-client
  applicationRef: app
```

### 3. Refer a Kubernetes Secret containing the Maskinporten integration secrets
If you have the necessary Maskinporten integration secrets stored in a Kubernetes Secret, you can reference it in the `SecurityConfig` manifest as shown below. 
```yaml
apiVersion: accesserator.kartverket.no/v1alpha
kind: SecurityConfig
metadata:
  name: security-config-app
spec:
  maskinporten:
    enabled: true
    secretRef:
      clientID:
        key: CLIENT_ID_KEY
        name: existing-maskinporten-secret
      clientJWK:
        key: CLIENT_JWK_KEY
        name: existing-maskinporten-secret
  applicationRef: app
```

## Obtaining access tokens from Maskinporten with `texas`
After configuring the Maskinporten capability with `SecurityConfig`, you can use the `texas` sidecar to obtain access tokens from Maskinporten.
The following manifest snippet shows how to configure a Skiperator application to have the `texas` sidecar injected.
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

The result is a pod where the main app container can call the API of the `texas` sidecar to obtain an access token from maskinporten.

### Example
[manifests.yaml](manifests.yaml) contains a complete example with a Skiperator application and a `SecurityConfig`.
The Chainsaw test [texas_maskinporten](../../test/chainsaw/securityconfig/texas_maskinporten/chainsaw-test.yaml) shows
how the application obtains an access token from the `texas` sidecar.
