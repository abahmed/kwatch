// Package mcp serves a read-only Model Context Protocol endpoint over
// streamable HTTP. It is mounted by the dashboard at /mcp behind the
// dashboard's own sign-in and answers three tools by reading the
// dashboard's own GET endpoints in process. It has no write tool, no
// listener and no outside call. The JSON-RPC subset is small enough to
// keep here instead of a dependency: initialize, ping, tools/list and
// tools/call.
package mcp
