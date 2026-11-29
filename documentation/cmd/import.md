## `microcks import` – Import API Artifacts into Microcks
Uploads one or more API spec files (e.g., OpenAPI, AsyncAPI, Postman) to the Microcks server and optionally watches them for changes.

### Usage
```bash
microcks import <specFile1[:main]>,<specFile2[:main]> [flags]
```

### Examples
```bash
# Import a single artifact (marked as main)
microcks import ./api.yaml

# Specify mainArtifact flag for each file
microcks import ./api.yaml:false,./schema.json:true

# Import and watch file for changes
microcks import ./api.yaml --watch

# Watch using a context from a custom configuration
microcks --config ./dev.yml --microcks-context team import ./api.yaml --watch

# Import specification to microcks without first running `microcks login`
microcks import ./api.yaml \
    --microcksURL <microcks-url> \ 
    --keycloakClientId <client-id> \
    --keycloakClientSecret <client-secret> 

# Import specification to microcks running without authentication (ie. local uber instance typically)
microcks import ./api.yaml --microcksURL <microcks-url>
```

### Options
| Flag        | Description                                         |
| ----------- | --------------------------------------------------- |
| `-h, --help`| help for import                                     |
| `--watch`   | Watch the file(s) and auto-reimport them on changes |
| `--output`  | Output format: `text` or `json` (`json` cannot be combined with `--watch`) |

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

When importing through a saved context, watch mode records the absolute config
path and reuses it for subsequent imports, including after restarting the
standalone watcher. A missing recorded config causes an error.

Each watched file has one associated config. Registering it with a different
config replaces its previous context association. Older watch entries without a
config path retain their default-config behavior; rerun `import --watch` with the
desired `--config` to update them.
