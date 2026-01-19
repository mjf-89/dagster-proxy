# specs.md — Dagster OSS AuthN/AuthZ Proxy (OIDC + Code-Location Authorization)

## 1. Purpose

Implement a reverse proxy in front of the Dagster OSS webserver that adds:

- **Authentication (AuthN)** via OAuth2/OIDC Authorization Code flow.
- **Session management** via signed **JWT cookies**.
- **Authorization (AuthZ)** based on **roles per user per code location**.
- **GraphQL-aware enforcement** with two modes:
  - **BLOCK**: requests that target a **single code location** are allowed or denied **before** forwarding.
  - **FILTER**: requests that involve **multiple code locations** are forwarded and the **response is filtered**.

The Dagster GraphQL schema evolves across versions, so all behavior is driven by a **versioned adapter config**.

---

## 2. High-level Architecture

### Components
1. **Reverse proxy**
   - Proxies UI assets and GraphQL endpoint.
   - Handles `/auth/login`, `/auth/callback`, `/auth/logout`.

2. **OIDC AuthN**
   - Authorization Code flow.
   - Validate ID token (issuer, audience, signature, nonce).
   - Extract username.
   - Issue session JWT cookie.

3. **GraphQL enforcement pipeline**
   - Parse request JSON.
   - Parse GraphQL document.
   - Canonicalize (expand fragments, resolve aliases).
   - Match adapter rule by root field.
   - Enforce:
     - **BLOCK**: extract one code location from request args → allow/deny.
     - **FILTER**: ensure discriminator field is selected (inject if needed) → forward → filter response → strip injected fields.

4. **Indirection mapping cache**
   - Resolves objects that do not directly expose code location (e.g. assets, runs).
   - Adapter defines mapping queries and extraction paths.

---

## 3. Security Requirements

- Unauthenticated access to UI and `/graphql` is denied.
- Cookies: `HttpOnly`, `Secure`, `SameSite=Lax` (default).
- Session JWT: signed, expiring.
- OIDC: validate issuer/audience/signature, `state`, `nonce`.
- Limits: request body size, AST depth/nodes.
- Default-deny:
  - If no adapter rule matches → DENY.
  - If code location cannot be determined in BLOCK mode → DENY.
- Introspection queries: deny by default unless explicitly allowed.

---

## 4. HTTP Endpoints

### Auth endpoints
- `GET /auth/login` → start OIDC flow.
- `GET /auth/callback` → exchange code, set cookie, redirect `/`.
- `POST /auth/logout` → clear cookie.

### Proxied endpoints
- `GET /` and static assets → redirect to login if unauthenticated.
- `POST /graphql`:
  - 401 if unauthenticated.
  - Otherwise apply GraphQL AuthZ pipeline.

---

## 5. Roles & Permissions

Roles are assigned **per user per code location**.

Example:
```yaml
authorization:
  assignments:
    - user: "alice"
      locations:
        "ml-prod": "ADMIN"
        "ml-dev": "EDITOR"
    - user: "bob"
      locations:
        "ml-dev": "VIEWER"
````

Permissions are explicit (not inferred from schema):

* `read:*`
* `write:launchRuns`
* `write:terminateRuns`
* `write:materialize`
* `*` (admin)

---

## 6. GraphQL Canonicalization

Canonicalization ensures stable matching across aliases and fragments.

Requirements:

* Parse AST.
* Select operation (use `operationName` if present; reject multiple unnamed ops).
* Expand fragments (named + inline).
* Resolve aliases to canonical field names.
* Enforce limits (depth, nodes, size).

Canonical output must allow:

* reading the **root field** (first-level field),
* traversing selections at configured paths.

---

## 7. Adapter Concept

Adapters encode **what to do for each GraphQL root field**.
There are only **two modes**:

* **BLOCK**: single code location → allow/deny pre-flight.
* **FILTER**: multiple code locations → forward, then filter response.

Adapters provide:

* which root field to match,
* which permission is required,
* how to obtain code location(s) via **paths**,
* optional indirection maps.

---

## 8. Adapter File Format

### Selection

Main config selects one adapter by id (or fingerprint). Load `adapters/<id>.yaml`.

### Schema

```yaml
adapter_id: "dagster_1_x"

defaults:
  on_no_rule_match: "DENY"
  on_location_missing: "DENY"

