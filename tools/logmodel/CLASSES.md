# Log line classes (student model)

One label per line. Pick the class that names the cause the line states, not a guess.
When a line states no cause, or the cause is outside these classes, use `unknown`.
A wrong cause is worse than `unknown`.

| class | the line says | examples | not this class |
|---|---|---|---|
| invalid-setting | a setting, env var, flag, config file or connection string is missing, empty or malformed | `env var DATABASE_URL not set`, `unknown flag --listen-adress`, `nginx: [emerg] unknown directive`, `missing key DB_PASSWORD`, `could not open config file` | a password that was sent and refused → rejected-credentials |
| connection | the app could not reach, resolve, or keep a connection to something it depends on | `ECONNREFUSED`, `no such host`, `i/o timeout` to a host, `MySQL server has gone away`, `lost its dependency` | the app's OWN probe failing (`Readiness probe failed ... connection refused`) → unknown |
| missing-schema | database tables, columns, migrations or message schema do not match what the code expects | `relation "x" does not exist`, `Unknown column`, `dirty database version`, `migration ... failed` | no space while writing db files → full-disk |
| rejected-credentials | a credential was presented and refused | `password authentication failed`, `Access denied for user`, `401 Unauthorized`, `InvalidAccessKeyId` | a credential that is missing from config → invalid-setting |
| full-disk | no space, quota, or a read-only filesystem blocked a write | `No space left on device`, `ENOSPC`, `EROFS`, `read-only file system`, `disk quota exceeded` | node eviction messages (`The node was low on resource`) → unknown |
| forbidden | permission denied by the OS or the Kubernetes API | `EACCES`, `Permission denied`, `Operation not permitted`, `is forbidden: User ... cannot` | TLS problems → certificate |
| certificate | TLS/x509 verification, expiry, or key/cert loading failed | `x509: certificate signed by unknown authority`, `CERTIFICATE_VERIFY_FAILED`, `PEM routines` | |
| port-in-use | the app could not bind a port or socket because it is taken | `EADDRINUSE`, `address already in use`, `Port 8080 was already in use` | bind refused for privileges (`bind ... permission denied`) → forbidden |
| program-defect | the program itself crashed on a bug | nil pointer, `TypeError`, `IndexError`, `NullPointerException`, `panicked at`, deadlock, segfault | a crash whose message names config → invalid-setting |
| unknown | no cause stated, normal output, or a cause outside these classes | startup/info lines, probe failures, OOMKilled, exit codes, signals, `exec format error`, scheduling, eviction, image pull | |

`name` is the one word or token from the line that the engine should match (host, env var, table, path, port, user). Empty when there is none. It must appear verbatim in the line.
