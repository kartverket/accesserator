# Accesserator

Accesserator is a Kubernetes operator that lets users configure security capabilities and 
make them available for [Skiperator](https://github.com/kartverket/skiperator) applications through a custom resource called `SecurityConfig`. 
To make the security capabilities easily available for the pod created by the Skiperator application, accesserator injects and configures different *services*. 
Accesserator currently supports two services; [texas](https://github.com/nais/texas) and [opa](https://www.openpolicyagent.org/).
Texas is a sidecar container that provides an API for applications to request different token-related operations, 
such as retrieval of access tokens, token exchange and token introspection. The API-documentation for the texas sidecar container can be found in [here](https://editor.swagger.io/?url=https://raw.githubusercontent.com/nais/texas/refs/heads/master/doc/openapi-spec.json).
OPA is a policy engine that can be used to enforce fine-grained access control policies for applications.

The injection of *services* is controlled through a pod annotation called `accesserator.kartverket.no/services`, which can be set in the Skiperator `Application` 
through the field `spec.podSettings.annotations`. If the annotation is set to for example `accesserator.kartverket.no/services: texas`, 
accesserator will inject the `texas` sidecar into the application pod and configure it according to the `SecurityConfig` that references the application. 
The accepted fields of `SecurityConfig` can be found in the [CRD reference](https://skip.kartverket.no/docs/tilgangsstyring/api-docs/accesserator-securityconfig).

> [!TIP]
> If you do not want any of the injected accesserator *services*, but you still want accesserator to verify that you have configured a `SercurityConfig` for your application, 
> you can set the annotation `accesserator.kartverket.no/verify-securityconfig: true`. This will make accesserator verify that you have ONE `SecurityConfig` for your application, 
> and deny the pod creation if this is not the case.

## 🔧 Examples
In the [examples](examples/) directory, you can find examples on how to configure different security capabilities with accesserator.

## 🧪 Local development

Refer to [CONTRIBUTING.md](CONTRIBUTING.md) for instructions on how to run and test accesserator locally.