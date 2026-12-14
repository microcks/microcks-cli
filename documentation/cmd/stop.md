## `microcks stop` – Stop a Local Microcks Instance
Stops the local Microcks instance associated with `--microcks-context`, or with the current context if the flag is omitted. Cleans up the stopped instance's config if `--rm` was used during start.

### Usage
```bash
microcks stop [--microcks-context <context>]
```

### Examples
```bash
# Stop the running instance linked to the current context
microcks stop

# Stop a local instance in another context
microcks stop --microcks-context http://localhost:8586
```

### Options Inherited from Parent Commands
| Flag                     | Description                                 |
| ------------------------ | ------------------------------------------- |
| `--config`               | Path to Microcks config file                |
| `--microcks-context`     | Name of the Microcks context to use         |
| `--verbose`              | Produce dumps of HTTP exchanges             |
| `--insecure-tls`         | Allow insecure HTTPS connections            |
| `--caCerts`              | Comma-separated paths of CA cert files      |
| `--keycloakClientId`     | Keycloak Realm Service Account ClientId     |
| `--keycloakClientSecret` | Keycloak Realm Service Account ClientSecret |
| `--microcksURL`          | Microcks API URL                            |
