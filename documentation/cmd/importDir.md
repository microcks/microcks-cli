# ImportDir Command

The `import-dir` command in Microcks CLI is used to import multiple API specification artifacts from a directory into a Microcks server.

📝 Description

The `import-dir` command provides a convenient way to bulk import API specifications from a local directory. It automatically scans for supported file types and imports them into Microcks.
This is particularly useful for CI/CD pipelines, bulk operations, and managing large collections of API specifications.

📌 Usage
```bash
microcks import-dir <directory-path> [flags]
```

Arguments
- `<directory-path>`: Path to the directory containing API specification files

| Flag                    | Type    | Required | Description                                                                 |
|-------------------------|---------|----------|-----------------------------------------------------------------------------|
| `--recursive`           | bool    | ❌        | Scan subdirectories recursively (default false)                            |
| `--pattern`             | string  | ❌        | File pattern to match (e.g., '*.yaml', 'openapi.*')                       |
| `--verbose`             | bool    | ❌        | Show detailed progress during import                                       |

🧪 Examples

- Basic Directory Import
```bash
microcks import-dir ./api-specs
```

- Recursive Import with Verbose Output
```bash
microcks import-dir ./api-specs --recursive --verbose
```

- Import Only YAML Files
```bash
microcks import-dir ./api-specs --pattern "*.yaml"
```

- Import OpenAPI Files Recursively
```bash
microcks import-dir ./api-specs --recursive --pattern "openapi.*"
```

- Import specification to microcks without first running `microcks login`
```bash
microcks import-dir ./api-spec \
    --microcksURL <microcks-url> \ 
    --keycloakClientId <client-id> \
    --keycloakClientSecret <client-secret> 
```

- Import specification to microcks running without authentication (ie. local uber instance typically)
```bash
microcks import-dir ./api-spec --microcksURL <microcks-url>
```

📋 Supported File Types

The command automatically detects and imports the following file types:
- `.yaml` / `.yml` - OpenAPI, AsyncAPI, and other YAML-based specifications
- `.json` - OpenAPI, AsyncAPI, Postman collections, and other JSON-based specifications  
- `.xml` - SOAP WSDL and other XML-based specifications

🔍 File Type Detection

The command reads each file to decide whether it is a primary or a secondary artifact. Primary artifacts are imported first, so secondary artifacts can complete the services they define.

- Files with a top level `openapi`, `swagger` or `asyncapi` key are primary
- Microcks `APIExamples` and `APIMetadata` files (`apiVersion: mocks.microcks.io/...`) are secondary
- Postman collections are primary, unless they complete a service defined in the same import:
  - A collection is secondary when an OpenAPI, Swagger or AsyncAPI file in the directory has the same name and version (`info.title` and `info.version`)
  - The collection name is `info.name`; its version comes from `info.version`, or from `version=x.y` in `info.description`
  - A collection with no version, or one imported next to a primary file whose service cannot be read (for example a SoapUI project), stays secondary
- Other files fall back to their filename:
  - Files containing "openapi" or "swagger" in the filename are marked as primary
  - Files containing "postman", "collection", "metadata" or "examples" in the filename are marked as secondary
  - All other files default to primary

> A Postman collection that completes a service imported earlier, outside this directory, is now imported as primary. Import it with `microcks import <file>:false` to keep it secondary.

📊 Output

The command provides:
- Progress reporting showing which files are being imported
- Success/failure status for each file
- Summary of total files found and successfully imported
- Detailed error messages for failed imports

💡 Use Cases

- **CI/CD Pipelines**: Automatically import API specs during build processes
- **Bulk Operations**: Import large collections of API specifications
- **Development Workflows**: Import specs from development directories
- **Testing**: Import test specifications for validation

🔧 Integration

This command integrates with the existing Microcks CLI context system and authentication, making it compatible with all existing workflows and configurations. 