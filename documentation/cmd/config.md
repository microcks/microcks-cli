## `microcks config show` – Show the active context

Displays the current context resolved from the local Microcks configuration.
The command shows the server URL, TLS setting, token presence, and linked local
instance name without printing token values.

### Usage

```bash
microcks config show [flags]
```

### Examples

```bash
microcks config show
microcks config show --output json
```

JSON output contains `currentContext`, `server`, `insecureTLS`,
`authTokenPresent`, `refreshTokenPresent`, and `instance` when a local instance
is linked.

### Options

| Flag | Description |
| --- | --- |
| `--output` | Output format: `text` or `json` |

### Options Inherited from Parent Commands

| Flag | Description |
| --- | --- |
| `--config` | Path to Microcks config file |
| `--microcks-context` | Name of the Microcks context to use |
| `--verbose` | Produce dumps of HTTP exchanges |
| `--insecure-tls` | Allow insecure HTTPS connections |
| `--caCerts` | Comma-separated paths of CA cert files |
| `--keycloakClientId` | Keycloak Realm Service Account ClientId |
| `--keycloakClientSecret` | Keycloak Realm Service Account ClientSecret |
| `--microcksURL` | Microcks API URL |
