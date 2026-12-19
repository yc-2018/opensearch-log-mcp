# Security

Please report suspected vulnerabilities through [GitHub private vulnerability reporting](https://github.com/yc-2018/opensearch-log-mcp/security/advisories/new). Private reporting is enabled for this repository.

For issues unrelated to security, use GitHub Issues.

Do not include OpenSearch credentials, `config.local.json`, unredacted log messages, request identifiers, or customer data in a report. Include the affected version, operating system, reproduction steps, and a minimal sanitized example.

The MCP server makes read-only OpenSearch requests. Store a read-only account in the local configuration and avoid sharing that configuration file.