rules:
  # BLOCK: extract one code location from request arguments
  - name: "LaunchRun"
    mode: "BLOCK"
    root_field: "launchPipelineExecution"
    permission: "write:launchRuns"
    location_path: "args.launchPipelineExecution.executionParams.selector.repositoryLocationName"

  # FILTER: list of repositories across locations
  - name: "WorkspaceRepositories"
    mode: "FILTER"
    root_field: "workspaceOrError"
    permission: "read:*"
    list_anchor: "ast.workspaceOrError.repositories"
    discriminator_path: "location.name"

  # FILTER: list of locations (element itself is the location)
  - name: "WorkspaceLocations"
    mode: "FILTER"
    root_field: "workspaceOrError"
    permission: "read:*"
    list_anchor: "ast.workspaceOrError.locationEntries"
    discriminator_path: "name"

  # BLOCK with indirection
  - name: "AssetDetails"
    mode: "BLOCK"
    root_field: "assetOrError"
    permission: "read:*"
    location_path: "args.assetOrError.assetKey"
    via_indirection: "ASSET_KEY_TO_LOCATION"

indirection_maps:
  - name: "ASSET_KEY_TO_LOCATION"
    ttl_seconds: 300
    query: |
      query AssetLocations {
        assetsOrError {
          ... on AssetConnection {
            nodes {
              assetKey { path }
              repository { location { name } }
            }
          }
        }
      }
    key_from_response: "resp.data.assetsOrError.nodes[*].assetKey.path"
    value_from_response: "resp.data.assetsOrError.nodes[*].repository.location.name"
```

### Path roots

* `args.` → materialized argument tree (inline args + variables merged).
* `ast.` → GraphQL selection tree (for injection and anchoring).
* `resp.` → JSON response.

---

## 9. Enforcement Algorithms

### Common

1. Authenticate session → get `username`.
2. Parse request JSON (`query`, `variables`, `operationName`).
3. Parse GraphQL → AST.
4. Canonicalize AST.
5. Determine `root_field` (deny if multiple root fields).

### Rule match

* Find first rule where `rule.root_field == root_field`.
* If none → DENY.

### BLOCK mode

1. Build argument tree (`args`) by resolving variables.
2. Evaluate `location_path` to get `codeLocationName`.
3. If missing:

   * If `via_indirection` set → resolve via map.
   * Else → DENY.
4. Check `(username, codeLocationName)` against role permissions.
5. If allowed → forward request unchanged.
6. If denied → return `403` GraphQL error.

### FILTER mode

1. Ensure user has at least one allowed code location for `permission`.
2. Ensure discriminator selection exists:

   * Traverse AST to `list_anchor`.
   * If `discriminator_path` not selected → inject it.
3. Forward (possibly modified) request upstream.
4. Parse upstream JSON response.
5. Locate list corresponding to `list_anchor` (map `ast.` → `resp.data.`).
6. For each element:

   * Read discriminator via `discriminator_path`.
   * Keep element only if allowed.
7. Strip injected discriminator fields if they were not originally requested.
8. Return filtered response.

---

## 10. Indirection Maps

* TTL cache with max size.
* Singleflight refresh.
* Adapter defines:

  * GraphQL query,
  * key and value extraction paths.

---

## 11. Errors & Logging

* Unauthorized:

  * UI → redirect to `/auth/login`.
  * `/graphql` → `401` (unauth) or `403` (forbidden) GraphQL-style error.
* Audit logging (optional):

  * username
  * root_field
  * rule name
  * mode (BLOCK/FILTER)
  * decision
  * code locations involved
* Never log tokens or cookies.

---

## 12. Testing

### Unit

* OIDC callback validation (mock).
* JWT issuance/validation.
* Canonicalization (aliases, fragments).
* Argument tree materialization.
* Injection + stripping correctness.
* Response filtering correctness.

### Golden (per adapter)

* Input query → matched rule.
* Expected injected query (if any).
* Sample upstream response → expected filtered output.

### Integration

* Proxy + Dagster container.
* Validate:

  * login flow,
  * blocked mutation,
  * filtered workspace queries,
  * indirection map refresh.

---

## 13. Deliverables

* Proxy service source code.
* `config.yaml.example`.
* `adapters/<adapter_id>.yaml.example`.
* README with:

  * setup,
  * OIDC configuration,
  * adding/updating adapters.
